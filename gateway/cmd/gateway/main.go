// Command gateway runs the sleep planner's Go gateway.
//
//	gateway            serve the HTTP API
//	gateway migrate    apply pending migrations, then exit
//	gateway migrate down   roll back the latest migration, then exit
//	gateway user ...   make or list users, or set a login email (internal/cli)
//	gateway token ...  make, list or revoke API tokens (internal/cli)
//	gateway invite ... make, list or revoke sign-up invite codes (internal/cli)
//	gateway demo snapshot [--from-user ID] [--out PATH] [--force]
//	                   write the demo's fixed snapshot, read only (internal/demo)
//
// Configuration comes from environment variables (see .env.example at the repo root).
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // embed zone data so time zone validation works in minimal containers

	"sleepplanner/gateway/internal/api"
	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/cli"
	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/demo"
	"sleepplanner/gateway/internal/mail"
	"sleepplanner/gateway/internal/providers/gcal"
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
	// gcal is empty of credentials when GCAL_CLIENT_ID or GCAL_CLIENT_SECRET
	// is unset; the gcal routes then answer 503 not_configured.
	gcal api.GCalConfig
	// gcalScheduler is false when GCAL_SCHEDULER=off. Even when true, the
	// scheduler starts only if Google Calendar is configured.
	gcalScheduler bool
	// corsOrigins are the local origins a browser page may call from
	// (CORS_ORIGINS). Empty: no CORS headers.
	corsOrigins []string
	// webAppURL is where the Oura and Google callbacks send the browser back
	// (WEB_APP_URL). Empty: they answer JSON.
	webAppURL string
	// publicURL is the gateway's https origin behind the edge (PUBLIC_URL;
	// plans/public-api.md, D5). Empty: no HSTS, localhost redirect defaults.
	publicURL string
	// trustedProxies are the peers whose X-Forwarded-For is read
	// (TRUSTED_PROXIES). Nil: the server's default list (D1).
	trustedProxies []netip.Prefix
	// signupInvite: sign-up needs an invite code (SIGNUP=invite; D7).
	signupInvite bool
	// webDir holds the built web page (WEB_DIR; plans/public-web.md). Empty:
	// the gateway serves no page. Only run() opens it, into page.
	webDir string
	page   *api.Page
}

func loadConfig() (config, error) {
	c := config{
		databaseURL:    os.Getenv("DATABASE_URL"),
		httpAddr:       envOr("HTTP_ADDR", "127.0.0.1:8080"),
		migrationsDir:  envOr("MIGRATIONS_DIR", "../db/migrations"),
		migrateOnStart: strings.EqualFold(os.Getenv("MIGRATE_ON_START"), "true"),
		ouraScheduler:  !strings.EqualFold(strings.TrimSpace(os.Getenv("OURA_SCHEDULER")), "off"),
		gcalScheduler:  !strings.EqualFold(strings.TrimSpace(os.Getenv("GCAL_SCHEDULER")), "off"),
	}
	if c.databaseURL == "" {
		return c, errors.New("DATABASE_URL is not set (copy .env.example to .env, or export it)")
	}
	sealer, err := loadSealer(os.Getenv("TOKEN_ENC_KEY"))
	if err != nil {
		return c, err
	}
	c.sealer = sealer
	if c.corsOrigins, err = loadCORSOrigins(os.Getenv("CORS_ORIGINS")); err != nil {
		return c, err
	}
	if c.publicURL, err = loadPublicURL(os.Getenv("PUBLIC_URL")); err != nil {
		return c, err
	}
	pageOrigin := ""
	if c.webDir = strings.TrimSpace(os.Getenv("WEB_DIR")); c.webDir != "" {
		pageOrigin = c.publicURL
	}
	if c.webAppURL, err = loadWebAppURL(os.Getenv("WEB_APP_URL"), c.corsOrigins, pageOrigin); err != nil {
		return c, err
	}
	if c.trustedProxies, err = loadTrustedProxies(os.Getenv("TRUSTED_PROXIES")); err != nil {
		return c, err
	}
	if c.signupInvite, err = loadSignup(os.Getenv("SIGNUP")); err != nil {
		return c, err
	}
	// Behind the edge, Oura and Google send people back to the public host.
	ouraRedirect, gcalRedirect := "http://localhost:8080/v1/oauth/oura/callback", "http://localhost:8080/v1/oauth/gcal/callback"
	if c.publicURL != "" {
		ouraRedirect, gcalRedirect = c.publicURL+"/v1/oauth/oura/callback", c.publicURL+"/v1/oauth/gcal/callback"
	}
	c.oura = api.OuraConfig{
		ClientID:     strings.TrimSpace(os.Getenv("OURA_CLIENT_ID")),
		ClientSecret: strings.TrimSpace(os.Getenv("OURA_CLIENT_SECRET")),
		RedirectURL:  envOr("OURA_REDIRECT_URL", ouraRedirect),
		AuthURL:      envOr("OURA_AUTH_URL", "https://cloud.ouraring.com"),
		APIURL:       envOr("OURA_API_URL", "https://api.ouraring.com"),
		UseSandbox:   strings.EqualFold(os.Getenv("OURA_USE_SANDBOX"), "true"),
	}
	// Google's authorize page, token endpoint and API are on three hosts, so
	// each is a full URL (plans/day-plan.md, A1).
	c.gcal = api.GCalConfig{
		ClientID:     strings.TrimSpace(os.Getenv("GCAL_CLIENT_ID")),
		ClientSecret: strings.TrimSpace(os.Getenv("GCAL_CLIENT_SECRET")),
		RedirectURL:  envOr("GCAL_REDIRECT_URL", gcalRedirect),
		AuthURL:      envOr("GCAL_AUTH_URL", "https://accounts.google.com/o/oauth2/v2/auth"),
		TokenURL:     envOr("GCAL_TOKEN_URL", "https://oauth2.googleapis.com/token"),
		APIURL:       envOr("GCAL_API_URL", "https://www.googleapis.com/calendar/v3"),
	}
	if c.publicURL != "" {
		for _, r := range []struct{ name, v string }{{"OURA_REDIRECT_URL", c.oura.RedirectURL}, {"GCAL_REDIRECT_URL", c.gcal.RedirectURL}} {
			if !strings.HasPrefix(r.v, c.publicURL+"/") {
				return c, fmt.Errorf("%s: %q is not on PUBLIC_URL %s; leave it unset to use PUBLIC_URL", r.name, r.v, c.publicURL)
			}
		}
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

// loadCORSOrigins reads CORS_ORIGINS: a comma list of exact origins, each
// http or https on localhost, 127.0.0.1 or [::1], with an optional port. The
// public page is served by the gateway itself, on the API's own origin
// (plans/public-web.md), so a page on any other host has no business calling
// it. A bad entry stops the gateway.
func loadCORSOrigins(v string) ([]string, error) {
	var out []string
	for _, o := range strings.Split(v, ",") {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		if !localOrigin(o) {
			return nil, fmt.Errorf("CORS_ORIGINS: %q is not an origin on this machine (want e.g. http://localhost:5173, no path)", o)
		}
		out = append(out, o)
	}
	return out, nil
}

// loadWebAppURL reads WEB_APP_URL, the web app's origin (plans/web-app.md,
// Design 5). pageOrigin is PUBLIC_URL when the gateway serves the page there
// (WEB_DIR), else empty: it is the default and the only public origin allowed
// (plans/public-web.md, D2). Any other value must be on this machine, like
// CORS_ORIGINS, and one of CORS_ORIGINS too: the page there calls the API. A
// bad value stops the gateway, the CLI included.
func loadWebAppURL(v string, cors []string, pageOrigin string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" || v == pageOrigin {
		return pageOrigin, nil
	}
	if !localOrigin(v) {
		return "", fmt.Errorf("WEB_APP_URL: %q is not an origin on this machine (want e.g. http://localhost:5173, no path)", v)
	}
	if !slices.Contains(cors, v) {
		return "", fmt.Errorf("WEB_APP_URL: %q is not in CORS_ORIGINS; add it there too", v)
	}
	return v, nil
}

// localOrigin reports whether o is exactly scheme://host[:port] with a local host.
func localOrigin(o string) bool {
	u, err := url.Parse(o)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || o != u.Scheme+"://"+u.Host {
		return false
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
	default:
		return false
	}
	host := u.Hostname()
	if host == "::1" {
		host = "[::1]"
	}
	rest := strings.TrimPrefix(u.Host, host) // "" or ":port"
	if rest == "" {
		return true
	}
	port := strings.TrimPrefix(rest, ":")
	return port != rest && len(port) >= 1 && len(port) <= 5 && strings.Trim(port, "0123456789") == ""
}

// loadPublicURL reads PUBLIC_URL, the gateway's origin behind the HTTPS edge
// (plans/public-api.md, D5): exactly https://host[:port], lower case, no
// userinfo, path, query or fragment. Empty: not behind an edge. A bad value
// stops the gateway and the CLI.
func loadPublicURL(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	bad := fmt.Errorf("PUBLIC_URL: %q must be exactly https://host[:port], e.g. https://name.duckdns.org", v)
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "https" || u.User != nil || v != "https://"+u.Host {
		return "", bad
	}
	host, port := u.Hostname(), u.Port()
	if host == "" || strings.Trim(host, "abcdefghijklmnopqrstuvwxyz0123456789.-") != "" {
		return "", bad
	}
	if strings.Contains(u.Host, ":") && (len(port) < 1 || len(port) > 5 || strings.Trim(port, "0123456789") != "") {
		return "", bad
	}
	return v, nil
}

// loadTrustedProxies reads TRUSTED_PROXIES, a comma list of prefixes
// (D1). Unset or blank is nil, so the server's default list applies: an
// empty non-nil list would trust nobody and put every caller in one bucket.
func loadTrustedProxies(v string) ([]netip.Prefix, error) {
	if strings.TrimSpace(v) == "" {
		return nil, nil
	}
	var out []netip.Prefix
	for _, p := range strings.Split(v, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		pre, err := netip.ParsePrefix(p)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES: %q is not a prefix like 10.0.0.0/8", p)
		}
		out = append(out, pre.Masked())
	}
	return out, nil
}

// loadSignup reads SIGNUP (D7): unset or open is open sign-up, invite needs
// an invite code. Anything else stops the gateway rather than guess.
func loadSignup(v string) (bool, error) {
	switch strings.TrimSpace(v) {
	case "", "open":
		return false, nil
	case "invite":
		return true, nil
	}
	return false, fmt.Errorf("SIGNUP: %q must be open or invite", v)
}

// newHTTPServer is the gateway's http.Server: timeouts against slow clients,
// and headers capped at 32 KiB (Go's default is 1 MiB) now that anyone can
// reach it (plans/public-api.md, D3).
func newHTTPServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
}

// newGatewayServer is run()'s server: the API with the gateway's config, its
// mail sender and demo snapshot. m must be a nil interface when mail is off,
// never a nil *mail.SMTP.
func newGatewayServer(c config, st *store.Store, m mail.Sender, d *demo.Snapshot) *http.Server {
	cfg := apiConfig(c)
	cfg.Mail, cfg.Demo = m, d
	return newHTTPServer(c.httpAddr, api.NewServerWithConfig(st, cfg))
}

// apiConfig is the server's config from the gateway's.
func apiConfig(c config) api.Config {
	return api.Config{Sealer: c.sealer, Oura: c.oura, GCal: c.gcal, CORSOrigins: c.corsOrigins, WebAppURL: c.webAppURL,
		PublicURL: c.publicURL, TrustedProxies: c.trustedProxies, SignupInvite: c.signupInvite, Page: c.page}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "user" || os.Args[1] == "token" || os.Args[1] == "invite") {
		// A person runs these by hand: one plain error line on stderr, no JSON logs.
		if err := runCLI(os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "gateway: "+strings.ReplaceAll(err.Error(), "\n", " "))
			os.Exit(1)
		}
		return
	}

	if len(os.Args) > 2 && os.Args[1] == "demo" {
		if err := runDemo(os.Args[2:]); err != nil {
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

// runDemo runs `demo snapshot [--from-user ID] [--out PATH] [--force]`
// against DATABASE_URL, opened read only (plans/demo-account.md, Design 1).
// It prints only the line count, never a value.
func runDemo(args []string) error {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if len(args) == 0 || args[0] != "snapshot" {
		return errors.New("want: demo snapshot [--from-user ID] [--out PATH] [--force]")
	}
	fs := flag.NewFlagSet("demo snapshot", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	from := fs.String("from-user", "", "the user to copy; empty: the only user")
	out := fs.String("out", demo.DefaultPath, "the snapshot file")
	force := fs.Bool("force", false, "replace an existing snapshot")
	if err := fs.Parse(args[1:]); err != nil {
		return fmt.Errorf("demo snapshot: %w", err)
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("demo snapshot: unexpected argument %q", fs.Arg(0))
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	src, err := db.OpenReadOnly(ctx, cfg.databaseURL)
	if err != nil {
		return err
	}
	defer src.Close()
	n, err := demo.WriteSnapshot(ctx, src, *from, *out, *force)
	if err != nil {
		return err
	}
	_, err = fmt.Printf("wrote %d lines\n", n)
	return err
}

// loadDemo reads the demo snapshot at path (DEMO_SNAPSHOT;
// plans/demo-account.md, Design 4). A missing file means the demo is off. A
// bad file is off too, with one warning that names the line and never a
// value; the rest of the app runs either way.
func loadDemo(path string, log *slog.Logger) *demo.Snapshot {
	s, err := demo.Load(path)
	if err != nil {
		log.Warn("demo off: the snapshot does not load", "reason", err.Error())
		return nil
	}
	return s
}

// demoCleanupEvery is how often the gateway deletes expired demo users, so
// they go even when nobody clicks the demo button.
const demoCleanupEvery = time.Hour

// cleanDemo deletes expired demo users now and then every
// demoCleanupEvery, until ctx ends. Only demo users are ever deleted.
func cleanDemo(ctx context.Context, st *store.Store) {
	t := time.NewTicker(demoCleanupEvery)
	defer t.Stop()
	for {
		if n, err := st.Users.DeleteExpiredDemo(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("demo clean-up failed", "err_type", fmt.Sprintf("%T", err))
		} else if n > 0 {
			slog.Info("demo clean-up", "deleted", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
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
			return fmt.Errorf("unknown command %q (want: migrate, migrate down, user ..., token ..., invite ...)", strings.Join(os.Args[1:], " "))
		}
	}

	// Before the migrations: a bad folder stops the start with nothing changed.
	if cfg.page, err = api.LoadPage(cfg.webDir); err != nil {
		return fmt.Errorf("WEB_DIR: %w", err)
	}

	if cfg.migrateOnStart {
		if err := db.MigrateUp(ctx, pool, cfg.migrationsDir); err != nil {
			return fmt.Errorf("migrate on start: %w", err)
		}
	}

	st := store.New(pool)
	apiCfg := apiConfig(cfg)
	// Only here, not in loadConfig: the CLI sends no mail (plans/email-auth.md).
	smtp, err := loadMail()
	if err != nil {
		return err
	}
	if smtp != nil {
		apiCfg.Mail = smtp // a nil *mail.SMTP would make a non-nil Sender
	} else {
		slog.Info("email not configured; sign-up and forgot-password answer 503 (needs SMTP_HOST, SMTP_USERNAME, SMTP_PASSWORD, SMTP_FROM)")
	}
	apiCfg.Demo = loadDemo(envOr("DEMO_SNAPSHOT", demo.DefaultPath), slog.Default())
	if apiCfg.Demo == nil {
		slog.Info("demo off: no snapshot (make demo-snapshot writes one)")
	}
	srv := newGatewayServer(cfg, st, apiCfg.Mail, apiCfg.Demo)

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
		// The morning fetch starts at PLAN_AT_LOCAL, and the worker's first
		// plan waits for it from then, so both read it
		// (plans/oura-fetch-times.md). Read here only, so the CLI never fails
		// on it.
		morning, err := oura.MorningAt(os.Getenv("PLAN_AT_LOCAL"))
		if err != nil {
			return err
		}
		sched := &oura.Scheduler{Store: st, Client: api.NewOuraClient(st, apiCfg), Morning: morning}
		go func() {
			defer close(schedDone)
			slog.Info("oura scheduler started")
			sched.Run(ctx)
			slog.Info("oura scheduler stopped")
		}()
	}

	gcalDone := make(chan struct{})
	switch {
	case !apiCfg.GCalConfigured():
		close(gcalDone)
		slog.Info("google calendar not configured; the gcal routes answer 503 and its scheduler is off (needs GCAL_CLIENT_ID, GCAL_CLIENT_SECRET, TOKEN_ENC_KEY)")
	case !cfg.gcalScheduler:
		close(gcalDone)
		slog.Info("gcal scheduler off (GCAL_SCHEDULER=off)")
	default:
		sched := &gcal.Scheduler{Store: st, Client: api.NewGCalClient(st, apiCfg, nil)}
		go func() {
			defer close(gcalDone)
			slog.Info("gcal scheduler started")
			sched.Run(ctx)
			slog.Info("gcal scheduler stopped")
		}()
	}

	demoDone := make(chan struct{})
	go func() {
		defer close(demoDone)
		cleanDemo(ctx, st)
	}()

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
	<-gcalDone
	<-demoDone
	return runErr
}
