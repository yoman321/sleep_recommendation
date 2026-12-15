# Build review: email-auth

Checked: gates (no test file changed after 4eff732: none), plan steps 1 to 5, security, money, rules. `DummyCheck` and the always-run PBKDF2 in login: correct on every path (unknown email, no password, locked, wrong, right). No new dependency, no paid call.

1. **medium** — `handoff.md` (whole file, "Next:" line). It still says the next step is step 1 and lists no build, no verification output, no review. `AGENTS.md` ("Before opening a pull request ... `handoff.md` is current") and "Before ending a session" are not met. Fix: rewrite it whole: steps 1 to 5 built, what was run, the review, what is open.

2. **low** — `gateway/internal/store/email_auth.go:135-147` (`Logins.SetEmail`). Rows in `auth_emails` written before the login existed (a pending `signup`, a `notice` for "no account") get `user_id` only in verify (`Claim`). After `user set-email` they stay unowned, so deleting that user leaves rows naming their address for up to 24 hours. Breaks "Deleting a user deletes every row they own" and plan Design 1 "Owner". Fix: in `SetEmail`, run `UPDATE auth_emails SET user_id = @user_id WHERE email = @email` after the upsert (same `dbtx`; wrap both in one transaction if it is not one already).

3. **low** — `gateway/internal/api/email_auth.go:125`. The mail is sent with the request context. If the client drops the connection after the row commits, the send is cancelled, no mail goes, and the 60 s limit blocks a retry. Fix: `s.cfg.Mail.Send(context.WithoutCancel(ctx), m)`; the 20 s timeout in `SMTP.Send` still bounds it.

4. **low** — `docs/project.md`, Style line "All input checks live in `Normalize()`, built from the helpers in `internal/store/validate.go` (...)". The list lacks the new `validEmail`, `validPassword`, `validCode`. Fix: add the three names.

## Decisions

1. **Applied.** `handoff.md` rewritten whole: steps 1 to 5 built, the checks run with their output, this review, what is open.
2. **Applied.** `Logins.SetEmail` now upserts the login and sets `user_id` on every `auth_emails` row of that address, in one transaction. A user deleted after `user set-email` takes those rows too.
3. **Applied.** The mail is sent with `context.WithoutCancel(ctx)`; `SMTP.Send` still stops after 20 s.
4. **Applied.** `validEmail`, `validPassword`, `validCode` added to the Style line in `docs/project.md`.
