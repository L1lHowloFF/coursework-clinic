package usecase

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"

	"clinic/internal/entity"
)

// MediaUseCase — работа с мультимедийными файлами: фото врачей и медицинские
// документы пациентов (снимки, результаты анализов) с автоматическими превью.
type MediaUseCase struct {
	doctors      DoctorRepository
	appointments AppointmentRepository
	media        MediaRepository
	storage      FileStorage
	images       ImageProcessor
	maxSize      int64
	now          Clock
}

func NewMediaUseCase(doctors DoctorRepository, appointments AppointmentRepository, media MediaRepository,
	storage FileStorage, images ImageProcessor, maxSize int64, now Clock) *MediaUseCase {
	return &MediaUseCase{doctors: doctors, appointments: appointments, media: media,
		storage: storage, images: images, maxSize: maxSize, now: now}
}

// UploadInput — загружаемый файл.
type UploadInput struct {
	Name    string
	Content io.Reader
}

// UploadDoctorPhoto загружает фото врача (администратор или сам врач).
// Прежнее фото, если оно было, удаляется из БД и хранилища, чтобы не копились файлы-сироты.
func (uc *MediaUseCase) UploadDoctorPhoto(ctx context.Context, actor Actor, doctorID int64, in UploadInput) (entity.MediaFile, error) {
	if err := canManage(ctx, uc.doctors, actor, doctorID); err != nil {
		return entity.MediaFile{}, err
	}
	d, err := uc.doctors.GetByID(ctx, doctorID)
	if err != nil {
		return entity.MediaFile{}, err
	}
	m, err := uc.store(ctx, actor, entity.MediaDoctorPhoto, nil, in)
	if err != nil {
		return m, err
	}
	if err := uc.doctors.SetPhoto(ctx, doctorID, m.ID); err != nil {
		uc.removeObjects(ctx, m)
		return m, err
	}
	if d.PhotoID != nil {
		uc.removeOldPhoto(ctx, *d.PhotoID)
	}
	return m, nil
}

// removeOldPhoto удаляет заменённое фото врача. Ошибка только журналируется:
// новое фото уже сохранено, и запрос пользователя выполнен.
func (uc *MediaUseCase) removeOldPhoto(ctx context.Context, id int64) {
	old, err := uc.media.GetByID(ctx, id)
	if err != nil {
		log.Printf("старое фото %d не найдено: %v", id, err)
		return
	}
	if err := uc.media.Delete(ctx, id); err != nil {
		log.Printf("не удалось удалить запись о старом фото %d: %v", id, err)
		return
	}
	uc.removeObjects(ctx, old)
}

// UploadDocument прикрепляет медицинский документ к записи на приём.
// Загружать может только пациент — владелец записи — и только к неотменённой записи.
func (uc *MediaUseCase) UploadDocument(ctx context.Context, actor Actor, appointmentID int64, in UploadInput) (entity.MediaFile, error) {
	if actor.Role != entity.RolePatient {
		return entity.MediaFile{}, fmt.Errorf("%w: документы прикрепляет пациент", entity.ErrForbidden)
	}
	a, err := uc.appointments.GetByID(ctx, appointmentID)
	if err != nil {
		return entity.MediaFile{}, err
	}
	if a.PatientID != actor.UserID {
		return entity.MediaFile{}, entity.ErrNotFound
	}
	if a.Status == entity.StatusCancelled {
		return entity.MediaFile{}, fmt.Errorf("%w: запись отменена", entity.ErrConflict)
	}
	return uc.store(ctx, actor, entity.MediaMedicalDocument, &appointmentID, in)
}

// ListForAppointment — документы, прикреплённые к записи.
func (uc *MediaUseCase) ListForAppointment(ctx context.Context, actor Actor, appointmentID int64) ([]entity.MediaFile, error) {
	a, err := uc.appointments.GetByID(ctx, appointmentID)
	if err != nil {
		return nil, err
	}
	if err := canSeeAppointment(ctx, uc.doctors, actor, a); err != nil {
		return nil, err
	}
	return uc.media.ListByAppointment(ctx, appointmentID)
}

// Content — открытый для чтения файл.
type Content struct {
	File entity.MediaFile
	Body io.ReadCloser
	// ContentType — тип отдаваемого содержимого (у превью всегда image/jpeg).
	ContentType string
}

// Open открывает файл (или его превью) на чтение с проверкой прав:
// фото врачей доступны всем, документы — пациенту, его врачу и администратору.
func (uc *MediaUseCase) Open(ctx context.Context, actor *Actor, id int64, thumbnail bool) (Content, error) {
	m, err := uc.media.GetByID(ctx, id)
	if err != nil {
		return Content{}, err
	}
	if m.Kind == entity.MediaMedicalDocument {
		if actor == nil {
			return Content{}, entity.ErrUnauthorized
		}
		a, err := uc.appointments.GetByID(ctx, *m.AppointmentID)
		if err != nil {
			return Content{}, err
		}
		if err := canSeeAppointment(ctx, uc.doctors, *actor, a); err != nil {
			return Content{}, err
		}
	}
	key, ct := m.ObjectKey, m.ContentType
	if thumbnail {
		if m.ThumbnailKey == "" {
			return Content{}, fmt.Errorf("%w: у файла нет превью", entity.ErrNotFound)
		}
		key, ct = m.ThumbnailKey, "image/jpeg"
	}
	body, err := uc.storage.Get(ctx, key)
	if err != nil {
		return Content{}, err
	}
	return Content{File: m, Body: body, ContentType: ct}, nil
}

// Delete удаляет медицинский документ (только его владелец).
func (uc *MediaUseCase) Delete(ctx context.Context, actor Actor, id int64) error {
	m, err := uc.media.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if m.Kind != entity.MediaMedicalDocument || m.OwnerID != actor.UserID {
		return entity.ErrNotFound
	}
	if err := uc.media.Delete(ctx, id); err != nil {
		return err
	}
	uc.removeObjects(ctx, m)
	return nil
}

// store проверяет файл, определяет его настоящий тип по содержимому,
// сохраняет оригинал и превью в хранилище, а метаданные — в БД.
func (uc *MediaUseCase) store(ctx context.Context, actor Actor, kind entity.MediaKind, appointmentID *int64, in UploadInput) (entity.MediaFile, error) {
	data, err := io.ReadAll(io.LimitReader(in.Content, uc.maxSize+1))
	if err != nil {
		return entity.MediaFile{}, err
	}
	// Тип определяется по первым байтам файла, а не по заголовку клиента.
	ct := http.DetectContentType(data)
	m, err := entity.NewMediaFile(actor.UserID, kind, in.Name, ct, int64(len(data)), uc.maxSize, uc.now())
	if err != nil {
		return m, err
	}
	m.AppointmentID = appointmentID
	id := randomID()
	m.ObjectKey = fmt.Sprintf("%s/%s%s", kind, id, extension(ct))

	if err := uc.storage.Put(ctx, m.ObjectKey, bytes.NewReader(data), m.Size, ct); err != nil {
		return m, err
	}
	if m.IsImage() {
		thumb, err := uc.images.Thumbnail(data)
		if err != nil {
			uc.removeObjects(ctx, m)
			return m, fmt.Errorf("%w: не удалось прочитать изображение", entity.ErrValidation)
		}
		m.ThumbnailKey = fmt.Sprintf("%s/%s_thumb.jpg", kind, id)
		if err := uc.storage.Put(ctx, m.ThumbnailKey, bytes.NewReader(thumb), int64(len(thumb)), "image/jpeg"); err != nil {
			uc.removeObjects(ctx, m)
			return m, err
		}
	}
	if err := uc.media.Create(ctx, &m); err != nil {
		uc.removeObjects(ctx, m)
		return m, err
	}
	return m, nil
}

func (uc *MediaUseCase) removeObjects(ctx context.Context, m entity.MediaFile) {
	for _, k := range []string{m.ObjectKey, m.ThumbnailKey} {
		if k == "" {
			continue
		}
		if err := uc.storage.Delete(ctx, k); err != nil {
			log.Printf("не удалось удалить объект %s: %v", k, err)
		}
	}
}

func randomID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func extension(contentType string) string {
	switch contentType {
	case "application/pdf":
		return ".pdf"
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	}
	return ""
}
