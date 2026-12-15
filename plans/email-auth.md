# Plan: email and password sign-in

_Status: draft 2026-12-15. Asked by the user, 2026-12-15: "build also an email password loging for users, so that they create themselves without admin help. Feel free to reuse the already user creation we made to create users. It should ask them to auth themselves using a verifcation code in their email."_

User decisions (2026-12-15, "Yes, all four picks"): **D1** the new `/v1/auth/` routes need no token, each with try limits; every other route still does. **D2** mail through `net/smtp` and an account the user picks; `SMTP_*` in `.env`; tests use a fake sender. **D3, D4** front end, not here. Login returns a normal `slp_` token.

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
  user_id uuid REFERENCES users (id) ON DELETE CASCADE,   -- null until a sign-up is verified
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

### 2. Secrets: `gateway/internal/auth/password.go`, `emailcode.go`

- `HashPassword(pw) (PasswordHash{Hash, Salt []byte; Iter int}, error)` = `pbkdf2.Key(sha256.New, pw, salt, 600000, 32)`, salt 16 bytes from `crypto/rand`. No dependency: `crypto/pbkdf2` is in the standard library since Go 1.24 (`go.mod` says 1.25.0). Signature read in `/opt/homebrew/Cellar/go/1.27.5/libexec/src/crypto/pbkdf2/pbkdf2.go`: `Key[Hash hash.Hash](h func() Hash, password string, salt []byte, iter, keyLength int) ([]byte, error)`. `Iter` is stored per row so it can rise later.
- `CheckPassword(pw, ph) bool` uses `subtle.ConstantTimeCompare`. `DummyCheck(pw)` runs one PBKDF2, so an unknown email costs the same time as a wrong password.
- `NewEmailCode() (code string, salt, hash []byte, err)`: 6 digits from `rand.Int`, zero-padded; hash = SHA-256(salt ‖ code). `CheckEmailCode` compares in constant time. No hash hides a 6-digit code from offline guessing; the 15-minute life and 5 tries are the guard.

### 3. Mail: `gateway/internal/mail` (new package)

- `Sender` interface: `Send(ctx, Message) error`. `Message.Format(from, now)` writes `From`, `To`, `Subject`, `Date`, `MIME-Version`, `Content-Type: text/plain; charset=UTF-8`, CRLF line ends. CR or LF in `To` or `From` → error. Bodies are fixed text plus the code: no names, no links.
- `SMTP{Host, Port, Username, Password, From}.Send`: dial with a 20 s deadline, `smtp.NewClient`, **require** `STARTTLS` (absent → error before `AUTH`), `StartTLS`, `Auth(smtp.PlainAuth(...))`, `Mail`, `Rcpt`, `Data`, `Quit`. Not `smtp.SendMail`: it has no timeout and goes on in clear if the server offers no TLS (read in `net/smtp/smtp.go`).
- **Settings** (`loadMail` in `cmd/gateway/main.go`): `SMTP_HOST`, `SMTP_PORT` (default 587), `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM`. No `SMTP_HOST` → mail off: the gateway starts and logs `email not configured`; signup and forgot answer 503 `not_configured`; login, verify, reset still work. Host set but another var missing, `SMTP_FROM` not an address, or port 465 (implicit TLS, not in `net/smtp`) → gateway and CLI stop with an error naming the var, never its value.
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

- **Input.** Email: at most 254 bytes, one `@`, non-empty local part, a dot in the domain, no space or control character. Password: 10 to 128 runes, no other rule. Code: exactly 6 ASCII digits. `display_name`, `timezone` go through `UserInput.Normalize()` at sign-up (bad zone → 400 `timezone`); verify makes the user with `Users.Create`, the existing path.
- **Sign-up.** Email has a login → mail a `notice` ("You already have an account. Use Forgot password."). Else a `signup` code. **Forgot.** Email has a login → a `reset` code (row has `user_id`). Else a `notice` ("No account uses this address."). Each answers the same 202 and, under the limits, sends exactly one mail, so neither bytes nor time tell whether an account exists.
- **Send limits**, in the database so they survive a restart, checked under `pg_advisory_xact_lock(hashtext(email))` in the transaction that adds the row: none if this email got a mail in the last 60 s, or 5 in the last hour, or all emails got 100 in the last hour (protects the user's mail account). Over: same 202, no row, no mail, a warn line `email limit reached`, no address. Asking again is how to get a new code.
- **Codes.** Only the newest `signup`/`reset` row for an email counts, taken `FOR UPDATE`. It works if unused, `expires_at > now()` (15 minutes, database clock) and `tries < 5`. Wrong → `tries + 1`. Every failure (wrong, dead, used, expired, none, malformed, or a sign-up code for an email that got a login meanwhile) is one 400 `invalid_code` body.
- **Verify**, one transaction: `Users.Create`, insert `user_logins` with the hash, mark the code used, set `user_id` on every `auth_emails` row of that email, `APITokens.Create` (name `email login`). The password comes with the code, not at sign-up: whoever holds the inbox sets it, so a stranger who signs up first with someone's email never owns the account.
- **Reset**, one transaction: check the code, set the new hash, `failed_logins = 0`, `locked_until = null`, mark used, make a token. The old password stops working. Other tokens: Q1.
- **Login.** Row `FOR UPDATE`. No row or no password → `DummyCheck`, 401. The PBKDF2 check always runs. Locked (`locked_until > now()`) → 401, not counted. Wrong → `failed_logins + 1`; at 5, `locked_until = now() + 15 min` and the count goes to 0. Right → count 0, new token, 200. One 401 body: `{"error":{"code":"invalid_login","message":"wrong email or password; after 5 wrong tries, wait 15 minutes"}}`.
- **Logs.** A 500 logs `method`, `pattern`, `err` only, as `tokenOwner` does. Request lines unchanged. No email, password, code, token, hash or user id in any line.

### 5. CLI: `user set-email --user ID --email E` (`internal/cli/cli.go`)

Upserts the user's `user_logins` email; the password, if any, is kept. Taken by another user, unknown user, or bad email → error, nothing on stdout. Sends no mail. The person then uses forgot and reset, which proves the address.

## Invariants this keeps

- **Changed (D1, approved 2026-12-15):** "Every API route but `GET /healthz`, the Oura callback and the five `POST /v1/auth/` routes needs a Bearer token." Edited in `docs/project.md` in this PR.
- **Added:** passwords only as PBKDF2-HMAC-SHA256 (600000 rounds, 16-byte salt); codes only as salted SHA-256; neither returned or logged. Signup and forgot answer the same bytes for any email; login has one 401 body. Email unique and lowercase.
- Kept: listen on 127.0.0.1 only (sign-up works only on this machine until TLS); request logs hold no bodies or ids; unknown JSON fields → 400; deleting a user deletes every row they own (`user_logins`, their `auth_emails`, tokens); UTC; tokens hashed, 90 days.

## Gates

Database gates run under `make test-full`, with a fake `mail.Sender` that records each message. Time moves by setting `created_at`, `expires_at` or `locked_until` in SQL. No sleeps.

| # | Gate | Asserts |
| --- | --- | --- |
| G1 | Secrets, unit (`auth`) | Hash 32 bytes, salt 16, iter 600000, equal to `pbkdf2.Key(sha256.New, pw, salt, 600000, 32)`; one password twice → 2 salts; right → true, one char changed → false. 1000 codes: `^[0-9]{6}$`, hash = SHA-256(salt‖code), right true, wrong false. |
| G2 | Inputs, unit (`store`) | `" Ann@Example.COM "` → `ann@example.com`. Field `email`: `""`, `a@b`, `a@@b.c`, `a b@c.d`, `a@b.c\r\nBcc: x@y.z`, 255 bytes. Field `password`: 9 and 129 runes; 10 passes. Field `code`: `12345`, `1234567`, `12a456`. Field `timezone`: `Mars/Base`. |
| G3 | Mail, unit (`mail`) | `Format`: 6 headers, every line ends CRLF, body holds the code; CR or LF in `To` → error. `Send` to a fake server on 127.0.0.1 with no STARTTLS → error; the server got 0 `AUTH`, `MAIL`, `DATA` lines. |
| G4 | Settings, unit (`cmd/gateway`) | No host → mail off, no error. Host set, no `SMTP_FROM` → error names `SMTP_FROM`; port 465 → names `SMTP_PORT`; port unset → 587. No error holds the `SMTP_PASSWORD` value. |
| G5 | Migration (`db`) | `migrationsUpTo("0007")` up, down, up; exact columns of both tables; after down both gone, `api_tokens` kept. |
| G6 | Happy path | Signup `G6-<uuid>@Example.com`, America/Toronto → 202; 1 mail to the lowercase address with one 6-digit code; 0 `users` rows with that name. Verify → 200, 47-char token; `/v1/me` has that name and zone. Login with the email upper-cased → 200. Both tokens → 200 on `/v1/me`. |
| G7 | No enumeration | Signup for a taken and a new email: 202, identical bytes, 1 mail each; the taken one has no 6-digit code, 0 `signup` rows. Forgot, unknown and known: same. Login 401 for unknown email, wrong password, locked, no password: 4 identical bodies. |
| G8 | Codes | 5 wrong → 5 identical 400s; then the right one → 400, `tries` 5. Expired → 400. Older code after a newer one → 400, newer → 200. Same code again → 400. Two verifies at once, one code → one 200, one 400, 1 user made. |
| G9 | Send limits | Second signup within 60 s → 1 mail, 1 row in total. Rows moved back 61 s each time: 5 mails, the 6th → no mail, 5 rows. 100 rows of other emails in the last hour → a new email gets no mail. |
| G10 | Lock | 5 wrong → 401s; then the right password → 401, `locked_until` = now + 15 min ± 5 s. Set to now − 1 s → 200, `failed_logins` 0. 4 wrong, then right → 200, count 0. |
| G11 | Forgot, reset | User from the store + `user set-email`, no password: login → 401. Forgot → 1 mail; reset → 200; login → 200; old password → 401. On a locked login, reset sets `failed_logins` 0, `locked_until` null. |
| G12 | Mail off | No sender: signup, forgot → 503 `not_configured`, 0 rows. Login unknown → 401; verify bad code → 400. |
| G13 | Routes | Unit: `handleAuth` panics for `GET /v1/users/{userID}` and `POST /v1/auth/other`, not for the 5. The 5 with no header → none 401. api-auth G2 (every other route 401 with no token) still passes. |
| G14 | Nothing leaks | After G6: `/v1/me` and `GET /v1/users/{id}` have exactly the 8 user keys; no answer body holds the password, code, or hex/base64 of a hash or salt; `user_logins::text` lacks the password, `auth_emails::text` the code. |
| G15 | Logs | slog captured over G6, G7, G10, a login on a closed pool (500) and a sender that fails (still 202). No email in any case, password, code, token or user id. The send-failure line has exactly `time, level, msg, kind, smtp_code`. Request lines keep exactly 7 keys. |
| G16 | Delete | A signed-up user with a pending reset code: `DELETE /v1/users/{id}` → 204; `user_logins`, `auth_emails` of that email, `api_tokens` → 0; another user's rows unchanged. |
| G17 | CLI | `user set-email --user U --email " Me@X.com "` → stdout 0 bytes, stored `me@x.com`; again with `you@x.com` → 1 row, updated. Email of another user, `--email bad`, unknown user → error, stdout 0 bytes, no change. |

Not a gate: equal timing for known and unknown emails. The build review checks `DummyCheck` and the always-run PBKDF2.

## Order of work

0. **Gates** and compile-only stubs, committed alone. G1 to G5 and G13 must fail on behavior.
1. **Storage and secrets**: migration, `auth` functions, `store.Logins`, `store.AuthEmails`, inputs. G1, G2, G5 pass. Then run G6 to G12, G14 to G17 with working fixtures; record each failing on behavior in `handoff.md`.
2. **Mail**: package, `loadMail`, `api.Config.Mail`. G3, G4.
3. **Routes**: `handleAuth`, five handlers. G6 to G16.
4. **CLI** `user set-email`. G17.
5. **Docs**: `docs/project.md` (D1 invariant text, new invariants, Style exception, `SMTP_*` in Stack), `.env.example` (`SMTP_*`, Gmail app password), README (sign-up section, routes, settings, Privacy), `scripts/smoke.sh` (login, unknown email → 401), BACKLOG, `handoff.md`.

## Assumptions

- A1. No resend route: signup or forgot again sends a new code and kills the old one, within the limits.
- A2. The password goes with the code (verify), not with signup. A front end keeps it from its first screen.
- A3. Forgot for an unknown email mails a short notice, so every path sends one mail.
- A4. The whole address is lowercased, local part too. Nearly every provider ignores case there.
- A5. Numbers: 600000 rounds; 10 to 128 runes; 6 digits, 15 minutes, 5 tries; 60 s, 5 per email per hour, 100 per hour total; 5 wrong logins → 15 minutes; `auth_emails` rows kept 24 hours.
- A6. Mail goes inside the request, 20 s deadline, STARTTLS only (port 587).
- A7. Each login makes a new 90-day token named `email login`.

## Out of scope (to `BACKLOG.md`)

Logout (revoke one's own token); change password while logged in; email on `/v1/me`; sign-up from other devices (needs TLS); a mail queue; cleanup of old `api_tokens`.

## Open questions

- **Q1 (security).** Should a password reset revoke the user's other API tokens (sign out other devices, CLI-made tokens too)? Until answered, reset touches no other token and no gate asserts either way.
