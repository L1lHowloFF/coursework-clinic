package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DeletionRepo — очередь удаления объектов хранилища в PostgreSQL.
type DeletionRepo struct{ db *pgxpool.Pool }

func NewDeletionRepo(db *pgxpool.Pool) *DeletionRepo { return &DeletionRepo{db: db} }

func (r *DeletionRepo) Enqueue(ctx context.Context, keys ...string) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO object_deletions (object_key) SELECT unnest($1::text[]) ON CONFLICT DO NOTHING`, keys)
	return err
}

func (r *DeletionRepo) Due(ctx context.Context, limit int) ([]string, error) {
	rows, err := r.db.Query(ctx,
		`SELECT object_key FROM object_deletions WHERE next_try <= now() ORDER BY next_try LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (r *DeletionRepo) Done(ctx context.Context, key string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM object_deletions WHERE object_key = $1`, key)
	return err
}

// Failed увеличивает паузу вдвое после каждой неудачи: от 30 секунд до часа.
func (r *DeletionRepo) Failed(ctx context.Context, key string, cause error) error {
	_, err := r.db.Exec(ctx,
		`UPDATE object_deletions
		 SET attempts = attempts + 1, last_error = $2,
		     next_try = now() + least(interval '30 seconds' * power(2, least(attempts, 10)), interval '1 hour')
		 WHERE object_key = $1`, key, cause.Error())
	return err
}
