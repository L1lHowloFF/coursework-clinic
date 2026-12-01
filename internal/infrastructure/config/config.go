// Package config читает настройки приложения из переменных окружения.
package config

import (
	"os"
	"strconv"
	"time"
)

// Config — все параметры, нужные для запуска сервера.
type Config struct {
	HTTPAddr string

	DatabaseURL string

	JWTSecret string
	JWTTTL    time.Duration

	MinioEndpoint  string
	MinioAccessKey string
	MinioSecretKey string
	MinioBucket    string
	MinioUseSSL    bool

	// MaxUploadBytes — максимальный размер загружаемого файла.
	MaxUploadBytes int64

	// Первый администратор создаётся при запуске, если его ещё нет.
	AdminEmail    string
	AdminPassword string
}

// Load собирает конфигурацию; для каждого параметра есть значение по умолчанию,
// подходящее для локального запуска через docker compose.
func Load() Config {
	return Config{
		HTTPAddr:       env("HTTP_ADDR", ":8080"),
		DatabaseURL:    env("DATABASE_URL", "postgres://clinic:clinic@localhost:5433/clinic?sslmode=disable"),
		JWTSecret:      env("JWT_SECRET", "dev-secret-change-me"),
		JWTTTL:         envDuration("JWT_TTL", 24*time.Hour),
		MinioEndpoint:  env("MINIO_ENDPOINT", "localhost:9000"),
		MinioAccessKey: env("MINIO_ACCESS_KEY", "minioadmin"),
		MinioSecretKey: env("MINIO_SECRET_KEY", "minioadmin"),
		MinioBucket:    env("MINIO_BUCKET", "clinic-media"),
		MinioUseSSL:    env("MINIO_USE_SSL", "false") == "true",
		MaxUploadBytes: envInt("MAX_UPLOAD_BYTES", 10<<20),
		AdminEmail:     env("ADMIN_EMAIL", "admin@clinic.local"),
		AdminPassword:  env("ADMIN_PASSWORD", "admin12345"),
	}
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func envInt(key string, def int64) int64 {
	if v, err := strconv.ParseInt(os.Getenv(key), 10, 64); err == nil {
		return v
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if v, err := time.ParseDuration(os.Getenv(key)); err == nil {
		return v
	}
	return def
}
