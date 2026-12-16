// Package cli runs the gateway's user and token commands (plans/api-auth.md).
// They run on the server, never over HTTP: no route makes users or tokens.
//
//	user create --name N [--timezone TZ]   prints the new user's id
//	user list                              id, name, timezone, created_at
//	user set-email --user ID --email E     gives the user a login email; prints nothing
//	token create --user ID [--name N]      prints the new token, once
//	token list --user ID                   id, name, created_at, expires_at, revoked_at or -
//	token revoke --id TOKEN_ID
//
// Output is tab-separated, times in UTC RFC 3339. Commands write no log lines.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"sleepplanner/gateway/internal/auth"
	"sleepplanner/gateway/internal/store"
)

const usage = "want: user create|list|set-email, token create|list|revoke"

// Run runs one command. On error it writes nothing to stdout.
func Run(ctx context.Context, st *store.Store, args []string, stdout, stderr io.Writer) error {
	if len(args) < 2 {
		return errors.New(usage)
	}
	cmd, rest := args[0]+" "+args[1], args[2:]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard) // errors come back as one line, through the caller
	var out strings.Builder
	var err error
	switch cmd {
	case "user create":
		name := fs.String("name", "", "display name")
		tz := fs.String("timezone", "", "IANA zone, default UTC")
		if err = parse(fs, rest); err == nil {
			err = userCreate(ctx, st, &out, *name, *tz)
		}
	case "user list":
		if err = parse(fs, rest); err == nil {
			err = userList(ctx, st, &out)
		}
	case "user set-email":
		user := fs.String("user", "", "user id")
		email := fs.String("email", "", "login email")
		if err = parse(fs, rest); err == nil {
			err = userSetEmail(ctx, st, *user, *email)
		}
	case "token create":
		user := fs.String("user", "", "user id")
		name := fs.String("name", "", "a label, e.g. laptop")
		if err = parse(fs, rest); err == nil {
			err = tokenCreate(ctx, st, &out, *user, *name)
		}
	case "token list":
		user := fs.String("user", "", "user id")
		if err = parse(fs, rest); err == nil {
			err = tokenList(ctx, st, &out, *user)
		}
	case "token revoke":
		id := fs.String("id", "", "token id")
		if err = parse(fs, rest); err == nil {
			err = tokenRevoke(ctx, st, *id)
		}
	default:
		return fmt.Errorf("unknown command %q (%s)", cmd, usage)
	}
	if err != nil {
		return err
	}
	_, err = io.WriteString(stdout, out.String())
	return err
}

func parse(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%s: %w", fs.Name(), err)
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("%s: unexpected argument %q", fs.Name(), fs.Arg(0))
	}
	return nil
}

func utc(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func userCreate(ctx context.Context, st *store.Store, out io.Writer, name, tz string) error {
	in := store.UserInput{DisplayName: name, Timezone: tz}
	if err := in.Normalize(); err != nil {
		return err
	}
	u, err := st.Users.Create(ctx, in)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, u.ID)
	return err
}

func userList(ctx context.Context, st *store.Store, out io.Writer) error {
	users, err := st.Users.List(ctx, store.MaxLimit)
	if err != nil {
		return err
	}
	for _, u := range users {
		fmt.Fprintf(out, "%s\t%s\t%s\t%s\n", u.ID, u.DisplayName, u.Timezone, utc(u.CreatedAt))
	}
	return nil
}

// userSetEmail gives a user a login email (plans/email-auth.md), keeping any
// password. It sends no mail: the person proves the address with Forgot password.
func userSetEmail(ctx context.Context, st *store.Store, userID, email string) error {
	err := st.Logins.SetEmail(ctx, userID, email)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return fmt.Errorf("no user with id %s", userID)
	case errors.Is(err, store.ErrEmailTaken):
		return errors.New("another user already has that email")
	}
	return err
}

func tokenCreate(ctx context.Context, st *store.Store, out io.Writer, userID, name string) error {
	token, hash, err := auth.NewAPIToken()
	if err != nil {
		return err
	}
	_, err = st.APITokens.Create(ctx, store.APITokenInput{UserID: userID, Name: name}, hash)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("no user with id %s", userID)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, token)
	return err
}

func tokenList(ctx context.Context, st *store.Store, out io.Writer, userID string) error {
	tokens, err := st.APITokens.List(ctx, userID)
	if err != nil {
		return err
	}
	for _, tk := range tokens {
		revoked := "-"
		if tk.RevokedAt != nil {
			revoked = utc(*tk.RevokedAt)
		}
		fmt.Fprintf(out, "%s\t%s\t%s\t%s\t%s\n", tk.ID, tk.Name, utc(tk.CreatedAt), utc(tk.ExpiresAt), revoked)
	}
	return nil
}

func tokenRevoke(ctx context.Context, st *store.Store, id string) error {
	err := st.APITokens.Revoke(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("no token with id %s", id)
	}
	return err
}
