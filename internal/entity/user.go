package entity

import (
	"fmt"
	"net/mail"
	"strings"
	"time"
)

// Role — роль пользователя в системе.
type Role string

const (
	RolePatient Role = "patient"
	RoleDoctor  Role = "doctor"
	RoleAdmin   Role = "admin"
)

// Valid сообщает, известна ли системе роль.
func (r Role) Valid() bool {
	return r == RolePatient || r == RoleDoctor || r == RoleAdmin
}

// User — учётная запись (пациент, врач или администратор).
type User struct {
	ID           int64
	Email        string
	PasswordHash string
	FullName     string
	Phone        string
	Role         Role
	CreatedAt    time.Time
}

// Ограничения длины пароля. Верхняя граница задана в байтах: bcrypt учитывает не
// больше 72 байт, а буква кириллицы в UTF-8 занимает два.
const (
	MinPasswordLen   = 8
	MaxPasswordBytes = 72
)

// NewUser проверяет данные регистрации и создаёт пользователя (без хеша пароля:
// хеширование — забота внешнего слоя).
func NewUser(email, fullName, phone string, role Role) (User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	fullName = strings.TrimSpace(fullName)
	if _, err := mail.ParseAddress(email); err != nil {
		return User{}, fmt.Errorf("%w: неверный email", ErrValidation)
	}
	if len([]rune(fullName)) < 3 {
		return User{}, fmt.Errorf("%w: укажите ФИО", ErrValidation)
	}
	if !role.Valid() {
		return User{}, fmt.Errorf("%w: неизвестная роль", ErrValidation)
	}
	return User{Email: email, FullName: fullName, Phone: strings.TrimSpace(phone), Role: role}, nil
}

// ValidatePassword проверяет требования к паролю.
func ValidatePassword(p string) error {
	if len([]rune(p)) < MinPasswordLen {
		return fmt.Errorf("%w: пароль короче %d символов", ErrValidation, MinPasswordLen)
	}
	if len(p) > MaxPasswordBytes {
		return fmt.Errorf("%w: пароль длиннее %d байт", ErrValidation, MaxPasswordBytes)
	}
	return nil
}
