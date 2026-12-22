package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"clinic/internal/entity"
)

// AppointmentRepo — записи на приём в PostgreSQL.
type AppointmentRepo struct{ db *pgxpool.Pool }

func NewAppointmentRepo(db *pgxpool.Pool) *AppointmentRepo { return &AppointmentRepo{db: db} }

const appointmentSelect = `
SELECT a.id, a.patient_id, a.doctor_id, a.slot_id, s.starts_at, s.ends_at,
       a.status, a.complaint, a.doctor_notes, a.created_at,
       p.full_name, du.full_name, sp.name, d.cabinet
FROM appointments a
JOIN slots s        ON s.id = a.slot_id
JOIN users p        ON p.id = a.patient_id
JOIN doctors d      ON d.id = a.doctor_id
JOIN users du       ON du.id = d.user_id
JOIN specialties sp ON sp.id = d.specialty_id`

// Create проверяет ограничения пациента и вставляет запись в одной транзакции.
// Строка пациента блокируется до конца транзакции, поэтому вторая одновременная
// заявка ждёт первую и видит уже сохранённую ею запись.
func (r *AppointmentRepo) Create(ctx context.Context, a *entity.Appointment, maxActive int) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 FOR NO KEY UPDATE`, a.PatientID).Scan(&id)
		if err != nil {
			return mapErr(err, "пациент")
		}
		var active int
		var overlap bool
		err = tx.QueryRow(ctx,
			`SELECT count(*) FILTER (WHERE s.ends_at > now()),
			        coalesce(bool_or(s.starts_at < $3 AND $2 < s.ends_at), false)
			 FROM appointments a JOIN slots s ON s.id = a.slot_id
			 WHERE a.patient_id = $1 AND a.status = 'booked'`,
			a.PatientID, a.StartsAt, a.EndsAt).Scan(&active, &overlap)
		if err != nil {
			return err
		}
		if active >= maxActive {
			return fmt.Errorf("%w: не больше %d активных записей", entity.ErrConflict, maxActive)
		}
		if overlap {
			return fmt.Errorf("%w: у вас уже есть запись на это время", entity.ErrConflict)
		}
		err = tx.QueryRow(ctx,
			`INSERT INTO appointments (patient_id, doctor_id, slot_id, status, complaint, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			a.PatientID, a.DoctorID, a.SlotID, a.Status, a.Complaint, a.CreatedAt).Scan(&a.ID)
		// Нарушение уникального индекса appointments_one_active_per_slot означает,
		// что слот успел занять другой пациент.
		return mapErr(err, "запись на этот слот")
	})
}

func (r *AppointmentRepo) GetByID(ctx context.Context, id int64) (entity.Appointment, error) {
	return scanAppointment(r.db.QueryRow(ctx, appointmentSelect+` WHERE a.id = $1`, id))
}

func (r *AppointmentRepo) ListByPatient(ctx context.Context, patientID int64) ([]entity.Appointment, error) {
	return r.list(ctx, appointmentSelect+` WHERE a.patient_id = $1 ORDER BY s.starts_at DESC`, patientID)
}

func (r *AppointmentRepo) ListByDoctor(ctx context.Context, doctorID int64) ([]entity.Appointment, error) {
	return r.list(ctx, appointmentSelect+` WHERE a.doctor_id = $1 ORDER BY s.starts_at DESC`, doctorID)
}

// Finish меняет статус, только если запись всё ещё активна: из двух одновременных
// запросов (например, отмена и завершение) выполнится один.
func (r *AppointmentRepo) Finish(ctx context.Context, a entity.Appointment) error {
	tag, err := r.db.Exec(ctx,
		`UPDATE appointments SET status = $2, doctor_notes = $3 WHERE id = $1 AND status = 'booked'`,
		a.ID, a.Status, a.DoctorNotes)
	if err != nil {
		return mapErr(err, "запись")
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: запись уже отменена или завершена", entity.ErrConflict)
	}
	return nil
}

func (r *AppointmentRepo) list(ctx context.Context, q string, arg any) ([]entity.Appointment, error) {
	rows, err := r.db.Query(ctx, q, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []entity.Appointment
	for rows.Next() {
		a, err := scanAppointment(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

func scanAppointment(row pgx.Row) (entity.Appointment, error) {
	var a entity.Appointment
	err := row.Scan(&a.ID, &a.PatientID, &a.DoctorID, &a.SlotID, &a.StartsAt, &a.EndsAt,
		&a.Status, &a.Complaint, &a.DoctorNotes, &a.CreatedAt,
		&a.PatientName, &a.DoctorName, &a.Specialty, &a.Cabinet)
	return a, mapErr(err, "запись")
}
