package entity

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func TestNewSlot(t *testing.T) {
	tests := []struct {
		name       string
		start, end time.Time
		wantErr    error
	}{
		{"обычный приём 30 минут", now.Add(time.Hour), now.Add(90 * time.Minute), nil},
		{"слишком короткий", now.Add(time.Hour), now.Add(time.Hour + 5*time.Minute), ErrValidation},
		{"слишком длинный", now.Add(time.Hour), now.Add(4 * time.Hour), ErrValidation},
		{"в прошлом", now.Add(-time.Hour), now.Add(-30 * time.Minute), ErrValidation},
		{"конец раньше начала", now.Add(2 * time.Hour), now.Add(time.Hour), ErrValidation},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewSlot(1, tt.start, tt.end, now)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ошибка %v, ожидалась %v", err, tt.wantErr)
			}
		})
	}
}

func TestGenerateSlots(t *testing.T) {
	from := now.Add(24 * time.Hour)
	slots, err := GenerateSlots(1, from, from.Add(3*time.Hour+10*time.Minute), 30*time.Minute, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 6 {
		t.Fatalf("создано %d слотов, ожидалось 6 (остаток 10 минут не должен становиться слотом)", len(slots))
	}
	for i := 1; i < len(slots); i++ {
		if slots[i].Overlaps(slots[i-1]) {
			t.Fatalf("слоты %d и %d пересекаются", i-1, i)
		}
	}
	if _, err := GenerateSlots(1, from, from.Add(15*24*time.Hour), time.Hour, now); !errors.Is(err, ErrValidation) {
		t.Fatalf("интервал больше 14 дней должен отклоняться, получено %v", err)
	}
}

func TestSlotOverlaps(t *testing.T) {
	a := Slot{StartsAt: now, EndsAt: now.Add(time.Hour)}
	cases := map[string]struct {
		b    Slot
		want bool
	}{
		"внутри":        {Slot{StartsAt: now.Add(10 * time.Minute), EndsAt: now.Add(20 * time.Minute)}, true},
		"частично":      {Slot{StartsAt: now.Add(30 * time.Minute), EndsAt: now.Add(90 * time.Minute)}, true},
		"встык после":   {Slot{StartsAt: now.Add(time.Hour), EndsAt: now.Add(2 * time.Hour)}, false},
		"встык до":      {Slot{StartsAt: now.Add(-time.Hour), EndsAt: now}, false},
		"полностью вне": {Slot{StartsAt: now.Add(3 * time.Hour), EndsAt: now.Add(4 * time.Hour)}, false},
	}
	for name, c := range cases {
		if got := a.Overlaps(c.b); got != c.want {
			t.Errorf("%s: Overlaps = %v, ожидалось %v", name, got, c.want)
		}
	}
}

func TestNewAppointment(t *testing.T) {
	free := Slot{ID: 7, DoctorID: 3, StartsAt: now.Add(time.Hour), EndsAt: now.Add(90 * time.Minute)}
	a, err := NewAppointment(5, free, "  болит голова ", now)
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != StatusBooked || a.DoctorID != 3 || a.SlotID != 7 || a.Complaint != "болит голова" {
		t.Fatalf("неверно заполнена запись: %+v", a)
	}

	booked := free
	booked.Booked = true
	if _, err := NewAppointment(5, booked, "", now); !errors.Is(err, ErrConflict) {
		t.Fatalf("занятый слот: ошибка %v, ожидался конфликт", err)
	}
	past := free
	past.StartsAt = now.Add(-time.Minute)
	if _, err := NewAppointment(5, past, "", now); !errors.Is(err, ErrValidation) {
		t.Fatalf("прошедший слот: ошибка %v", err)
	}
}

func TestAppointmentCancel(t *testing.T) {
	mk := func(in time.Duration) Appointment {
		return Appointment{Status: StatusBooked, StartsAt: now.Add(in), EndsAt: now.Add(in + 30*time.Minute)}
	}
	tests := []struct {
		name    string
		a       Appointment
		role    Role
		wantErr error
	}{
		{"пациент за сутки", mk(24 * time.Hour), RolePatient, nil},
		{"пациент за час — поздно", mk(time.Hour), RolePatient, ErrConflict},
		{"врач за час — можно", mk(time.Hour), RoleDoctor, nil},
		{"приём уже начался", mk(-time.Minute), RoleAdmin, ErrConflict},
		{"уже отменена", Appointment{Status: StatusCancelled, StartsAt: now.Add(48 * time.Hour)}, RolePatient, ErrConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.a.Cancel(tt.role, now)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ошибка %v, ожидалась %v", err, tt.wantErr)
			}
			if err == nil && tt.a.Status != StatusCancelled {
				t.Fatal("статус не изменился на cancelled")
			}
		})
	}
}

func TestAppointmentComplete(t *testing.T) {
	a := Appointment{Status: StatusBooked, StartsAt: now.Add(time.Hour)}
	if err := a.Complete("ОРВИ", now); !errors.Is(err, ErrConflict) {
		t.Fatalf("нельзя завершить будущий приём, получено %v", err)
	}
	if err := a.Complete(" ОРВИ ", now.Add(time.Hour+5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if a.Status != StatusCompleted || a.DoctorNotes != "ОРВИ" {
		t.Fatalf("неверное состояние после завершения: %+v", a)
	}
}

func TestNewMediaFile(t *testing.T) {
	const limit = 10 << 20
	tests := []struct {
		name    string
		kind    MediaKind
		ct      string
		size    int64
		wantErr bool
	}{
		{"фото JPEG", MediaDoctorPhoto, "image/jpeg", 1000, false},
		{"фото PDF нельзя", MediaDoctorPhoto, "application/pdf", 1000, true},
		{"документ PDF", MediaMedicalDocument, "application/pdf", 1000, false},
		{"документ exe нельзя", MediaMedicalDocument, "application/octet-stream", 1000, true},
		{"пустой файл", MediaMedicalDocument, "image/png", 0, true},
		{"слишком большой", MediaMedicalDocument, "image/png", limit + 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewMediaFile(1, tt.kind, "f", tt.ct, tt.size, limit, now)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ошибка %v, ожидалась ошибка: %v", err, tt.wantErr)
			}
		})
	}
	m, _ := NewMediaFile(1, MediaMedicalDocument, `..\..\etc\passwd.png`, "image/png", 10, limit, now)
	if m.OriginalName != "passwd.png" {
		t.Fatalf("имя файла не очищено от пути: %q", m.OriginalName)
	}
}

func TestNewUser(t *testing.T) {
	u, err := NewUser("  Ivan@Mail.RU ", "Иванов Иван", "", RolePatient)
	if err != nil || u.Email != "ivan@mail.ru" {
		t.Fatalf("email должен нормализоваться: %q, %v", u.Email, err)
	}
	if _, err := NewUser("not-email", "Иванов Иван", "", RolePatient); !errors.Is(err, ErrValidation) {
		t.Fatal("некорректный email должен отклоняться")
	}
	if _, err := NewUser("a@b.ru", "Иванов", "", Role("root")); !errors.Is(err, ErrValidation) {
		t.Fatal("неизвестная роль должна отклоняться")
	}
	if err := ValidatePassword("1234567"); !errors.Is(err, ErrValidation) {
		t.Fatal("короткий пароль должен отклоняться")
	}
}

// Предел bcrypt — 72 байта, а не символа: 37 букв кириллицы занимают 74 байта.
func TestPasswordUpperBound(t *testing.T) {
	for p, ok := range map[string]bool{
		strings.Repeat("a", 72): true,
		strings.Repeat("a", 73): false,
		strings.Repeat("я", 36): true,
		strings.Repeat("я", 37): false,
	} {
		if err := ValidatePassword(p); ok != (err == nil) || (!ok && !errors.Is(err, ErrValidation)) {
			t.Errorf("пароль %d байт: ошибка %v, допустим: %v", len(p), err, ok)
		}
	}
}
