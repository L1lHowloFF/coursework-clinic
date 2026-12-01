package entity

import (
	"fmt"
	"strings"
)

// Specialty — медицинская специальность (терапевт, кардиолог и т. д.).
type Specialty struct {
	ID   int64
	Name string
}

// Doctor — профиль врача, привязанный к учётной записи с ролью doctor.
type Doctor struct {
	ID          int64
	UserID      int64
	FullName    string
	SpecialtyID int64
	Specialty   string
	Cabinet     string
	Bio         string
	// PhotoID — идентификатор медиафайла с фотографией врача (если загружена).
	PhotoID *int64
}

// Validate проверяет обязательные поля профиля врача.
func (d Doctor) Validate() error {
	if d.SpecialtyID <= 0 {
		return fmt.Errorf("%w: не указана специальность", ErrValidation)
	}
	if strings.TrimSpace(d.Cabinet) == "" {
		return fmt.Errorf("%w: не указан кабинет", ErrValidation)
	}
	return nil
}
