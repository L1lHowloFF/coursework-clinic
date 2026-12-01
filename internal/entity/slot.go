package entity

import (
	"fmt"
	"time"
)

// Ограничения на длительность приёма.
const (
	MinSlotDuration = 10 * time.Minute
	MaxSlotDuration = 2 * time.Hour
)

// Slot — интервал времени в расписании врача, на который можно записаться.
type Slot struct {
	ID       int64
	DoctorID int64
	StartsAt time.Time
	EndsAt   time.Time
	// Booked — занят ли слот активной записью (вычисляется хранилищем).
	Booked bool
}

// NewSlot создаёт слот и проверяет бизнес-правила расписания:
// приём длится от 10 минут до 2 часов и не может начинаться в прошлом.
func NewSlot(doctorID int64, start, end, now time.Time) (Slot, error) {
	d := end.Sub(start)
	switch {
	case d < MinSlotDuration || d > MaxSlotDuration:
		return Slot{}, fmt.Errorf("%w: длительность приёма должна быть от %v до %v", ErrValidation, MinSlotDuration, MaxSlotDuration)
	case !start.After(now):
		return Slot{}, fmt.Errorf("%w: нельзя создать слот в прошлом", ErrValidation)
	}
	return Slot{DoctorID: doctorID, StartsAt: start.UTC(), EndsAt: end.UTC()}, nil
}

// Overlaps сообщает, пересекаются ли два интервала.
func (s Slot) Overlaps(o Slot) bool {
	return s.StartsAt.Before(o.EndsAt) && o.StartsAt.Before(s.EndsAt)
}

// GenerateSlots нарезает рабочий интервал [from, to) на слоты длительностью step.
func GenerateSlots(doctorID int64, from, to time.Time, step time.Duration, now time.Time) ([]Slot, error) {
	if !to.After(from) {
		return nil, fmt.Errorf("%w: конец интервала раньше начала", ErrValidation)
	}
	if to.Sub(from) > 14*24*time.Hour {
		return nil, fmt.Errorf("%w: за раз можно создать расписание не более чем на 14 дней", ErrValidation)
	}
	var slots []Slot
	for t := from; !t.Add(step).After(to); t = t.Add(step) {
		s, err := NewSlot(doctorID, t, t.Add(step), now)
		if err != nil {
			return nil, err
		}
		slots = append(slots, s)
	}
	if len(slots) == 0 {
		return nil, fmt.Errorf("%w: в интервал не помещается ни одного приёма", ErrValidation)
	}
	return slots, nil
}
