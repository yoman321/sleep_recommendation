package db

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Migrations live in db/migrations at the repo root (shared with the Python worker),
// named NNNN_description.up.sql and NNNN_description.down.sql. Applied versions are
// recorded in schema_migrations. An advisory lock stops two processes migrating at once.

var migrationRE = regexp.MustCompile(`^(\d+)_[\w-]+\.(up|down)\.sql$`)

const migrationLockID = 7_402_215 // arbitrary, fixed

type migration struct {
	version string
	up      string // file paths
	down    string
}

func loadMigrations(dir string) ([]migration, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations dir %q: %w", dir, err)
	}
	byVersion := map[string]*migration{}
	for _, e := range entries {
		m := migrationRE.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		mig := byVersion[m[1]]
		if mig == nil {
			mig = &migration{version: m[1]}
			byVersion[m[1]] = mig
		}
		path := filepath.Join(dir, e.Name())
		if m[2] == "up" {
			mig.up = path
		} else {
			mig.down = path
		}
	}
	out := make([]migration, 0, len(byVersion))
	for _, m := range byVersion {
		if m.up == "" {
			return nil, fmt.Errorf("migration %s has no .up.sql file", m.version)
		}
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}

// withLock runs fn on a single connection holding the migration advisory lock.
func withLock(ctx context.Context, pool *pgxpool.Pool, fn func(*pgx.Conn) error) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLockID); err != nil {
		return err
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, migrationLockID) //nolint:errcheck
	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	return fn(conn.Conn())
}

func applied(ctx context.Context, conn *pgx.Conn) (map[string]bool, error) {
	rows, err := conn.Query(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	versions, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	done := map[string]bool{}
	for _, v := range versions {
		done[v] = true
	}
	return done, nil
}

// runFile executes one SQL file and records (or removes) its version, in one transaction.
func runFile(ctx context.Context, conn *pgx.Conn, path, record string, version string) error {
	sql, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		// No arguments, so pgx uses the simple protocol and the file may hold many statements.
		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		_, err := tx.Exec(ctx, record, version)
		return err
	})
}

// MigrateUp applies every migration that has not been applied yet.
func MigrateUp(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	migs, err := loadMigrations(dir)
	if err != nil {
		return err
	}
	return withLock(ctx, pool, func(conn *pgx.Conn) error {
		done, err := applied(ctx, conn)
		if err != nil {
			return err
		}
		for _, m := range migs {
			if done[m.version] {
				continue
			}
			if err := runFile(ctx, conn, m.up, `INSERT INTO schema_migrations (version) VALUES ($1)`, m.version); err != nil {
				return err
			}
			slog.Info("migration applied", "version", m.version, "file", filepath.Base(m.up))
		}
		return nil
	})
}

// MigrateDown rolls back the most recently applied migration.
func MigrateDown(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	migs, err := loadMigrations(dir)
	if err != nil {
		return err
	}
	return withLock(ctx, pool, func(conn *pgx.Conn) error {
		done, err := applied(ctx, conn)
		if err != nil {
			return err
		}
		for i := len(migs) - 1; i >= 0; i-- {
			m := migs[i]
			if !done[m.version] {
				continue
			}
			if m.down == "" {
				return fmt.Errorf("migration %s has no .down.sql file", m.version)
			}
			if err := runFile(ctx, conn, m.down, `DELETE FROM schema_migrations WHERE version = $1`, m.version); err != nil {
				return err
			}
			slog.Info("migration rolled back", "version", m.version, "file", filepath.Base(m.down))
			return nil
		}
		slog.Info("no migrations to roll back")
		return nil
	})
}
