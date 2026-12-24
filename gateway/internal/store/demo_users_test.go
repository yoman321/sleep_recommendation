package store_test

import (
	"context"
	"slices"
	"testing"

	"sleepplanner/gateway/internal/demo/demotest"
	"sleepplanner/gateway/internal/store"
)

// demoScratch is a store on a migrated scratch database of its own: clean-up
// deletes every expired demo user in a database, so these gates do not share
// the test database with other packages (plans/demo-account.md, Gates).
func demoScratch(t *testing.T) *store.Store {
	t.Helper()
	pool, _ := demotest.ScratchDB(t, "store")
	return store.New(pool)
}

func demoUser(t *testing.T, st *store.Store, name string) store.User {
	t.Helper()
	in := store.UserInput{DisplayName: name, Timezone: "America/Toronto"}
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	u, err := st.Users.CreateDemo(context.Background(), in)
	if err != nil {
		t.Fatalf("CreateDemo: %v", err)
	}
	if !u.IsDemo {
		t.Fatalf("CreateDemo made a user with is_demo false")
	}
	return u
}

func userIDs(t *testing.T, st *store.Store) []string {
	t.Helper()
	rows, err := st.Pool.Query(context.Background(), `SELECT id::text FROM users ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

// G13 (plans/demo-account.md): DeleteExpiredDemo deletes only demo users
// made over 24 h ago. A demo user at -25 h goes; a demo user at -1 h and a
// real user at -25 h stay.
func TestDeleteExpiredDemo(t *testing.T) {
	st := demoScratch(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := st.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	var old, fresh, real string
	for _, u := range []struct {
		id   *string
		demo bool
		ago  string
	}{{&old, true, "25 hours"}, {&fresh, true, "1 hour"}, {&real, false, "25 hours"}} {
		if err := st.Pool.QueryRow(ctx, `INSERT INTO users (display_name, is_demo) VALUES ('g13', $1) RETURNING id`,
			u.demo).Scan(u.id); err != nil {
			t.Fatal(err)
		}
		exec(`UPDATE users SET created_at = now() - $2::interval WHERE id = $1`, *u.id, u.ago)
	}
	exec(`INSERT INTO api_tokens (user_id, token_hash) VALUES ($1, decode(repeat('ab', 32), 'hex'))`, old)

	n, err := st.Users.DeleteExpiredDemo(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("DeleteExpiredDemo = %d, want 1", n)
	}
	want := []string{fresh, real}
	slices.Sort(want)
	if got := userIDs(t, st); !slices.Equal(got, want) {
		t.Errorf("users left: %v, want the fresh demo user and the real user %v", got, want)
	}
	var tokens int
	if err := st.Pool.QueryRow(ctx, `SELECT count(*) FROM api_tokens WHERE user_id = $1`, old).Scan(&tokens); err != nil || tokens != 0 {
		t.Errorf("the expired user's tokens: %d (%v), want 0 (the cascade)", tokens, err)
	}
}

// G15 (plans/demo-account.md): the schedulers never list a demo user. Its
// connections are active with no tokens, as POST /v1/demo/start makes them,
// so SyncRuns.Due lists 0 demo users for oura and gcal, and 1 real user with
// sealed tokens.
func TestDueSkipsDemoUsers(t *testing.T) {
	st := demoScratch(t)
	ctx := context.Background()
	d := demoUser(t, st, "g15-demo")
	in := store.UserInput{DisplayName: "g15-real", Timezone: "America/Toronto"}
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	r, err := st.Users.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"oura", "gcal"} {
		if _, err := st.Tokens.Connect(ctx, d.ID, p, nil, nil, store.SealedTokens{}); err != nil {
			t.Fatal(err)
		}
		if _, err := st.Tokens.Connect(ctx, r.ID, p, nil, nil, store.SealedTokens{
			AccessTokenEnc: []byte("sealed-access"), RefreshTokenEnc: []byte("sealed-refresh")}); err != nil {
			t.Fatal(err)
		}
	}
	for _, uid := range []string{d.ID, r.ID} {
		if _, err := st.Pool.Exec(ctx, `INSERT INTO api_tokens (user_id, token_hash) VALUES ($1, decode(md5(random()::text) || md5(random()::text), 'hex'))`, uid); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"oura", "gcal"} {
		due, err := st.SyncRuns.Due(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		var demos, reals int
		for _, u := range due {
			switch u.UserID {
			case d.ID:
				demos++
			case r.ID:
				reals++
			}
		}
		if demos != 0 || reals != 1 {
			t.Errorf("Due(%s): %d demo users, %d real users; want 0 and 1", p, demos, reals)
		}
	}
}
