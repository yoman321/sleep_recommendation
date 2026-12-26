# public-api

_Status: frozen 2026-12-25 (three grading rounds, every finding decided). Risk: high._

Asked by the user, 2026-12-25, through the top session. On access: "no make an open api for everybody, make it secure, make no mistake". On data: "the data should be living in the server now". On sign-up: invite codes (U3). The `mobile-app` session (owns `mobile/`) and the web app call the existing routes. Changes they must handle: `POST /v1/auth/signup` takes an optional `invite_code`; new answers are 403 `invalid_invite` (signup), 413 `too_large` (any route), and 429 `rate_limited` with `Retry-After` (auth routes, demo start). They are named in `docs/architecture.md`, `handoff.md` and the PR body. **Open item, owned by the top session:** with `SIGNUP=invite` (the server default), the web sign-up form cannot make an account until it gains the invite field (Out of scope item 1). This session may not edit `web/`; the PR body lists it as open.

## Goal

1. The gateway trusts any `RemoteAddr`, so behind an edge every caller looks the same. Per-IP limits need the real client, read safely.
2. Anyone online can call the five `/v1/auth/` routes and `POST /v1/demo/start`. Only the 4-hash cap and per-account limits stop floods and guessing.
3. Header size uses Go's 1 MiB default. Bodies are capped only inside `decodeJSON`. The server is built inline, so none of this can be tested.
4. No security headers. Over HTTPS, browsers need HSTS.
5. The OAuth redirect URLs default to `http://localhost:8080`. A public host needs them on its HTTPS origin.
6. Open sign-up on a public host lets anyone make an account. With `PLANNER=claude`, each account costs money. The user wants sign-up by invite code.
7. Nothing deploys this on homeserver: no stack file, no worker image, no runbook for the edge or the data move.

**Done when** G1–G13 pass and the B1 Docker checks pass. `deploy/homeserver/` holds the stack, the `Caddyfile` and three runbooks. Verify passes. Q7 is answered (U6, approved). (Q6 is the user's own file, not a Done-when item.)

## Design

### D1 Client IP (`internal/api/clientip.go`)
`clientKey(r *http.Request, trusted []netip.Prefix) string`, with `net/netip`. Peer = `RemoteAddr`, unmapped, zone dropped. Untrusted peer: the peer is the client, and `X-Forwarded-For` is ignored. Trusted peer: join every `X-Forwarded-For` line in order, then walk the entries right to left. Each entry is trimmed; an empty one is skipped. Each is an `Addr`, or an `AddrPort` (port dropped, IPv6 in brackets), unmapped before the prefix check. The first entry outside `trusted` is the client. An entry that does not parse ends the walk: the client is the last trusted address seen. If every entry is trusted, the client is the leftmost one. That happens with a LAN caller through the router's hairpin; it cannot forge, because Caddy replaces the header (U2). Key: IPv4 as text. IPv6 as its `/64` prefix, because one host often owns a whole /64. `api.Config.TrustedProxies` nil means `DefaultTrustedProxies`: `127.0.0.0/8, ::1/128, 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, fc00::/7`. That is safe because every published port is on 127.0.0.1: only local processes and stack containers reach the gateway. Docker's proxy shows the edge as the bridge gateway, which is an RFC1918 address. `TRUSTED_PROXIES` is read by `loadTrustedProxies(v string) ([]netip.Prefix, error)`: a comma list of prefixes; unset or blank gives nil, so the default applies (an empty non-nil list would trust nobody and put every caller in one bucket). A bad entry stops the gateway, naming `TRUSTED_PROXIES`. `X-Forwarded-Proto` and `X-Forwarded-Host` are never read: every URL comes from config. The gateway never logs a client IP (Caddy's journal: D10).

### D2 Per-IP limits (`internal/api/ratelimit.go`)
A local token bucket, about 70 lines, no new dependency. `newLimiter(group string, burst int, every time.Duration, maxKeys int, now func() time.Time) *limiter`. `allow(key string) (ok bool, retry time.Duration)`. A mutex guards a map of key → (tokens, last). `rateGroups` maps each pattern to its group:

- `auth`: the five `authPatterns`, sharing one bucket per IP. Burst 10, one token back every 30 s.
- `demo`: `POST /v1/demo/start`. Burst 3, one token back every 20 min.

Each group's map holds at most 100000 keys. A new key on a full map first sweeps the buckets that have refilled (at most once a second, so a flood cannot make every request walk the map). If the map is still full, the request is allowed and not stored: fail open, because a full map must never lock out everyone. The 4-hash cap and the mail limits still hold. The limiter then writes `slog.Warn("rate limit keys full", "group", group)`, with no key, at most once a minute per group by its clock.

`s.limited(pattern, h)` wraps the handler when it is registered. `handleAuth` and `mountDemo` call it, so this is the one place limits are applied. Being over the limit means a 429 with `Retry-After` set to the whole seconds until the next token (at least 1). It comes before the body is read, Mail is checked or a hash slot is taken. An auth 429 has the same bytes as the existing `takeSlot` body (`rate_limited`), so the auth answers stay one body each. A demo 429 has `rate_limited` with "Too many demo starts from here. Try again later."

`newServer` builds the limiters unless `Config.RateLimitOff`. That flag is for tests only, and `cmd/gateway` never sets it. The existing test helpers that go past the bursts (`newAuthEnv`, `newDemoServer`, the dead server in `TestEmailAuthLogs`) set it. A `Server` with no limiters (the bare `&Server{}` in `TestHandleAuthOnlyFive`) limits nothing.

### D3 Sizes and timeouts
In `cmd/gateway/main.go`, `newHTTPServer(addr string, h http.Handler) *http.Server` keeps the four timeouts (5/15/30/60 s) and adds `MaxHeaderBytes: 32 << 10`. `newGatewayServer(c config, st *store.Store, m mail.Sender, d *demo.Snapshot) *http.Server` does `apiConfig(c)`, sets `Mail` and `Demo`, and returns `newHTTPServer(c.httpAddr, api.NewServerWithConfig(st, cfg))`. `run()` builds its server only through it (passing a nil `Sender`, never a nil `*mail.SMTP`), so G6 tests the real wiring. In `internal/api/edge.go`, `withEdge(cfg Config, next)`. It answers 413 `too_large` when `ContentLength > maxBodyBytes`, before routing. Otherwise it wraps `r.Body` in `http.MaxBytesReader(w, r.Body, maxBodyBytes)`. `NewServerWithConfig` becomes `withMiddleware(withEdge(cfg, withCORS(...)))`. `withMiddleware` keeps its signature, which the existing tests use.

### D4 Headers (`withEdge`)
These are set on every response, before `next` runs, so a 413, a 429, a 404, a preflight and a recovered panic all carry them: `X-Content-Type-Options: nosniff`, `Cache-Control: no-store`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`, `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'`. When `cfg.PublicURL` is set (always https, D5), also `Strict-Transport-Security: max-age=31536000`. Caddy sets HSTS too; the gateway sends it as well, as a second guard (U2). The 303 callback redirects (`ouraReturn`, the gcal twin) keep working: CSP does not apply to a redirect, and they already set `no-store`.

### D5 `PUBLIC_URL`
`loadPublicURL` in `main.go`, called from `loadConfig`. The value must be exactly `https://host[:port]`: no userinfo, path, query or fragment. Host is `[a-z0-9.-]+`, port is 1–5 digits. A bad value stops the gateway and the CLI, naming `PUBLIC_URL`. When it is set, the unset `OURA_REDIRECT_URL` and `GCAL_REDIRECT_URL` default to `PUBLIC_URL + /v1/oauth/oura/callback` and `PUBLIC_URL + /v1/oauth/gcal/callback`. A set value on another origin stops the gateway, naming that setting. When it is unset, nothing changes. Signature: `loadPublicURL(v string) (string, error)`. `config` gains `publicURL`, `trustedProxies` and `signupInvite`; `apiConfig` carries them to `api.Config.PublicURL`, `TrustedProxies` and `SignupInvite`. `PUBLIC_URL`, `TRUSTED_PROXIES` and `SIGNUP` are read with a literal `os.Getenv("...")`, so `TestConfigEnvCleared` sees them, and go in `configEnv` in the gates commit.

### D6 CORS: no change (pushes back on the brief's item 6)
A native app sends no `Origin`, so the phone needs no CORS. Opening `CORS_ORIGINS` or `WEB_APP_URL` to public origins is a Security Stop-and-ask item that nothing in the goal needs. The only change is the "until TLS" comment in `loadCORSOrigins`. A public web app goes to BACKLOG.

### D7 `SIGNUP` and invite codes (U3)
`loadSignup(v string) (invite bool, err error)`: unset or `open` is today's flow; `invite` is invite only; anything else stops the gateway, naming `SIGNUP`. It becomes `api.Config.SignupInvite`; the zero value stays open. The homeserver compose sets `SIGNUP: ${SIGNUP:-invite}`.

- **Table.** Migration `0012_invite_codes`, up and down. Additive, no row changed. `invite_codes`: `id uuid` pk, `code_hash bytea NOT NULL UNIQUE CHECK (octet_length(code_hash) = 32)`, `expires_at timestamptz NOT NULL`, `used_at timestamptz`, `used_by uuid REFERENCES users (id) ON DELETE SET NULL`, `created_at`, `updated_at` and the `set_updated_at` trigger. Plus `auth_emails.invite_id uuid REFERENCES invite_codes (id) ON DELETE SET NULL` (nullable, no default: no rewrite). Secret-holding and admin-level, like `api_tokens`: never mounted, no route returns its rows. Not user-owned, so no cascade; `used_by` goes null when that user is deleted.
- **Codes** (`internal/auth/invite.go`). `NewInviteCode() (shown string, hash []byte, err error)`: 10 random bytes (80 bits) as 16 Crockford base32 characters (`encoding/base32`, alphabet `0123456789ABCDEFGHJKMNPQRSTVWXYZ`, no padding), shown as `XXXX-XXXX-XXXX-XXXX`. `HashInviteCode(canon string) []byte` is SHA-256 of the 16 characters. 80 random bits cannot be guessed back, so an unsalted hash that can be looked up is enough, as for API tokens. Life: 7 days, fixed.
- **Store** `store.Invites` (`internal/store/invites.go`, hand-written). `Create(ctx, hash) (Invite, error)`: `expires_at = now() + interval '7 days'`, by the database clock like the checks. `Usable(ctx, hash) (id string, err error)`: `ErrNotFound` unless unused and `expires_at > now()`. `Use(ctx, id, userID) (bool, error)`: `UPDATE ... SET used_at = now(), used_by = @user WHERE id = @id AND used_at IS NULL AND expires_at > now()`, true when one row changed. `List`. `Revoke(ctx, id)`: `UPDATE ... SET expires_at = now() WHERE id = @id AND used_at IS NULL AND expires_at > now()`; no row changed (unknown, used, expired or already revoked) is `ErrNotFound`, so it never claims a revoke that changed nothing. `Invite` never holds the hash. `NewAuthEmail` and `AuthCode` gain `InviteID *string`; `Add` writes it, `NewestCode` reads it.
- **Input.** `SignupInput` gains `InviteCode string` (`json:"invite_code"`, optional). `Normalize` drops spaces and dashes, upper-cases, and maps `O` to `0` and `I`, `L` to `1` (Crockford's reading rule). Over 64 characters before that is a 400 naming `invite_code`. No other format rule: a wrong code is the 403 below.
- **Signup.** With `SignupInvite`, `authSignup` checks the invite right after decoding, before the Mail check and before the email is looked up. Empty (no lookup), unknown, used, revoked or expired: one fixed 403 `{"error":{"code":"invalid_invite","message":"That invite code is wrong, used or expired. Ask for a new one."}}` for every caller, no mail, no row. A usable code: today's flow (202, one mail either way). The signup row stores `invite_id`. A taken-email notice row stores none and uses nothing.
- **Verify.** With `SignupInvite`, in the transaction after the code check: the code row must carry `invite_id`, and `Invites.Use(invite_id, user.ID)` must change one row. Otherwise `errBadCode`: rollback and the one bad-code 400. One invite makes at most one account, even if two sign-ups started with it. The `invite_id` link is required: verify's body carries the email code, not the invite code, so the row is the only way back to the invite. A row made in open mode has none and cannot verify in invite mode.
- **Open mode.** `invite_code` is accepted and ignored: no lookup, no `invite_id`.
- **CLI** (`internal/cli`; `main.go` routes `invite` to `runCLI` like `user` and `token`). `invite create` (no flags) prints one line: id, the shown code and its expiry, once. `invite list` prints id, created, expires, and used_at or `-`; never the code or hash, so the owner sees which codes are open. `invite revoke --id ID` stops a leaked code (a revoked code is an expired one, as U6 words it); `ErrNotFound` prints "no open invite with that id" and exits non-zero. Run as `make admin ARGS='invite create'`, or on the server `docker compose exec gateway /gateway invite create`. The owner's old path still works: `user create`, `user set-email`, then Forgot password.

### D8 Demo
On, on the server (U4). The compose mounts `/data/clients/sleep-planner/demo:/demo:ro` on the gateway and sets `DEMO_SNAPSHOT: /demo/snapshot.jsonl`. A missing or bad file still means the demo is off (`loadDemo`, unchanged). The snapshot is the user's real data, time-shifted, so two guards stand between it and floods: the D2 `demo` limit (burst 3, then one every 20 min per IP) and the 20-live cap. The gateway image runs as distroless `nonroot` (uid 65532), so DEPLOY.md installs the folder `0755` and the file `0644`. `/data/clients` is apps-only above that.

### D9 Stack (`deploy/homeserver/compose.yaml`, from `~/templates/client-compose.yaml`)
`name: sleep-planner`. Three services, each with `restart: unless-stopped`, `mem_limit` and `cpus`, and no `env_file` (each env var is listed by name):

- `gateway`: build context `../..`, `gateway/Dockerfile`. Port `"127.0.0.1:${GATEWAY_PORT:-18471}:8080"`. Env: `DATABASE_URL`, `MIGRATE_ON_START: "true"`, `PUBLIC_URL: ${PUBLIC_URL:?...}`, `SIGNUP: ${SIGNUP:-invite}`, `TRUSTED_PROXIES: ${TRUSTED_PROXIES:-}` (blank: the default list, D1), `TOKEN_ENC_KEY: ${TOKEN_ENC_KEY:?...}` (an empty key would start the gateway with no sealer, and the restored tokens would not open), `OURA_CLIENT_ID/SECRET`, `GCAL_CLIENT_ID/SECRET`, the five `SMTP_*`, `PLAN_AT_LOCAL`, `LOG_LEVEL`, `DEMO_SNAPSHOT: /demo/snapshot.jsonl`. One volume, `/data/clients/sleep-planner/demo:/demo:ro`. 256m, 0.5.
- `worker`: new `worker/Dockerfile`. `python:3.14-slim`, `pip install --no-cache-dir --only-binary=:all: -r worker/requirements.txt`. It keeps the repo layout: `COPY` to `/app/worker/sleepworker`, `/app/worker/rules`, `/app/data/research` and `/app/docs/label-spec.md`, with `WORKDIR /app/worker`, so `REPO_ROOT` (`parents[2]` of `config.py`) is `/app`. It runs as a numeric non-root `USER` (not `root` or `0`), with `CMD ["python","-m","sleepworker","run"]`. Env: `DATABASE_URL`, `PLAN_AT_LOCAL`, `PLANNER: ${PLANNER:-none}`, `PLANNER_MODEL`, `PLANNER_BATCH`, `ANTHROPIC_API_KEY: ${ANTHROPIC_API_KEY:-}`. `depends_on`: db healthy, gateway started. A pass before the migrations exist fails and the loop goes on (`__main__.main`). 1g, 1.0.
- `db`: `postgres:16-alpine` (same major as today). User `sleep`, database `sleep_planner`, `${DB_PASSWORD:?...}`. Data at `/data/clients/sleep-planner/pg`. Labels `backup.postgres: "true"` and `backup.postgres.user: sleep`. A `pg_isready` healthcheck. No ports. 512m, 0.5.

No `llm` network. `deploy/homeserver/root-compose.example.yaml` is the stack root's `compose.yaml`: `name: sleep-planner` plus `include: [{path: deploy/homeserver/compose.yaml, env_file: .env}]`. The repo never tracks a root `compose.yaml`, because it would clash with the stack's untracked one on `git checkout`.

### D10 Runbooks (`deploy/homeserver/`)
- `EDGE.md` (U2): Caddy on the homeserver host, a system package run by failingengine (not a client stack), on `<name>.duckdns.org`. The steps, in order:
  1. Sign up at DuckDNS and pick the name.
  2. A root-only updater. The update URL carries the token, so it sits only in `/root/duckdns.curl` (`0600`, one line: `url = "https://www.duckdns.org/update?domains=<name>&token=<token>"`). A root cron job runs `curl -s -o /dev/null -K /root/duckdns.curl` every 5 min. The token is never on a command line, so never in `ps`, syslog, the repo or a log line.
  3. CGNAT check: the router's WAN IP must equal the public IP (`curl` an IP echo service from homeserver). If they differ, port forwarding cannot work: stop and tell the user.
  4. On the router, forward TCP 80 and 443 to homeserver.
  5. `sudo ufw allow 80/tcp` and `443/tcp`. Docker goes around ufw, but every Docker port is on 127.0.0.1, so only Caddy answers.
  6. `sudo apt install caddy`.
  7. Install `deploy/homeserver/Caddyfile` as `/etc/caddy/Caddyfile`, with the `PUBLIC_HOST` placeholder replaced by the DuckDNS name. Its one site block: `header Strict-Transport-Security "max-age=31536000"` and `reverse_proxy 127.0.0.1:18471`. Stock Caddy gets the Let's Encrypt cert itself over HTTP-01 or TLS-ALPN-01 (no DNS plugin) and redirects http to https. No `log` directive, so no access log. Caddy's own journal can still hold client IPs in error and TLS lines; journald rotates it. "Never logs a client IP" is the gateway's rule, not the host's.
  8. `sudo systemctl reload caddy`.
  9. The outside checks (below).

  Caddy's `reverse_proxy` ignores an incoming `X-Forwarded-For` from a peer not in its `trusted_proxies` (none are set) and sets the header to the real client IP. This is from Caddy's docs. At build time it is checked against `caddy version` and the docs for that version; the 12-forged-header check proves it on the real host. Tailscale Funnel and Cloudflare Tunnel get one line: considered, not chosen.
- `DEPLOY.md`: the stack at `/home/apps/stacks/sleep-planner` as a git checkout. Copy the root `compose.yaml` and write `.env` with `PUBLIC_URL=https://<name>.duckdns.org`. Copy `TOKEN_ENC_KEY` from the Mac, so the sealed tokens still open. Set SMTP. Copy the Mac's `demo/snapshot.jsonl` to `/data/clients/sleep-planner/demo/` (`install -d -m 0755`, `install -m 0644`); the user runs this. Register the new redirect URIs at Oura and Google. Run `sudo deploy-app sleep-planner <ref>`. Invite people with `docker compose exec gateway /gateway invite create`, one code each. Then check from outside:
  - `curl -sI <PUBLIC_URL>/healthz`: 200, HSTS and the D4 headers.
  - `curl -sI http://<name>.duckdns.org/healthz`: a redirect to https, never the API over http.
  - `GET /v1/demo` gives `{"available":true}`.
  - `POST /v1/auth/signup` with no `invite_code`: 403 `invalid_invite`.
  - 12 `POST /v1/auth/login` calls, each with a different forged `X-Forwarded-For`: the 11th and 12th must be 429.
  - One more login from a second network (a phone on mobile data) must not be 429. This proves the edge keys by the real client and not one shared address.
- `DATA-MOVE.md`:
  1. Stop the Mac's gateway and worker for good. Two copies refreshing the same Oura tokens would break one.
  2. Check the Mac's newest migration is not newer than the image's. The dump is restored as it is; `MIGRATE_ON_START` then applies 0012 (additive) on the server. Never run a migration by hand on the Mac's data.
  3. On the Mac, run `pg_dump -Fc --no-owner --no-acl`, then `scp` the dump.
  4. As failingengine, run `docker compose up -d db` in the stack folder, then `pg_restore --no-owner --no-acl` into it, all before the first `deploy-app` starts the gateway.
  5. Run `rowcounts.sql` (one count per table) on both sides and compare.
  6. The Mac's data stays, and deleting it is the user's call.
  7. After the move, the user's `~/SERVER.md` line (Q6) is stale; the PR says so.

  Agents never read `sleep_planner`.

### D11 Docs
- `.env.example`: `PUBLIC_URL`, `TRUSTED_PROXIES`, `SIGNUP`, and a commented line `# HTTP_ADDR=127.0.0.1:18470  # homeserver only: 8080 there is the LLM`. The code default stays 8080.
- `docs/architecture.md` Gateway: D1–D5 and D7, with the new request field and answers (header).
- `docs/project.md`: the ports, `deploy/homeserver/`, a Style line for `s.limited` and `withEdge`, `invite_codes` in the never-mounted list, `invite` in the `make admin` comment, one Databases sentence (the server copy after `DATA-MOVE.md` is the same real data: agents never read it), U1's invariant wording, and the U6 invite sentence.
- `README.md` deploy section, `BACKLOG.md`, `handoff.md`.
- PR body: an "Open" list that names the web form's invite field (owner: the top session) and the same for `mobile-app`.

## Invariants this keeps

- Request logs: method, pattern, status, duration. The gateway adds no client IP (G8). Caddy's journal is named in EDGE.md.
- `/v1/auth/` sends no account signal. The limit's 429 is decided before the email is read, with the same bytes as the hash-slot 429. The invite 403 is decided before the email is read, one body for every caller. With `SIGNUP=invite` that is an exception to "signup and forgot ... send one mail either way", its wording is U6 (approved).
- Deleting a user deletes every row they own. `invite_codes` rows are the owner's, not the user's: `used_by` goes null.
- At most 4 hashes at once: unchanged. Password reset revokes other tokens: unchanged.
- Demo users are never sent to a model; demo clean-up after 24 h, and no other user is deleted by time: both unchanged. The demo is on on the server (U4), behind the per-IP limit and the 20-live cap.
- OAuth tokens are sealed and never logged. `TOKEN_ENC_KEY` is only in the gateway's env.
- Unknown JSON fields get a 400. Bodies over 1 MiB were already refused; a declared size over it is now a 413.
- Every port is published on 127.0.0.1 only (G9). The "until TLS" sentence becomes U1's approved wording.
- Missing values stay null; timestamps stay UTC: untouched.

## Gates

All are unit tests unless marked. Each fails today on a value, with compile-only stubs (a stub returns "", allows everything, or leaves a field zero). A line marked *guard* passes today: a regression guard, not a gate.

- **G1** `internal/api/clientip_test.go`, default trusted list:

  | RemoteAddr | `X-Forwarded-For` | Expected key |
  |---|---|---|
  | `203.0.113.5:1` | none | `203.0.113.5` |
  | `203.0.113.5:1` | `198.51.100.7` | `203.0.113.5` |
  | `127.0.0.1:1` | `198.51.100.7` | `198.51.100.7` |
  | `172.18.0.1:1` | `1.1.1.1, 198.51.100.7` | `198.51.100.7` |
  | `127.0.0.1:1` | `198.51.100.7, 10.0.0.2` | `198.51.100.7` |
  | `127.0.0.1:1` | `garbage` | `127.0.0.1` |
  | `127.0.0.1:1` | none | `127.0.0.1` |
  | `127.0.0.1:1` | two lines, `1.1.1.1` then `198.51.100.7` | `198.51.100.7` |
  | `127.0.0.1:1` | `198.51.100.7:4711` | `198.51.100.7` |
  | `[::ffff:198.51.100.7]:1` | none | `198.51.100.7` |
  | `127.0.0.1:1` | `10.0.0.9, 192.168.1.4` (all trusted) | `10.0.0.9` |
  | `127.0.0.1:1` | `198.51.100.7, garbage` | `127.0.0.1` |
  | `127.0.0.1:1` | `garbage, 10.0.0.2` | `10.0.0.2` |
  | `127.0.0.1:1` | `198.51.100.7,,10.0.0.2` | `198.51.100.7` |
  | `127.0.0.1:1` | ` 1.1.1.1 , 198.51.100.7 ` | `198.51.100.7` |
  | `127.0.0.1:1` | `198.51.100.7, ::ffff:10.0.0.2` | `198.51.100.7` |
  | `127.0.0.1:1` | `[2001:db8:1:2::1]:443` | `2001:db8:1:2::/64` |
  | `[::ffff:127.0.0.1]:1` | `198.51.100.7` | `198.51.100.7` |
  | `[::1]:1` | `198.51.100.7` | `198.51.100.7` |
  | `[fd00::5]:1` | `198.51.100.8` | `198.51.100.8` |
  | `127.0.0.1:1` | `198.51.100.7`, plus `X-Forwarded-Proto: https`, `X-Forwarded-Host: evil.example` | `198.51.100.7` |

  `2001:db8:1:2:aaaa::1` and `2001:db8:1:2:bbbb::9` both give `2001:db8:1:2::/64`. With trusted `[192.0.2.0/24]`, `127.0.0.1:1` plus `X-Forwarded-For: 198.51.100.7` gives `127.0.0.1`. *Guard:* no non-comment line (trimmed, not starting `//`) of a non-test file in `internal/api` or `cmd/gateway` holds `X-Forwarded-Proto` or `X-Forwarded-Host`.
- **G2** `internal/api/ratelimit_test.go`, fake clock, `newLimiter("auth", 10, 30*time.Second, 100000, clock.now)`:
  - Calls 1–10 are ok. Call 11 is denied with retry 30 s. Another key is ok.
  - At +29 s it is denied, retry 1 s. At +30 s one call is ok, the next is denied.
  - Full map (`maxKeys` 2): a and b each use one token. Then c is ok 20 times in a row, and the map still holds exactly a and b. At +30 s, c is ok and stored (a and b swept): c's next 9 calls are ok, its 10th is denied, and the map holds ≤ 2 keys.
  - Demo: `newLimiter("demo", 3, 20*time.Minute, 100000, clock.now)`: the 4th call is denied with retry 1200 s.
- **G3** `internal/api/ratelimit_http_test.go`, in `package api`, through `newServer` with `store.New(nil)`, never queried, and `Config{}` (nil `TrustedProxies`: the default list). Calls come from `127.0.0.1` with `X-Forwarded-For`:
  - 10 empty-body POSTs, 2 to each auth route, from `198.51.100.1`: each is a 400.
  - The 11th is a 429. Its body bytes equal what `takeSlot` writes on a `Server` with a full `hashSlots` (an unbuffered channel), and `Retry-After` is an integer from 1 to 30.
  - From `198.51.100.2`: a 400.
  - Demo from `198.51.100.3`, with `Demo` nil: three 503s, then a 429 with `Retry-After` from 1 to 1200.
  - From `198.51.100.4`: 20 × `GET /v1/demo` give 20 × 200, and 20 × `GET /v1/me` with no token give 20 × 401 (*guard*: unlimited routes stay unlimited).
  - *Guard:* with `RateLimitOff`, 12 auth POSTs give 12 × 400.
- **G4** `internal/api/edge_test.go`, every case through `NewServerWithConfig` (`ServeHTTP` on a recorder): the five D4 headers, with exact values, on a 200 (`GET /v1/demo`), a 404 (`GET /nope`), the G3 429, a 413, and a preflight 204 (`CORSOrigins: ["http://localhost:5173"]`, that `Origin`, `OPTIONS` with `Access-Control-Request-Method`). A panic route, built as `withMiddleware(withEdge(cfg, panicking))` as `TestPanicLogsNoID` does, gives a 500 with the headers. HSTS is `max-age=31536000` with `PublicURL: "https://x.example"`, and absent with `Config{}`.
- **G5** `internal/api/edge_test.go`, `NewServerWithConfig(...).ServeHTTP` on a recorder, never a live socket: a POST to `/v1/auth/login` with `ContentLength` 2097152 and a small body gets a 413 with code `too_large`. *Guard:* one declaring 1048576 bytes of `{` gets a 400, not a 413. *Guard:* a chunked body (`ContentLength` -1) of `{"email":"` plus padding to 1 MiB + 1 bytes gets 400 `invalid_json` with message `body is too large` (with no cap it would be `malformed JSON: unexpected EOF`).
- **G6** `cmd/gateway/server_test.go`: `newHTTPServer` has `MaxHeaderBytes` 32768, `ReadHeaderTimeout` 5 s, `ReadTimeout` 15 s, `WriteTimeout` 30 s and `IdleTimeout` 60 s. On a live listener, through a raw `net.Dial` (the request written in a goroutine, the reply read until the status line), a request with one 40 KiB header gets the status line `HTTP/1.1 431`. 40 KiB is just over the 32 KiB limit plus Go's 4096 slack, so little stays unread; Go writes the 431, half-closes and waits before it closes. Wiring: with `DATABASE_URL=postgres://unused`, `PUBLIC_URL=https://x.example` and `SIGNUP=invite` set by `t.Setenv`, `loadConfig()` then `newGatewayServer(c, store.New(nil), nil, nil)`: `MaxHeaderBytes` is 32768; `GET /v1/demo` carries HSTS; from `127.0.0.1` with `X-Forwarded-For: 198.51.100.1`, the 11th empty-body `POST /v1/auth/login` is a 429; from `198.51.100.2`, a valid signup body with no `invite_code` is 403 `invalid_invite`.
- **G7** `cmd/gateway/public_config_test.go`, through `loadConfig()` with `t.Setenv` (`DATABASE_URL` set):
  - `PUBLIC_URL=https://sleep.example.net` gives the Oura and Google redirects `https://sleep.example.net/v1/oauth/{oura,gcal}/callback`, and `apiConfig(c).PublicURL` equals it.
  - Each of these is refused with an error naming `PUBLIC_URL`: `http://sleep.example.net`, `https://sleep.example.net/`, `…/x`, `https://u@sleep.example.net`, `…?q=1`, `*`, `https://`.
  - An explicit `OURA_REDIRECT_URL=http://localhost:8080/…` gives an error naming it. The same origin given explicitly is ok.
  - *Guard:* with `PUBLIC_URL` unset, both defaults stay `http://localhost:8080/…`.
  - `TRUSTED_PROXIES="10.0.0.0/8, 127.0.0.1/32"` gives `len(apiConfig(c).TrustedProxies) == 2`. `bogus` gives an error naming it. *Guard:* unset, `""` and `" "` give nil.
  - `SIGNUP`: `invite` gives `apiConfig(c).SignupInvite` true; `closed` and `maybe` give an error naming `SIGNUP`. *Guard:* unset or `open` gives false.
  - *Guard:* `apiConfig(c).RateLimitOff` is false. *Guard:* `TestConfigEnvCleared` passes with the three new names in `configEnv`.
- **G8** `internal/api/log_ids_test.go`, extended. On one server, requests from `127.0.0.1:1` with `X-Forwarded-For: 203.0.113.77`: 1 × 200, 1 × 404, 11 auth posts and 1 × 413. That gives exactly 14 request lines, and exactly 1 of them has status 429. No line holds `203.0.113.77` or `127.0.0.1`. Warning: `newLimiter("auth", 10, 30*time.Second, 1, clock.now)`, key a uses all 10 tokens, then 50 new keys within one minute: all 50 are allowed and exactly 1 line `rate limit keys full` with `"group":"auth"` and none of the keys. At +61 s one more new key gives a 2nd line.
- **G9** `cmd/gateway/compose_test.go`, extended, a line scan of `deploy/homeserver/compose.yaml`. Each service block and the `reverse_proxy` line must be found and non-empty before any absence is checked:
  - Services: exactly `gateway`, `worker`, `db`.
  - 1 port item, `127.0.0.1:${GATEWAY_PORT:-18471}:8080`. `db` has no `ports:`.
  - Each service has `mem_limit:` and `cpus:`.
  - `db` has `backup.postgres: "true"` and `backup.postgres.user:`.
  - Every `/data/` path starts with `/data/clients/sleep-planner/`. The gateway's only volume is `/data/clients/sleep-planner/demo:/demo:ro`, and its block has `DEMO_SNAPSHOT: /demo/snapshot.jsonl`.
  - `deploy/homeserver/Caddyfile` has `reverse_proxy 127.0.0.1:18471`, `Strict-Transport-Security "max-age=31536000"` and no `trusted_proxies`.
  - No `env_file`, `network_mode` or `llm` anywhere.
  - The gateway block has no `ANTHROPIC`. The worker block has no `SMTP_`, `TOKEN_ENC_KEY` or `_SECRET`.
  - The lines `SIGNUP: ${SIGNUP:-invite}`, `PLANNER: ${PLANNER:-none}`, `TRUSTED_PROXIES: ${TRUSTED_PROXIES:-}` and a line starting `TOKEN_ENC_KEY: ${TOKEN_ENC_KEY:?` (gateway block) are present.
  - `worker/Dockerfile` has `FROM python:3.14-slim`, `--only-binary=:all:`, COPY destinations `/app/worker/sleepworker`, `/app/worker/rules`, `/app/data/research` and `/app/docs/label-spec.md`, `WORKDIR /app/worker`, and a `USER` whose value is not `root` or `0`.
  - `root-compose.example.yaml` names `deploy/homeserver/compose.yaml` and `env_file: .env`.
  - Today it fails because these files do not exist yet; the deliverable is the files.
- **G10** database tests, `internal/api/invite_signup_test.go`, sign-up through the real chain:
  - (a) `SignupInvite`, limiter off: no code, a wrong code, a used code (used by a real verify) and an expired code (`UPDATE invite_codes SET expires_at = now() - interval '1 second'`), each for a known email (`storeUser` + `setEmail`) and an unknown one. All eight are 403, with identical bytes, code `invalid_invite`. Zero mails, zero `auth_emails` rows for either email.
  - (b) A valid code (`Invites.Create`), sent with dashes and lower case: 202, 1 mail, and the row's `invite_id` is the invite. Verify makes the user; the invite has `used_at` set and `used_by` that user.
  - (c) Two emails sign up with one code before either verifies: both 202. The first verify makes the user; the second is 400 with the bad-code bytes, and no second user exists. A third signup with that code is then 403.
  - (d) *Guard:* `Config{}` (open): signup with no code gives 202 and 1 mail, as today.
  - (e) `Mail` nil, `SignupInvite`, no code: 403 `invalid_invite`, not 503.
  - (f) `SignupInvite`, limiter on: the 11th signup from one IP is the 429 with the `takeSlot` bytes, not a 403.
  - (g) `SignupInvite`, verify refusals, each the bad-code 400 bytes and no user made: (1) a signup row with no `invite_id` (written by `AuthEmails.Add`, as open mode does) plus its right code; (2) a valid invite signup, then `Invites.Revoke`, then verify with the right code; the invite's `used_at` stays null.
- **G11** `internal/auth/invite_test.go` and `internal/store/validate_test.go` (unit): `NewInviteCode` 100 times gives 100 distinct codes of 19 characters matching `^[0-9A-HJKMNP-TV-Z]{4}(-[0-9A-HJKMNP-TV-Z]{4}){3}$`, each with `hash == HashInviteCode(code without dashes)`, 32 bytes. `SignupInput.Normalize` turns ` abcd-efgh ijkl-mnop ` into `ABCDEFGH1JK1MN0P`, and 65 characters into a 400 naming `invite_code`.
- **G12** database test, `internal/cli/invite_test.go`. The test database is shared, so it never counts totals: it finds lines by the created id, as `TestCLI` uses uuid names. `invite create` prints one line holding an id, a 19-character code and an expiry 7 days out (± 1 min). `invite list` has exactly one line holding that id, and no line holds the code or its dash-free form. After `invite revoke --id`, `Invites.Usable(hash)` is `ErrNotFound`. A used code (`Invites.Use` first) gets the "no open invite" error and keeps its `used_at`. *Guard:* revoking a revoked code, or a fresh `uuid.NewString()`, is an error.
- **G13** database test, `internal/db/migrate_0012_test.go`, on `scratchDB(t)` (its own database, as `TestMigration0011RoundTrip`), never the shared one. Up to `migrationsUpTo(t, "0011")`, insert one `auth_emails` row, then up to 0012: `invite_codes` has its 7 columns and `auth_emails.invite_id` is null on that row. Down removes both and keeps `auth_emails`' other columns and the row. Up again works and the row is still there.

**B1 Docker checks** (build time, rootless Docker; reported in the PR, not Go tests, no new Makefile target): `docker build -f worker/Dockerfile -t sp-worker .`, then `docker run --rm sp-worker python -c "from sleepworker import config; assert str(config.REPO_ROOT) == '/app' and config.rules_file().is_file() and config.research_dir().is_dir()"`. `docker build -f gateway/Dockerfile .`. `docker compose -f deploy/homeserver/compose.yaml config -q` with dummy `PUBLIC_URL`, `DB_PASSWORD` and `TOKEN_ENC_KEY`.

## Assumptions

- **A1** Caddy replaces an untrusted caller's `X-Forwarded-For` with the real client IP. The code does not rely on that; the DEPLOY.md check proves it.
- **A2** Docker's proxy shows Caddy (on 127.0.0.1) as an RFC1918 bridge address. If it showed a public one, the header would be ignored: every caller would share one bucket, and DEPLOY.md's second-network check would fail. Nothing becomes spoofable.
- **A3** A LAN caller through the router's hairpin arrives with a private address. It is keyed by that address (D1). It cannot forge one, because Caddy replaces the header.
- **A4** Sign-in mail holds codes only, no links, so the public host changes no mail.
- **A5** Ports: 18470 for a dev `make run` on homeserver, 18471 for the stack. Both are free today.
- **A6** With `WEB_APP_URL` unset on the server, the OAuth callbacks answer JSON. A return to the phone app is `mobile-app`'s follow-up.
- **A7** No route needs a body over 1 MiB.
- **A8** `.dockerignore` stays as it is (not in this feature's files). The COPY lines name exact paths, and `.env` is already ignored.
- **A9** The router can forward 80 and 443, and the line is not behind CGNAT. EDGE.md step 3 checks this first.
- **A10** An invite lives 7 days, with no flag to change it. Codes read `O` as `0` and `I`, `L` as `1`, so a mistyped letter still works.
- **A11** Clients always show the invite field; no route tells them the mode.

## Out of scope (to `BACKLOG.md`)

- Handover to the top session (this session may not edit `web/`): the sign-up form gains an "Invite code" field, sent as `invite_code`; a 403 `invalid_invite` shows its `message` as plain text. The same for `mobile-app` in `mobile/`. Also an open item in the header and the PR body.
- An invite life other than 7 days (`--days`).
- Public web app and CORS (D6).
- Per-IP limits on token routes. Tokens are 256-bit random.
- Account lockout used as a DoS from many IPs.
- A container healthcheck for the distroless gateway.
- TLS inside the gateway.
- Deleting the Mac's copy.
- An OAuth return deep link for the phone.
- Tailscale Funnel and Cloudflare Tunnel (not chosen, U2).

## User decisions

The user's answers, 2026-12-25, through the top session.

- **U1 Invariant wording: approved as proposed.** In `docs/project.md`, the last Invariants bullet becomes:

  > Every API route but [today's list] needs a Bearer token. The gateway is reached from outside this machine only through the HTTPS edge (`deploy/homeserver/EDGE.md`), which ends TLS and forwards to a port published on 127.0.0.1 only. Every compose file publishes every port on 127.0.0.1 only, and the API is never served over plain HTTP beyond this machine. `X-Forwarded-For` is read only from peers in `TRUSTED_PROXIES`; `X-Forwarded-Proto` is never read. The `/v1/auth/` routes and `POST /v1/demo/start` are rate-limited per client IP (`plans/public-api.md`).
- **U2 Edge: "I can use a duck.dns.org address".** Caddy as a host package on homeserver, on a DuckDNS name, with ports 80 and 443 forwarded (D10). The gateway still sends HSTS (D4).
- **U3 Sign-up: invite codes** (replaces the first answer, "closed"). Asked to approve the closed-signup sentence, the user said: "make it a bit different for invite only, I will generate to you a code that you can use on sign up to use the app, so you can sign up yourself with the code". Then: "add also the invite only sign up with the code for the website too". So: `SIGNUP=invite` by default in the homeserver compose, codes from `gateway invite create` (D7), the web and phone forms by handover (Out of scope). `PLANNER` stays none on the server at first (D9). The invariant wording is Q7.
- **U4 Demo: on, on the public server.** The snapshot is mounted read only (D8).
- **U5 Worker image `python:3.14-slim`: approved** (D9).

- **U6 Invite invariant wording (Q7): approved** by the user, 2026-12-25, as written: "With `SIGNUP=invite`, signup needs an invite code from `gateway invite create`: a missing, wrong, used or expired code gets one 403 body for every caller and sends no mail, and verify uses the code up when it makes the account. Invite codes are stored only as SHA-256 and shown once."

## Open questions

- **Q6 `~/SERVER.md`** says "the sleep planner's real Oura data stays on the Mac". The user's words say to move it. The user should confirm and update that line; agents cannot edit it. Not a code blocker, and not a Done-when item.
## Review round 1

Three graders (invariants, gates, scope), cross-checked. Findings copied as written; `SAME AS` marks show duplicates, `DISPUTE` marks sit with the finding they dispute.

### invariants

SAME AS scope #4 on finding 1. SAME AS gates #1 on finding 4. SAME AS scope #1 on finding 6.

1. HIGH. Location: Goal "Done when", D7, "Invariants this keeps" (auth bullet), U3, D11, Open questions. Q7 is named four times and never defined. The only open question is Q6. The auth invariant in `docs/project.md` says "signup and forgot answer the same bytes and send one mail either way". With `SIGNUP=closed`, signup answers 403 and sends no mail while forgot answers 202 and sends one mail. That is a changed rule under "Invariants", a Stop-and-ask item. U3 approved the behavior. It did not approve a reworded invariant, as U1 did for the TLS line. Smallest fix: write Q7 with the exact new wording of that bullet, for example "open: as before; closed: signup answers one 403 to every caller and sends no mail; forgot, verify, login and reset are unchanged", and mark it for the user to approve. Remove Q7 from "Done when" or define it. Add the Q7 wording to D11's `docs/project.md` line.

2. MEDIUM. Location: D2, "When the map is full ... the request gets a 429"; G2 (`maxKeys` 2, c is denied). Over 100000 keys, the limiter fails closed for every new IP, `login` and `reset` included. One attacker with a /48 can mint 65536 /64 keys. Each key lives for 300 s until its bucket refills (10 tokens at 30 s each), so a few thousand requests a minute lock out every person whose key is not already in the map. The limiter becomes the denial of service. The 4-hash cap still protects the CPU. Smallest fix: when the map is still full after the sweep, allow the request (fail open) and log the warning. Change G2 and G8 to match. Alternatively, evict the oldest key.

3. MEDIUM. Location: D2, `slog.Warn("rate limit keys full")`, and G8 ("a `maxKeys` 1 limiter that fills writes 1 warning line"). The warning is written once per rejected request. During the flood in finding 2, that is one line per request: log and disk flood. It also pairs with a request line. Smallest fix: write it at most once per minute per group. Test this in G8 with the fake clock.

4. MEDIUM. Location: D1 and D9 (`TRUSTED_PROXIES` in the gateway env), G7 (`TRUSTED_PROXIES` cases). The compose file passes `TRUSTED_PROXIES` by name, so an unset value arrives as an empty string. The plan does not say what empty means. If the loader returns an empty non-nil slice, that means "trust nothing". Then every caller is keyed by Caddy's bridge address, which is one shared bucket for the whole internet: 10 auth calls and everyone is blocked. If `nil` stays the default, an empty string must become `nil`. Smallest fix: in D1 or D5, say "unset or empty means nil, which means `DefaultTrustedProxies`". Add G7 case `TRUSTED_PROXIES=""` that gives the default list.

5. MEDIUM. Location: D10 EDGE.md step 2. "A root cron job runs `curl` to DuckDNS's update URL". The DuckDNS update URL carries the token as a query parameter. Putting it on a cron command line leaks it to `ps` and to syslog (`CRON ... CMD (...)`). That breaks "Secrets ... never in logs". The `0600` file the plan mentions does not help if the URL is on the command line. Smallest fix: write `url = "https://www.duckdns.org/update?...&token=..."` into the `0600` root file and run `curl -s -o /dev/null -K /root/duckdns.curl`. Say so in step 2.

6. MEDIUM. Location: D9 worker Dockerfile. "copies `worker/sleepworker` ... into `/app` (`REPO_ROOT` resolves to `/app`)". `REPO_ROOT = Path(__file__).resolve().parents[2]`. With `/app/sleepworker/config.py`, that is `/`, not `/app`. The default `rules_file()` and `research_dir()` then point at `/worker/rules/...` and `/data/research`. The loop in `__main__.main` keeps going after a failed pass, so the worker looks healthy and plans nothing. G9 only line-scans the Dockerfile and cannot catch this. Smallest fix: copy to `/app/worker/sleepworker`, `/app/worker/rules`, `/app/data/research` and `/app/docs/label-spec.md`, run with `WORKDIR /app/worker`, and add a G9 assertion on those COPY destinations.

7. LOW. Location: D9 gateway env `TOKEN_ENC_KEY`. A bare name gives an empty string when unset, and `loadSealer` then returns nil. The gateway starts, the restored sealed tokens cannot be opened, and the Oura and Google schedulers log "not configured" and stay off. The invariant "key comes from the environment" holds, but it fails silently on the real data. Smallest fix: `TOKEN_ENC_KEY: ${TOKEN_ENC_KEY:?...}`. Add it to G9's line list.

8. LOW. Location: D10 EDGE.md step 7 and D1 ("A client IP is never logged"), invariant "Request logs hold method, route pattern, status and duration". The Caddyfile has no `log` directive. Caddy's journald output still holds the client IP in its error and TLS lines. The plan never says that this is outside the gateway rule. Smallest fix: one line in EDGE.md that names it ("Caddy's own journal holds client IPs; no access log is enabled; the journal rotates by default"). Do not claim "never logged" for the host.

9. LOW. Location: D11 and Q6. Moving the real data to the server changes the facts in `docs/project.md` "Databases" ("`sleep_planner`: the user's real Oura data. Ask before reading it", demo-snapshot "run once") and `~/SERVER.md` ("stays on the Mac"). Only the SERVER.md line is raised. Smallest fix: add to D11 an update to the "Databases" bullet for the server copy, keeping "agents never read it". Note in Q6 that "Done when" cannot require the user's SERVER.md edit.

11. MEDIUM. From gates #3 and #4. Location: G4 and G6. G4 does not say it runs through `NewServerWithConfig`. Nothing checks that `run()` uses `newHTTPServer` or that `apiConfig` carries `TrustedProxies`, `PublicURL` and `SignupClosed`. A `run()` that keeps its inline `http.Server` (main.go:369) or drops a field passes every gate, and then HSTS, the limits and closed sign-up never reach production. Fix: as gates #3 and #4 say.

12. LOW. From scope #3. Location: header "no route shape changes". New answers (403 `signup_closed`, 413 `too_large`, 429 with `Retry-After`) reach the auth contract that the mobile client relies on. They should be named in `docs/architecture.md` and the PR.

DISPUTE scope #2: the /64 key is a security measure, not extra. Keying IPv6 by full address lets one host with a /64 take unlimited keys and evade the limit, and that is the very flood the plan defends against. Keep /64. Dropping the sweep is not smaller: the map then fills and fails closed (see my finding 2).

10. LOW. Location: Gates (no gate covers D1's "`X-Forwarded-Proto` is never read" and the Caddy overwrite). Part of U1's approved invariant text has no test. Smallest fix: add a G1 row: peer `127.0.0.1:1` with `X-Forwarded-Proto: https` and `X-Forwarded-Host: evil.example` changes neither the key nor any redirect or URL the API builds. Also add an XFF entry `::ffff:10.0.0.2` (IPv4-mapped, trusted) to G1, which D1 should unmap before the prefix check.

### gates

1. **High** — G7 and D1/D2: nothing gates an empty `TRUSTED_PROXIES`. The compose passes `TRUSTED_PROXIES` by name, so an unset host variable can reach the gateway as `""`. If the loader turns `""` into an empty non-nil slice, "nil means default" no longer holds. Nobody is trusted. Every caller then shares the edge's bridge address as one key, so one flood locks out every login and every demo start. G1 and G7 pass with that bug. Fix: add to G7 that `TRUSTED_PROXIES=""` and unset both give nil, so `DefaultTrustedProxies` applies. Add a G1 or G3 row showing that a nil `Config.TrustedProxies` honours `X-Forwarded-For` from `127.0.0.1`. Also say whether compose writes `${TRUSTED_PROXIES:-}`.

2. **Medium** — G5: a 2 MiB body with `Content-Length: 2097152` over a live `httptest.Server` is flaky. `withEdge` answers 413 without reading the body, and Go then closes the connection. The client can see a write error or reset instead of the 413. Fix: say G5 drives `NewServerWithConfig(...).ServeHTTP` with `httptest.NewRecorder`, or sends a small body with a forged `ContentLength`. Add a chunked case (ContentLength -1, over 1 MiB) that asserts the status, since `MaxBytesReader` in `withEdge` is the only guard there. The plan does not say which status that is today (400 `invalid_json` from `decodeJSON`).

3. **Medium** — G4 does not say it goes through `NewServerWithConfig`. If it tests `withEdge` alone, the chain in D3 (`withMiddleware(withEdge(cfg, withCORS(...)))`) is not gated, and a handler wired without it passes. D4 promises headers on a recovered panic and G4 omits that case. Fix: G4 uses `NewServerWithConfig` for every case, and adds a panic route. A panic needs a mux hook, so use the `withMiddleware(withEdge(...))` pair as `TestPanicLogsNoID` does. The 204 preflight needs `CORSOrigins` set and an `Origin` header, so say so.

4. **Medium** — Nothing gates that `run()` uses `newHTTPServer` and `apiConfig` carries the new fields. G6 tests the constructor only. A `run()` that keeps its inline `&http.Server{...}` (main.go:369) passes every gate. Fix: a G6 check that `apiConfig(c)` carries `TrustedProxies`, `PublicURL`, `SignupClosed`. For `run()`, either extract the wiring into a function the test calls, or add a source scan that main.go has no `http.Server{` literal besides `newHTTPServer`.

5. **Medium** — G9 checks only file text. Nothing builds the worker image or parses the compose. D9 claims `REPO_ROOT` resolves to `/app` and that the pip step works with `--only-binary`. Both are checked by nothing but the first deploy. `USER` passes with `USER root`. Fix: G9 asserts the `USER` value is not `root` or `0`. Add a verify step the agent can run in rootless Docker: `docker build -f worker/Dockerfile .`, then `docker run --rm <img> python -c "import sleepworker"`. Add `docker compose -f deploy/homeserver/compose.yaml config` with dummy `PUBLIC_URL` and `DB_PASSWORD` values. Report both in the PR.

6. **Medium** — G1 leaves rows that D1 spells out. Missing:
   - Every entry trusted: the client is the leftmost entry.
   - A garbage entry in the middle (`198.51.100.7, garbage`): the walk ends and the client is the last trusted address seen.
   - Empty entries (`a,,b`).
   - An IPv6 entry with brackets and a port (`[2001:db8::1]:443`).
   - A mapped peer that is trusted (`[::ffff:127.0.0.1]:1` with a forged header).
   - An IPv6 trusted peer (`::1`, `fc00::/7`) with an IPv4 header.
   - Case-insensitive header name, and a header over 1 line mixed with spaces.

   Fix: add these rows with expected keys. The "leftmost if all trusted" rule is the only one with a security reading, so it needs a test.

7. **Medium** — G2 and G8 use `newLimiter` and `Server` in ways the plan does not define:
   - G2 calls `newLimiter(10, 30s, 100000)`, but D2's signature takes a fourth `now func() time.Time`. The fake clock has no way in.
   - G8's "`maxKeys` 1 limiter that fills writes 1 warning" needs a way to set `maxKeys`. `Config` gives no knob (fixed at 100000), and the limiter has no `group` argument for the `slog.Warn("rate limit keys full","group",g)` line. So the warning must live in `limited()`, and the test must build a `Server` by hand with its own limiter.

   Fix: write the exact signature in G2 (`newLimiter(10, 30*time.Second, 100000, clock.now)`). State that the warn is in `s.limited`. State that G8 builds `&Server{...}` with a 1-key limiter map and the `rateGroups` entry for one pattern.

8. **Medium** — G7 compiles against names the plan does not give. The plan names only `loadPublicURL`, `apiConfig(c).PublicURL`, `RateLimitOff` and "2 prefixes". Not named: the loader for `TRUSTED_PROXIES`, the loader for `SIGNUP`, the field the test reads for the prefix count, `Config.SignupClosed`, `Config.TrustedProxies`. Compile-only stubs cannot be written from the plan, so the gates-first commit gets guessed names. Fix: list the symbol names and signatures (for example `loadTrustedProxies(v string) ([]netip.Prefix, error)`, `loadSignup(v string) (closed bool, err error)`). Say G7 reads them via `loadConfig()` with `t.Setenv`, including `DATABASE_URL`.

9. **Low** — Two G7 assertions pass before the work exists, so they are not gates. `apiConfig(c).RateLimitOff` false holds with a zero-value field. "New settings are in `configEnv`" holds until non-test code reads them, and `TestConfigEnvCleared` finds them only through literal `os.Getenv("X")` or `envOr("X"`. Fix: mark both as regression guards, not gates. Say the loaders must read `PUBLIC_URL`, `TRUSTED_PROXIES` and `SIGNUP` with a literal `os.Getenv("...")`, so the scan sees them. Add `PUBLIC_URL`, `TRUSTED_PROXIES`, `SIGNUP` to `configEnv` in the gates commit.

10. **Low** — G10 does not cover the order in D7 ("first step", before the body is read). Add a case with `Mail` nil and `SignupClosed` true: it must be 403 `signup_closed`, not 503 `not_configured`. Today the 503 comes first. Also add that the 403 comes from the real chain with the limiter on, so one IP making more than 10 calls gets a 429 rather than a 403. That is the same bytes as takeSlot, so no account signal.

11. **Low** — G3 does not say how the test gets the `takeSlot` 429 bytes. In `package api_test` it cannot reach the private `takeSlot`. Fix: say G3 sits in `package api` and fills `hashSlots` through `newServer`, as the existing internal tests do. Or it compares to the literal JSON `{"error":{"code":"rate_limited","message":"too many sign-in tries right now; try again in a moment"}}`. Also add: `GET /v1/demo` and `/healthz` are never limited after 20 calls, and a token route is not limited. D2 says the limits apply only to the six patterns, but nothing checks that.

13. **Medium** — Cross-check, from invariants #2 and #3. G2 (`maxKeys` 2, c denied) and G8 (one warning line) pin the fail-closed behaviour and a warning with no rate limit. A full map then locks out every new IP, and the warning writes one line per request. Whichever way the plan settles #2, G2 and G8 must change with it. Fix: after the decision, G2 asserts the chosen full-map behaviour (allow, or evict). G8 uses the fake clock to assert at most 1 warning per group per minute over 50 rejected requests.

14. **Low** — Cross-check, from invariants #7 and #10, and scope #1. G9 should assert `TOKEN_ENC_KEY: ${TOKEN_ENC_KEY:?` in the gateway block, because an empty key starts the gateway silently with no sealer. G1 should gain an `X-Forwarded-Proto: https` plus `X-Forwarded-Host: evil.example` row that changes neither the key nor any URL built (the U1 invariant text). It should also gain an IPv4-mapped trusted entry (`::ffff:10.0.0.2`). G9 should assert the worker COPY destinations (`/app/worker/sleepworker`, and so on), since `REPO_ROOT` is `parents[2]` of `config.py`. This supports my #5, which asked for a worker image build and run check: the line scan alone cannot catch it.

SAME AS invariants #4 (my #1). SAME AS invariants #6 and scope #1 (the `REPO_ROOT` fault, my #5 and #14).

12. **Low** — G9's "Today it fails because these files do not exist" fails on a missing file, not on missing behaviour (AGENTS.md "Tests first"). The gate is still a gate here, since the deliverable is the file. But two scans, "no `trusted_proxies` in the Caddyfile" and "no `ANTHROPIC` in the gateway block", pass trivially on an empty block. Fix: assert the service blocks and the `reverse_proxy` line are found before checking absences, so an empty or misparsed block cannot pass.

### scope

1. **Medium.** D9 worker image. The plan says it copies `worker/sleepworker`, `worker/rules`, `data/research` and `docs/label-spec.md` into `/app`, and that "`REPO_ROOT` resolves to `/app`". `worker/sleepworker/config.py` sets `REPO_ROOT = Path(__file__).resolve().parents[2]`. A package at `/app/sleepworker/config.py` gives `/`, not `/app`. The defaults `data/research` and `worker/rules/rules-2.toml` then resolve to `/data/research` and `/worker/rules/...`, so the worker would fail to start or find no rules. Fix: say the COPY keeps the repo layout (`/app/worker/sleepworker`, `/app/worker/rules`, `/app/data/research`, `/app/docs/label-spec.md`) and the CMD runs from `/app/worker`. Add a G9 line for those destination paths.

2. **Low.** Goal and D1 against "smallest change". The `/64` IPv6 grouping, the multi-line `X-Forwarded-For` join and the swept key map (D2) are more than the goal needs. Goal 1 asks for the real client, read safely. Fix: keep them only if the user asked for them. Otherwise key IPv6 by full address and drop the sweep. A full map would then give 429 with no sweep, and the cap would be the only guard.

3. **Low.** The header says "no route shape changes" for `mobile/`. New answers exist: 403 `signup_closed` on signup, 413 `too_large`, and 429 with `Retry-After` on the auth and demo routes. The `mobile-app` session calls these routes and must handle them. Fix: list the three new answers in the `docs/architecture.md` Gateway section and in the handoff. Name them in the PR body for `mobile-app`. Do not edit `mobile/`.

4. **Low.** D11 edits `docs/project.md` "ports", a Style line and the Invariants bullet (U1, Q7). `AGENTS.md` allows only the plan's own sections. Fix: state that Q7's wording is the only Invariants edit besides U1's, and that the new auth-invariant sentence from U3 is an addition, not a rewrite of "send one mail either way". If it is a rewrite, that item is Stop-and-ask. The plan's own words, "the reword ... waits on Q7", say it is a rewrite, but Q7 does not exist in the plan (only Q6). Fix: add Q7 to Open questions, or state that U3 settles it.

5. **Low.** `D11` sets `HTTP_ADDR=127.0.0.1:18470` in `.env.example`. A dev port is not needed by the goal, since the stack publishes 18471. It also changes the example for every other checkout, including the Mac where 8080 is free. Fix: drop it, or add it as a comment line for homeserver only.

## Cross-check

SAME AS invariants #6 (finding 1: worker REPO_ROOT layout). Also SAME AS gates #5 on the REPO_ROOT point.

SAME AS invariants #1 (finding 4: Q7 undefined; reword of the auth invariant is Stop-and-ask).

6. **Medium.** Invariants #2 (full map fails closed) shows that my finding 2 is worse than extra code: the sweep and the 100000-key cap create a lockout path for new IPs. Smallest fix: drop the sweep and the cap (the 4-hash cap guards CPU), or fail open when full. Either one also removes invariants #3 (warning flood) and the gates G2/G8 maxKeys cases.

7. **Low.** Gates #5 asks for `docker build`, `docker run` and `docker compose config` as verify steps. This is in scope (rootless Docker is allowed, deploy/ is this feature's) but must stay a one-time check reported in the PR, not a new Makefile target or a new `docs/project.md` command. Fix: say so in G9.

DISPUTE invariants #9: the "Databases" bullet in `docs/project.md` describes the Mac's `sleep_planner`; the server copy is not a database agents can name or reach, and the move itself is the user's step. Adding a server-copy line there widens scope. Smallest fix: only note in `DATA-MOVE.md` and the PR that SERVER.md and the bullet go stale after the move (Q6 already covers it).

## Decisions round 1

Each claim was checked against the code before deciding. The user's new answer (U3, invite codes) supersedes the closed-signup findings. 26 applied, 6 applied another way, 1 rejected. One item is Stop-and-ask: Q7.

### invariants

1. **Applied another way.** Superseded by the user's invite-code answer: D7 and U3 rewritten. Q7 is now defined: the exact invariant wording for invite mode, waiting on the user. Done-when needs Q7, not Q6. D11 names Q7's wording.
2. **Applied.** Fail open: a full map, after a sweep (at most once a second), allows the request unstored. No lockout. Evicting the oldest was not chosen: it would let a flood reset real people's buckets. G2 changed.
3. **Applied.** The warning is at most once a minute per group, written by the limiter (which now takes the group name). G8 tests it with the fake clock.
4. **Applied.** `loadTrustedProxies`: unset or blank gives nil, so the default list applies. The compose passes `${TRUSTED_PROXIES:-}`. G7 has the `""` and `" "` cases.
5. **Applied.** EDGE.md step 2: the URL with the token sits in a `0600` curl config file, run with `curl -K`. Never on a command line.
6. **Applied.** Checked: `REPO_ROOT = Path(__file__).resolve().parents[2]` (`worker/sleepworker/config.py:15`), so `/app/sleepworker/config.py` gives `/`. D9 keeps the repo layout under `/app`, with `WORKDIR /app/worker`. G9 checks the COPY destinations, and B1 runs the image to check `REPO_ROOT`.
7. **Applied.** Checked: `loadSealer("")` returns nil, nil (`main.go:119`). The compose uses `${TOKEN_ENC_KEY:?...}`, and G9 checks it.
8. **Applied.** EDGE.md step 7: no access log, Caddy's journal can hold client IPs, journald rotates it. D1 now says the gateway never logs a client IP, not the host.
9. **Applied.** One Databases sentence in D11: the server copy is the same real data, and agents never read it. Q6 is not a Done-when item. DATA-MOVE.md step 7 names the stale SERVER.md line. The DISPUTE is rejected: the "agents never read" rule should name where the real data lives after the move.
10. **Applied.** G1 rows: `X-Forwarded-Proto` and `X-Forwarded-Host` change nothing, and a mapped trusted entry `::ffff:10.0.0.2`. D1 unmaps entries before the prefix check. A source scan for the two header names is a guard, since it passes today.
11. **Applied.** As gates #3 and #4 below.
12. **Applied.** The header now lists the new request field and the new answers. D11 puts them in `docs/architecture.md`, and the PR names them.

DISPUTE on scope #2: accepted. The /64 key and the sweep stay.

### gates

1. **Applied.** As invariants #4. G3 states it uses `Config{}`, so nil `TrustedProxies` must honour `X-Forwarded-For` from `127.0.0.1`.
2. **Applied.** G5 uses `ServeHTTP` on a recorder, never a live socket. Checked: `decodeJSON` wraps `MaxBytesReader` and answers 400 `invalid_json` (`respond.go:85`). So the chunked case is a guard, not a gate.
3. **Applied.** G4 runs every case through `NewServerWithConfig`. A panic case uses the `withMiddleware(withEdge(...))` pair. The preflight sets `CORSOrigins` and `Origin`.
4. **Applied.** The wiring is pulled out into `newGatewayServer` (D3), and `run()` uses only that. G6 calls it from `loadConfig()` and checks HSTS, the 429, the invite 403 and `MaxHeaderBytes`. No source scan.
5. **Applied.** G9: `USER` is not `root` or `0`. B1 adds `docker build` for both images, a `docker run` check of `REPO_ROOT`, rules and research, and `docker compose config -q`. These are build-time checks, reported in the PR, not Go tests.
6. **Applied another way.** All rows added with expected keys, plus a D1 rule that empty entries are skipped. The header-case row is rejected: Go canonicalizes header names when it parses a request and in `Header.Set`, so that row tests nothing of ours.
7. **Applied another way.** The exact signature is in G2: `newLimiter(group, burst, every, maxKeys, now)`. The warning lives in the limiter, not in `s.limited`, because the limiter now knows its group. G8 builds a limiter directly.
8. **Applied.** Names given: `loadTrustedProxies`, `loadSignup`, `loadPublicURL`; `config.publicURL/trustedProxies/signupInvite`; `api.Config.PublicURL/TrustedProxies/SignupInvite`. G7 goes through `loadConfig()` with `t.Setenv`.
9. **Applied.** Both are marked *guard*. D5 requires literal `os.Getenv("...")`, and `configEnv` gains the three names in the gates commit.
10. **Applied another way.** G10 is now the invite gates. (e) checks `Mail` nil plus no code gives 403, not 503. (f) checks the limiter's 429 comes before the 403.
11. **Applied.** G3 is in `package api`, and gets the bytes from `takeSlot` on a full `hashSlots`. `GET /v1/demo` and token-less `GET /v1/me` stay unlimited (a guard). `/healthz` was left out because it may touch the database, and the store is nil.
12. **Applied.** G9 must find each block and the `reverse_proxy` line before it checks for absences.
13. **Applied.** G2 asserts fail-open on a full map. G8 asserts 1 warning per group per minute over 50 calls, and a 2nd after +61 s.
14. **Applied.** `TOKEN_ENC_KEY:?` is in G9. The XFP/XFH row and the `::ffff:10.0.0.2` row are in G1. The COPY destinations are in G9, and B1 runs the image.

### scope

1. **Applied.** Same as invariants #6.
2. **Rejected.** The /64 key stops one host with a /64 from minting unlimited keys. The sweep lets a full map recover. The invariants DISPUTE holds.
3. **Applied.** Same as invariants #12, and it now covers `invite_code` and 403 `invalid_invite`.
4. **Applied another way.** Superseded by U3. The invite-mode sentence changes the auth bullet (it is an exception to "one mail either way"), so it is a Stop-and-ask item, logged as Q7. U1's wording and Q7's are the only Invariants edits.
5. **Applied.** `.env.example` gets only a commented `HTTP_ADDR` line, marked homeserver only.
6. **Applied another way.** Fail open when the map is full, as invariants #2. The sweep and the cap stay, so memory stays bounded.
7. **Applied.** B1 is a one-time check reported in the PR. No Makefile target and no `docs/project.md` command.

DISPUTE on invariants #9: rejected (see invariants #9).

## Review round 2

Three fresh graders (invariants, gates, scope), on the changes since round 1 and the invite design, cross-checked. Findings copied as written.

### invariants

Round-1 invariants findings 1 to 12: each fix landed in the plan (Q7 is now U6, approved; fail open on a full map; warning once a minute; blank `TRUSTED_PROXIES` gives nil; `0600` curl file; worker layout; `TOKEN_ENC_KEY:?`; Caddy journal; Databases sentence; XFP/XFH row; wiring through `newGatewayServer`; new answers named). The invite-code design (D7, U3, U6, G10 to G13, migration 0012) keeps the invariants, with the findings below.

1. MEDIUM. Location: D7 "Verify" and G10. The U6 invariant says verify "uses the code up when it makes the account". D7 gives two refusals: a code row with no `invite_id`, and `Invites.Use` changing no row (revoked or expired between signup and verify). G10 (b) and (c) test only the happy path and a second verify after the first used the code. A verify that skips the `invite_id` check, or one that does not re-test expiry or revoke, passes every gate. That would let a sign-up row made in open mode, or a revoked code, make an account under `SIGNUP=invite`. Smallest fix: add G10 (g): under `SignupInvite`, (1) an `auth_emails` signup row with no `invite_id` (written with `AuthEmails.Add`, as an open-mode row would be) plus the right code gives the bad-code 400 and no user; (2) a valid signup, then `Invites.Revoke`, then verify gives the same 400 and no user. Both fail today.

2. LOW. Location: D7 `Revoke`, G12. "An unknown id is `ErrNotFound`" and "`expires_at = now()` on an unused code". A used code is not said. If it matches zero rows and returns `ErrNotFound`, the CLI says the id is unknown for a real used code. If it returns nil, it claims a revoke that changed nothing. Smallest fix: say a used or already revoked code is `ErrNotFound`, and add a G12 case for a used code.

DISPUTE scope #1: `Revoke` is the only way to kill a leaked or mis-sent code before its 7 days end. U6's invariant says a revoked code gets the one 403 body, so the control belongs to the security design. Keep `revoke`. `list` is what finds the id, so keep it too, or print the id in `create`. If scope's smaller shape is chosen anyway, my #1 test (2) can expire the code by a direct SQL update.

DISPUTE scope #2: low cost and harmless to the invariants; not a defect. Take no side beyond that.

SAME AS gates #5 on my #3's test side: G13 must run on `scratchDB(t)`. A down on the shared `sleep_planner_test` would drop `invite_codes` under the parallel api and cli tests that use it. It also must check that an existing `auth_emails` row survives up, down, up.

4. LOW. From gates #2 and scope #5. Location: G12 and the header. G12's line count on the shared test database fails at random, which weakens the "shown once, never listed" invariant gate: it should assert on the line holding the created id, not on totals. Separately, `SIGNUP: ${SIGNUP:-invite}` means the shipped web form cannot create accounts until the top session adds the field. That is a product effect that should be an open item in the PR body, not only in BACKLOG. Smallest fix: both as those findings say.

3. LOW. Location: DATA-MOVE.md step 2 and migration 0012. "Check both sides are on the same newest migration". The Mac's database is at 0011 and the gateway image has 0012. As written, step 2 fails, or it is read as "run 0012 on the real Oura database first". Smallest fix: say the dump is restored as it is, and `MIGRATE_ON_START` applies 0012 on the server (the migration is additive). Step 2 then checks that the Mac's newest migration is not newer than the image's.

### gates

Round-1 gates findings 1-14: each fix landed in the plan (empty `TRUSTED_PROXIES`, G5 on a recorder, G4 through `NewServerWithConfig`, `newGatewayServer` wiring, G1 rows, G2/G8 signatures and fail-open, G7 names, guards marked, G9 block-found checks, B1). New findings only.

1. MEDIUM. G6, "On a live listener, a 64 KiB header gets a 431". The server reads about 36 KiB, answers 431 and closes with the rest of the header unread. The client can get a write error or a reset before it reads the answer. This is the same flake round 1 removed from G5. Fix: drive it with a raw `net.Dial` that writes the request and reads until the status line, and accept a 431 status line only; or send a header of 40 KiB, just over the limit plus Go's 4096 slack, so little stays unread. Say which in G6.

2. MEDIUM. G12, "`invite list` has one line per invite". `sleep_planner_test` is shared. G10 and G13-style tests in `internal/api` run in parallel with `internal/cli` under `go test ./...` and make their own invites. A count of lines fails at random. `TestCLI` in `cli_test.go` avoids this with uuid names. Fix: G12 asserts on the line holding the created id (exactly one, no code, no dash-free form), never on the total. Same for "an unknown id is an error": use a fresh uuid.

3. LOW. G1 guard, "no non-test file in `internal/api` or `cmd/gateway` holds `X-Forwarded-Proto`". D1 and D4 invite a comment such as "X-Forwarded-Proto is never read" in `clientip.go`, and the scan then fails on its own comment. Fix: the scan skips comment lines, or the plan says no comment names these headers.

4. LOW. G5 chunked guard, "a chunked body of 1 MiB + 1 bytes gets 400 `invalid_json`". If the body is `{{{...`, the decoder fails at byte 2 and the 400 appears with or without any cap, so it guards nothing. Fix: say the body is a valid JSON prefix, for example `{"email":"` then padding, so only the cap can stop it.

5. LOW. G13 says "on `migrationsUpTo(t, "0012")`" and does not name `scratchDB(t)`. `TestMigration0011RoundTrip` runs on `scratchDB`, its own database. Down on the shared test database would drop `invite_codes` under the parallel api and cli tests. Fix: say G13 uses `scratchDB(t)`, migrates to 0011, inserts an `auth_emails` row, then up, down, up, and checks the row survives.

6. LOW. Unmarked lines that pass today, against "a gate that passes before the work exists is not a gate": G3 "With `RateLimitOff`, 12 auth POSTs give 12 x 400"; G7 "With `PUBLIC_URL` unset, both defaults stay `http://localhost:8080/...`"; G7 "Unset, `""` and `" "` give nil" and "`SIGNUP` unset or `open` gives false". Each shares a bullet with a failing check, but is not marked. Fix: mark these *guard*, as G1, G5 and G10(d) are.

## Cross-check

7. MEDIUM. From invariants #1 (and #2). G10 has no gate for D7's two verify refusals: a signup row with no `invite_id`, and `Invites.Use` changing no row after a revoke or expiry. A verify that skips either passes every gate, and U6 says verify uses the code up. Fix: add G10 (g) as invariants #1 states, both cases failing today with a stub. Add a G12 case for `invite revoke` of a used code, once D7 says what it returns.

SAME AS invariants #1 on finding 7.

Scope #1 to #3 (drop `list`, `revoke`, `--days`, the Crockford mapping): if the user accepts them, G11 and G12 shrink, and my #2 is moot for `list`. No dispute from the gates lens; the gates must follow whichever way it is decided.

### scope

Round-1 scope fixes checked: #1 (worker layout, G9 and B1), #3 (new answers named in header, D11), #5 (HTTP_ADDR as a comment) and #7 (B1 only, no Makefile target) all landed in the plan text. #2 stays rejected with a reason; accepted. #4 is superseded by U6, which is approved.

1. MEDIUM. Location: D7 CLI (`invite list`, `invite revoke --id`), `Invites.List`, `Invites.Revoke`, G12. The user asked for one thing: "I will generate a code that you can use on sign up". `list` and `revoke` are a second admin surface (two store methods, two CLI verbs, id printing, an `ErrNotFound` path, and gate lines) that nothing in the goal needs. Codes expire in 7 days anyway. Smallest fix: ship `invite create` only. Put `list` and `revoke` in `BACKLOG.md`. If revoke is kept as a safety for a leaked code, keep it alone and drop `list`; then `revoke` needs the id, so print the id in `create`.

2. LOW. Location: D7 Input, A10, G11. The Crockford reading rule (`O` to `0`, `I` and `L` to `1`) is extra code and an extra test for a code a person pastes from a message. Dash and space stripping plus upper-casing is enough. The alphabet already has no `O`, `I` or `L`, so the mapping only forgives typos. Smallest fix: drop the mapping, A10's second sentence and the `ABCDEFGH1JK1MN0P` expectation. Keep strip, upper-case and the 64-character cap.

3. LOW. Location: D7 `--days N` (1 to 30, default 7), G12 (`--days 2`, `0`, `31`). A configurable life with bounds is more than the user asked for. Smallest fix: fix the life at 7 days, with no flag. Or keep the flag and say it is the one thing the user may want to change per code.

4. LOW. Location: D7 Table, `Invites.Usable` plus `Invites.Use`, `auth_emails.invite_id`, G10(c). The two-phase design (check at signup, spend at verify, with a column on `auth_emails` to link them) is the largest part of the invite work. It is justified only by "one invite makes at most one account even if two sign-ups started with it". That is a real edge, but a smaller shape exists: spend the code at verify by looking it up again from the code the person sends. That is not possible, since verify does not carry the code, so the link column is needed. Keep it, but state in D7 why the link is required, so a later reader does not drop it. No change to the design.

5. LOW. Location: Out of scope item 1 and U3 ("the website too"). The user asked for the invite field on the website as well. The plan hands it over by BACKLOG, header and PR body only. With `SIGNUP: ${SIGNUP:-invite}` as the compose default, the shipped web sign-up form cannot create an account until the top session adds the field. That is a product effect the user will notice. Smallest fix: state it in the header and in the PR body as an open item, not only a BACKLOG line, and name the top session as the owner. Do not edit `web/`.

7. LOW. Cross-check. Location: D7 `list` and `revoke`, with invariants #1 and #2 and gates #2. Three findings from the other lenses (invariants #1 part 2 revoke-then-verify case, invariants #2 revoke of a used code, gates #2 the `list` line count) exist only because `revoke` and `list` exist. If finding 1 is applied, all three shrink: invariants #1 keeps only the no-`invite_id` case plus an expired code, invariants #2 and gates #2 go away. Smallest fix: decide finding 1 first, then apply those three to what is left.

DISPUTE invariants #3: partly wrong. The plan's step 2 is not new scope, and the fix is only wording; but do not add a step that runs 0012 anywhere by hand. `MIGRATE_ON_START` already applies it on the server. Keep the fix to one sentence in DATA-MOVE.md.

SAME AS gates #5 is not mine; no other overlap with scope.

6. LOW. Location: D11, `docs/project.md` edits: ports, `deploy/homeserver/`, Style line, never-mounted list, `make admin` comment, Databases sentence, U1 wording, U6 sentence. That is eight edits in one file, each tied to a change in this feature, so none is a drive-by. Only the Databases sentence (round-1 scope DISPUTE) is borderline: it records a fact that becomes true only after the user moves the data. Smallest fix: phrase it as "after `deploy/homeserver/DATA-MOVE.md`" so it is not stated before the move happens. Already worded that way in D11; keep it.

## Decisions round 2

Each claim was checked against the code (`email_auth.go` verify and `errBadCode`, `respond.go` `decodeJSON`/`jsonErrorMessage`, `cli_test.go` uuid names, `scratchDB` in `migrate_0003_test.go`, `migrationsUpTo` in `migrate_copy_test.go`, Go's `net/http` 431 path). 15 applied, 1 applied another way, 2 rejected. None is Stop-and-ask.

### invariants

1. **Applied.** G10 (g): a signup row with no `invite_id`, and revoke-then-verify; both the bad-code 400 and no user. D7 Verify already refuses both.
2. **Applied.** `Revoke` only touches an open code; unknown, used, expired or already revoked is `ErrNotFound`, and the CLI says "no open invite with that id". G12 has the used-code case.
3. **Applied.** DATA-MOVE step 2: the Mac's newest migration must not be newer than the image's; the dump is restored as is and `MIGRATE_ON_START` applies 0012. No hand-run migration, per the scope DISPUTE.
4. **Applied.** G12 finds lines by the created id, never totals. The web form gap is an open item in the header, D11's PR body line and Out of scope, owned by the top session.

DISPUTE scope #1: accepted (see scope #1). DISPUTE scope #2: noted; scope #2 is rejected on its own merits.

### gates

1. **Applied.** G6 uses a raw `net.Dial`, a 40 KiB header, and reads only the status line. Checked: Go reads `MaxHeaderBytes + 4096`, writes the 431, then `closeWriteAndWait`.
2. **Applied.** As invariants #4: one line holding the created id; unknown id is a fresh uuid.
3. **Applied.** The G1 guard scan skips comment lines, so a "never read" comment cannot fail it.
4. **Applied another way.** The body is `{"email":"` plus padding, and the guard also asserts the message `body is too large`. Checked: with no cap, the unterminated string still gives 400 `invalid_json` ("malformed JSON: unexpected EOF"), so the prefix alone would guard nothing.
5. **Applied.** G13 runs on `scratchDB(t)`, migrates to 0011, inserts an `auth_emails` row, and checks it survives up, down, up.
6. **Applied.** Marked *guard*: G3 `RateLimitOff`, G7 unset `PUBLIC_URL`, unset or blank `TRUSTED_PROXIES`, unset or `open` `SIGNUP`.
7. **Applied.** Same as invariants #1 and #2.

### scope

1. **Rejected.** `revoke` is the only way to stop a leaked code before 7 days end; U6 counts a revoked code as expired. `list` lets the owner see which codes are open, never the codes. `create` now also prints the id.
2. **Rejected.** The reading rule is three character swaps and one test line. Codes go person to person and may be typed by hand; the alphabet has no `O`, `I` or `L`, so the swaps cost no entropy.
3. **Applied.** No `--days`: a fixed 7-day life, set by the database clock in `Invites.Create(ctx, hash)`. A per-code life goes to BACKLOG.
4. **Applied.** D7 Verify says why `invite_id` is required: verify's body has no invite code.
5. **Applied.** As invariants #4.
6. **Applied.** D11 already says "after `DATA-MOVE.md`"; no edit.
7. **Applied.** #1 was decided first (kept), so invariants #1, #2 and gates #2 apply in full.

## Review round 3

Three fresh graders, on the round-2 changes only. Two low findings, nothing high or medium, so grading stops (no cross-check needed for two lows).

### invariants

Round-2 invariants findings 1 to 4: each fix landed in the plan (G10 (g) both refusals; `Revoke` returns `ErrNotFound` for unknown, used, expired or revoked, with the G12 used-code case; DATA-MOVE step 2 as one sentence; G12 finds lines by the created id, and the web-form gap is in the header). Checked against `authVerify` and `checkCode` in `gateway/internal/api/email_auth.go`: an `errBadCode` return inside `InTx` rolls the user, login and token back and `badCode` writes the one 400, so D7 Verify and G10 (c), (g) hold.

1. LOW. Location: G10 (a), D7 `Invites.Create`. The gate needs an "expired code", but `Create(ctx, hash)` fixes the life at 7 days by the database clock, and the plan does not say how a test makes an expired one. A builder may skip the case or fake the clock, so the invariant "expired gets the one 403" has no gate. Smallest fix: say G10 (a) expires a code with `UPDATE invite_codes SET expires_at = now() - interval '1 second'` on the test pool (or `Revoke`, which sets `expires_at = now()`), and keeps it distinct from the used case.

### gates

Round-2 gates findings 1 to 7: each fix landed as decided. Checked against code: G6 (40960 > 32768 + 4096, so the 431 path leaves little unread), G5 chunked (`decodeJSON` wraps `http.MaxBytesReader`, `jsonErrorMessage` gives "body is too large" for `*http.MaxBytesError`), G12 (uuid names as in `TestCLI`), G13 (`scratchDB` makes its own database; `migrationsUpTo` copies migrations up to a version), G10 (g) (fails today: no `invite_id` check exists).

1. LOW. Location: G5, "One declaring 1048576 bytes of `{` gets a 400, not a 413". `decodeJSON` already caps at `maxBodyBytes` and fails at byte 2 on `{{`, so this passes today and is not marked *guard*. It shares a bullet with the failing 2097152 case, the same class as round-2 gates #6. Fix: mark it *guard*.

### scope

Checked the `## Decisions round 2` changes against `## Review round 2`. All landed in the plan text. No new findings.

- Scope #3 (no `--days`): D7 CLI says `invite create` has no flags; Out of scope item 2 holds the per-code life; grep finds no other `--days`.
- Scope #4 (why `invite_id` is required): D7 Verify has the sentence.
- Scope #5 (web form gap): the header carries the open item, owned by the top session; D11 and Out of scope item 1 repeat it; `web/` is not edited.
- Scope #1 and #2 rejected with reasons; G11 and G12 match the kept shape (`list`, `revoke`, the reading rule).
- Added gates (G10 g, G12 used-code case, G13 on `scratchDB`) test behavior already in the design and add no files outside the allowed list.

Findings: 0.

## Decisions round 3

Decided by the main session (two lows, nothing to weigh).

- invariants #1 **Applied.** G10 (a) makes the expired code with `UPDATE invite_codes SET expires_at = now() - interval '1 second'` on the test pool, distinct from the used code (used through a real verify) and the revoked one (G10 g).
- gates #1 **Applied.** G5's 1048576-byte case is marked *guard*.
- scope: no findings.
