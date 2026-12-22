package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"clinic/internal/entity"
)

// DoctorRepo — врачи и справочник специальностей в PostgreSQL.
type DoctorRepo struct{ db *pgxpool.Pool }

func NewDoctorRepo(db *pgxpool.Pool) *DoctorRepo { return &DoctorRepo{db: db} }

const doctorSelect = `
SELECT d.id, d.user_id, u.full_name, d.specialty_id, s.name, d.cabinet, d.bio, d.photo_id
FROM doctors d
JOIN users u ON u.id = d.user_id
JOIN specialties s ON s.id = d.specialty_id`

func (r *DoctorRepo) CreateWithUser(ctx context.Context, u *entity.User, d *entity.Doctor) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx,
			`INSERT INTO users (email, password_hash, full_name, phone, role, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			u.Email, u.PasswordHash, u.FullName, u.Phone, u.Role, u.CreatedAt).Scan(&u.ID)
		if err != nil {
			return mapErr(err, "пользователь с таким email")
		}
		d.UserID = u.ID
		err = tx.QueryRow(ctx,
			`INSERT INTO doctors (user_id, specialty_id, cabinet, bio) VALUES ($1, $2, $3, $4) RETURNING id`,
			d.UserID, d.SpecialtyID, d.Cabinet, d.Bio).Scan(&d.ID)
		return mapErr(err, "врач")
	})
}

func (r *DoctorRepo) GetByID(ctx context.Context, id int64) (entity.Doctor, error) {
	return scanDoctor(r.db.QueryRow(ctx, doctorSelect+` WHERE d.id = $1`, id))
}

func (r *DoctorRepo) GetByUserID(ctx context.Context, userID int64) (entity.Doctor, error) {
	return scanDoctor(r.db.QueryRow(ctx, doctorSelect+` WHERE d.user_id = $1`, userID))
}

func (r *DoctorRepo) List(ctx context.Context, specialtyID int64) ([]entity.Doctor, error) {
	rows, err := r.db.Query(ctx, doctorSelect+` WHERE ($1 = 0 OR d.specialty_id = $1) ORDER BY u.full_name`, specialtyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []entity.Doctor
	for rows.Next() {
		d, err := scanDoctor(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

// ReplacePhoto блокирует строку врача, поэтому из двух одновременных замен
// вторая увидит фото, назначенное первой, и корректно его удалит.
func (r *DoctorRepo) ReplacePhoto(ctx context.Context, doctorID, mediaID int64) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var old *int64
		err := tx.QueryRow(ctx, `SELECT photo_id FROM doctors WHERE id = $1 FOR NO KEY UPDATE`, doctorID).Scan(&old)
		if err != nil {
			return mapErr(err, "врач")
		}
		if _, err := tx.Exec(ctx, `UPDATE doctors SET photo_id = $2 WHERE id = $1`, doctorID, mediaID); err != nil {
			return mapErr(err, "врач")
		}
		if old == nil {
			return nil
		}
		return deleteMedia(ctx, tx, *old)
	})
}

func (r *DoctorRepo) ListSpecialties(ctx context.Context) ([]entity.Specialty, error) {
	rows, err := r.db.Query(ctx, `SELECT id, name FROM specialties ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (entity.Specialty, error) {
		var s entity.Specialty
		return s, row.Scan(&s.ID, &s.Name)
	})
}

func (r *DoctorRepo) SpecialtyExists(ctx context.Context, id int64) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM specialties WHERE id = $1)`, id).Scan(&ok)
	return ok, err
}

func scanDoctor(row pgx.Row) (entity.Doctor, error) {
	var d entity.Doctor
	err := row.Scan(&d.ID, &d.UserID, &d.FullName, &d.SpecialtyID, &d.Specialty, &d.Cabinet, &d.Bio, &d.PhotoID)
	return d, mapErr(err, "врач")
}
