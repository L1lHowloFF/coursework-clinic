package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"clinic/internal/entity"
)

// Простые in-memory реализации портов: сценарии тестируются без БД,
// что и обеспечивает Чистая архитектура.

type memDoctors struct {
	DoctorRepository
	list []entity.Doctor
}

func (m *memDoctors) GetByID(_ context.Context, id int64) (entity.Doctor, error) {
	for _, d := range m.list {
		if d.ID == id {
			return d, nil
		}
	}
	return entity.Doctor{}, entity.ErrNotFound
}

func (m *memDoctors) GetByUserID(_ context.Context, uid int64) (entity.Doctor, error) {
	for _, d := range m.list {
		if d.UserID == uid {
			return d, nil
		}
	}
	return entity.Doctor{}, entity.ErrNotFound
}

type memSlots struct {
	SlotRepository
	slots map[int64]entity.Slot
	appts *memAppointments
}

func (m *memSlots) GetByID(_ context.Context, id int64) (entity.Slot, error) {
	s, ok := m.slots[id]
	if !ok {
		return s, entity.ErrNotFound
	}
	for _, a := range m.appts.items {
		if a.SlotID == id && a.Active() {
			s.Booked = true
		}
	}
	return s, nil
}

type memAppointments struct {
	AppointmentRepository
	items map[int64]entity.Appointment
}

func (m *memAppointments) Create(_ context.Context, a *entity.Appointment) error {
	for _, x := range m.items {
		if x.SlotID == a.SlotID && x.Active() {
			return entity.ErrConflict
		}
	}
	a.ID = int64(len(m.items) + 1)
	m.items[a.ID] = *a
	return nil
}

func (m *memAppointments) GetByID(_ context.Context, id int64) (entity.Appointment, error) {
	a, ok := m.items[id]
	if !ok {
		return a, entity.ErrNotFound
	}
	return a, nil
}

func (m *memAppointments) Update(_ context.Context, a entity.Appointment) error {
	m.items[a.ID] = a
	return nil
}

func (m *memAppointments) CountActiveByPatient(_ context.Context, pid int64) (int, error) {
	n := 0
	for _, a := range m.items {
		if a.PatientID == pid && a.Active() {
			n++
		}
	}
	return n, nil
}

func (m *memAppointments) HasOverlap(_ context.Context, pid int64, start, end time.Time) (bool, error) {
	probe := entity.Slot{StartsAt: start, EndsAt: end}
	for _, a := range m.items {
		if a.PatientID == pid && a.Active() && probe.Overlaps(entity.Slot{StartsAt: a.StartsAt, EndsAt: a.EndsAt}) {
			return true, nil
		}
	}
	return false, nil
}

var testNow = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

const (
	patientA = 100
	patientB = 101
	doctorU  = 200
)

func setup() *AppointmentUseCase {
	appts := &memAppointments{items: map[int64]entity.Appointment{}}
	slots := &memSlots{slots: map[int64]entity.Slot{}, appts: appts}
	day := testNow.Add(24 * time.Hour)
	for i := int64(1); i <= 10; i++ {
		start := day.Add(time.Duration(i) * 30 * time.Minute)
		slots.slots[i] = entity.Slot{ID: i, DoctorID: 1, StartsAt: start, EndsAt: start.Add(30 * time.Minute)}
	}
	// Слот 11 другого врача в то же время, что и слот 1.
	slots.slots[11] = entity.Slot{ID: 11, DoctorID: 2, StartsAt: slots.slots[1].StartsAt, EndsAt: slots.slots[1].EndsAt}
	doctors := &memDoctors{list: []entity.Doctor{{ID: 1, UserID: doctorU}, {ID: 2, UserID: 201}}}
	return NewAppointmentUseCase(doctors, slots, appts, func() time.Time { return testNow })
}

var (
	pA     = Actor{UserID: patientA, Role: entity.RolePatient}
	pB     = Actor{UserID: patientB, Role: entity.RolePatient}
	doctor = Actor{UserID: doctorU, Role: entity.RoleDoctor}
)

func TestBookHappyPath(t *testing.T) {
	uc := setup()
	a, err := uc.Book(context.Background(), pA, 1, "кашель")
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != entity.StatusBooked || a.PatientID != patientA || a.DoctorID != 1 {
		t.Fatalf("неверная запись: %+v", a)
	}
}

func TestBookRules(t *testing.T) {
	ctx := context.Background()

	t.Run("слот уже занят", func(t *testing.T) {
		uc := setup()
		uc.Book(ctx, pA, 1, "")
		if _, err := uc.Book(ctx, pB, 1, ""); !errors.Is(err, entity.ErrConflict) {
			t.Fatalf("ожидался конфликт, получено %v", err)
		}
	})

	t.Run("врач не может записываться", func(t *testing.T) {
		uc := setup()
		if _, err := uc.Book(ctx, doctor, 1, ""); !errors.Is(err, entity.ErrForbidden) {
			t.Fatalf("ожидался запрет, получено %v", err)
		}
	})

	t.Run("две записи на одно время к разным врачам", func(t *testing.T) {
		uc := setup()
		uc.Book(ctx, pA, 1, "")
		if _, err := uc.Book(ctx, pA, 11, ""); !errors.Is(err, entity.ErrConflict) {
			t.Fatalf("ожидался конфликт пересечения, получено %v", err)
		}
	})

	t.Run("лимит активных записей", func(t *testing.T) {
		uc := setup()
		for i := int64(1); i <= entity.MaxActiveAppointments; i++ {
			if _, err := uc.Book(ctx, pA, i*2, ""); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := uc.Book(ctx, pA, 1, ""); !errors.Is(err, entity.ErrConflict) {
			t.Fatalf("ожидался отказ по лимиту, получено %v", err)
		}
	})

	t.Run("несуществующий слот", func(t *testing.T) {
		uc := setup()
		if _, err := uc.Book(ctx, pA, 999, ""); !errors.Is(err, entity.ErrNotFound) {
			t.Fatalf("ожидалось «не найдено», получено %v", err)
		}
	})
}

func TestAccessToAppointment(t *testing.T) {
	ctx := context.Background()
	uc := setup()
	a, _ := uc.Book(ctx, pA, 1, "")

	if _, err := uc.Get(ctx, pB, a.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("чужой пациент не должен видеть запись, получено %v", err)
	}
	if _, err := uc.Get(ctx, doctor, a.ID); err != nil {
		t.Fatalf("лечащий врач должен видеть запись: %v", err)
	}
	other := Actor{UserID: 201, Role: entity.RoleDoctor}
	if _, err := uc.Get(ctx, other, a.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("другой врач не должен видеть запись, получено %v", err)
	}
	if _, err := uc.Cancel(ctx, pB, a.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("чужой пациент не может отменить запись, получено %v", err)
	}
}

func TestCancelFreesSlot(t *testing.T) {
	ctx := context.Background()
	uc := setup()
	a, _ := uc.Book(ctx, pA, 1, "")
	if _, err := uc.Cancel(ctx, pA, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Book(ctx, pB, 1, ""); err != nil {
		t.Fatalf("после отмены слот должен освободиться: %v", err)
	}
}

func TestCompleteOnlyByDoctor(t *testing.T) {
	ctx := context.Background()
	uc := setup()
	a, _ := uc.Book(ctx, pA, 1, "")
	if _, err := uc.Complete(ctx, pA, a.ID, "сам себе поставил диагноз"); !errors.Is(err, entity.ErrForbidden) {
		t.Fatalf("пациент не может завершить приём, получено %v", err)
	}
	uc.now = func() time.Time { return a.StartsAt.Add(10 * time.Minute) }
	done, err := uc.Complete(ctx, doctor, a.ID, "ОРВИ")
	if err != nil || done.Status != entity.StatusCompleted {
		t.Fatalf("врач должен завершить приём: %+v, %v", done, err)
	}
}
