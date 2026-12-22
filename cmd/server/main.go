// Точка входа серверной части системы записи к врачу.
// Здесь (в «главном компоненте» Чистой архитектуры) создаются реализации
// всех портов и внедряются в сценарии.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"clinic/internal/adapter/auth"
	httpapi "clinic/internal/adapter/http"
	"clinic/internal/adapter/repository"
	"clinic/internal/adapter/storage"
	"clinic/internal/infrastructure/config"
	"clinic/internal/infrastructure/database"
	"clinic/internal/usecase"
	"clinic/migrations"
)

func main() {
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := database.Migrate(ctx, pool, migrations.FS); err != nil {
		log.Fatal(err)
	}

	files, err := storage.NewMinioStorage(ctx, cfg.MinioEndpoint, cfg.MinioAccessKey, cfg.MinioSecretKey, cfg.MinioBucket, cfg.MinioUseSSL)
	if err != nil {
		log.Fatal(err)
	}

	// Слой Интерфейсов: реализации портов.
	users := repository.NewUserRepo(pool)
	doctors := repository.NewDoctorRepo(pool)
	slots := repository.NewSlotRepo(pool)
	appointments := repository.NewAppointmentRepo(pool)
	media := repository.NewMediaRepo(pool)
	deletions := repository.NewDeletionRepo(pool)
	hasher := auth.BcryptHasher{}
	tokens := auth.NewJWT(cfg.JWTSecret, cfg.JWTTTL)
	now := usecase.Clock(time.Now)

	// Слой Сценариев.
	authUC := usecase.NewAuthUseCase(users, hasher, tokens, now)
	mediaUC := usecase.NewMediaUseCase(doctors, appointments, media, deletions, files, storage.NewThumbnailMaker(), cfg.MaxUploadBytes, now)
	handlers := &httpapi.Handlers{
		Auth:         authUC,
		Doctors:      usecase.NewDoctorUseCase(doctors, hasher, now),
		Schedule:     usecase.NewScheduleUseCase(doctors, slots, now),
		Appointments: usecase.NewAppointmentUseCase(doctors, slots, appointments, now),
		Media:        mediaUC,
		MaxUpload:    cfg.MaxUploadBytes,
	}

	if created, err := authUC.EnsureAdmin(ctx, cfg.AdminEmail, cfg.AdminPassword); err != nil {
		log.Fatal("создание администратора: ", err)
	} else if created {
		log.Printf("создан администратор %s", cfg.AdminEmail)
	}

	go cleanUpStorage(ctx, mediaUC)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpapi.NewRouter(handlers, tokens),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()

	log.Printf("сервер запущен на %s", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	log.Print("сервер остановлен")
}

// cleanUpStorage раз в 30 секунд повторяет удаление файлов, которые не удалось
// убрать из хранилища сразу.
func cleanUpStorage(ctx context.Context, media *usecase.MediaUseCase) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n, err := media.CleanUp(ctx)
			if err != nil {
				log.Printf("очистка хранилища: %v", err)
			}
			if n > 0 {
				log.Printf("очистка хранилища: удалено объектов %d", n)
			}
		}
	}
}
