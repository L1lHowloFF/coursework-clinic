// Package entity — слой Сущностей: бизнес-объекты системы записи к врачу
// и правила, которые не зависят ни от БД, ни от веб-сервера.
package entity

import "errors"

// Ошибки предметной области. Внешние слои превращают их в HTTP-коды.
var (
	ErrNotFound     = errors.New("объект не найден")
	ErrValidation   = errors.New("некорректные данные")
	ErrConflict     = errors.New("конфликт с текущим состоянием")
	ErrForbidden    = errors.New("недостаточно прав")
	ErrUnauthorized = errors.New("требуется авторизация")
)
