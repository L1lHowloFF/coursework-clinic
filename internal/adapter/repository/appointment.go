package repository

import (
	"context"
	"time"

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

func (r *AppointmentRepo) Create(ctx context.Context, a *entity.Appointment) error {
	err := r.db.QueryRow(ctx,
		`INSERT INTO appointments (patient_id, doctor_id, slot_id, status, complaint, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		a.PatientID, a.DoctorID, a.SlotID, a.Status, a.Complaint, a.CreatedAt).Scan(&a.ID)
	// Нарушение уникального индекса appointments_one_active_per_slot означает,
	// что слот успел занять другой пациент.
	return mapErr(err, "запись на этот слот")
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

func (r *AppointmentRepo) Update(ctx context.Context, a entity.Appointment) error {
	_, err := r.db.Exec(ctx, `UPDATE appointments SET status = $2, doctor_notes = $3 WHERE id = $1`,
		a.ID, a.Status, a.DoctorNotes)
	return mapErr(err, "запись")
}

func (r *AppointmentRepo) CountActiveByPatient(ctx context.Context, patientID int64) (int, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT count(*) FROM appointments a JOIN slots s ON s.id = a.slot_id
		 WHERE a.patient_id = $1 AND a.status = 'booked' AND s.ends_at > now()`, patientID).Scan(&n)
	return n, err
}

func (r *AppointmentRepo) HasOverlap(ctx context.Context, patientID int64, start, end time.Time) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS (
		   SELECT 1 FROM appointments a JOIN slots s ON s.id = a.slot_id
		   WHERE a.patient_id = $1 AND a.status = 'booked' AND s.starts_at < $3 AND $2 < s.ends_at)`,
		patientID, start, end).Scan(&ok)
	return ok, err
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
