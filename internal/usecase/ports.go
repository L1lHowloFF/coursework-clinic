// Package usecase — слой Сценариев. Здесь собраны варианты использования
// системы (регистрация, запись к врачу, загрузка документов и т. д.).
// Слой зависит только от сущностей; хранилища и внешние сервисы описаны
// интерфейсами (портами), которые реализует слой Интерфейсов.
package usecase

import (
	"context"
	"io"
	"time"

	"clinic/internal/entity"
)

// Actor — тот, кто выполняет действие (берётся из токена авторизации).
type Actor struct {
	UserID int64
	Role   entity.Role
}

// UserRepository — хранилище учётных записей.
type UserRepository interface {
	// Create сохраняет пользователя и заполняет ID; ErrConflict, если email занят.
	Create(ctx context.Context, u *entity.User) error
	GetByID(ctx context.Context, id int64) (entity.User, error)
	GetByEmail(ctx context.Context, email string) (entity.User, error)
	ExistsWithRole(ctx context.Context, role entity.Role) (bool, error)
}

// DoctorRepository — хранилище профилей врачей и справочника специальностей.
type DoctorRepository interface {
	// CreateWithUser атомарно создаёт учётную запись врача и его профиль.
	CreateWithUser(ctx context.Context, u *entity.User, d *entity.Doctor) error
	GetByID(ctx context.Context, id int64) (entity.Doctor, error)
	GetByUserID(ctx context.Context, userID int64) (entity.Doctor, error)
	// List возвращает врачей; specialtyID = 0 — без фильтра.
	List(ctx context.Context, specialtyID int64) ([]entity.Doctor, error)
	// ReplacePhoto назначает врачу новое фото. Метаданные прежнего фото удаляются, а его
	// файлы ставятся в очередь на удаление в той же транзакции.
	ReplacePhoto(ctx context.Context, doctorID, mediaID int64) error
	ListSpecialties(ctx context.Context) ([]entity.Specialty, error)
	SpecialtyExists(ctx context.Context, id int64) (bool, error)
}

// SlotRepository — хранилище расписания.
type SlotRepository interface {
	// CreateMany сохраняет слоты целиком или не сохраняет ничего. Точные повторы
	// пропускаются, пересечение с другим слотом врача — ErrConflict.
	// Возвращает число созданных слотов.
	CreateMany(ctx context.Context, slots []entity.Slot) (int, error)
	GetByID(ctx context.Context, id int64) (entity.Slot, error)
	ListByDoctor(ctx context.Context, doctorID int64, from, to time.Time, onlyFree bool) ([]entity.Slot, error)
}

// AppointmentRepository — хранилище записей на приём.
type AppointmentRepository interface {
	// Create атомарно проверяет ограничения пациента и сохраняет запись.
	// ErrConflict, если слот занят, активных записей уже maxActive или есть
	// активная запись на пересекающееся время. Проверки и вставка неделимы:
	// одновременные заявки одного пациента выполняются по очереди.
	Create(ctx context.Context, a *entity.Appointment, maxActive int) error
	GetByID(ctx context.Context, id int64) (entity.Appointment, error)
	ListByPatient(ctx context.Context, patientID int64) ([]entity.Appointment, error)
	ListByDoctor(ctx context.Context, doctorID int64) ([]entity.Appointment, error)
	// Finish переводит активную запись в конечное состояние (отмена, завершение);
	// ErrConflict, если запись уже перестала быть активной.
	Finish(ctx context.Context, a entity.Appointment) error
}

// MediaRepository — метаданные мультимедийных файлов.
type MediaRepository interface {
	Create(ctx context.Context, m *entity.MediaFile) error
	GetByID(ctx context.Context, id int64) (entity.MediaFile, error)
	ListByAppointment(ctx context.Context, appointmentID int64) ([]entity.MediaFile, error)
	// Delete удаляет метаданные и в той же транзакции ставит файлы в очередь на удаление.
	Delete(ctx context.Context, id int64) error
}

// DeletionQueue — очередь объектов, которые нужно удалить из файлового хранилища.
// Объект остаётся в очереди, пока удаление не подтверждено.
type DeletionQueue interface {
	Enqueue(ctx context.Context, keys ...string) error
	// Due возвращает ключи, для которых подошло время очередной попытки.
	Due(ctx context.Context, limit int) ([]string, error)
	Done(ctx context.Context, key string) error
	// Failed сохраняет причину сбоя и откладывает следующую попытку.
	Failed(ctx context.Context, key string, cause error) error
}

// FileStorage — объектное хранилище содержимого файлов (S3/MinIO).
type FileStorage interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

// ImageProcessor создаёт уменьшенные копии изображений.
type ImageProcessor interface {
	// Thumbnail возвращает JPEG-превью исходного изображения.
	Thumbnail(data []byte) ([]byte, error)
}

// PasswordHasher хеширует и проверяет пароли.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) bool
}

// TokenIssuer выпускает токены доступа.
type TokenIssuer interface {
	Issue(u entity.User) (string, error)
}

// Clock возвращает текущее время (подменяется в тестах).
type Clock func() time.Time
