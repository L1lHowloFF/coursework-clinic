package entity

import (
	"fmt"
	"strings"
	"time"
)

// AppointmentStatus — состояние записи на приём.
type AppointmentStatus string

const (
	StatusBooked    AppointmentStatus = "booked"
	StatusCancelled AppointmentStatus = "cancelled"
	StatusCompleted AppointmentStatus = "completed"
)

// CancelDeadline — позже этого срока до начала приёма пациент отменить запись не может.
const CancelDeadline = 2 * time.Hour

// MaxActiveAppointments — сколько одновременно активных записей может иметь пациент.
const MaxActiveAppointments = 5

// Appointment — запись пациента на приём к врачу.
type Appointment struct {
	ID          int64
	PatientID   int64
	DoctorID    int64
	SlotID      int64
	StartsAt    time.Time
	EndsAt      time.Time
	Status      AppointmentStatus
	Complaint   string
	DoctorNotes string
	CreatedAt   time.Time

	// Поля для отображения (заполняются хранилищем).
	PatientName string
	DoctorName  string
	Specialty   string
	Cabinet     string
}

// NewAppointment создаёт запись на свободный слот, который ещё не начался.
func NewAppointment(patientID int64, slot Slot, complaint string, now time.Time) (Appointment, error) {
	if slot.Booked {
		return Appointment{}, fmt.Errorf("%w: слот уже занят", ErrConflict)
	}
	if !slot.StartsAt.After(now) {
		return Appointment{}, fmt.Errorf("%w: приём уже начался или прошёл", ErrValidation)
	}
	complaint = strings.TrimSpace(complaint)
	if len([]rune(complaint)) > 1000 {
		return Appointment{}, fmt.Errorf("%w: описание жалоб длиннее 1000 символов", ErrValidation)
	}
	return Appointment{
		PatientID: patientID,
		DoctorID:  slot.DoctorID,
		SlotID:    slot.ID,
		StartsAt:  slot.StartsAt,
		EndsAt:    slot.EndsAt,
		Status:    StatusBooked,
		Complaint: complaint,
		CreatedAt: now,
	}, nil
}

// Cancel отменяет запись. Пациент может отменить её не позднее чем за 2 часа
// до приёма; врач и администратор — в любой момент до начала.
func (a *Appointment) Cancel(by Role, now time.Time) error {
	if a.Status != StatusBooked {
		return fmt.Errorf("%w: отменить можно только активную запись", ErrConflict)
	}
	if !a.StartsAt.After(now) {
		return fmt.Errorf("%w: приём уже начался", ErrConflict)
	}
	if by == RolePatient && a.StartsAt.Sub(now) < CancelDeadline {
		return fmt.Errorf("%w: отмена возможна не позднее чем за %v до приёма", ErrConflict, CancelDeadline)
	}
	a.Status = StatusCancelled
	return nil
}

// Complete отмечает, что приём состоялся, и сохраняет заключение врача.
func (a *Appointment) Complete(notes string, now time.Time) error {
	if a.Status != StatusBooked {
		return fmt.Errorf("%w: завершить можно только активную запись", ErrConflict)
	}
	if now.Before(a.StartsAt) {
		return fmt.Errorf("%w: приём ещё не начался", ErrConflict)
	}
	a.Status = StatusCompleted
	a.DoctorNotes = strings.TrimSpace(notes)
	return nil
}

// Active сообщает, является ли запись действующей.
func (a Appointment) Active() bool { return a.Status == StatusBooked }
