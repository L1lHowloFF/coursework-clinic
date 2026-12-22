// Package repository — реализации портов хранения данных для PostgreSQL
// (часть слоя Интерфейсов). Здесь ошибки драйвера превращаются в ошибки
// предметной области.
package repository

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"clinic/internal/entity"
)

// errOverlap — интервал пересекается с другим слотом врача.
var errOverlap = fmt.Errorf("%w: интервал пересекается с расписанием врача", entity.ErrConflict)

// mapErr переводит ошибки PostgreSQL в ошибки предметной области.
func mapErr(err error, what string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: %s", entity.ErrNotFound, what)
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505": // unique_violation
			return fmt.Errorf("%w: %s уже существует", entity.ErrConflict, what)
		case "23P01": // exclusion_violation
			return errOverlap
		case "23503": // foreign_key_violation
			return fmt.Errorf("%w: связанный объект не найден", entity.ErrValidation)
		}
	}
	return err
}
