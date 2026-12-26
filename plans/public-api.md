# public-api

_Status: draft 2026-12-25. Risk: high._

Asked by the user, 2026-12-25, through the top session. On access: "no make an open api for everybody, make it secure, make no mistake". On data: "the data should be living in the server now". The `mobile-app` session (owns `mobile/`) calls the existing routes; no route shape changes here.

## Goal

1. The gateway trusts any `RemoteAddr`, so behind an edge every caller looks the same. Per-IP limits need the real client, read safely.
2. Anyone online can call the five `/v1/auth/` routes and `POST /v1/demo/start`. Only the 4-hash cap and per-account limits stop floods and guessing.
3. Header size uses Go's 1 MiB default. Bodies are capped only inside `decodeJSON`. The server is built inline, so none of this can be tested.
4. No security headers. Over HTTPS, browsers need HSTS.
5. The OAuth redirect URLs default to `http://localhost:8080`. A public host needs them on its HTTPS origin.
6. Open sign-up on a public host lets anyone make an account. With `PLANNER=claude`, each account costs money.
7. Nothing deploys this on homeserver: no stack file, no worker image, no runbook for the edge or the data move.

**Done when** G1–G10 pass. `deploy/homeserver/` holds the stack, the `Caddyfile` and three runbooks. Verify passes. Q6 and Q7 are answered.

## Design

### D1 Client IP (`internal/api/clientip.go`)
`clientKey(r *http.Request, trusted []netip.Prefix) string`, with `net/netip`. Peer = `RemoteAddr`, unmapped, zone dropped. Untrusted peer: the peer is the client, and `X-Forwarded-For` is ignored. Trusted peer: join every `X-Forwarded-For` line in order, then walk the entries right to left. Each entry is an `Addr`, or an `AddrPort` (port dropped). The first entry outside `trusted` is the client. An entry that does not parse ends the walk: the client is the last trusted address seen. If every entry is trusted, the client is the leftmost one. That happens with a LAN caller through the router's hairpin; it cannot forge, because Caddy replaces the header (U2). Key: IPv4 as text. IPv6 as its `/64` prefix, because one host often owns a whole /64. `api.Config.TrustedProxies` nil means `DefaultTrustedProxies`: `127.0.0.0/8, ::1/128, 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, fc00::/7`. That is safe because every published port is on 127.0.0.1: only local processes and stack containers reach the gateway. Docker's proxy shows the edge as the bridge gateway, which is an RFC1918 address. `X-Forwarded-Proto` is never read: every URL comes from config. A client IP is never logged.

### D2 Per-IP limits (`internal/api/ratelimit.go`)
A local token bucket, about 60 lines, no new dependency. `newLimiter(burst int, every time.Duration, maxKeys int, now func() time.Time)`. `allow(key) (ok bool, retry time.Duration)`. A mutex guards a map of key → (tokens, last). `rateGroups` maps each pattern to its group:

- `auth`: the five `authPatterns`, sharing one bucket per IP. Burst 10, one token back every 30 s.
- `demo`: `POST /v1/demo/start`. Burst 3, one token back every 20 min.

Each group's map holds at most 100000 keys. When the map is full, buckets that have refilled are swept. If it is still full, the request gets a 429 and one `slog.Warn("rate limit keys full", "group", g)` line, with no key.

`s.limited(pattern, h)` wraps the handler when it is registered. `handleAuth` and `mountDemo` call it, so this is the one place limits are applied. Being over the limit means a 429 with `Retry-After` set to the whole seconds until the next token (at least 1). It comes before the body is read, Mail is checked or a hash slot is taken. An auth 429 has the same bytes as the existing `takeSlot` body (`rate_limited`), so the auth answers stay one body each. A demo 429 has `rate_limited` with "Too many demo starts from here. Try again later."

`newServer` builds the limiters unless `Config.RateLimitOff`. That flag is for tests only, and `cmd/gateway` never sets it. The existing test helpers that go past the bursts (`newAuthEnv`, `newDemoServer`, the dead server in `TestEmailAuthLogs`) set it. A `Server` with no limiters (the bare `&Server{}` in `TestHandleAuthOnlyFive`) limits nothing.

### D3 Sizes and timeouts
In `cmd/gateway/main.go`, `newHTTPServer(addr string, h http.Handler) *http.Server`, used by `run()`. It keeps the four timeouts (5/15/30/60 s) and adds `MaxHeaderBytes: 32 << 10`. In `internal/api/edge.go`, `withEdge(cfg Config, next)`. It answers 413 `too_large` when `ContentLength > maxBodyBytes`, before routing. Otherwise it wraps `r.Body` in `http.MaxBytesReader(w, r.Body, maxBodyBytes)`. `NewServerWithConfig` becomes `withMiddleware(withEdge(cfg, withCORS(...)))`. `withMiddleware` keeps its signature, which the existing tests use.

### D4 Headers (`withEdge`)
These are set on every response, before `next` runs, so a 413, a 429, a 404, a preflight and a recovered panic all carry them: `X-Content-Type-Options: nosniff`, `Cache-Control: no-store`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`, `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'`. When `cfg.PublicURL` is set (always https, D5), also `Strict-Transport-Security: max-age=31536000`. Caddy sets HSTS too; the gateway sends it as well, as a second guard (U2). The 303 callback redirects (`ouraReturn`, the gcal twin) keep working: CSP does not apply to a redirect, and they already set `no-store`.

### D5 `PUBLIC_URL`
`loadPublicURL` in `main.go`, called from `loadConfig`. The value must be exactly `https://host[:port]`: no userinfo, path, query or fragment. Host is `[a-z0-9.-]+`, port is 1–5 digits. A bad value stops the gateway and the CLI, naming `PUBLIC_URL`. When it is set, the unset `OURA_REDIRECT_URL` and `GCAL_REDIRECT_URL` default to `PUBLIC_URL + /v1/oauth/oura/callback` and `PUBLIC_URL + /v1/oauth/gcal/callback`. A set value on another origin stops the gateway, naming that setting. When it is unset, nothing changes. It is passed on as `api.Config.PublicURL`.

### D6 CORS: no change (pushes back on the brief's item 6)
A native app sends no `Origin`, so the phone needs no CORS. Opening `CORS_ORIGINS` or `WEB_APP_URL` to public origins is a Security Stop-and-ask item that nothing in the goal needs. The only change is the "until TLS" comment in `loadCORSOrigins`. A public web app goes to BACKLOG.

### D7 `SIGNUP`
`SIGNUP` unset or `open` means open. `closed` means closed. Anything else stops the gateway, naming `SIGNUP`. This becomes `api.Config.SignupClosed`, and the zero value stays open. When closed, `authSignup` answers one fixed 403 `signup_closed` ("Sign-up is closed on this server. Ask its owner for an invite.") as its first step. That comes before the body is read, so every caller gets the same bytes and no mail is sent. Invites use the existing CLI (`user create`, `user set-email`), then Forgot password. Verify, login, forgot and reset are unchanged. The homeserver compose sets `SIGNUP: ${SIGNUP:-closed}` (U3).

### D8 Demo
On, on the server (U4). The compose mounts `/data/clients/sleep-planner/demo:/demo:ro` on the gateway and sets `DEMO_SNAPSHOT: /demo/snapshot.jsonl`. A missing or bad file still means the demo is off (`loadDemo`, unchanged). The snapshot is the user's real data, time-shifted, so two guards stand between it and floods: the D2 `demo` limit (burst 3, then one every 20 min per IP) and the 20-live cap. The gateway image runs as distroless `nonroot` (uid 65532), so DEPLOY.md installs the folder `0755` and the file `0644`. `/data/clients` is apps-only above that.

### D9 Stack (`deploy/homeserver/compose.yaml`, from `~/templates/client-compose.yaml`)
`name: sleep-planner`. Three services, each with `restart: unless-stopped`, `mem_limit` and `cpus`, and no `env_file` (each env var is listed by name):

- `gateway`: build context `../..`, `gateway/Dockerfile`. Port `"127.0.0.1:${GATEWAY_PORT:-18471}:8080"`. Env: `DATABASE_URL`, `MIGRATE_ON_START: "true"`, `PUBLIC_URL: ${PUBLIC_URL:?...}`, `SIGNUP: ${SIGNUP:-closed}`, `TRUSTED_PROXIES`, `TOKEN_ENC_KEY`, `OURA_CLIENT_ID/SECRET`, `GCAL_CLIENT_ID/SECRET`, the five `SMTP_*`, `PLAN_AT_LOCAL`, `LOG_LEVEL`, `DEMO_SNAPSHOT: /demo/snapshot.jsonl`. One volume, `/data/clients/sleep-planner/demo:/demo:ro`. 256m, 0.5.
- `worker`: new `worker/Dockerfile`. `python:3.14-slim`, `pip install --no-cache-dir --only-binary=:all: -r worker/requirements.txt`. It copies `worker/sleepworker`, `worker/rules`, `data/research` and `docs/label-spec.md` into `/app` (`REPO_ROOT` resolves to `/app`), runs as a non-root `USER`, and has `CMD ["python","-m","sleepworker","run"]`. Env: `DATABASE_URL`, `PLAN_AT_LOCAL`, `PLANNER: ${PLANNER:-none}`, `PLANNER_MODEL`, `PLANNER_BATCH`, `ANTHROPIC_API_KEY: ${ANTHROPIC_API_KEY:-}`. `depends_on`: db healthy, gateway started. A pass before the migrations exist fails and the loop goes on (`__main__.main`). 1g, 1.0.
- `db`: `postgres:16-alpine` (same major as today). User `sleep`, database `sleep_planner`, `${DB_PASSWORD:?...}`. Data at `/data/clients/sleep-planner/pg`. Labels `backup.postgres: "true"` and `backup.postgres.user: sleep`. A `pg_isready` healthcheck. No ports. 512m, 0.5.

No `llm` network. `deploy/homeserver/root-compose.example.yaml` is the stack root's `compose.yaml`: `name: sleep-planner` plus `include: [{path: deploy/homeserver/compose.yaml, env_file: .env}]`. The repo never tracks a root `compose.yaml`, because it would clash with the stack's untracked one on `git checkout`.

### D10 Runbooks (`deploy/homeserver/`)
- `EDGE.md` (U2): Caddy on the homeserver host, a system package run by failingengine (not a client stack), on `<name>.duckdns.org`. The steps, in order:
  1. Sign up at DuckDNS and pick the name.
  2. A root-only updater: a root cron job runs `curl` to DuckDNS's update URL every 5 min. The token sits in a root `0600` file, never in the repo or a log line (`curl -s -o /dev/null`).
  3. CGNAT check: the router's WAN IP must equal the public IP (`curl` an IP echo service from homeserver). If they differ, port forwarding cannot work: stop and tell the user.
  4. On the router, forward TCP 80 and 443 to homeserver.
  5. `sudo ufw allow 80/tcp` and `443/tcp`. Docker goes around ufw, but every Docker port is on 127.0.0.1, so only Caddy answers.
  6. `sudo apt install caddy`.
  7. Install `deploy/homeserver/Caddyfile` as `/etc/caddy/Caddyfile`, with the `PUBLIC_HOST` placeholder replaced by the DuckDNS name. Its one site block: `header Strict-Transport-Security "max-age=31536000"` and `reverse_proxy 127.0.0.1:18471`. Stock Caddy gets the Let's Encrypt cert itself over HTTP-01 or TLS-ALPN-01 (no DNS plugin) and redirects http to https.
  8. `sudo systemctl reload caddy`.
  9. The outside checks (below).

  Caddy's `reverse_proxy` ignores an incoming `X-Forwarded-For` from a peer not in its `trusted_proxies` (none are set) and sets the header to the real client IP. This is from Caddy's docs. At build time it is checked against `caddy version` and the docs for that version; the 12-forged-header check proves it on the real host. Tailscale Funnel and Cloudflare Tunnel get one line: considered, not chosen.
- `DEPLOY.md`: the stack at `/home/apps/stacks/sleep-planner` as a git checkout. Copy the root `compose.yaml` and write `.env` with `PUBLIC_URL=https://<name>.duckdns.org`. Copy `TOKEN_ENC_KEY` from the Mac, so the sealed tokens still open. Set SMTP. Copy the Mac's `demo/snapshot.jsonl` to `/data/clients/sleep-planner/demo/` (`install -d -m 0755`, `install -m 0644`); the user runs this. Register the new redirect URIs at Oura and Google. Invite people with `user create` and `user set-email`, then Forgot password. Run `sudo deploy-app sleep-planner <ref>`. Then check from outside:
  - `curl -sI <PUBLIC_URL>/healthz`: 200, HSTS and the D4 headers.
  - `curl -sI http://<name>.duckdns.org/healthz`: a redirect to https, never the API over http.
  - `GET /v1/demo` gives `{"available":true}`.
  - 12 `POST /v1/auth/login` calls, each with a different forged `X-Forwarded-For`: the 11th and 12th must be 429.
  - One more login from a second network (a phone on mobile data) must not be 429. This proves the edge keys by the real client and not one shared address.
- `DATA-MOVE.md`:
  1. Stop the Mac's gateway and worker for good. Two copies refreshing the same Oura tokens would break one.
  2. Check both sides are on the same newest migration.
  3. On the Mac, run `pg_dump -Fc --no-owner --no-acl`, then `scp` the dump.
  4. As failingengine, run `docker compose up -d db` in the stack folder, then `pg_restore --no-owner --no-acl` into it, all before the first `deploy-app` starts the gateway.
  5. Run `rowcounts.sql` (one count per table) on both sides and compare.
  6. The Mac's data stays, and deleting it is the user's call.

  Agents never read `sleep_planner`.

### D11 Docs
- `.env.example`: `PUBLIC_URL`, `TRUSTED_PROXIES`, `SIGNUP`, and `HTTP_ADDR=127.0.0.1:18470` on homeserver, since 8080 there is the LLM. The code default stays 8080.
- `docs/architecture.md` Gateway: D1–D5 and D7.
- `docs/project.md`: the ports, `deploy/homeserver/`, a Style line for `s.limited` and `withEdge`, and U1's invariant wording (plus Q7's, once answered).
- `README.md` deploy section, `BACKLOG.md`, `handoff.md`.

## Invariants this keeps

- Request logs: method, pattern, status, duration. No client IP is ever added (G8).
- `/v1/auth/` sends no account signal. The limit's 429 is decided before the email is read, with the same bytes as the hash-slot 429. Closed signup is one 403 for everyone (the reword of "send one mail either way" waits on Q7).
- At most 4 hashes at once: unchanged. Password reset revokes other tokens: unchanged.
- Demo users are never sent to a model; demo clean-up after 24 h, and no other user is deleted by time: both unchanged. The demo is on on the server (U4), behind the per-IP limit and the 20-live cap.
- OAuth tokens are sealed and never logged. `TOKEN_ENC_KEY` is only in the gateway's env.
- Unknown JSON fields get a 400. Bodies over 1 MiB were already refused; a declared size over it is now a 413.
- Every port is published on 127.0.0.1 only (G9). The "until TLS" sentence becomes U1's approved wording.
- Missing values stay null; timestamps stay UTC: untouched.

## Gates

All are unit tests unless marked. Each fails today on a value, with compile-only stubs (a stub returns "", allows everything, or leaves a field zero).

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

  `2001:db8:1:2:aaaa::1` and `2001:db8:1:2:bbbb::9` both give `2001:db8:1:2::/64`. With trusted `[192.0.2.0/24]`, `127.0.0.1:1` plus `X-Forwarded-For: 198.51.100.7` gives `127.0.0.1`.
- **G2** `internal/api/ratelimit_test.go`, fake clock, `newLimiter(10, 30s, 100000)`:
  - Calls 1–10 are ok. Call 11 is denied with retry 30 s. Another key is ok.
  - At +29 s it is denied, retry 1 s. At +30 s one call is ok, the next is denied.
  - With `maxKeys` 2, keys a and b each use one token, then c is denied. At +30 s c is ok, and the map holds ≤ 2 keys.
  - Demo: `newLimiter(3, 20m, …)`: the 4th call is denied with retry 1200 s.
- **G3** `internal/api/ratelimit_http_test.go`, `store.New(nil)`, never queried. Calls come from `127.0.0.1` with `X-Forwarded-For`:
  - 10 empty-body POSTs, 2 to each auth route, from `198.51.100.1`: each is a 400.
  - The 11th is a 429. Its body bytes equal the `takeSlot` 429 body, and `Retry-After` is an integer from 1 to 30.
  - From `198.51.100.2`: a 400.
  - Demo from `198.51.100.3`, with `Demo` nil: three 503s, then a 429 with `Retry-After` from 1 to 1200.
  - With `RateLimitOff`, 12 auth POSTs give 12 × 400.
- **G4** `internal/api/edge_test.go`: the five D4 headers, with exact values, on a 200 (`GET /v1/demo`), a 404 (`GET /nope`), the G3 429, a 413 and a CORS preflight 204. HSTS is `max-age=31536000` with `PublicURL: "https://x.example"`, and absent with `Config{}`.
- **G5** `internal/api/edge_test.go`: a POST to `/v1/auth/login` declaring `Content-Length: 2097152` gets a 413 with code `too_large`. One declaring 1048576 bytes of `{` gets a 400, not a 413.
- **G6** `cmd/gateway/server_test.go`: `newHTTPServer` has `MaxHeaderBytes` 32768, `ReadHeaderTimeout` 5 s, `ReadTimeout` 15 s, `WriteTimeout` 30 s and `IdleTimeout` 60 s. On a live listener, a 64 KiB header gets a 431.
- **G7** `cmd/gateway/public_config_test.go`:
  - `PUBLIC_URL=https://sleep.example.net` gives the Oura and Google redirects `https://sleep.example.net/v1/oauth/{oura,gcal}/callback`, and `apiConfig(c).PublicURL` equals it.
  - Each of these is refused with an error naming `PUBLIC_URL`: `http://sleep.example.net`, `https://sleep.example.net/`, `…/x`, `https://u@sleep.example.net`, `…?q=1`, `*`, `https://`.
  - An explicit `OURA_REDIRECT_URL=http://localhost:8080/…` gives an error naming it. The same origin given explicitly is ok.
  - With `PUBLIC_URL` unset, both defaults stay `http://localhost:8080/…`.
  - `TRUSTED_PROXIES="10.0.0.0/8, 127.0.0.1/32"` gives 2 prefixes. `bogus` gives an error naming it.
  - `SIGNUP`: unset or `open` gives false, `closed` gives true, `maybe` gives an error naming it.
  - `apiConfig(c).RateLimitOff` is false.
  - The new settings are in `configEnv`.
- **G8** `internal/api/log_ids_test.go`, extended. On one server, requests from `127.0.0.1:1` with `X-Forwarded-For: 203.0.113.77`: 1 × 200, 1 × 404, 11 auth posts and 1 × 413. That gives exactly 14 request lines, and exactly 1 of them has status 429. No line holds `203.0.113.77` or `127.0.0.1`. A `maxKeys` 1 limiter that fills writes 1 warning line with no key in it.
- **G9** `cmd/gateway/compose_test.go`, extended, a line scan of `deploy/homeserver/compose.yaml`:
  - Services: exactly `gateway`, `worker`, `db`.
  - 1 port item, `127.0.0.1:${GATEWAY_PORT:-18471}:8080`. `db` has no `ports:`.
  - Each service has `mem_limit:` and `cpus:`.
  - `db` has `backup.postgres: "true"` and `backup.postgres.user:`.
  - Every `/data/` path starts with `/data/clients/sleep-planner/`. The gateway's only volume is `/data/clients/sleep-planner/demo:/demo:ro`, and its block has `DEMO_SNAPSHOT: /demo/snapshot.jsonl`.
  - `deploy/homeserver/Caddyfile` has `reverse_proxy 127.0.0.1:18471`, `Strict-Transport-Security "max-age=31536000"` and no `trusted_proxies`.
  - No `env_file`, `network_mode` or `llm` anywhere.
  - The gateway block has no `ANTHROPIC`. The worker block has no `SMTP_`, `TOKEN_ENC_KEY` or `_SECRET`.
  - The lines `SIGNUP: ${SIGNUP:-closed}` and `PLANNER: ${PLANNER:-none}` are present.
  - `worker/Dockerfile` has `FROM python:3.14-slim`, `--only-binary=:all:` and a `USER`.
  - `root-compose.example.yaml` names `deploy/homeserver/compose.yaml` and `env_file: .env`.
  - Today it fails because these files do not exist yet.
- **G10** database test, `internal/api/signup_closed_test.go`, with `SignupClosed`. A known email (`storeUser` + `setEmail`), an unknown email and the body `{` each get a 403 with identical bytes and code `signup_closed`. Zero mails are sent and zero `auth_emails` rows exist for either email. A forgot for the known email still gives a 202 and 1 mail.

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

## Out of scope (to `BACKLOG.md`)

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
- **U3 Sign-up: invite only.** The option the user picked said: "Signup route answers 'closed' to everyone. You add a person with the CLI (user create, set-email), they set a password with Forgot password. Server starts with PLANNER=none." `SIGNUP=closed` by default in the homeserver compose; `PLANNER` none on the server at first (D7, D9). Because the user chose that behavior, the auth invariant gains, in the same pull request: "With `SIGNUP=closed`, signup answers one 403 to every caller and sends no mail." Still no account signal. Named in the pull request.
- **U4 Demo: on, on the public server.** The snapshot is mounted read only (D8).
- **U5 Worker image `python:3.14-slim`: approved** (D9).

## Open questions

Not a code blocker.

- **Q6 `~/SERVER.md`** says "the sleep planner's real Oura data stays on the Mac". The user's words say to move it. The user should confirm and update that line; agents cannot edit it.
