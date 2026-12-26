# public-web

_Status: draft 2026-12-26. Risk: high._

Asked by the user, 2026-12-26, through the top session: "I plan to run this as an ec2 instance, normally fe and be can be on the instance, but the phone app might not be able to be there" and "EC2 replaces homeserver. I start the build for EC2. Real data goes there, not to homeserver". The EC2 stack, guide and data move are the next task.

## Goal

1. A production build of `web/` calls `http://127.0.0.1:8080`: on a public host, the visitor's own machine.
2. Nothing serves `web/dist`. The gateway answers `/` with a JSON 404 and a CSP that blocks any page.
3. `WEB_APP_URL` takes only local origins, so public Oura and Google callbacks end in raw JSON.
4. With `SIGNUP=invite`, neither sign-up form can make an account: no invite field. The 429 text says "a few seconds" when the wait can be 20 minutes.

**Done when** G1–G8, B1 and B2 pass, verify exits 0, U1–U3 are answered, and the docs and `handoff.md` are updated (D6).

## Design

### D1 The gateway serves the page (goal 2)
One origin for page and API. Caddy serving files would put the path split and the CSP in a config no test runs. Two origins would need public CORS. With the gateway serving, Caddy stays one `reverse_proxy` line and `make test-full` covers it.

New `gateway/internal/api/page.go`, standard library only:
- `LoadPage(dir string) (*Page, error)` reads the build **into memory at start**: `index.html` and each entry of `assets/`. `""` gives nil, nil. Dot names are skipped. Anything else must be a regular file by `Lstat` (no symlink, no folder) ending `.js` or `.css`. If not, or if `index.html` or every asset is missing: an error naming the file. No request touches the disk, so traversal, symlinks, dotfiles and listings reach nothing.
- `mountPage()`, only when `Config.Page` is set: `GET /{$}` and `GET /assets/{file}` (a map lookup); Go's `GET` also answers HEAD. All else (other methods, unknown `/v1` paths) still falls to `/`, the JSON 404. An unknown asset writes that same 404. The page routes by `#/`, so it needs no other path.
- A fixed type table (distroless has no mime table): `text/html`, `text/javascript`, `text/css`, each `; charset=utf-8`.
- `withEdge` is unchanged, so API answers keep their bytes and headers. The page handlers override only:
  - CSP: `default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`. Checked on `web/dist`: one external module script, one stylesheet, no `url(`, no `data:`. React sets `style` props through the DOM, which CSP allows; forms submit by `fetch`; `img-src` is for the browser's favicon request.
  - `Cache-Control` on assets: `public, max-age=31536000, immutable` (hashed names). `index.html` keeps `no-store`, so a deploy shows at once.

### D2 Settings (goals 2, 3), `cmd/gateway/main.go`
- `WEB_DIR`, optional. `loadConfig` reads only the string. `run()` calls `LoadPage` after the subcommand switch, before `MIGRATE_ON_START`, into `config.page` (`apiConfig` carries it), and stops naming `WEB_DIR` on an error. The CLI and `migrate` never open it. Unset: today's behavior.
- `loadWebAppURL(v, cors, pageOrigin)` (U2): `pageOrigin` is `PUBLIC_URL` when `WEB_DIR` is set, else `""`. Unset `WEB_APP_URL` gives `pageOrigin`. A set one must equal a non-empty `pageOrigin`, or pass today's rule. `oura.go` and `gcal.go` do not change. The return is always a setting, never from the request.
- The phone opens no consent link ("Connect it on the web page"), so consent starts and ends in one browser tab, whose `sessionStorage` still holds the sign-in.

### D3 The build (goal 1)
- `web/src/lib/api.ts`: `apiBase(v, prod = false)`. Unset gives `""` (same origin) when `prod`, else today's default. A set value keeps today's local-only rule (for `vite preview`). `web/src/config.ts` passes `import.meta.env.PROD`.
- `gateway/Dockerfile`: a `web` stage (`node:26-bookworm-slim`, U3) runs `npm ci` and `vite build`, copying by name only `package.json`, `package-lock.json`, `index.html`, `vite.config.ts`, `tsconfig.json` and `src`, so no `web/.env*` gets in and `.dockerignore` needs no edit. Today's final stage becomes `base`; `with-web` adds `/web` and `ENV WEB_DIR=/web`; the last stage is `FROM base AS api`. Both existing compose files name no target, so they still build today's image, and BuildKit skips the node stage. CI needs no change.

### D4 Invite field (goal 4)
- `signup` in `api.ts` takes optional `invite_code`, sent trimmed, left out when blank (open sign-up sends today's body). The server cleans dashes and case.
- `web/src/ui/Auth.tsx` and `mobile/src/ui/Auth.tsx`: a field "Invite code", hint "Leave it empty if you don't have one.", not required, marked wrong on code `invalid_invite` or field `invite_code`. The 403's `message` already shows as plain text.

### D5 Wait time (goal 4)
- `ApiError` gains a last `retryAfter: number | null = null`; `call` fills it when `Retry-After` is a whole number ≥ 1.
- `tooMany(seconds)` in `web/src/lib/format.ts`: "Too many tries. Wait 25 seconds, then try again."; from 120 s, minutes rounded up. Web's `message` (`common.tsx`) and the phone's copy (`words.ts`) use it when `retryAfter` is set. Else today's text: the hash-slot 429 has no header, and a cross-origin dev page cannot read it (exposing it is a CORS change).

### D6 Docs
`.env.example`, `README.md`, `docs/architecture.md`, `docs/project.md` (Stack, Style, U1), stale comments in `api.ts`, `main.go`, `server.go`, `BACKLOG.md` (drop the two done items). `handoff.md` records "EC2 replaces homeserver; real data goes there" and, for the EC2 task:
- Build `gateway/Dockerfile` with `target: with-web`. Set `PUBLIC_URL`, `SIGNUP=invite`; leave `WEB_DIR`, `WEB_APP_URL`, `CORS_ORIGINS` unset.
- Caddy: one `reverse_proxy`, no CSP or `Cache-Control` of its own; `encode gzip` for `/assets/*` only.
- Without Docker: `make build`, then `WEB_DIR=../web/dist`; a new build needs a gateway restart.

## Invariants this keeps

- A token on every API route: the two page routes are new, hold only build output and need none (U1).
- Logs: method, pattern, status, duration (G3).
- Token only in `sessionStorage`; plan text stays plain text; the CSP is a second guard.
- Reached only through the HTTPS edge; ports, CORS and proxy trust unchanged. Sign-up answers unchanged.

## Gates

*Guard* = passes today. Go stubs: `LoadPage` returns nil, nil.

- **G1** `internal/api/page_test.go`, unit; temp folder with `index.html`, `assets/app-AbC12345.js`, `.css`, `assets/.DS_Store`; `PublicURL` set:
  - `GET /` and `/?oura=connected`: 200, exact bytes, type and D1 CSP, `no-store`, `nosniff`, `no-referrer`, `DENY`, HSTS. Each asset: 200, exact bytes, type, `Cache-Control`; the same after the folder is deleted. `HEAD /` on a live server: `Content-Length` = file size, 0 body bytes.
  - *Guard:* the exact JSON 404 with the five `edgeHeaders` for `GET` `/v1/nope`, `/index.html`, `/login`, `/favicon.ico`, `/assets/`, `/assets/nope.js`, `/assets/.DS_Store`, `/assets/%2e%2e%2findex.html`, for `POST /`, and for `GET /` with `Page` nil. `GET /v1/demo` is the same with and without the page.
- **G2** same file: `LoadPage` errors naming the culprit: missing folder; no `index.html`; `index.html` a symlink; no `assets`; only a dotfile in it; `a.js.map`; `x.js` a symlink; a sub-folder.
- **G3** `log_ids_test.go`: `/?oura=connected`, the asset and `/assets/secret-name.js` give exactly 3 request lines, patterns `GET /{$}`, `GET /assets/{file}`, `GET /assets/{file}`; none holds `connected`, `AbC12345` or `secret-name`.
- **G4** `cmd/gateway/page_config_test.go`, `loadConfig()` with `PUBLIC_URL=https://x.example`, no `CORS_ORIGINS`, `WEB_DIR` a folder that does not exist:
  - `WEB_APP_URL` unset or equal to `PUBLIC_URL`: `WebAppURL` is `https://x.example`. Through `newGatewayServer`, both callbacks (not configured) give 303 to `https://x.example/?oura=not_configured` and `/?gcal=not_configured`; with `c.page` loaded from a temp folder, `GET /` is 200.
  - *Guard:* error naming `WEB_APP_URL` for `https://other.example`, `https://x.example/`, and `PUBLIC_URL`'s value with `WEB_DIR` unset; `""` when `WEB_DIR` or `PUBLIC_URL` is unset; a local value in `CORS_ORIGINS` is kept. `WEB_DIR` joins `configEnv`.
- **G5** `cmd/gateway/main_test.go`, database: the real gateway with `WEB_DIR` an empty folder exits 1 naming `WEB_DIR` (today it serves until the test's 1-minute limit). *Guard:* `user list` and `migrate` with it exit 0.
- **G6** `web/tests/build.test.ts`: Vite's `build()` on `src/config.ts` (`write: false`, library output, an `envPrefix` that hides a local `VITE_API_URL`), imported as a `data:` module: `API_BASE` is `""` (today `http://127.0.0.1:8080`). *Guard:* a full build gives only `index.html` and `assets/<name>-<hash>.js|css`; the HTML has 1 script, `src="/assets/…"`, no `<style`, `style=` or `on…=`; the CSS no `url(` or `@import`. The old `apiBase` test stays as is.
- **G7** `web/tests/api.test.ts`: `invite_code` `" abcd-efgh "` is sent as `"abcd-efgh"`; `"  "` leaves exactly `display_name`, `email`, `timezone`. `Retry-After: 25` gives `retryAfter` 25; none, `0`, `soon` give null. `time_format.test.ts`: `tooMany` of 1, 25, 119, 120, 1141 says "1 second", "25 seconds", "119 seconds", "2 minutes", "20 minutes".
- **G8** `mobile/tests/words.test.ts`: `message` of a 429 with `retryAfter` 25 is D5's exact text. By source, as screens cannot run under Node: each `Signup` has one `label="Invite code"` and passes `invite_code:` to `api.signup(`. *Guard:* web's and the phone's `message` bodies match line for line, comments aside; `invalid_invite` shows its message.

**B1 Docker:** the default build has no `/web` and no `WEB_DIR`; `--target with-web` has both and answers `GET /` with 200 HTML; both existing compose files pass `config -q` and build.

**B2 Browser** (`mcr.microsoft.com/playwright:v1.66.1-noble`): `make build`, the real gateway on `127.0.0.1:18470` with `WEB_DIR=../web/dist`, `SIGNUP=invite`, a scratch database.
- 0 `securitypolicyviolation` events; every request goes to `http://127.0.0.1:18470/`.
- Sign-up shows the field; a wrong code shows the 403 text; the 11th try says "Wait N seconds", N from 1 to 30.
- With a CLI token and a plan posted from `web/tests/fixtures/plan.json`, the day line is drawn in place, and `/?oura=connected` shows the banner.
- `make web-dev` with `VITE_API_URL` on that gateway still works.

## Assumptions

- A1 The bundle fits in memory and in the 30 s write timeout.
- A2 From 2 minutes up, minutes read better than "1200 seconds".
- A3 A production build with a local `VITE_API_URL` set on purpose keeps it; the Docker build never sees one.
- A4 A new kind of built file (image, font) is added to `LoadPage` on purpose; G6 fails first.

## Out of scope

- Hand-over to the EC2 task: `deploy/ec2/`, its guide, the data move. `deploy/homeserver/` is untouched and works as today, with no page; its runbooks and the edge path in Invariants go stale once EC2 replaces it.
- To `BACKLOG.md`: gzip in the gateway; a favicon.

## Open questions

- **U1 Invariant wording (`docs/project.md`).** After "Every API route but … needs a Bearer token (…)." add: "With `WEB_DIR` set, the gateway also serves the built web page with no token: `GET /` and `GET /assets/{file}`, only files read from that folder at start, which hold no user data (`plans/public-web.md`)." Recommended: yes.
- **U2 Where consent returns.** May the Oura and Google callbacks send the browser to `PUBLIC_URL` itself, by default when the page is served? Other public addresses stay refused; `CORS_ORIGINS` stays local only. Recommended: yes.
- **U3 Build image.** May `gateway/Dockerfile` build the page with `node:26-bookworm-slim`? Nothing of Node ships, and no package is added. Recommended: yes.
