package usecase

import (
	"context"
	"fmt"
	"time"

	"clinic/internal/entity"
)

// ScheduleUseCase — формирование и просмотр расписания врачей.
type ScheduleUseCase struct {
	doctors DoctorRepository
	slots   SlotRepository
	now     Clock
}

func NewScheduleUseCase(doctors DoctorRepository, slots SlotRepository, now Clock) *ScheduleUseCase {
	return &ScheduleUseCase{doctors: doctors, slots: slots, now: now}
}

// GenerateInput — рабочий интервал врача и длительность одного приёма.
type GenerateInput struct {
	DoctorID int64
	From     time.Time
	To       time.Time
	Step     time.Duration
}

// Generate нарезает рабочее время врача на слоты. Уже существующие слоты не дублируются.
func (uc *ScheduleUseCase) Generate(ctx context.Context, actor Actor, in GenerateInput) (int, error) {
	if err := canManage(ctx, uc.doctors, actor, in.DoctorID); err != nil {
		return 0, err
	}
	slots, err := entity.GenerateSlots(in.DoctorID, in.From, in.To, in.Step, uc.now())
	if err != nil {
		return 0, err
	}
	return uc.slots.CreateMany(ctx, slots)
}

// List возвращает слоты врача в интервале (по умолчанию — ближайшие 7 дней).
func (uc *ScheduleUseCase) List(ctx context.Context, doctorID int64, from, to time.Time, onlyFree bool) ([]entity.Slot, error) {
	if _, err := uc.doctors.GetByID(ctx, doctorID); err != nil {
		return nil, err
	}
	if from.IsZero() {
		from = uc.now()
	}
	if to.IsZero() {
		to = from.Add(7 * 24 * time.Hour)
	}
	if to.Sub(from) > 31*24*time.Hour {
		return nil, fmt.Errorf("%w: интервал не больше 31 дня", entity.ErrValidation)
	}
	return uc.slots.ListByDoctor(ctx, doctorID, from, to, onlyFree)
}
