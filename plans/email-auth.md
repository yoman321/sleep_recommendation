# Plan: email and password sign-in

_Status: **frozen** 2026-12-15, after its findings were decided (see `## Decisions`). Asked by the user, 2026-12-15: "build also an email password loging for users, so that they create themselves without admin help. Feel free to reuse the already user creation we made to create users. It should ask them to auth themselves using a verifcation code in their email."_

User decisions (2026-12-15, "Yes, all four picks"): **D1** the new `/v1/auth/` routes need no token, each with try limits; every other route still does. **D2** mail through `net/smtp` and an account the user picks; `SMTP_*` in `.env`; tests use a fake sender. **D3, D4** front end, not here. Login returns a normal `slp_` token. **D5** (Q1, answered in chat 2026-12-15, "Yes, revoke others"): a password reset revokes every other API token of that user, browser and CLI-made, and keeps only the token the reset returns.

## Goal

1. A person makes their own account with email and password, proved by a 6-digit code mailed to them. Today only `make admin` makes users.
2. A person logs in and gets an `slp_` token, so every existing route works unchanged.
3. A person who forgot the password sets a new one with a mailed code. The existing CLI user gets a password this way.
4. No one can guess passwords or codes, learn which emails have accounts, or flood an inbox.

**Done when** every gate passes, and `make test-full`, `vet`, `lint`, `build` pass.

## Design

### 1. Storage: migration `0007_email_auth`

```sql
CREATE TABLE user_logins (
  user_id uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
  email text NOT NULL UNIQUE CHECK (email = lower(email) AND length(email) BETWEEN 3 AND 254),
  password_hash bytea CHECK (octet_length(password_hash) = 32),   -- null: no password yet
  password_salt bytea CHECK (octet_length(password_salt) = 16),
  password_iter integer CHECK (password_iter > 0),               -- hash, salt, iter: all null or none
  failed_logins integer NOT NULL DEFAULT 0 CHECK (failed_logins BETWEEN 0 AND 5),
  locked_until timestamptz, created_at, updated_at);              -- + set_updated_at trigger
CREATE TABLE auth_emails (           -- every mail sent; also the send-limit ledger
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email text NOT NULL CHECK (email = lower(email)),
  kind text NOT NULL CHECK (kind IN ('signup', 'reset', 'notice')),
  user_id uuid REFERENCES users (id) ON DELETE CASCADE,   -- set whenever the email has a login; null only for a pending sign-up or a notice to an address with no account
  display_name text, timezone text,                       -- sign-up only
  code_hash bytea, code_salt bytea,                       -- 32 and 16 bytes; null only for 'notice'
  tries integer NOT NULL DEFAULT 0 CHECK (tries BETWEEN 0 AND 5),
  expires_at timestamptz, used_at timestamptz, created_at, updated_at);  -- + trigger
-- indexes: auth_emails (email, created_at), (user_id), (created_at)
```

Down drops both. The hash never sits on `users`, so `userCols` and the `Users` queries do not change. Neither table is mounted: `store.Logins` and `store.AuthEmails` are hand-written, like `APITokens` (Style exception, added to `docs/project.md`).

- **Email** is trimmed and lowercased before every read and write. `UNIQUE (email)` makes it one account per address.
- **No unverified accounts.** Sign-up writes only an `auth_emails` row. `users` and `user_logins` rows are made at verify, in one transaction. So nothing in `users` needs cleanup, and every password was set by someone who entered a code mailed to that address.
- **Cleanup.** Adding an `auth_emails` row first deletes rows older than 24 hours, as `OAuthStates.Save` does. They are short-lived auth records, not user data.
- **Owner.** Every `auth_emails` row written for an email that has a login carries that login's `user_id`: `reset` rows and the `notice` sent on sign-up for a taken email. Verify sets `user_id` on every earlier row of that email. So deleting a user cascades every row that names their address.

### 2. Secrets: `gateway/internal/auth/password.go`, `emailcode.go`

- `HashPassword(pw) (PasswordHash{Hash, Salt []byte; Iter int}, error)` = `pbkdf2.Key(sha256.New, pw, salt, 600000, 32)`, salt 16 bytes from `crypto/rand`. No dependency: `crypto/pbkdf2` is in the standard library since Go 1.24 (`go.mod` says 1.25.0). Signature read in `/opt/homebrew/Cellar/go/1.27.5/libexec/src/crypto/pbkdf2/pbkdf2.go`: `Key[Hash hash.Hash](h func() Hash, password string, salt []byte, iter, keyLength int) ([]byte, error)`. `Iter` is stored per row so it can rise later.
- `CheckPassword(pw, ph) bool` uses `subtle.ConstantTimeCompare`. `DummyCheck(pw)` runs one PBKDF2, so an unknown email costs the same time as a wrong password.
- `NewEmailCode() (code string, salt, hash []byte, err)`: 6 digits from `rand.Int`, zero-padded; hash = SHA-256(salt ‖ code). `CheckEmailCode` compares in constant time. No hash hides a 6-digit code from offline guessing; the 15-minute life and 5 tries are the guard.

### 3. Mail: `gateway/internal/mail` (new package)

- `Sender` interface: `Send(ctx, Message) error`. `Message.Format(from, now)` writes `From`, `To`, `Subject`, `Date`, `MIME-Version`, `Content-Type: text/plain; charset=UTF-8`, CRLF line ends. CR or LF in `To` or `From` → error. Bodies are fixed text plus the code: no names, no links.
- `SMTP{Host, Port, Username, Password, From}.Send`: dial with a 20 s deadline, `smtp.NewClient`, **require** `STARTTLS` (absent → error before `AUTH`), `StartTLS(&tls.Config{ServerName: Host, MinVersion: tls.VersionTLS12, RootCAs: s.RootCAs})`, `Auth(smtp.PlainAuth(...))`, `Mail`, `Rcpt`, `Data`, `Quit`. Certificate checks stay on: never `InsecureSkipVerify`. `RootCAs *x509.CertPool` is a field on `SMTP`, nil (system roots) in the gateway, a test CA in G3. Not `smtp.SendMail`: it has no timeout and goes on in clear if the server offers no TLS (read in `net/smtp/smtp.go`).
- **Settings** (`loadMail` in `cmd/gateway/main.go`): `SMTP_HOST`, `SMTP_PORT` (default 587), `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM`. No `SMTP_HOST` → mail off: the gateway starts and logs `email not configured`; signup and forgot answer 503 `not_configured`; login, verify, reset still work. Host set but another var missing, `SMTP_FROM` not an address, or port 465 (implicit TLS, not in `net/smtp`) → the gateway stops with an error naming the var, never its value. `loadMail` is called only in `run()`, never from `loadConfig`, so the CLI (`runCLI`, which sends no mail) is not stopped by a bad `SMTP_*` value.
- **A failed send** does not change the HTTP answer. It logs `slog.Error("email send failed", "kind", k, "smtp_code", n)`, `n` the `*textproto.Error` code or 0. Never the address or error text (a reply can quote the address).

### 4. Routes: `gateway/internal/api/email_auth.go`

Registered by `s.handleAuth`, which panics for any pattern but these five (fail closed, like `handleSelf`). No token is read. Bodies go through `decodeJSON` and an input's `Normalize()`, with new `validate.go` helpers `validEmail`, `validPassword`, `validCode`.

| Route | Body | Answer |
| --- | --- | --- |
| `POST /v1/auth/signup` | `email`, `display_name`?, `timezone`? | 202 `{"status":"accepted"}` |
| `POST /v1/auth/verify` | `email`, `code`, `password` | 200 `{"token","user_id","expires_at"}` / 400 `invalid_code` |
| `POST /v1/auth/login` | `email`, `password` | 200 same / 401 `invalid_login` |
| `POST /v1/auth/forgot` | `email` | 202 `{"status":"accepted"}` |
| `POST /v1/auth/reset` | `email`, `code`, `password` | 200 same / 400 `invalid_code` |

- **Input.** Email: printable ASCII only (Go and Postgres lowercase it the same way, and `net/smtp` has no SMTPUTF8), at most 254 bytes, one `@`, non-empty local part, a dot in the domain, no space or control character. Password: 10 to 128 runes, no other rule. Code: exactly 6 ASCII digits. `display_name`, `timezone` go through `UserInput.Normalize()` at sign-up (bad zone → 400 `timezone`); verify makes the user with `Users.Create`, the existing path.
- **Sign-up.** Email has a login → mail a `notice` ("You already have an account. Use Forgot password."). Else a `signup` code. **Forgot.** Email has a login → a `reset` code (row has `user_id`). Else a `notice` ("No account uses this address."). Each answers the same 202 and, under the limits, sends exactly one mail, so neither bytes nor time tell whether an account exists.
- **Send limits**, in the database so they survive a restart, checked under `pg_advisory_xact_lock(hashtext(email))` in the transaction that adds the row: none if this email got a mail in the last 60 s, or 5 in the last hour, or all emails got 100 in the last hour (protects the user's mail account). Over: same 202, no row, no mail, a warn line `email limit reached`, no address. Asking again is how to get a new code. The row commits first; the mail is sent after the commit, so a slow SMTP server never holds a pool connection or the advisory lock.
- **Hash slots.** At most 4 password hashes run at once, server-wide (`s.hashSlots`, a buffered channel of 4, taken without waiting). Login, verify and reset take a slot after their input check and before any database read, and hold it until their PBKDF2 work (`DummyCheck` included) is done. No free slot → 429 `{"error":{"code":"rate_limited","message":"too many sign-in tries right now; try again in a moment"}}`, one body, nothing read or changed. It does not depend on the email, so it tells nothing about accounts.
- **Codes.** Only the newest `signup`/`reset` row for an email counts, taken `FOR UPDATE`. It works if unused, `expires_at > now()` (15 minutes, database clock) and `tries < 5`. Wrong → `tries + 1`. Every failure (wrong, dead, used, expired, none, malformed, or a sign-up code for an email that got a login meanwhile) is one 400 `invalid_code` body.
- **Verify**, one transaction: `Users.Create`, insert `user_logins` with the hash, mark the code used, set `user_id` on every `auth_emails` row of that email, `APITokens.Create` (name `email login`). The password comes with the code, not at sign-up: whoever holds the inbox sets it, so a stranger who signs up first with someone's email never owns the account. A unique violation on `user_logins.email` (a race with `user set-email` or another verify) rolls back and answers the same 400 `invalid_code`. No `/v1/auth/` route ever answers 409.
- **Reset**, one transaction: check the code, set the new hash, `failed_logins = 0`, `locked_until = null`, mark used, set `revoked_at = now()` on every live token of the user (D5; rows kept, not deleted), then make the one new token. The old password and every older token stop working.
- **Login.** Row `FOR UPDATE`. No row or no password → `DummyCheck`, 401. The PBKDF2 check always runs. Locked (`locked_until > now()`) → 401, not counted. Wrong → `failed_logins + 1`; at 5, `locked_until = now() + 15 min` and the count goes to 0. Right → count 0, new token, 200. One 401 body: `{"error":{"code":"invalid_login","message":"wrong email or password; after 5 wrong tries, wait 15 minutes"}}`.
- **Logs.** A 500 logs `method`, `pattern`, `err` only, as `tokenOwner` does. Request lines unchanged. No email, password, code, token, hash or user id in any line.

### 5. CLI: `user set-email --user ID --email E` (`internal/cli/cli.go`)

Upserts the user's `user_logins` email; the password, if any, is kept. Taken by another user, unknown user, or bad email → error, nothing on stdout. Sends no mail. The person then uses forgot and reset, which proves the address.

## Invariants this keeps

- **Changed (D1, approved 2026-12-15):** "Every API route but `GET /healthz`, the Oura callback and the five `POST /v1/auth/` routes needs a Bearer token." Edited in `docs/project.md` in this PR.
- **Added:** passwords only as PBKDF2-HMAC-SHA256 (600000 rounds, 16-byte salt); codes only as salted SHA-256; neither returned or logged. Signup and forgot answer the same bytes for any email; login has one 401 body; no auth route answers 409. Email unique, lowercase, ASCII. At most 4 password hashes at once. A password reset revokes every older token of that user.
- Kept: listen on 127.0.0.1 only (sign-up works only on this machine until TLS); request logs hold no bodies or ids; unknown JSON fields → 400; deleting a user deletes every row they own (`user_logins`, their `auth_emails`, tokens); UTC; tokens hashed, 90 days.

## Gates

Database gates run under `make test-full`, with a fake `mail.Sender` that records each message. Time moves by setting `created_at`, `expires_at` or `locked_until` in SQL. No sleeps.

| # | Gate | Asserts |
| --- | --- | --- |
| G1 | Secrets, unit (`auth`) | Hash 32 bytes, salt 16, iter 600000, equal to `pbkdf2.Key(sha256.New, pw, salt, 600000, 32)`; one password twice → 2 salts; right → true, one char changed → false. 1000 codes: `^[0-9]{6}$`, hash = SHA-256(salt‖code), right true, wrong false. |
| G2 | Inputs, unit (`store`) | `" Ann@Example.COM "` → `ann@example.com`. Field `email`: `""`, `a@b`, `a@@b.c`, `a b@c.d`, `a@b.c\r\nBcc: x@y.z`, `ä@x.com`, 255 bytes. Field `password`: 9 and 129 runes; 10 passes. Field `code`: `12345`, `1234567`, `12a456`. Field `timezone`: `Mars/Base`. |
| G3 | Mail, unit (`mail`) | `Format`: 6 headers, every line ends CRLF, body holds the code; CR or LF in `To` → error. Fake SMTP servers on 127.0.0.1, `RootCAs` = a test CA: no STARTTLS → error, the server got 0 `AUTH`, `MAIL`, `DATA` lines; a cert for `localhost` signed by the CA → nil, the server got 1 `AUTH`, 1 `MAIL`, 1 `RCPT` and the exact `Format` bytes; a cert for `other.example` → error, 0 `AUTH` lines. |
| G4 | Settings, unit (`cmd/gateway`) | No host → mail off, no error. Host set, no `SMTP_FROM` → error names `SMTP_FROM`; port 465 → names `SMTP_PORT`; port unset → 587. No error holds the `SMTP_PASSWORD` value. `loadConfig` with `SMTP_PORT=465` → no error (the CLI path is not stopped). |
| G5 | Migration (`db`) | `migrationsUpTo("0007")` up, down, up; exact columns of both tables; after down both gone, `api_tokens` kept. |
| G6 | Happy path | Signup `G6-<uuid>@Example.com`, America/Toronto → 202; 1 mail to the lowercase address with one 6-digit code; 0 `users` rows with that name. Verify → 200, 47-char token; `/v1/me` has that name and zone. Login with the email upper-cased → 200. Both tokens → 200 on `/v1/me`. |
| G7 | No enumeration | Signup for a taken and a new email: 202, identical bytes, 1 mail each; the taken one has no 6-digit code, 0 `signup` rows. Forgot, unknown and known: same. Login 401 for unknown email, wrong password, locked, no password: 4 identical bodies. |
| G8 | Codes | 5 wrong → 5 identical 400s; then the right one → 400, `tries` 5. Expired → 400. Older code after a newer one → 400, newer → 200. Same code again → 400. Two verifies at once, one code → one 200, one 400, 1 user made. Signup, then `user set-email` gives that address to another user, then verify with the right code → 400 `invalid_code` (the G7 bytes, not 409), 0 users made. |
| G9 | Send limits | Second signup within 60 s → 1 mail, 1 row in total. Rows moved back 61 s each time: 5 mails, the 6th → no mail, 5 rows. 100 rows of other emails in the last hour → a new email gets no mail. |
| G10 | Lock | 5 wrong → 401s; then the right password → 401, `locked_until` = now + 15 min ± 5 s. Set to now − 1 s → 200, `failed_logins` 0. 4 wrong, then right → 200, count 0. |
| G11 | Forgot, reset | User from the store + `user set-email`, no password: login → 401. Forgot → 1 mail; reset → 200; login → 200; old password → 401. On a locked login, reset sets `failed_logins` 0, `locked_until` null. Revoke (D5): before a reset the user holds a login token T1 and a CLI token T2, both 200 on `/v1/me`; after it T1 → 401, T2 → 401, the reset's token → 200; `api_tokens` rows for the user = 3, live = 1; another user's token still 200. |
| G12 | Mail off | No sender: signup, forgot → 503 `not_configured`, 0 rows. Login unknown → 401; verify bad code → 400. |
| G13 | Routes | Unit: `handleAuth` panics for `GET /v1/users/{userID}` and `POST /v1/auth/other`, not for the 5. The 5 with no header → none 401. Each of the 5 with one extra JSON field → 400 `invalid_json`, 0 new `auth_emails` or `users` rows. api-auth G2 (every other route 401 with no token) still passes. |
| G14 | Nothing leaks | After G6: `/v1/me` and `GET /v1/users/{id}` have exactly the 8 user keys; no answer body holds the password, code, or hex/base64 of a hash or salt; `user_logins::text` lacks the password, `auth_emails::text` the code. |
| G15 | Logs | slog captured over G6, G7, G10, a login on a closed pool (500) and a sender that fails (still 202). No email in any case, password, code, token or user id. The send-failure line has exactly `time, level, msg, kind, smtp_code`. Request lines keep exactly 7 keys. |
| G16 | Delete | A signed-up user with a pending reset code and a `notice` from a later signup for the same (taken) email: 3 `auth_emails` rows with that email, each with the user's `user_id`. `DELETE /v1/users/{id}` → 204; `user_logins`, `auth_emails` of that email, `api_tokens` → 0; another user's rows unchanged. |
| G17 | CLI | `user set-email --user U --email " Me@X.com "` → stdout 0 bytes, stored `me@x.com`; again with `you@x.com` → 1 row, updated. Email of another user, `--email bad`, unknown user → error, stdout 0 bytes, no change. |
| G18 | Hash slots (`package api`, database) | All 4 slots taken by the test: login (right password), verify, reset → 3 × 429, identical `rate_limited` bodies; `failed_logins`, code `tries`, `api_tokens` count unchanged. Slots freed → the same login → 200. |

Not a gate: equal timing for known and unknown emails. The build review checks `DummyCheck` and the always-run PBKDF2.

## Order of work

0. **Gates**, all 18, with compile-only stubs, committed alone. No migration in this commit. Run all; each must fail. Record in `handoff.md` how each fails: on behavior (e.g. the catch-all 404 for a missing route), or at a fixture (missing relation). Those failing at a fixture are run again after step 1 (api-auth Decision 2 precedent).
1. **Storage and secrets**: migration, `auth` functions, `store.Logins`, `store.AuthEmails`, inputs. G1, G2, G5 pass. Then run G6 to G12 and G14 to G18 with working fixtures; record each failing on behavior in `handoff.md`.
2. **Mail**: package, `loadMail` (in `run()` only), `api.Config.Mail`. G3, G4.
3. **Routes**: `handleAuth`, hash slots, five handlers. G6 to G16, G18.
4. **CLI** `user set-email`. G17.
5. **Docs**: `docs/project.md` (D1 invariant text, new invariants, Style exception, `SMTP_*` in Stack), `.env.example` (`SMTP_*`, Gmail app password), README (sign-up section, routes, settings, Privacy), `scripts/smoke.sh` (login, unknown email → 401), BACKLOG, `handoff.md`.

## Assumptions

- A1. No resend route: signup or forgot again sends a new code and kills the old one, within the limits.
- A2. The password goes with the code (verify), not with signup. A front end keeps it from its first screen.
- A3. Forgot for an unknown email mails a short notice, so every path sends one mail.
- A4. The whole address is lowercased, local part too. Nearly every provider ignores case there.
- A5. Numbers: 600000 rounds; 10 to 128 runes; 6 digits, 15 minutes, 5 tries; 60 s, 5 per email per hour, 100 per hour total; 5 wrong logins → 15 minutes; `auth_emails` rows kept 24 hours.
- A6. Mail goes inside the request, after the row commits, 20 s deadline, STARTTLS only (port 587).
- A7. Each login makes a new 90-day token named `email login`.
- A8. The 100-per-hour total cap means anyone who can reach the gateway can use it up, and stop sign-up and reset mail for everyone until the hour rolls on. Accepted while the gateway is on 127.0.0.1 only.
- A9. Anyone who knows an email can lock its login for 15 minutes with 5 wrong tries, again and again. Reset still works while locked, and clears the lock. Accepted while on 127.0.0.1 only.
- A10. At most 4 password hashes at once; the 5th caller gets 429 and tries again.

## Out of scope (to `BACKLOG.md`)

Logout (revoke one's own token); change password while logged in; email on `/v1/me`; sign-up from other devices (needs TLS); a mail queue; cleanup of old `api_tokens`.

## Open questions

None. Q1 (does a reset revoke other tokens?) was answered by the user on 2026-12-15: yes (D5).

## Review

1. **medium** — Design 4 Login / D1 "each with try limits". Login for an unknown email, and verify/reset for any email, have no try limit: the lock counts only on an existing row. Every login runs 600000-round PBKDF2 (`DummyCheck` included), and holds a row lock and a pool connection. One anonymous client can pin every CPU. Fix: add a cap on password hashes running at once (a small semaphore; over it, 429 `rate_limited` with one fixed body), say so in Design 4, and add a gate that starts N+1 logins and asserts the excess get 429 and no hash runs for them.
2. **medium** — Open question Q1. Whether a reset revokes other tokens is a security choice, and the plan sets a default ("reset touches no other token") with no gate. A stolen token then survives the very reset meant to recover the account. This is "Stop and ask" (Security); it must go to the user before the plan freezes. Fix: ask, then write the answer into Design 4 Reset and add a gate (tokens before reset → 401 or 200 as decided).
3. **medium** — Design 3 `SMTP.Send`. `StartTLS` needs a `*tls.Config`; the plan does not say certificate checks stay on. A default `tls.Config{}` gets no `ServerName` from `smtp.NewClient`, so the SMTP password could go to an impostor. G3 only tests the failure path (no STARTTLS), never a good send. Fix: name `tls.Config{ServerName: Host, MinVersion: TLS12}`, no `InsecureSkipVerify`; add to G3 a fake TLS SMTP server with a test CA (a `RootCAs` field on `SMTP`) asserting a good send delivers the message, and a wrong-name cert is refused with 0 `AUTH` lines.
4. **medium** — Design 1 and G16. `notice` rows, and the `signup` rows made for an address that already has a login, are not said to carry `user_id`. Only rows with `user_id` go with the cascade, so a deleted user's address stays in `auth_emails` up to 24 hours, and G16 ("`auth_emails` of that email → 0") cannot pass as designed. Invariant: deleting a user deletes every row they own. Fix: set `user_id` on every `auth_emails` row written for an email that has a login (notice included), and give G16 a notice row and a later signup-for-taken row.
5. **low** — Design 4 Verify. A race with `user set-email` or a second verify can hit the `user_logins.email` unique violation. Through `writeStoreError` that is a 409 `conflict`, which is not the one `invalid_code` body and tells a stranger the address has an account. Fix: say verify and reset map 23505 to the `invalid_code` 400 (no 409 on any `/v1/auth/` route), and assert it in G8.
6. **low** — Design 4 Input, Design 1 `CHECK (email = lower(email))`. Go `ToLower` and Postgres `lower()` can disagree on non-ASCII, so a valid-looking address may fail the CHECK and come back as an `invalid` 400 only for some inputs. Non-ASCII also needs SMTPUTF8, which `net/smtp` does not offer. Fix: `validEmail` accepts printable ASCII only; add one non-ASCII case to G2.
7. **low** — Design 4 Send limits. A global cap of 100/hour lets any anonymous caller switch off sign-up and reset for everyone for the rest of the hour. Five wrong logins let anyone lock out a known email every 15 minutes. Both are side effects of D1's limits, but neither is in Assumptions. Fix: add them as A8 and A9 so the user sees them in the pull request.
8. **low** — Design 4, Send limits / A6. It is not said whether the mail is sent after the transaction commits. Sent inside it, one slow SMTP server holds a pool connection and the advisory lock for up to 20 s. Fix: say the row commits first, then the mail is sent; the failed-send path (G15) already fits that.
9. **low** — Design 3 Settings. `runCLI` calls `loadConfig`, so a bad `SMTP_*` value would stop `make admin token create`, which sends no mail. Fix: call `loadMail` only in `run()`, not in the CLI path; G4 tests `loadMail` directly.
10. **low** — Invariants / Gates. "Unknown JSON fields in a request are rejected with a 400" has no gate for the five new routes (they bypass `decodeInput`). Fix: add to G13 one request per route with an extra field → 400 `invalid_json`, no row in `auth_emails`.
11. **low** — Order of work, step 0 and 1. G6 to G12 and G14 to G17 are shown failing only after the migration and stores exist (step 1), so the gates are not committed alone before any implementation (`AGENTS.md`, Tests first). Fix: at step 0 commit them all with stubs and show each failing on the missing route or table (404 or missing relation); record in `handoff.md` any that fail for a fixture, and keep the migration out of the gates commit.

## Decisions

1. **Applied, another way.** Not a semaphore that waits: 4 hash slots taken without waiting (Design 4, "Hash slots"). Login, verify and reset take one before any database read, so a full set answers 429 `rate_limited` with nothing read or changed. Gate G18 holds all 4 slots from inside `package api` and checks 3 × 429 and no counter change. Starting N+1 real logins at once would be a timing race, not a gate. A10 states the number.
2. **Applied (user).** The user answered Q1 on 2026-12-15: "Yes, revoke others" (D5). Reset sets `revoked_at` on every live token of the user, CLI-made ones included, then makes the one new token (Design 4 Reset). G11 checks: a login token and a CLI token → 401 after a reset, the reset's token → 200, 1 live of 3 rows, another user's token unaffected. Rows are revoked, not deleted, so no data is lost. Open questions is now empty.
3. **Applied.** `StartTLS(&tls.Config{ServerName: Host, MinVersion: tls.VersionTLS12, RootCAs})`, never `InsecureSkipVerify`; `RootCAs` is a field on `SMTP` (Design 3). G3 adds a good TLS send through a test CA (exact bytes delivered) and a wrong-name certificate (error, 0 `AUTH` lines).
4. **Applied.** Every `auth_emails` row written for an email that has a login carries its `user_id`, notices included (Design 1, "Owner"). G16 now has a reset row and a notice row, and checks all 3 rows go with the delete.
5. **Applied.** A unique violation on `user_logins.email` during verify rolls back and answers the one `invalid_code` 400; no `/v1/auth/` route answers 409 (Design 4 Verify, Invariants). G8 adds the `user set-email` race case. Reset never writes `email`, so it cannot hit this.
6. **Applied.** `validEmail` takes printable ASCII only (Design 4 Input). G2 adds `ä@x.com` → field `email`.
7. **Applied.** A8 (the total cap can be used up by anyone) and A9 (anyone can keep a known email locked) added, so the user sees both in the pull request. Both accepted while the gateway is on 127.0.0.1 only.
8. **Applied.** The row commits first; the mail is sent after the commit (Design 4 Send limits, A6).
9. **Applied.** Checked: `runCLI` calls `loadConfig` (`cmd/gateway/main.go:177-179`). `loadMail` is called only in `run()` (Design 3 Settings). G4 adds `loadConfig` with `SMTP_PORT=465` → no error.
10. **Applied.** `decodeJSON` already rejects unknown fields (`respond.go:79`), so this is coverage only. G13 sends each of the 5 routes one extra field → 400 `invalid_json`, 0 new rows.
11. **Applied.** Step 0 commits all 18 gates with stubs and no migration, runs them all, and records in `handoff.md` how each fails. Gates that fail at a fixture (missing relation) are run again after step 1 to show them failing on behavior, as in api-auth Decision 2.
