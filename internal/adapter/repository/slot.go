package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"clinic/internal/entity"
)

// SlotRepo — расписание врачей в PostgreSQL. Занятость слота вычисляется
// по наличию активной записи, а не хранится отдельно.
type SlotRepo struct{ db *pgxpool.Pool }

func NewSlotRepo(db *pgxpool.Pool) *SlotRepo { return &SlotRepo{db: db} }

const slotSelect = `
SELECT s.id, s.doctor_id, s.starts_at, s.ends_at,
       EXISTS (SELECT 1 FROM appointments a WHERE a.slot_id = s.id AND a.status = 'booked') AS booked
FROM slots s`

func (r *SlotRepo) CreateMany(ctx context.Context, slots []entity.Slot) (int, error) {
	created := 0
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		for i, s := range slots {
			if i == 0 {
				// Расписание одного врача изменяется по очереди.
				var id int64
				if err := tx.QueryRow(ctx, `SELECT id FROM doctors WHERE id = $1 FOR NO KEY UPDATE`, s.DoctorID).Scan(&id); err != nil {
					return mapErr(err, "врач")
				}
			}
			// Слот с тем же началом пропускается только при полном совпадении. Остальные
			// пересечения отклоняет ограничение slots_no_overlap (код 23P01).
			tag, err := tx.Exec(ctx,
				`INSERT INTO slots (doctor_id, starts_at, ends_at) VALUES ($1, $2, $3)
				 ON CONFLICT (doctor_id, starts_at) DO NOTHING`,
				s.DoctorID, s.StartsAt, s.EndsAt)
			if err != nil {
				return mapErr(err, "слот")
			}
			if tag.RowsAffected() == 1 {
				created++
				continue
			}
			var same bool
			err = tx.QueryRow(ctx, `SELECT ends_at = $3 FROM slots WHERE doctor_id = $1 AND starts_at = $2`,
				s.DoctorID, s.StartsAt, s.EndsAt).Scan(&same)
			if err != nil {
				return mapErr(err, "слот")
			}
			if !same {
				return errOverlap
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return created, nil
}

func (r *SlotRepo) GetByID(ctx context.Context, id int64) (entity.Slot, error) {
	return scanSlot(r.db.QueryRow(ctx, slotSelect+` WHERE s.id = $1`, id))
}

func (r *SlotRepo) ListByDoctor(ctx context.Context, doctorID int64, from, to time.Time, onlyFree bool) ([]entity.Slot, error) {
	q := `SELECT * FROM (` + slotSelect + ` WHERE s.doctor_id = $1 AND s.starts_at >= $2 AND s.starts_at < $3) t
	      WHERE NOT ($4 AND booked) ORDER BY starts_at`
	rows, err := r.db.Query(ctx, q, doctorID, from, to, onlyFree)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []entity.Slot
	for rows.Next() {
		s, err := scanSlot(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

func scanSlot(row pgx.Row) (entity.Slot, error) {
	var s entity.Slot
	err := row.Scan(&s.ID, &s.DoctorID, &s.StartsAt, &s.EndsAt, &s.Booked)
	return s, mapErr(err, "слот")
}
