// Package auth — хеширование паролей (bcrypt) и токены доступа (JWT).
package auth

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"clinic/internal/entity"
	"clinic/internal/usecase"
)

// BcryptHasher реализует usecase.PasswordHasher.
type BcryptHasher struct{}

func (BcryptHasher) Hash(p string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
	return string(b), err
}

func (BcryptHasher) Compare(hash, p string) bool {
	return len(p) <= entity.MaxPasswordBytes && bcrypt.CompareHashAndPassword([]byte(hash), []byte(p)) == nil
}

// JWT выпускает и проверяет токены доступа (HMAC-SHA256).
type JWT struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

func NewJWT(secret string, ttl time.Duration) *JWT {
	return &JWT{secret: []byte(secret), ttl: ttl, now: time.Now}
}

type claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// Issue реализует usecase.TokenIssuer.
func (j *JWT) Issue(u entity.User) (string, error) {
	now := j.now()
	c := claims{
		Role: string(u.Role),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(u.ID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(j.ttl)),
			Issuer:    "clinic",
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(j.secret)
}

// Parse проверяет подпись и срок действия токена и возвращает пользователя.
func (j *JWT) Parse(token string) (usecase.Actor, error) {
	var c claims
	_, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return j.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer("clinic"),
		jwt.WithTimeFunc(j.now))
	if err != nil {
		return usecase.Actor{}, fmt.Errorf("%w: %v", entity.ErrUnauthorized, err)
	}
	id, err := strconv.ParseInt(c.Subject, 10, 64)
	role := entity.Role(c.Role)
	if err != nil || !role.Valid() {
		return usecase.Actor{}, fmt.Errorf("%w: %v", entity.ErrUnauthorized, errors.New("некорректный токен"))
	}
	return usecase.Actor{UserID: id, Role: role}, nil
}
