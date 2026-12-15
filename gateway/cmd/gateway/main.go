// Command gateway runs the sleep planner's Go gateway.
//
//	gateway            serve the HTTP API
//	gateway migrate    apply pending migrations, then exit
//	gateway migrate down   roll back the latest migration, then exit
//	gateway user ...   make or list users (internal/cli)
//	gateway token ...  make, list or revoke API tokens (internal/cli)
//
// Configuration comes from environment variables (see .env.example at the repo root).
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // embed zone data so time zone validation works in minimal containers

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/cli"
	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/providers/oura"
	"sleepplanner/gateway/internal/store"
)

type config struct {
	databaseURL    string
	httpAddr       string
	migrationsDir  string
	migrateOnStart bool
	// sealer is nil when TOKEN_ENC_KEY is unset. The server still starts; the
	// Oura routes then answer 503 not_configured.
	sealer *auth.Sealer
	// oura is empty of credentials when OURA_CLIENT_ID or OURA_CLIENT_SECRET is
	// unset; the Oura routes then answer 503 not_configured.
	oura api.OuraConfig
	// ouraScheduler is false when OURA_SCHEDULER=off. Even when true, the
	// scheduler starts only if Oura is configured.
	ouraScheduler bool
	// corsOrigins: stub for the fe-ready gates; not filled yet.
	corsOrigins []string
}

func loadConfig() (config, error) {
	c := config{
		databaseURL:    os.Getenv("DATABASE_URL"),
		httpAddr:       envOr("HTTP_ADDR", "127.0.0.1:8080"),
		migrationsDir:  envOr("MIGRATIONS_DIR", "../db/migrations"),
		migrateOnStart: strings.EqualFold(os.Getenv("MIGRATE_ON_START"), "true"),
		ouraScheduler:  !strings.EqualFold(strings.TrimSpace(os.Getenv("OURA_SCHEDULER")), "off"),
	}
	if c.databaseURL == "" {
		return c, errors.New("DATABASE_URL is not set (copy .env.example to .env, or export it)")
	}
	sealer, err := loadSealer(os.Getenv("TOKEN_ENC_KEY"))
	if err != nil {
		return c, err
	}
	c.sealer = sealer
	c.oura = api.OuraConfig{
		ClientID:     strings.TrimSpace(os.Getenv("OURA_CLIENT_ID")),
		ClientSecret: strings.TrimSpace(os.Getenv("OURA_CLIENT_SECRET")),
		RedirectURL:  envOr("OURA_REDIRECT_URL", "http://localhost:8080/v1/oauth/oura/callback"),
		AuthURL:      envOr("OURA_AUTH_URL", "https://cloud.ouraring.com"),
		APIURL:       envOr("OURA_API_URL", "https://api.ouraring.com"),
		UseSandbox:   strings.EqualFold(os.Getenv("OURA_USE_SANDBOX"), "true"),
	}
	return c, nil
}

// loadSealer builds the token sealer from TOKEN_ENC_KEY. A key that is set but
// wrong stops the server: running on with it would write tokens nobody can open.
// The error names the var and never includes its value.
func loadSealer(v string) (*auth.Sealer, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	key, err := base64.StdEncoding.DecodeString(v)
	if err != nil || len(key) != auth.KeySize {
		return nil, fmt.Errorf("TOKEN_ENC_KEY must be base64 of exactly %d bytes (make one with: openssl rand -base64 32)", auth.KeySize)
	}
	return auth.NewSealer(key)
}

// loadCORSOrigins: stub for the fe-ready gates; checks nothing yet.
func loadCORSOrigins(v string) ([]string, error) { return nil, nil }

// apiConfig: stub for the fe-ready gates.
func apiConfig(c config) api.Config { return api.Config{Sealer: c.sealer, Oura: c.oura} }

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "user" || os.Args[1] == "token") {
		// A person runs these by hand: one plain error line on stderr, no JSON logs.
		if err := runCLI(os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "gateway: "+strings.ReplaceAll(err.Error(), "\n", " "))
			os.Exit(1)
		}
		return
	}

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

// runCLI runs a user or token command (internal/cli) against DATABASE_URL.
func runCLI(args []string) error {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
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
	return cli.Run(ctx, store.New(pool), args, os.Stdout, os.Stderr)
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
			return fmt.Errorf("unknown command %q (want: migrate, migrate down, user ..., token ...)", strings.Join(os.Args[1:], " "))
		}
	}

	if cfg.migrateOnStart {
		if err := db.MigrateUp(ctx, pool, cfg.migrationsDir); err != nil {
			return fmt.Errorf("migrate on start: %w", err)
		}
	}

	st := store.New(pool)
	apiCfg := api.Config{Sealer: cfg.sealer, Oura: cfg.oura}
	srv := &http.Server{
		Addr:              cfg.httpAddr,
		Handler:           api.NewServerWithConfig(st, apiCfg),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// The scheduler stops with ctx; schedDone closes once it has.
	schedDone := make(chan struct{})
	switch {
	case !apiCfg.OuraConfigured():
		close(schedDone)
		slog.Info("oura not configured; the oura routes answer 503 and the scheduler is off (needs OURA_CLIENT_ID, OURA_CLIENT_SECRET, TOKEN_ENC_KEY)")
	case !cfg.ouraScheduler:
		close(schedDone)
		slog.Info("oura scheduler off (OURA_SCHEDULER=off)")
	default:
		sched := &oura.Scheduler{Store: st, Client: api.NewOuraClient(st, apiCfg)}
		go func() {
			defer close(schedDone)
			slog.Info("oura scheduler started")
			sched.Run(ctx)
			slog.Info("oura scheduler stopped")
		}()
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("gateway listening", "addr", cfg.httpAddr)
		errCh <- srv.ListenAndServe()
	}()

	var runErr error
	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			runErr = err
		}
	case <-ctx.Done():
		slog.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		runErr = srv.Shutdown(shutdownCtx)
	}
	// A run in progress is cut: it rolls back and leaves no sync_runs row,
	// so the person is still due at the next start.
	stop()
	<-schedDone
	return runErr
}
