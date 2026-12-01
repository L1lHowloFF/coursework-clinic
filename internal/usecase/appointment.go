package usecase

import (
	"context"
	"fmt"

	"clinic/internal/entity"
)

// AppointmentUseCase — запись на приём, отмена, завершение и история приёмов.
type AppointmentUseCase struct {
	doctors      DoctorRepository
	slots        SlotRepository
	appointments AppointmentRepository
	now          Clock
}

func NewAppointmentUseCase(doctors DoctorRepository, slots SlotRepository, appointments AppointmentRepository, now Clock) *AppointmentUseCase {
	return &AppointmentUseCase{doctors: doctors, slots: slots, appointments: appointments, now: now}
}

// Book записывает пациента на слот.
//
// Правила: записываться может только пациент; не больше 5 активных записей;
// нельзя иметь две записи на одно и то же время; слот должен быть свободен
// (последнее дополнительно гарантирует уникальный индекс в БД).
func (uc *AppointmentUseCase) Book(ctx context.Context, actor Actor, slotID int64, complaint string) (entity.Appointment, error) {
	if actor.Role != entity.RolePatient {
		return entity.Appointment{}, fmt.Errorf("%w: записываться на приём может только пациент", entity.ErrForbidden)
	}
	slot, err := uc.slots.GetByID(ctx, slotID)
	if err != nil {
		return entity.Appointment{}, err
	}
	a, err := entity.NewAppointment(actor.UserID, slot, complaint, uc.now())
	if err != nil {
		return entity.Appointment{}, err
	}
	n, err := uc.appointments.CountActiveByPatient(ctx, actor.UserID)
	if err != nil {
		return entity.Appointment{}, err
	}
	if n >= entity.MaxActiveAppointments {
		return entity.Appointment{}, fmt.Errorf("%w: не больше %d активных записей", entity.ErrConflict, entity.MaxActiveAppointments)
	}
	overlap, err := uc.appointments.HasOverlap(ctx, actor.UserID, slot.StartsAt, slot.EndsAt)
	if err != nil {
		return entity.Appointment{}, err
	}
	if overlap {
		return entity.Appointment{}, fmt.Errorf("%w: у вас уже есть запись на это время", entity.ErrConflict)
	}
	if err := uc.appointments.Create(ctx, &a); err != nil {
		return entity.Appointment{}, err
	}
	return uc.appointments.GetByID(ctx, a.ID)
}

// Cancel отменяет запись (пациент — свою, врач — к себе, администратор — любую).
func (uc *AppointmentUseCase) Cancel(ctx context.Context, actor Actor, id int64) (entity.Appointment, error) {
	a, err := uc.Get(ctx, actor, id)
	if err != nil {
		return a, err
	}
	if err := a.Cancel(actor.Role, uc.now()); err != nil {
		return a, err
	}
	return a, uc.appointments.Update(ctx, a)
}

// Complete завершает приём и сохраняет заключение. Только лечащий врач.
func (uc *AppointmentUseCase) Complete(ctx context.Context, actor Actor, id int64, notes string) (entity.Appointment, error) {
	if actor.Role != entity.RoleDoctor {
		return entity.Appointment{}, entity.ErrForbidden
	}
	a, err := uc.Get(ctx, actor, id)
	if err != nil {
		return a, err
	}
	if err := a.Complete(notes, uc.now()); err != nil {
		return a, err
	}
	return a, uc.appointments.Update(ctx, a)
}

// ListMine — записи текущего пользователя: пациента — его визиты, врача — его приёмы.
func (uc *AppointmentUseCase) ListMine(ctx context.Context, actor Actor) ([]entity.Appointment, error) {
	switch actor.Role {
	case entity.RolePatient:
		return uc.appointments.ListByPatient(ctx, actor.UserID)
	case entity.RoleDoctor:
		d, err := uc.doctors.GetByUserID(ctx, actor.UserID)
		if err != nil {
			return nil, err
		}
		return uc.appointments.ListByDoctor(ctx, d.ID)
	default:
		return nil, entity.ErrForbidden
	}
}

// Get возвращает запись, если у actor есть к ней доступ. Чужая запись выглядит
// как несуществующая, чтобы не раскрывать её наличие.
func (uc *AppointmentUseCase) Get(ctx context.Context, actor Actor, id int64) (entity.Appointment, error) {
	a, err := uc.appointments.GetByID(ctx, id)
	if err != nil {
		return a, err
	}
	if err := canSeeAppointment(ctx, uc.doctors, actor, a); err != nil {
		return entity.Appointment{}, err
	}
	return a, nil
}

func canSeeAppointment(ctx context.Context, doctors DoctorRepository, actor Actor, a entity.Appointment) error {
	switch actor.Role {
	case entity.RoleAdmin:
		return nil
	case entity.RolePatient:
		if a.PatientID == actor.UserID {
			return nil
		}
	case entity.RoleDoctor:
		d, err := doctors.GetByUserID(ctx, actor.UserID)
		if err != nil {
			return err
		}
		if d.ID == a.DoctorID {
			return nil
		}
	}
	return entity.ErrNotFound
}
