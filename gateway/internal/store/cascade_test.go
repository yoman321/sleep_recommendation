package store_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/store"
)

// G12 (plans/oura-ingest.md): deleting a user deletes their oauth_states,
// connections, raw_payloads and time_series rows, and nobody else's.
// Rows are written through the store helpers, so this also checks that each
// helper writes a row owned by the user.

var cascadeTables = []string{"oauth_states", "connections", "raw_payloads", "time_series"}

func openStore(t *testing.T) *store.Store {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateUp(ctx, pool, "../../../db/migrations"); err != nil {
		t.Fatal(err)
	}
	return store.New(pool)
}

// seedOura gives the user one row in each table of cascadeTables.
func seedOura(t *testing.T, st *store.Store, userID string) {
	t.Helper()
	ctx := context.Background()

	if _, _, err := st.Connections.Create(ctx, userID, store.ConnectionInput{
		Provider: "oura", Status: "pending", Scopes: []string{"daily"},
	}); err != nil {
		t.Errorf("Connections.Create: %v", err)
	}

	if err := st.OAuthStates.Save(ctx, store.OAuthState{
		State:        uuid.NewString(),
		UserID:       userID,
		Provider:     "oura",
		CodeVerifier: uuid.NewString(),
		ExpiresAt:    time.Now().UTC().Add(10 * time.Minute),
	}); err != nil {
		t.Errorf("OAuthStates.Save: %v", err)
	}

	id := "sleep-" + uuid.NewString()
	added, err := st.RawPayloads.Append(ctx, userID, store.RawPayloadInput{
		Provider:     "oura",
		ResourceType: "sleep",
		ExternalID:   &id,
		Body:         json.RawMessage(`{"id":"` + id + `","day":"2026-12-11"}`),
	})
	if err != nil {
		t.Errorf("RawPayloads.Append: %v", err)
	} else if !added {
		t.Errorf("RawPayloads.Append of a new document returned added=false")
	}

	ins, upd, err := st.TimeSeries.Upsert(ctx, userID, []store.Sample{{
		Source: "oura",
		Metric: "heart_rate",
		TS:     time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC),
		Value:  52,
		Attrs:  json.RawMessage(`{"context":"sleep"}`),
	}})
	if err != nil {
		t.Errorf("TimeSeries.Upsert: %v", err)
	} else if ins != 1 || upd != 0 {
		t.Errorf("TimeSeries.Upsert of 1 new sample: inserted=%d updated=%d, want 1 and 0", ins, upd)
	}
}

func countRows(t *testing.T, st *store.Store, table, userID string) int {
	t.Helper()
	var n int
	// table comes from the tests themselves, never from input.
	if err := st.Pool.QueryRow(context.Background(),
		"SELECT count(*) FROM "+table+" WHERE user_id = $1", userID).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func newUser(t *testing.T, st *store.Store, name string) store.User {
	t.Helper()
	in := store.UserInput{DisplayName: name}
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	u, err := st.Users.Create(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestDeleteUserCascadesOuraRows(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()

	gone := newUser(t, st, "g12-deleted")
	kept := newUser(t, st, "g12-kept")
	t.Cleanup(func() {
		_ = st.Users.Delete(context.Background(), gone.ID)
		_ = st.Users.Delete(context.Background(), kept.ID)
	})

	seedOura(t, st, gone.ID)
	seedOura(t, st, kept.ID)
	if t.Failed() {
		t.FailNow()
	}

	for _, table := range cascadeTables {
		for _, u := range []string{gone.ID, kept.ID} {
			if n := countRows(t, st, table, u); n != 1 {
				t.Errorf("before delete: %s has %d rows for user %s, want 1", table, n, u)
			}
		}
	}
	if t.Failed() {
		t.FailNow()
	}

	if err := st.Users.Delete(ctx, gone.ID); err != nil {
		t.Fatalf("Users.Delete: %v", err)
	}

	for _, table := range cascadeTables {
		if n := countRows(t, st, table, gone.ID); n != 0 {
			t.Errorf("after delete: %s has %d rows for the deleted user, want 0", table, n)
		}
		if n := countRows(t, st, table, kept.ID); n != 1 {
			t.Errorf("after delete: %s has %d rows for the other user, want 1", table, n)
		}
	}
}

// G20 (plans/oura-scheduled-sync.md): deleting a user deletes their sync_runs
// rows, and nobody else's. The rows go in with plain SQL, in the plan's
// columns, so this gate does not lean on the SyncRuns API.
func TestDeleteUserCascadesSyncRuns(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()

	gone := newUser(t, st, "g20-deleted")
	kept := newUser(t, st, "g20-kept")
	t.Cleanup(func() {
		_ = st.Users.Delete(context.Background(), gone.ID)
		_ = st.Users.Delete(context.Background(), kept.ID)
	})

	addRun := func(userID, kind, outcome string, failed []string) {
		t.Helper()
		if _, err := st.Pool.Exec(ctx, `
			INSERT INTO sync_runs (user_id, provider, kind, from_day, to_day, outcome, failed_types, started_at, finished_at)
			VALUES ($1, 'oura', $2, '2026-06-16', '2026-12-13', $3, $4, '2026-12-13T15:00:00Z', '2026-12-13T15:01:00Z')`,
			userID, kind, outcome, failed); err != nil {
			t.Fatalf("insert sync_runs row: %v", err)
		}
	}
	addRun(gone.ID, "import", "failed", []string{"daily_stress"})
	addRun(gone.ID, "import", "partial", []string{"daily_stress"})
	addRun(gone.ID, "hourly", "ok", []string{})
	addRun(kept.ID, "import", "ok", []string{})

	if n := countRows(t, st, "sync_runs", gone.ID); n != 3 {
		t.Fatalf("before delete: sync_runs has %d rows for the user to delete, want 3", n)
	}
	if n := countRows(t, st, "sync_runs", kept.ID); n != 1 {
		t.Fatalf("before delete: sync_runs has %d rows for the other user, want 1", n)
	}

	if err := st.Users.Delete(ctx, gone.ID); err != nil {
		t.Fatalf("Users.Delete: %v", err)
	}

	if n := countRows(t, st, "sync_runs", gone.ID); n != 0 {
		t.Errorf("after delete: sync_runs has %d rows for the deleted user, want 0", n)
	}
	if n := countRows(t, st, "sync_runs", kept.ID); n != 1 {
		t.Errorf("after delete: sync_runs has %d rows for the other user, want 1", n)
	}
}
