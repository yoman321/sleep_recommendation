package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// G17 (plans/email-auth.md): user set-email gives a user a login email,
// trimmed and lowercased; it prints nothing, keeps one row per user, and
// changes nothing when the email is taken, bad, or the user unknown.
func TestUserSetEmail(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	newUser := func(name string) string {
		t.Helper()
		out, err := run(st, "user", "create", "--name", name)
		if err != nil {
			t.Fatalf("user create: %v", err)
		}
		id := strings.TrimSuffix(out, "\n")
		t.Cleanup(func() { _ = st.Users.Delete(ctx, id) })
		return id
	}
	emailOf := func(id string) (string, int) {
		t.Helper()
		var n int
		var email string
		if err := st.Pool.QueryRow(ctx, `SELECT count(*), coalesce(max(email), '') FROM user_logins WHERE user_id = $1`, id).Scan(&n, &email); err != nil {
			t.Fatal(err)
		}
		return email, n
	}

	u := newUser("g17-" + uuid.NewString())
	tag := uuid.NewString()
	me := "Me-" + tag + "@X.com"
	out, err := run(st, "user", "set-email", "--user", u, "--email", " "+me+" ")
	if err != nil || len(out) != 0 {
		t.Fatalf("set-email: stdout %d bytes, err %v; want 0, nil", len(out), err)
	}
	if email, n := emailOf(u); n != 1 || email != strings.ToLower(me) {
		t.Errorf("stored %d rows, email %q; want 1, %q", n, email, strings.ToLower(me))
	}

	you := "you-" + tag + "@x.com"
	if out, err := run(st, "user", "set-email", "--user", u, "--email", you); err != nil || len(out) != 0 {
		t.Fatalf("set-email again: stdout %d bytes, err %v; want 0, nil", len(out), err)
	}
	if email, n := emailOf(u); n != 1 || email != you {
		t.Errorf("after a second set-email: %d rows, email %q; want 1, %q", n, email, you)
	}

	other := newUser("g17-other-" + uuid.NewString())
	for _, c := range []struct {
		what, user, email string
	}{
		{"an email another user has", other, you},
		{"a bad email", other, "bad"},
		{"an unknown user", uuid.NewString(), "new-" + tag + "@x.com"},
	} {
		out, err := run(st, "user", "set-email", "--user", c.user, "--email", c.email)
		if err == nil || len(out) != 0 {
			t.Errorf("set-email, %s: stdout %d bytes, err %v; want 0 and an error", c.what, len(out), err)
		}
	}
	if email, n := emailOf(u); n != 1 || email != you {
		t.Errorf("the first user after the refused calls: %d rows, email %q; want 1, %q", n, email, you)
	}
	if _, n := emailOf(other); n != 0 {
		t.Errorf("the other user has %d login rows, want 0", n)
	}
	var unknown int
	if err := st.Pool.QueryRow(ctx, `SELECT count(*) FROM user_logins WHERE email = $1`, "new-"+tag+"@x.com").Scan(&unknown); err != nil {
		t.Fatal(err)
	}
	if unknown != 0 {
		t.Errorf("%d rows for the unknown user's email, want 0", unknown)
	}
}
