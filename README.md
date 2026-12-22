# Серверная часть системы записи к врачу

Курсовая работа по дисциплине «Разработка серверных частей интернет-ресурсов».

**Стек:** Go 1.26, chi, PostgreSQL 17, S3-хранилище (RustFS, клиент minio-go), JWT, bcrypt,
OpenAPI 3.0 / Swagger UI, Docker Compose.
**Архитектура:** Чистая архитектура (Clean Architecture).

## Возможности

- регистрация пациентов, вход по JWT, роли: пациент, врач, администратор;
- каталог врачей по специальностям;
- расписание врача: нарезка рабочего времени на приёмы;
- запись на приём, отмена, завершение приёма с заключением врача;
- мультимедиа: фото врачей и медицинские документы пациентов (JPEG, PNG, PDF)
  в объектном хранилище S3; автоматические превью изображений; проверка
  настоящего типа файла по содержимому;
- простой веб-клиент и интерактивная документация API.

Бизнес-правила: слот нельзя занять дважды (гарантируется уникальным индексом БД);
пациент отменяет запись не позднее чем за 2 часа; не больше 5 активных записей;
нельзя иметь две записи на одно время; интервалы одного врача не пересекаются.
Ограничения соблюдаются и при одновременных запросах: проверки и вставка выполняются в одной транзакции.

## Запуск

Нужен Docker Desktop.

```
docker compose up -d --build
```

| Адрес | Что там |
|-------|---------|
| http://localhost:8080 | веб-клиент |
| http://localhost:8080/swagger | Swagger UI |
| http://localhost:8080/openapi.yaml | контракт API |
| http://localhost:9001 | консоль S3-хранилища (minioadmin / minioadmin) |

Учётная запись администратора для локального запуска: `admin@clinic.local` / `admin12345`
(меняется переменными `ADMIN_EMAIL`, `ADMIN_PASSWORD`).

Проверка API (42 сценария): `python scripts/smoke_test.py`.
Модульные тесты: `go test ./...`.

Интеграционные тесты одновременных запросов работают с отдельной базой, имя которой
заканчивается на `_test` (схема в ней пересоздаётся); без переменной они пропускаются:

```
docker compose exec db psql -U clinic -c "CREATE DATABASE clinic_test"
TEST_DATABASE_URL="postgres://clinic:clinic@localhost:5433/clinic_test?sslmode=disable" go test ./internal/adapter/repository/
```

Остановить: `docker compose stop`; удалить вместе с данными: `docker compose down -v`.

### Запуск без Docker для приложения

```
docker compose up -d db s3
go run ./cmd/server
```

PostgreSQL проброшен на порт 5433, чтобы не конфликтовать с локально установленным.

## Структура (слои Чистой архитектуры)

```
cmd/server/                точка входа, сборка зависимостей
internal/entity/           слой Сущностей: бизнес-объекты и правила
internal/usecase/          слой Сценариев: варианты использования и порты
internal/adapter/          слой Интерфейсов:
    http/                    REST-контроллеры, middleware, DTO
    repository/              репозитории PostgreSQL
    storage/                 S3-хранилище, генерация превью
    auth/                    bcrypt, JWT
internal/infrastructure/   слой Инфраструктуры: конфигурация, подключение к БД, миграции
migrations/                SQL-миграции
api/                       OpenAPI-контракт и Swagger UI
web/                       веб-клиент
scripts/                   сквозной тест API
docs/diagrams/             UML-диаграммы
```

## Переменные окружения

| Переменная | По умолчанию |
|-----------|--------------|
| `HTTP_ADDR` | `:8080` |
| `DATABASE_URL` | `postgres://clinic:clinic@localhost:5433/clinic?sslmode=disable` |
| `JWT_SECRET` | `dev-secret-change-me` |
| `JWT_TTL` | `24h` |
| `MINIO_ENDPOINT` | `localhost:9000` |
| `MINIO_ACCESS_KEY` / `MINIO_SECRET_KEY` | `minioadmin` |
| `MINIO_BUCKET` | `clinic-media` |
| `MAX_UPLOAD_BYTES` | `10485760` (10 МБ) |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD` | `admin@clinic.local` / `admin12345` |
