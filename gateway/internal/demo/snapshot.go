package demo

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// WriteSnapshot writes one person's snapshot to path. Stub for the demo-account gates.
func WriteSnapshot(ctx context.Context, src *pgxpool.Pool, userID, path string, force bool) (int, error) {
	return 0, errors.New("demo snapshot: not built")
}

// beginSource opens the read-only snapshot transaction. Stub for the demo-account gates.
func beginSource(ctx context.Context, src *pgxpool.Pool) (pgx.Tx, error) {
	return src.Begin(ctx)
}
