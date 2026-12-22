package entity

import (
	"fmt"
	"path"
	"strings"
	"time"
)

// MediaKind — назначение мультимедийного файла.
type MediaKind string

const (
	// MediaDoctorPhoto — фотография врача в карточке.
	MediaDoctorPhoto MediaKind = "doctor_photo"
	// MediaMedicalDocument — медицинский документ пациента (снимок, результат анализа),
	// прикреплённый к записи на приём.
	MediaMedicalDocument MediaKind = "medical_document"
)

// Допустимые типы содержимого.
var (
	imageTypes    = map[string]bool{"image/jpeg": true, "image/png": true}
	documentTypes = map[string]bool{"image/jpeg": true, "image/png": true, "application/pdf": true}
)

// MediaFile — сведения о файле в объектном хранилище.
type MediaFile struct {
	ID            int64
	OwnerID       int64
	Kind          MediaKind
	AppointmentID *int64
	OriginalName  string
	ContentType   string
	Size          int64
	ObjectKey     string
	// ThumbnailKey — ключ уменьшенной копии (только для изображений).
	ThumbnailKey string
	CreatedAt    time.Time
}

// IsImage сообщает, является ли файл изображением.
func (m MediaFile) IsImage() bool { return imageTypes[m.ContentType] }

// Keys возвращает ключи всех объектов файла в хранилище: оригинала и превью.
func (m MediaFile) Keys() []string {
	keys := []string{m.ObjectKey}
	if m.ThumbnailKey != "" {
		keys = append(keys, m.ThumbnailKey)
	}
	return keys
}

// NewMediaFile проверяет тип и размер файла в зависимости от его назначения.
func NewMediaFile(ownerID int64, kind MediaKind, name, contentType string, size, maxSize int64, now time.Time) (MediaFile, error) {
	switch {
	case size <= 0:
		return MediaFile{}, fmt.Errorf("%w: пустой файл", ErrValidation)
	case size > maxSize:
		return MediaFile{}, fmt.Errorf("%w: файл больше %d МБ", ErrValidation, maxSize>>20)
	}
	switch kind {
	case MediaDoctorPhoto:
		if !imageTypes[contentType] {
			return MediaFile{}, fmt.Errorf("%w: фото врача должно быть в формате JPEG или PNG", ErrValidation)
		}
	case MediaMedicalDocument:
		if !documentTypes[contentType] {
			return MediaFile{}, fmt.Errorf("%w: документ должен быть JPEG, PNG или PDF", ErrValidation)
		}
	default:
		return MediaFile{}, fmt.Errorf("%w: неизвестный тип медиафайла", ErrValidation)
	}
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "." || name == "/" || name == "" {
		name = "file"
	}
	return MediaFile{
		OwnerID:      ownerID,
		Kind:         kind,
		OriginalName: name,
		ContentType:  contentType,
		Size:         size,
		CreatedAt:    now,
	}, nil
}
