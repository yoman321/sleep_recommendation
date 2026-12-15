package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/store"
)

// G10 (plans/api-auth.md): the user and token commands, run in process.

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

func run(st *store.Store, args ...string) (string, error) {
	var out, errOut bytes.Buffer
	err := Run(context.Background(), st, args, &out, &errOut)
	return out.String(), err
}

// fieldOf is the field a *store.ValidationError names, or "".
func fieldOf(err error) string {
	var ve *store.ValidationError
	if errors.As(err, &ve) {
		return ve.Field
	}
	return ""
}

// secretForms is the token and every usual text form of its hash.
func secretForms(tok string) []string {
	sum := sha256.Sum256([]byte(tok))
	return []string{tok, hex.EncodeToString(sum[:]),
		base64.StdEncoding.EncodeToString(sum[:]), base64.RawStdEncoding.EncodeToString(sum[:]),
		base64.URLEncoding.EncodeToString(sum[:]), base64.RawURLEncoding.EncodeToString(sum[:])}
}

func TestCLI(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := st.Pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return n
	}
	usersNamed := func(name string) int { return count(`SELECT count(*) FROM users WHERE display_name = $1`, name) }

	// user create
	name := "g10-" + uuid.NewString()
	out, err := run(st, "user", "create", "--name", name, "--timezone", "America/Toronto")
	if err != nil {
		t.Fatalf("user create: %v", err)
	}
	if len(out) != 37 {
		t.Fatalf("user create: stdout %d bytes %q, want 37 (an id and a newline)", len(out), out)
	}
	uid := strings.TrimSuffix(out, "\n")
	t.Cleanup(func() { _ = st.Users.Delete(ctx, uid) })
	u, err := st.Users.Get(ctx, uid)
	if err != nil {
		t.Fatalf("the new user %q: %v", uid, err)
	}
	if u.Timezone != "America/Toronto" || u.DisplayName != name {
		t.Errorf("new user: timezone %q name %q, want America/Toronto %q", u.Timezone, u.DisplayName, name)
	}

	bad := "g10-bad-" + uuid.NewString()
	t.Cleanup(func() { _, _ = st.Pool.Exec(ctx, `DELETE FROM users WHERE display_name = $1`, bad) })
	out, err = run(st, "user", "create", "--name", bad, "--timezone", "Mars/Base")
	if fieldOf(err) != "timezone" {
		t.Errorf("user create with Mars/Base: error %v, want one naming timezone", err)
	}
	if len(out) != 0 || usersNamed(bad) != 0 {
		t.Errorf("user create with Mars/Base: stdout %d bytes, %d users made; want 0, 0", len(out), usersNamed(bad))
	}

	out, err = run(st, "user", "list")
	if err != nil || !strings.Contains(out, uid+"\t") {
		t.Errorf("user list: err %v; output does not hold the new id as a field", err)
	}

	// token create
	tokensOf := func(id string) int { return count(`SELECT count(*) FROM api_tokens WHERE user_id = $1`, id) }
	var tokens []string
	create := func(args ...string) {
		t.Helper()
		out, err := run(st, append([]string{"token", "create", "--user", uid}, args...)...)
		if err != nil {
			t.Fatalf("token create %v: %v", args, err)
		}
		if len(out) != 48 || strings.Count(out, "\n") != 1 {
			t.Fatalf("token create %v: stdout %d bytes in %d lines, want 48 in 1", args, len(out), strings.Count(out, "\n"))
		}
		tokens = append(tokens, strings.TrimSuffix(out, "\n"))
	}
	create("--name", "laptop")
	create("--name", strings.Repeat("é", 100)) // 100 runes, 200 bytes: allowed
	create("--name", "  laptop ")
	if n := tokensOf(uid); n != 3 {
		t.Fatalf("%d tokens for the user, want 3", n)
	}
	var stored string
	last := sha256.Sum256([]byte(tokens[2]))
	if err := st.Pool.QueryRow(ctx, `SELECT name FROM api_tokens WHERE token_hash = $1`, last[:]).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != "laptop" {
		t.Errorf(`--name "  laptop " stored %q, want "laptop"`, stored)
	}

	unknown := uuid.NewString()
	for _, c := range []struct {
		what  string
		args  []string
		field string // "" when any error will do
	}{
		{"unknown user", []string{"token", "create", "--user", unknown}, ""},
		{"user not a UUID", []string{"token", "create", "--user", "not-a-uuid"}, "user_id"},
		{"name of 101 runes", []string{"token", "create", "--user", uid, "--name", strings.Repeat("é", 101)}, "name"},
		{"list, user not a UUID", []string{"token", "list", "--user", "x"}, "user_id"},
		{"revoke, id not a UUID", []string{"token", "revoke", "--id", "x"}, "id"},
	} {
		out, err := run(st, c.args...)
		switch {
		case err == nil:
			t.Errorf("%s: no error", c.what)
		case c.field != "" && fieldOf(err) != c.field:
			t.Errorf("%s: error %v, want one naming %s", c.what, err, c.field)
		}
		if len(out) != 0 {
			t.Errorf("%s: stdout %d bytes, want 0", c.what, len(out))
		}
		if n, m := tokensOf(uid), tokensOf(unknown); n != 3 || m != 0 {
			t.Errorf("%s: tokens now %d for the user and %d for the unknown id, want 3 and 0", c.what, n, m)
		}
	}

	// token list
	list := func() [][]string {
		t.Helper()
		out, err := run(st, "token", "list", "--user", uid)
		if err != nil {
			t.Fatalf("token list: %v", err)
		}
		for _, tok := range tokens {
			for _, s := range secretForms(tok) {
				if strings.Contains(out, s) {
					t.Fatalf("token list shows a token or a form of its hash")
				}
			}
		}
		var lines [][]string
		for _, l := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
			lines = append(lines, strings.Split(l, "\t"))
		}
		return lines
	}
	lines := list()
	if len(lines) != 3 {
		t.Fatalf("token list: %d lines, want 3", len(lines))
	}
	for i, f := range lines {
		if len(f) != 5 {
			t.Fatalf("token list line %d: %d tab-separated fields, want 5: %q", i, len(f), f)
		}
		created, err1 := time.Parse(time.RFC3339Nano, f[2])
		expires, err2 := time.Parse(time.RFC3339Nano, f[3])
		if err1 != nil || err2 != nil {
			t.Fatalf("token list line %d: created_at %q, expires_at %q are not RFC 3339", i, f[2], f[3])
		}
		if d := expires.Sub(created); d != 2160*time.Hour {
			t.Errorf("token list line %d: expires_at - created_at = %v, want 2160h", i, d)
		}
		if f[4] != "-" {
			t.Errorf("token list line %d: revoked_at %q, want - (none revoked yet)", i, f[4])
		}
	}

	// token revoke
	out, err = run(st, "token", "revoke", "--id", lines[0][0])
	if err != nil || len(out) != 0 {
		t.Fatalf("token revoke: err %v, stdout %d bytes; want nil, 0", err, len(out))
	}
	revoked := 0
	for _, f := range list() {
		if f[0] == lines[0][0] {
			if _, err := time.Parse(time.RFC3339Nano, f[4]); err != nil {
				t.Errorf("revoked token: revoked_at %q is not RFC 3339", f[4])
			}
		}
		if f[4] != "-" {
			revoked++
		}
	}
	if revoked != 1 {
		t.Errorf("after one revoke, %d tokens show revoked, want 1", revoked)
	}
}
