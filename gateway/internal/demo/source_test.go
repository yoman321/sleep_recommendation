package demo

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/demo/demotest"
)

// G2 (plans/demo-account.md): the snapshot's source is read only twice over:
// the pool and the transaction each refuse a write with SQLSTATE 25006.
func TestSourceReadOnly(t *testing.T) {
	f := demotest.Seed(t, demotest.F)
	ctx := context.Background()
	src, err := db.OpenReadOnly(ctx, f.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()

	readOnly := func(where string, err error) {
		t.Helper()
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "25006" {
			t.Errorf("%s: INSERT gave %v, want SQLSTATE 25006", where, err)
		}
	}
	_, err = src.Exec(ctx, "INSERT INTO users DEFAULT VALUES")
	readOnly("OpenReadOnly pool", err)
	var n int
	if err := src.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&n); err != nil || n != 2 {
		t.Errorf("read through the pool: %d users, %v; want 2", n, err)
	}

	// beginSource on a plain pool: the transaction alone must refuse.
	tx, err := beginSource(ctx, f.Pool)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&n); err != nil || n != 2 {
		t.Errorf("read in beginSource: %d users, %v; want 2", n, err)
	}
	_, err = tx.Exec(ctx, "INSERT INTO users DEFAULT VALUES")
	readOnly("beginSource", err)
	_ = tx.Rollback(ctx)

	if err := f.Pool.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&n); err != nil || n != 2 {
		t.Errorf("source users after: %d, %v; want 2", n, err)
	}
}
