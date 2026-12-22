package repository_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"clinic/internal/adapter/repository"
	"clinic/internal/entity"
	"clinic/internal/infrastructure/database"
	"clinic/internal/usecase"
	"clinic/migrations"
)

// Интеграционные тесты работают с настоящей PostgreSQL и проверяют то, что
// нельзя проверить на реализациях портов в памяти: поведение при одновременных
// запросах. Адрес отдельной тестовой базы передаётся в TEST_DATABASE_URL,
// без него тесты пропускаются.

type env struct {
	pool     *pgxpool.Pool
	users    *repository.UserRepo
	doctors  *repository.DoctorRepo
	slots    *repository.SlotRepo
	appts    *repository.AppointmentRepo
	media    *repository.MediaRepo
	booking  *usecase.AppointmentUseCase
	schedule *usecase.ScheduleUseCase
	seq      int
}

var admin = usecase.Actor{UserID: 1, Role: entity.RoleAdmin}

func newEnv(t *testing.T) *env {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL не задан")
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	// Схема пересоздаётся, поэтому рабочую базу использовать нельзя.
	if name := pool.Config().ConnConfig.Database; !strings.HasSuffix(name, "_test") {
		t.Fatalf("имя тестовой базы должно заканчиваться на _test, получено %q", name)
	}
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	e := &env{
		pool:    pool,
		users:   repository.NewUserRepo(pool),
		doctors: repository.NewDoctorRepo(pool),
		slots:   repository.NewSlotRepo(pool),
		appts:   repository.NewAppointmentRepo(pool),
		media:   repository.NewMediaRepo(pool),
	}
	e.booking = usecase.NewAppointmentUseCase(e.doctors, e.slots, e.appts, time.Now)
	e.schedule = usecase.NewScheduleUseCase(e.doctors, e.slots, time.Now)
	return e
}

func (e *env) patient(t *testing.T) usecase.Actor {
	t.Helper()
	e.seq++
	u := entity.User{Email: fmt.Sprintf("p%d@test.local", e.seq), PasswordHash: "x", FullName: "Пациент", Role: entity.RolePatient, CreatedAt: time.Now()}
	if err := e.users.Create(context.Background(), &u); err != nil {
		t.Fatal(err)
	}
	return usecase.Actor{UserID: u.ID, Role: entity.RolePatient}
}

func (e *env) doctor(t *testing.T) entity.Doctor {
	t.Helper()
	e.seq++
	u := entity.User{Email: fmt.Sprintf("d%d@test.local", e.seq), PasswordHash: "x", FullName: "Врач", Role: entity.RoleDoctor, CreatedAt: time.Now()}
	d := entity.Doctor{SpecialtyID: 1, Cabinet: "1"}
	if err := e.doctors.CreateWithUser(context.Background(), &u, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

// slot создаёт новому врачу один получасовой слот со сдвигом offset от базового времени.
func (e *env) slot(t *testing.T, offset time.Duration) int64 {
	t.Helper()
	ctx := context.Background()
	d := e.doctor(t)
	start := baseTime().Add(offset)
	if _, err := e.schedule.Generate(ctx, admin, usecase.GenerateInput{DoctorID: d.ID, From: start, To: start.Add(30 * time.Minute), Step: 30 * time.Minute}); err != nil {
		t.Fatal(err)
	}
	list, err := e.slots.ListByDoctor(ctx, d.ID, start, start.Add(time.Hour), true)
	if err != nil || len(list) != 1 {
		t.Fatalf("слот не создан: %v, %v", list, err)
	}
	return list[0].ID
}

func baseTime() time.Time {
	return time.Now().UTC().Add(48 * time.Hour).Truncate(24 * time.Hour).Add(9 * time.Hour)
}

// parallel одновременно запускает функции и возвращает число успешных.
// Любая ошибка, кроме конфликта, считается провалом теста.
func parallel(t *testing.T, fns ...func() error) int {
	t.Helper()
	start := make(chan struct{})
	errs := make([]error, len(fns))
	var wg sync.WaitGroup
	for i, fn := range fns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = fn()
		}()
	}
	close(start)
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, entity.ErrConflict):
			t.Fatalf("ожидался конфликт, получено: %v", err)
		}
	}
	return ok
}

func (e *env) book(a usecase.Actor, slotID int64) func() error {
	return func() error {
		_, err := e.booking.Book(context.Background(), a, slotID, "")
		return err
	}
}

// Четыре активные записи и восемь одновременных заявок на разное время:
// лимит в пять записей не должен быть превышен.
func TestActiveLimitUnderConcurrency(t *testing.T) {
	e := newEnv(t)
	for round := 0; round < 10; round++ {
		p := e.patient(t)
		for i := 0; i < entity.MaxActiveAppointments-1; i++ {
			if err := e.book(p, e.slot(t, time.Duration(i)*time.Hour))(); err != nil {
				t.Fatal(err)
			}
		}
		var fns []func() error
		for i := 0; i < 8; i++ {
			fns = append(fns, e.book(p, e.slot(t, time.Duration(10+i)*time.Hour)))
		}
		if ok := parallel(t, fns...); ok != 1 {
			t.Fatalf("раунд %d: создано %d записей сверх четырёх, допустима одна", round, ok)
		}
	}
}

// Одновременные заявки одного пациента на 09:00–09:30 и 09:15–09:45 к разным врачам.
func TestPatientOverlapUnderConcurrency(t *testing.T) {
	e := newEnv(t)
	for round := 0; round < 10; round++ {
		p := e.patient(t)
		if ok := parallel(t, e.book(p, e.slot(t, 0)), e.book(p, e.slot(t, 15*time.Minute))); ok != 1 {
			t.Fatalf("раунд %d: создано %d пересекающихся записей, допустима одна", round, ok)
		}
	}
}

// Несколько пациентов одновременно занимают один слот.
func TestSameSlotUnderConcurrency(t *testing.T) {
	e := newEnv(t)
	id := e.slot(t, 0)
	var fns []func() error
	for i := 0; i < 8; i++ {
		fns = append(fns, e.book(e.patient(t), id))
	}
	if ok := parallel(t, fns...); ok != 1 {
		t.Fatalf("слот занят %d раз", ok)
	}
}

// Расписание одного врача не может содержать пересекающиеся интервалы.
func TestDoctorScheduleOverlap(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	d := e.doctor(t)
	gen := func(from, to, step time.Duration) (int, error) {
		b := baseTime()
		return e.schedule.Generate(ctx, admin, usecase.GenerateInput{DoctorID: d.ID, From: b.Add(from), To: b.Add(to), Step: step})
	}
	const half = 30 * time.Minute
	if n, err := gen(0, half, half); err != nil || n != 1 {
		t.Fatalf("первый слот: %d, %v", n, err)
	}
	if n, err := gen(0, half, half); err != nil || n != 0 {
		t.Fatalf("повтор того же слота должен пропускаться: %d, %v", n, err)
	}
	if _, err := gen(15*time.Minute, 45*time.Minute, half); !errors.Is(err, entity.ErrConflict) {
		t.Fatalf("пересечение 09:15–09:45 с 09:00–09:30: %v", err)
	}
	if _, err := gen(0, time.Hour, time.Hour); !errors.Is(err, entity.ErrConflict) {
		t.Fatalf("то же начало, другая длительность: %v", err)
	}
	if n, err := gen(half, time.Hour, half); err != nil || n != 1 {
		t.Fatalf("слот встык должен создаваться: %d, %v", n, err)
	}
	ok := parallel(t,
		func() error { _, err := gen(5*time.Hour, 6*time.Hour, half); return err },
		func() error { _, err := gen(5*time.Hour+15*time.Minute, 6*time.Hour+15*time.Minute, half); return err },
	)
	if ok != 1 {
		t.Fatalf("одновременно создано %d пересекающихся расписаний, допустимо одно", ok)
	}
}

// Замена фото удаляет прежние метаданные и ставит файлы в очередь в одной
// транзакции, в том числе при одновременных заменах.
func TestReplacePhotoQueuesOldFiles(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	d := e.doctor(t)
	photo := func(n int) func() error {
		m := entity.MediaFile{OwnerID: d.UserID, Kind: entity.MediaDoctorPhoto, OriginalName: "a.png", ContentType: "image/png",
			Size: 1, ObjectKey: fmt.Sprintf("k%d", n), ThumbnailKey: fmt.Sprintf("t%d", n), CreatedAt: time.Now()}
		if err := e.media.Create(ctx, &m); err != nil {
			t.Fatal(err)
		}
		return func() error { return e.doctors.ReplacePhoto(ctx, d.ID, m.ID) }
	}
	const n = 6
	var fns []func() error
	for i := 0; i < n; i++ {
		fns = append(fns, photo(i))
	}
	if ok := parallel(t, fns...); ok != n {
		t.Fatalf("успешных замен %d из %d", ok, n)
	}
	var left int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM media_files`).Scan(&left); err != nil || left != 1 {
		t.Fatalf("осталось фото: %d, %v; ожидалось одно", left, err)
	}
	queue := repository.NewDeletionRepo(e.pool)
	keys, err := queue.Due(ctx, 100)
	if err != nil || len(keys) != 2*(n-1) {
		t.Fatalf("в очереди %d объектов, %v; ожидалось %d", len(keys), err, 2*(n-1))
	}
	if err := queue.Failed(ctx, keys[0], errors.New("сбой")); err != nil {
		t.Fatal(err)
	}
	if err := queue.Done(ctx, keys[1]); err != nil {
		t.Fatal(err)
	}
	if rest, err := queue.Due(ctx, 100); err != nil || len(rest) != len(keys)-2 {
		t.Fatalf("после сбоя и удаления к выполнению готовы %d, %v", len(rest), err)
	}
}
