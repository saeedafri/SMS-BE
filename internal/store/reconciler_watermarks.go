package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ReconcilerWatermarks keeps the reconciler's positions in Postgres, so a
// restart resumes where the last process stopped. Pool must be the operator
// pool: the table is visible only with app.operator on.
type ReconcilerWatermarks struct {
	Pool *pgxpool.Pool
}

// LoadWatermark returns the named position; found is false when none has
// been saved yet.
func (w ReconcilerWatermarks) LoadWatermark(ctx context.Context, name string) (time.Time, bool, error) {
	var position time.Time
	err := w.Pool.QueryRow(ctx, `SELECT position FROM reconciler_watermarks WHERE name = $1`,
		name).Scan(&position)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("store: load reconciler watermark: %w", err)
	}
	return position.UTC(), true, nil
}

// SaveWatermark moves the named position forward. Never back: two processes
// sharing the database (a second, SMPP_ENVIRONMENT=test, server) must not
// undo each other's progress.
func (w ReconcilerWatermarks) SaveWatermark(ctx context.Context, name string, position time.Time) error {
	_, err := w.Pool.Exec(ctx, `
		INSERT INTO reconciler_watermarks (name, position) VALUES ($1, $2)
		ON CONFLICT (name) DO UPDATE
		   SET position = GREATEST(reconciler_watermarks.position, EXCLUDED.position),
		       updated_at = now()`, name, position)
	if err != nil {
		return fmt.Errorf("store: save reconciler watermark: %w", err)
	}
	return nil
}
