# Серверная часть системы записи к врачу

Курсовая работа по дисциплине «Разработка серверных частей интернет-ресурсов».

Стек: Go, PostgreSQL, MinIO (S3-хранилище медиафайлов), JWT, OpenAPI/Swagger, Docker Compose.
Архитектура: Чистая архитектура (Clean Architecture).

## Структура

```
cmd/server/            точка входа
internal/entity/       слой Сущностей
internal/usecase/      слой Сценариев
internal/adapter/      слой Интерфейсов (HTTP, репозитории, хранилище файлов)
internal/infrastructure/ слой Инфраструктуры (конфиг, БД, веб-сервер)
migrations/            SQL-миграции
api/openapi.yaml       контракт API
web/                   простой веб-клиент
docs/diagrams/         UML-диаграммы
```
