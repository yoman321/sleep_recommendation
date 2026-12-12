// Command gateway runs the sleep planner's Go gateway.
//
//	gateway            serve the HTTP API
//	gateway migrate    apply pending migrations, then exit
//	gateway migrate down   roll back the latest migration, then exit
//
// Configuration comes from environment variables (see .env.example at the repo root).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // embed zone data so time zone validation works in minimal containers

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/store"
)

type config struct {
	databaseURL    string
	httpAddr       string
	migrationsDir  string
	migrateOnStart bool
}

func loadConfig() (config, error) {
	c := config{
		databaseURL:    os.Getenv("DATABASE_URL"),
		httpAddr:       envOr("HTTP_ADDR", ":8080"),
		migrationsDir:  envOr("MIGRATIONS_DIR", "../db/migrations"),
		migrateOnStart: strings.EqualFold(os.Getenv("MIGRATE_ON_START"), "true"),
	}
	if c.databaseURL == "" {
		return c, errors.New("DATABASE_URL is not set (copy .env.example to .env, or export it)")
	}
	return c, nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	level := slog.LevelInfo
	if strings.EqualFold(os.Getenv("LOG_LEVEL"), "debug") {
		level = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})))

	if err := run(); err != nil {
		slog.Error("gateway stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if len(os.Args) > 1 {
		switch strings.Join(os.Args[1:], " ") {
		case "migrate", "migrate up":
			return db.MigrateUp(ctx, pool, cfg.migrationsDir)
		case "migrate down":
			return db.MigrateDown(ctx, pool, cfg.migrationsDir)
		default:
			return fmt.Errorf("unknown command %q (want: migrate, migrate down)", strings.Join(os.Args[1:], " "))
		}
	}

	if cfg.migrateOnStart {
		if err := db.MigrateUp(ctx, pool, cfg.migrationsDir); err != nil {
			return fmt.Errorf("migrate on start: %w", err)
		}
	}

	srv := &http.Server{
		Addr:              cfg.httpAddr,
		Handler:           api.NewServer(store.New(pool)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("gateway listening", "addr", cfg.httpAddr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		slog.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
	}
	return nil
}
