package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"clinic/internal/entity"
)

// MediaRepo — метаданные медиафайлов в PostgreSQL (само содержимое лежит в MinIO).
type MediaRepo struct{ db *pgxpool.Pool }

func NewMediaRepo(db *pgxpool.Pool) *MediaRepo { return &MediaRepo{db: db} }

const mediaSelect = `SELECT id, owner_id, kind, appointment_id, original_name, content_type,
	size_bytes, object_key, thumbnail_key, created_at FROM media_files`

func (r *MediaRepo) Create(ctx context.Context, m *entity.MediaFile) error {
	err := r.db.QueryRow(ctx,
		`INSERT INTO media_files (owner_id, kind, appointment_id, original_name, content_type,
		   size_bytes, object_key, thumbnail_key, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		m.OwnerID, m.Kind, m.AppointmentID, m.OriginalName, m.ContentType,
		m.Size, m.ObjectKey, m.ThumbnailKey, m.CreatedAt).Scan(&m.ID)
	return mapErr(err, "файл")
}

func (r *MediaRepo) GetByID(ctx context.Context, id int64) (entity.MediaFile, error) {
	return scanMedia(r.db.QueryRow(ctx, mediaSelect+` WHERE id = $1`, id))
}

func (r *MediaRepo) ListByAppointment(ctx context.Context, appointmentID int64) ([]entity.MediaFile, error) {
	rows, err := r.db.Query(ctx, mediaSelect+` WHERE appointment_id = $1 ORDER BY created_at`, appointmentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []entity.MediaFile
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func (r *MediaRepo) Delete(ctx context.Context, id int64) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error { return deleteMedia(ctx, tx, id) })
}

// deleteMedia удаляет метаданные файла и ставит его объекты в очередь на удаление.
func deleteMedia(ctx context.Context, tx pgx.Tx, id int64) error {
	_, err := tx.Exec(ctx,
		`WITH removed AS (DELETE FROM media_files WHERE id = $1 RETURNING object_key, thumbnail_key)
		 INSERT INTO object_deletions (object_key)
		 SELECT key FROM removed, unnest(ARRAY[object_key, thumbnail_key]) AS key WHERE key <> ''
		 ON CONFLICT DO NOTHING`, id)
	return mapErr(err, "файл")
}

func scanMedia(row pgx.Row) (entity.MediaFile, error) {
	var m entity.MediaFile
	err := row.Scan(&m.ID, &m.OwnerID, &m.Kind, &m.AppointmentID, &m.OriginalName, &m.ContentType,
		&m.Size, &m.ObjectKey, &m.ThumbnailKey, &m.CreatedAt)
	return m, mapErr(err, "файл")
}
