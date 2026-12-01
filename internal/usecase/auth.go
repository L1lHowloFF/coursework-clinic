package usecase

import (
	"context"
	"errors"
	"fmt"

	"clinic/internal/entity"
)

// AuthUseCase — регистрация пациентов и вход в систему.
type AuthUseCase struct {
	users  UserRepository
	hasher PasswordHasher
	tokens TokenIssuer
	now    Clock
}

func NewAuthUseCase(users UserRepository, hasher PasswordHasher, tokens TokenIssuer, now Clock) *AuthUseCase {
	return &AuthUseCase{users: users, hasher: hasher, tokens: tokens, now: now}
}

// RegisterInput — данные формы регистрации.
type RegisterInput struct {
	Email    string
	Password string
	FullName string
	Phone    string
}

// AuthResult — пользователь и выданный ему токен.
type AuthResult struct {
	User  entity.User
	Token string
}

// Register создаёт учётную запись пациента и сразу выдаёт токен.
func (uc *AuthUseCase) Register(ctx context.Context, in RegisterInput) (AuthResult, error) {
	u, err := entity.NewUser(in.Email, in.FullName, in.Phone, entity.RolePatient)
	if err != nil {
		return AuthResult{}, err
	}
	if err := entity.ValidatePassword(in.Password); err != nil {
		return AuthResult{}, err
	}
	if u.PasswordHash, err = uc.hasher.Hash(in.Password); err != nil {
		return AuthResult{}, err
	}
	u.CreatedAt = uc.now()
	if err := uc.users.Create(ctx, &u); err != nil {
		return AuthResult{}, err
	}
	return uc.issue(u)
}

// Login проверяет email и пароль. Ошибка одинакова для неверного email и пароля,
// чтобы по ответу нельзя было узнать, зарегистрирован ли адрес.
func (uc *AuthUseCase) Login(ctx context.Context, email, password string) (AuthResult, error) {
	u, err := uc.users.GetByEmail(ctx, email)
	if errors.Is(err, entity.ErrNotFound) || (err == nil && !uc.hasher.Compare(u.PasswordHash, password)) {
		return AuthResult{}, fmt.Errorf("%w: неверный email или пароль", entity.ErrUnauthorized)
	}
	if err != nil {
		return AuthResult{}, err
	}
	return uc.issue(u)
}

// Me возвращает профиль текущего пользователя.
func (uc *AuthUseCase) Me(ctx context.Context, a Actor) (entity.User, error) {
	return uc.users.GetByID(ctx, a.UserID)
}

// EnsureAdmin создаёт первого администратора, если в системе его ещё нет.
func (uc *AuthUseCase) EnsureAdmin(ctx context.Context, email, password string) (bool, error) {
	exists, err := uc.users.ExistsWithRole(ctx, entity.RoleAdmin)
	if err != nil || exists {
		return false, err
	}
	u, err := entity.NewUser(email, "Администратор", "", entity.RoleAdmin)
	if err != nil {
		return false, err
	}
	if err := entity.ValidatePassword(password); err != nil {
		return false, err
	}
	if u.PasswordHash, err = uc.hasher.Hash(password); err != nil {
		return false, err
	}
	u.CreatedAt = uc.now()
	return true, uc.users.Create(ctx, &u)
}

func (uc *AuthUseCase) issue(u entity.User) (AuthResult, error) {
	t, err := uc.tokens.Issue(u)
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{User: u, Token: t}, nil
}
