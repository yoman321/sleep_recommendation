package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/providers/oura"
	"sleepplanner/gateway/internal/store"
)

// G13, the invalid_grant part (plans/oura-ingest.md, "Permission errors";
// phase 3). A refresh refused with invalid_grant sets status=error, and then
// the pre-sync check answers 409 oura_reconnect_needed with that user's
// action_url. The sync route itself is phase 4: its G13 gates call the route.
// This file is in package api because requireOuraConnection is unexported.
func TestOuraReconnectAfterInvalidGrant(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateUp(ctx, pool, "../../../db/migrations"); err != nil {
		t.Fatal(err)
	}
	st := store.New(pool)
	key := make([]byte, auth.KeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	sealer, err := auth.NewSealer(key)
	if err != nil {
		t.Fatal(err)
	}

	// Fake token endpoint: every refresh is refused with invalid_grant.
	var mu sync.Mutex
	tokenCalls, dataCalls := 0, 0
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodPost && r.URL.Path == "/oauth/token" {
			tokenCalls++
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
			return
		}
		dataCalls++
		w.WriteHeader(http.StatusTeapot)
	}))
	t.Cleanup(fake.Close)

	in := store.UserInput{DisplayName: "oura-g13-gate"}
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	u, err := st.Users.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Users.Delete(context.Background(), u.ID) })

	now := time.Now().UTC()
	var sealed store.SealedTokens
	if sealed.AccessTokenEnc, err = sealer.Seal([]byte("fixture-access-" + uuid.NewString())); err != nil {
		t.Fatal(err)
	}
	if sealed.RefreshTokenEnc, err = sealer.Seal([]byte("fixture-refresh-" + uuid.NewString())); err != nil {
		t.Fatal(err)
	}
	exp := now.Add(2 * time.Minute) // expiring: Start must refresh
	sealed.ExpiresAt = &exp
	if _, err := st.Tokens.Connect(ctx, u.ID, "oura", ouraRequestedScopes, nil, sealed); err != nil {
		t.Fatalf("Tokens.Connect: %v", err)
	}

	cfg := Config{Sealer: sealer, Oura: OuraConfig{
		ClientID: "fixture-client-id-g13", ClientSecret: "fixture-client-secret-" + uuid.NewString(),
		RedirectURL: "http://localhost:8080/v1/oauth/oura/callback", AuthURL: fake.URL, APIURL: fake.URL,
	}}
	srv := &Server{store: st, cfg: cfg}

	check := func() (bool, *httptest.ResponseRecorder) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/users/"+u.ID+"/connections/oura/sync", nil)
		return srv.requireOuraConnection(rec, req, u.ID), rec
	}

	// Precondition: an active connection with tokens passes, and nothing is written.
	if ok, rec := check(); !ok || rec.Body.Len() != 0 {
		t.Errorf("active connection: requireOuraConnection = %v, status %d, body %q; want true and no body", ok, rec.Code, rec.Body.Bytes())
	}

	c := oura.NewClient(oura.Config{
		APIURL: fake.URL,
		OAuth:  srv.ouraClient(),
		Sealer: sealer,
		Store:  st,
		HTTP:   fake.Client(),
		Sleep:  func(context.Context, time.Duration) error { return nil },
		Now:    func() time.Time { return now },
	})
	_, err = c.Start(ctx, u.ID)
	if !errors.Is(err, oura.ErrReconnectNeeded) {
		t.Errorf("Start: %v, want ErrReconnectNeeded", err)
	}
	mu.Lock()
	if tokenCalls != 1 || dataCalls != 0 {
		t.Errorf("token URL hit %d times and data URL %d times, want 1 and 0", tokenCalls, dataCalls)
	}
	mu.Unlock()
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM connections WHERE user_id = $1 AND provider = 'oura'`, u.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "error" {
		t.Errorf("status %q after invalid_grant, want error", status)
	}

	// exactMessage: the user set the text for status error; whether revoked
	// gets its own text is still open (handoff.md), so there only presence is checked.
	assertReconnect := func(t *testing.T, exactMessage bool) {
		t.Helper()
		ok, rec := check()
		if ok {
			t.Errorf("requireOuraConnection = true, want false")
		}
		if rec.Code != http.StatusConflict {
			t.Errorf("status %d, want 409; body %s", rec.Code, rec.Body.Bytes())
		}
		var body struct {
			Error struct {
				Code      string `json:"code"`
				Message   string `json:"message"`
				ActionURL string `json:"action_url"`
			} `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("body is not JSON: %v; body %q", err, rec.Body.Bytes())
		}
		if body.Error.Code != "oura_reconnect_needed" {
			t.Errorf("code %q, want oura_reconnect_needed", body.Error.Code)
		}
		if want := ouraPermissionErrors[ouraReconnectNeeded].message; exactMessage && body.Error.Message != want {
			t.Errorf("message %q, want %q", body.Error.Message, want)
		}
		if body.Error.Message == "" {
			t.Errorf("message is empty")
		}
		if want := "/v1/users/" + u.ID + "/connections/oura/authorize"; body.Error.ActionURL != want {
			t.Errorf("action_url %q, want %q", body.Error.ActionURL, want)
		}
	}

	t.Run("status error gives 409 oura_reconnect_needed", func(t *testing.T) { assertReconnect(t, true) })

	// A 401 straight after a good refresh sets revoked; it gets the same 409.
	t.Run("status revoked gives 409 oura_reconnect_needed", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `UPDATE connections SET status = 'revoked' WHERE user_id = $1 AND provider = 'oura'`, u.ID); err != nil {
			t.Fatal(err)
		}
		assertReconnect(t, false)
	})
}
