package cli

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/store"
)

// G12 (plans/public-api.md, D7): invite create, list and revoke, run in
// process. The test database is shared, so lines are found by the created
// id, never counted in total.

var shownInvite = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{4}(-[0-9A-HJKMNP-TV-Z]{4}){3}$`)

// inviteCreate runs invite create and returns the id and the shown code; the
// row goes at the end.
func inviteCreate(t *testing.T, st *store.Store) (id, code string) {
	t.Helper()
	start := time.Now()
	out, err := run(st, "invite", "create")
	if err != nil {
		t.Fatalf("invite create: %v", err)
	}
	if strings.Count(out, "\n") != 1 || !strings.HasSuffix(out, "\n") {
		t.Fatalf("invite create: stdout %q, want one line", out)
	}
	f := strings.Fields(out)
	if len(f) != 3 {
		t.Fatalf("invite create: %d fields in %q, want 3 (id, code, expiry)", len(f), out)
	}
	if _, err := uuid.Parse(f[0]); err != nil {
		t.Fatalf("invite create: first field %q is not an id", f[0])
	}
	id, code = f[0], f[1]
	t.Cleanup(func() {
		_, _ = st.Pool.Exec(context.Background(), `DELETE FROM invite_codes WHERE id = $1`, id)
	})
	if len(code) != 19 || !shownInvite.MatchString(code) {
		t.Fatalf("invite create: code %q, want 19 characters as XXXX-XXXX-XXXX-XXXX", code)
	}
	exp, err := time.Parse(time.RFC3339Nano, f[2])
	if err != nil {
		t.Fatalf("invite create: expiry %q is not RFC 3339", f[2])
	}
	if d := exp.Sub(start.Add(7 * 24 * time.Hour)); d < -time.Minute || d > time.Minute {
		t.Errorf("invite create: expiry %s is %s off 7 days from now, want within 1 min", f[2], d)
	}
	return id, code
}

func TestCLIInvite(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()

	id, code := inviteCreate(t, st)
	canon := strings.ReplaceAll(code, "-", "")
	hash := auth.HashInviteCode(canon)

	// invite list: one line for the id, never the code or its hash.
	out, err := run(st, "invite", "list")
	if err != nil {
		t.Fatalf("invite list: %v", err)
	}
	for _, s := range append(secretForms(canon), code) {
		if strings.Contains(out, s) {
			t.Fatalf("invite list shows the code or a form of its hash")
		}
	}
	var mine []string
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, id) {
			mine = append(mine, l)
		}
	}
	if len(mine) != 1 {
		t.Fatalf("invite list: %d lines hold the new id, want 1", len(mine))
	}
	if f := strings.Fields(mine[0]); len(f) != 4 || f[0] != id || f[3] != "-" {
		t.Errorf("invite list line %q: want 4 fields: the id, created, expires, and - (unused)", mine[0])
	}

	// invite revoke: the code is no longer usable.
	if got, err := st.Invites.Usable(ctx, hash); err != nil || got != id {
		t.Fatalf("before revoke: Usable = %q, %v; want %s", got, err, id)
	}
	if out, err := run(st, "invite", "revoke", "--id", id); err != nil || out != "" {
		t.Fatalf("invite revoke: stdout %q, error %v; want nothing and no error", out, err)
	}
	if _, err := st.Invites.Usable(ctx, hash); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("after revoke: Usable error %v, want ErrNotFound", err)
	}

	// A used code cannot be revoked, and keeps its used_at.
	usedID, _ := inviteCreate(t, st)
	in := store.UserInput{DisplayName: "g12-" + uuid.NewString()}
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	u, err := st.Users.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Users.Delete(context.Background(), u.ID) })
	if ok, err := st.Invites.Use(ctx, usedID, u.ID); err != nil || !ok {
		t.Fatalf("Invites.Use: %v, %v; want true", ok, err)
	}
	usedAt := func() *time.Time {
		t.Helper()
		var at *time.Time
		if err := st.Pool.QueryRow(ctx, `SELECT used_at FROM invite_codes WHERE id = $1`, usedID).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	before := usedAt()
	out, err = run(st, "invite", "revoke", "--id", usedID)
	if err == nil || !strings.Contains(err.Error(), "no open invite") || out != "" {
		t.Errorf("revoke a used code: stdout %q, error %v; want nothing and the \"no open invite\" error", out, err)
	}
	if after := usedAt(); before == nil || after == nil || !after.Equal(*before) {
		t.Errorf("revoke a used code: used_at %v then %v, want it set and unchanged", before, after)
	}

	// Guard: a revoked code, or an unknown id, is an error.
	for what, rid := range map[string]string{"a revoked code": id, "an unknown id": uuid.NewString()} {
		if out, err := run(st, "invite", "revoke", "--id", rid); err == nil || out != "" {
			t.Errorf("revoke %s: stdout %q, error %v; want nothing and an error", what, out, err)
		}
	}
}
