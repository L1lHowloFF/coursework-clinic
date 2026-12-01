package repository

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"clinic/internal/entity"
)

// UserRepo — учётные записи в PostgreSQL.
type UserRepo struct{ db *pgxpool.Pool }

func NewUserRepo(db *pgxpool.Pool) *UserRepo { return &UserRepo{db: db} }

const userCols = `id, email, password_hash, full_name, phone, role, created_at`

func (r *UserRepo) Create(ctx context.Context, u *entity.User) error {
	err := r.db.QueryRow(ctx,
		`INSERT INTO users (email, password_hash, full_name, phone, role, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		u.Email, u.PasswordHash, u.FullName, u.Phone, u.Role, u.CreatedAt).Scan(&u.ID)
	return mapErr(err, "пользователь с таким email")
}

func (r *UserRepo) GetByID(ctx context.Context, id int64) (entity.User, error) {
	return r.get(ctx, `SELECT `+userCols+` FROM users WHERE id = $1`, id)
}

func (r *UserRepo) GetByEmail(ctx context.Context, email string) (entity.User, error) {
	return r.get(ctx, `SELECT `+userCols+` FROM users WHERE email = $1`, strings.ToLower(strings.TrimSpace(email)))
}

func (r *UserRepo) ExistsWithRole(ctx context.Context, role entity.Role) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE role = $1)`, role).Scan(&ok)
	return ok, err
}

func (r *UserRepo) get(ctx context.Context, q string, arg any) (entity.User, error) {
	var u entity.User
	err := r.db.QueryRow(ctx, q, arg).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.Role, &u.CreatedAt)
	return u, mapErr(err, "пользователь")
}
