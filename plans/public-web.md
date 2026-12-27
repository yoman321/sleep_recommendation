# public-web

_Status: frozen 2026-12-26 (three grading rounds, every finding decided). Risk: high._

Asked by the user, 2026-12-26, through the top session: "I plan to run this as an ec2 instance, normally fe and be can be on the instance, but the phone app might not be able to be there" and "EC2 replaces homeserver. I start the build for EC2. Real data goes there, not to homeserver". The EC2 stack, guide and data move are the next task.

## Goal

1. A production build of `web/` calls `http://127.0.0.1:8080`: on a public host, the visitor's own machine.
2. Nothing serves `web/dist`. The gateway answers `/` with a JSON 404 and a CSP that blocks any page.
3. `WEB_APP_URL` takes only local origins, so public Oura and Google callbacks end in raw JSON.
4. With `SIGNUP=invite`, neither sign-up form can make an account: no invite field. The 429 text says "a few seconds" when the wait can be 20 minutes.

**Done when** G1–G8, B1 and B2 pass, verify exits 0, and the docs and `handoff.md` are updated (D6).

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
- `web/src/lib/api.ts`: `apiBase(v, prod = false)`. With `prod` it is `""` (same origin) whatever `v` is: `make build` exports `.env`, so a `VITE_API_URL` meant for `make web-dev` must not end up in the page. Without `prod`, today's rule. `web/src/config.ts` passes `import.meta.env.PROD`. A built page is now tried through the gateway with `WEB_DIR`, not `vite preview` (in no make target or doc).
- `gateway/Dockerfile`: a `web` stage (`node:26-bookworm-slim`, U3) runs `npm ci` and `vite build`, copying by name only `package.json`, `package-lock.json`, `index.html`, `vite.config.ts`, `tsconfig.json` and `src`, so no `web/.env*` gets in and `.dockerignore` needs no edit. Today's final stage becomes `base`; `with-web` adds `/web` and `ENV WEB_DIR=/web`; the last stage is `FROM base AS api`. Both existing compose files name no target, so they still build today's image, and BuildKit skips the node stage. CI needs no change.

### D4 Invite field (goal 4)
- `signup` in `api.ts` takes optional `invite_code`, sent trimmed, left out when blank (open sign-up sends today's body). The server cleans dashes and case.
- `web/src/ui/Auth.tsx` and `mobile/src/ui/Auth.tsx`: a field "Invite code", hint "Leave it empty if you don't have one.", not required, marked wrong on code `invalid_invite` or field `invite_code`. The 403's `message` already shows as plain text.

### D5 Wait time (goal 4)
- `ApiError` gains a last `retryAfter: number | null = null`; `call` fills it when `Retry-After` is a whole number ≥ 1.
- `tooMany(seconds)` in `web/src/lib/format.ts`: "Too many tries. Wait 25 seconds, then try again."; from 120 s, minutes rounded up. Web's `message` (`common.tsx`) and the phone's copy (`words.ts`) use it when `retryAfter` is set. Else today's text: the hash-slot 429 has no header, and a cross-origin dev page cannot read it (exposing it is a CORS change).

### D6 Docs
`.env.example`, `README.md`, `docs/architecture.md`, `docs/project.md` (Stack, Style, U1), stale comments in `api.ts`, `main.go`, `server.go`. `BACKLOG.md`: drop the public web app line and the invite hand-over line; cut "serve `web/dist` from the gateway" from the web follow-ups; reword the phone deep-link line (callbacks now end on the web page when it is served). The pull request body shows the D1 CSP and the `apiBase` change. `handoff.md` records "EC2 replaces homeserver; real data goes there" and, for the EC2 task:
- Build `gateway/Dockerfile` with `target: with-web`. Set `PUBLIC_URL`, `SIGNUP=invite`; leave `WEB_DIR`, `WEB_APP_URL`, `CORS_ORIGINS` unset.
- Without Docker: `make build`, then `WEB_DIR=../web/dist`, with `HTTP_ADDR` on 127.0.0.1. A new build needs a gateway restart.
- The image listens on `:8080` inside: publish it on 127.0.0.1 only. The security group opens only 80 and 443 for the app.
- The HTTPS edge: one `reverse_proxy`, no CSP or `Cache-Control` of its own; `encode gzip` for `/assets/*` only. On the host or in the stack is that task's choice. The invariant says every compose file publishes only on 127.0.0.1 and names `deploy/homeserver/EDGE.md` as the edge: changing either is a Stop-and-ask.
- Also needed: worker and Postgres; backups (homeserver's nightly job read the `backup.postgres` labels; EC2 has none); the same `TOKEN_ENC_KEY` as the moved data; new redirect URIs at Oura and Google; SMTP; the phone's `EXPO_PUBLIC_API_URL`.

## Invariants this keeps

- A token on every API route: the two page routes are new, hold only build output and need none (U1).
- Logs: method, pattern, status, duration (G3).
- Token only in `sessionStorage`; plan text stays plain text; the CSP is a second guard.
- Reached only through the HTTPS edge; ports, CORS and proxy trust unchanged. Sign-up answers unchanged.

## Gates

*Guard* = passes today. Compile-only stubs: the `Page` type, `LoadPage` returning nil, nil, the fields `api.Config.Page` and `config.page`, and a `tooMany` returning `""`. No gateway a test or check starts on this machine binds 8080 (the shared LLM).

- **G1** `internal/api/page_test.go`, unit; temp folder with `index.html`, `assets/app-AbC12345.js`, `.css`, `assets/.DS_Store`; `PublicURL` set:
  - `GET /` and `/?oura=connected`: 200, exact bytes, type and D1 CSP, `no-store`, `nosniff`, `no-referrer`, `DENY`, HSTS. Each asset: 200, exact bytes, type, `Cache-Control`; the same after the folder is deleted. `HEAD /` on a live server: `Content-Length` = file size, 0 body bytes.
  - *Guard:* the exact JSON 404 with the five `edgeHeaders` for `GET` `/v1/nope`, `/index.html`, `/login`, `/favicon.ico`, `/assets/`, `/assets/nope.js`, `/assets/.DS_Store`, `/assets/%2e%2e%2findex.html`, for `POST /`, and for `GET /` with `Page` nil. `GET /v1/demo` is the same with and without the page.
- **G2** same file: `LoadPage` errors naming the culprit: missing folder; no `index.html`; `index.html` a symlink; no `assets`; only a dotfile in it; `a.js.map`; `x.js` a symlink; a sub-folder.
- **G3** `log_ids_test.go`: `/?oura=connected`, the asset and `/assets/secret-name.js` give exactly 3 request lines, patterns `GET /{$}`, `GET /assets/{file}`, `GET /assets/{file}`; none holds `connected`, `AbC12345` or `secret-name`.
- **G4** `cmd/gateway/page_config_test.go`, `loadConfig()` with `PUBLIC_URL=https://x.example`, no `CORS_ORIGINS`, `WEB_DIR` a folder that does not exist:
  - `WEB_APP_URL` unset or equal to `PUBLIC_URL`: `WebAppURL` is `https://x.example`. Through `newGatewayServer`, both callbacks (not configured) give 303 to `https://x.example/?oura=not_configured` and `/?gcal=not_configured`; with `c.page` loaded from a temp folder, `GET /` is 200.
  - *Guard:* error naming `WEB_APP_URL` for `https://other.example`, `https://x.example/`, and `PUBLIC_URL`'s value with `WEB_DIR` unset; `""` when `WEB_DIR` or `PUBLIC_URL` is unset; a local value in `CORS_ORIGINS` is kept. `WEB_DIR` joins `configEnv`.
- **G5** `cmd/gateway/main_test.go`, database, the real gateway as a child process:
  - `WEB_DIR` an empty folder, `HTTP_ADDR=127.0.0.1:0`: exits 1, with a JSON log line on stdout naming `WEB_DIR` (today it serves until the test's 1-minute limit).
  - `WEB_DIR` a good temp folder, `HTTP_ADDR` a free 127.0.0.1 port (listen on `:0`, read it, close): polled until it answers, `GET /` is 200 with the file's exact bytes (today 404); then the child is stopped.
  - *Guard:* `user list`, and `migrate` with `MIGRATIONS_DIR=../../../db/migrations`, exit 0 with the empty folder.
- **G6** `web/tests/build.test.ts`: Vite's `build()` on `src/config.ts` (`write: false`, library output, `define` setting `import.meta.env.VITE_API_URL` to `http://localhost:18080`), imported as a `data:` module: `API_BASE` is `""` (today `http://localhost:18080`). *Guard:* `web/public` is missing or empty (Vite copies it only when it writes, so the next check cannot see it); a full build gives only `index.html` and `assets/<name>-<hash>.js|css`; the HTML has 1 script, `src="/assets/…"`, no `<style`, `style=` or `on…=`; the CSS no `url(` or `@import`. The old `apiBase` test stays as is.
- **G7** `web/tests/api.test.ts`: `apiBase(v, true)` is `""` for `undefined`, `http://localhost:18080` and `https://example.com`. `invite_code` `" abcd-efgh "` is sent as `"abcd-efgh"`; `"  "` leaves exactly `display_name`, `email`, `timezone`. `Retry-After: 25` gives `retryAfter` 25; none, `0`, `soon` give null. `time_format.test.ts`: `tooMany` of 1, 25, 119, 120, 1141 says "1 second", "25 seconds", "119 seconds", "2 minutes", "20 minutes".
- **G8** `mobile/tests/words.test.ts`: `message` of a 429 with `retryAfter` 25 is D5's exact text. By source, as screens cannot run under Node: each `Signup` has one `label="Invite code"` field; its `value`, its `onChange` setter and `invite_code:` in `api.signup(` use the same `useState` pair; its `error=` names `invalid_invite` and `invite_code`; web's has `required={false}`. *Guard:* web's and the phone's `message` bodies match line for line, comments aside; `invalid_invite` shows its message.

**B1 Docker:** the default build has no `/web` and no `WEB_DIR`; `--target with-web` has both and answers `GET /` with 200 HTML; both existing compose files pass `config -q` and build. Containers publish on `127.0.0.1:18472`, never with host networking.

**B2 Browser** (`mcr.microsoft.com/playwright:v1.66.1-noble`): `make build`, the real gateway on `127.0.0.1:18470` with `WEB_DIR=../web/dist`, `SIGNUP=invite`, `CORS_ORIGINS=http://localhost:5173`, no SMTP, a scratch database.
- 0 `securitypolicyviolation` events; every request goes to `http://127.0.0.1:18470/`.
- Sign-up shows the field; a wrong code shows the 403 text; a real code from `gateway invite create` gets past it to the 503 "Email codes are not set up" text; the 11th try says "Wait N seconds", N from 1 to 30.
- Signed in: make a user and token with the CLI; with that token, `PUT /v1/users/{userID}` `display_name`, `timezone` `America/Toronto` and `settings` `{"onboarding_step":"done"}` (PUT replaces the user, and without the step the page shows onboarding); a Playwright init script puts the token and user id in `sessionStorage` (`TOKEN_KEY`, `USER_KEY`) before the page loads. Then, with `web/tests/fixtures/plan.json` posted as night 2026-12-15 and the browser clock fixed at 2026-12-14 15:00 Toronto, the day line is drawn in place, and `/?oura=connected` shows the banner.
- `make web-dev` with `VITE_API_URL` on that gateway still works.

## Assumptions

- A1 The bundle fits in memory and in the 30 s write timeout.
- A2 From 2 minutes up, minutes read better than "1200 seconds".
- A3 A new kind of built file (image, font) is added to `LoadPage` on purpose; G6 fails first.

## Out of scope

- Hand-over to the EC2 task: `deploy/ec2/`, its guide, the data move. `deploy/homeserver/` is untouched and works as today, with no page; its runbooks and the edge path in Invariants go stale once EC2 replaces it.
- To `BACKLOG.md`: gzip in the gateway; a favicon.

## Open questions

None open. The user's answers, 2026-12-26, passed on by the main session: **U1 yes**, wording as below. They were told that page and API share one address, that anyone can load the sign-in page, that only the built `.js` and `.css` are served, and that all data still needs a token. **U2 yes**, "PUBLIC_URL only". **U3 yes**.

- **U1 Invariant wording (`docs/project.md`).** After "Every API route but … needs a Bearer token (…)." add: "With `WEB_DIR` set, the gateway also serves the built web page with no token: `GET /` and `GET /assets/{file}`, only files read from that folder at start, which hold no user data (`plans/public-web.md`)." Recommended: yes.
- **U2 Where consent returns.** May the Oura and Google callbacks send the browser to `PUBLIC_URL` itself, by default when the page is served? Other public addresses stay refused; `CORS_ORIGINS` stays local only. Recommended: yes.
- **U3 Build image.** May `gateway/Dockerfile` build the page with `node:26-bookworm-slim`? Nothing of Node ships, and no package is added. Recommended: yes.

## Build notes

Choices made while building, 2026-12-26.

1. D3 says BuildKit skips the node stage for the default image. True for both compose files (Compose 2.40 builds with BuildKit; no `npm ci` in either log). Plain `docker build` without buildx, as on homeserver, uses the legacy builder, which runs every stage; the image is the same, the build is slower.
2. G5's bad-folder child has a 20 s limit, not 1 minute.
3. G6's `web/public` guard changed after the gates commit, for types only: the repo's `node:fs` shim has no `existsSync`, so it reads the folder and takes "missing" from the error's `ENOENT`. Any other error still fails it. G2 gained one case in the build review: `assets` itself a symlink.
4. `retryAfter` and `invite_code` were not stubbed: tests run without types, so they failed on values.

## Review round 1

### invariants

1. **Low.** U1 and D3, Stop and ask (Security). U1 asks only about the invariant wording for two token-less routes. It does not put the security change itself to the user: a public browser sign-in on the API's own origin, a new CSP that lets scripts run there (today `default-src 'none'`, `edge.go`), and a production build that drops the local-only rule of `apiBase`, so passwords and tokens go to whatever origin served the page. `plans/public-api.md` D6 left the public web app to BACKLOG and called opening it to public origins a Stop-and-ask item. The user's quoted words place the front end on the instance, but settle none of these terms. Smallest fix: add these three points to U1's question, with the D1 CSP string, so one "yes" covers them.

2. **Low.** D6 hand-over to the EC2 task, invariant "the API is never served over plain HTTP beyond this machine". `with-web` inherits `ENV HTTP_ADDR=:8080` (`gateway/Dockerfile`), and nothing requires `PUBLIC_URL` when `WEB_DIR` is set. Publishing that port openly now gives a working sign-in page that sends passwords in clear; before, the web page could not be used from another host. The hand-over lines say which settings to set but not this limit, and the invariant's edge path names homeserver only. Smallest fix: add to the D6 hand-over that the port is published on `127.0.0.1` only, behind Caddy's HTTPS; without Docker `HTTP_ADDR` stays on loopback; the EC2 security group opens only 80 and 443 for the app.

   SAME AS scope #2 (in part): its Caddy-on-host and edge-path bullets. The `HTTP_ADDR=:8080` exposure is only here.

Cross-check:

DISPUTE scope #1: the bug is real (`Makefile` lines 2-3 export `.env` into `make build`), but "the kept value has no working use" is not. `web/vite.config.ts` has a `preview` server on `localhost:5173` that serves the built page with no gateway CSP, and there a set local `VITE_API_URL` is the only way to reach the gateway; D3 keeps it for that. Returning `""` always would end that use. Narrower fix: `make build` clears `VITE_API_URL` for the Vite step (`Makefile` is on the Auto-merge list, and this PR already waits). Gates #6's cases then stand.

### gates

1. **major**: D2, G4, G5. No gate shows that `run()` serves the page. G4 sets `c.page` by hand, and G5 covers only the failing folder. A `run()` that calls `LoadPage`, checks the error and drops the result passes G1-G8. Only the hand-run B1 and B2 would catch it, not `make test-full` or CI. Fix: add a G5 case that starts the real gateway with a good `WEB_DIR` on a free port, asserts `GET /` is 200 with the file's exact bytes, then stops it.

2. **major**: D4, G8, B2 (goal 4). Nothing shows that the typed code reaches the gateway. G8 only looks for the text `invite_code:`, so `invite_code: ""` or an unbound field passes. B2's "a wrong code shows the 403 text" also passes when no code is sent, because a missing and a wrong code get the same 403 (`email_auth.go` `authSignup`). No B step runs the phone form. D4's "not required" and "marked wrong" are unchecked too, and web's `Field` is required by default (`common.tsx`). Fix: in B2, submit a real code from `gateway invite create` and assert the answer is not `invalid_invite` (with mail off it is the 503 email text). In G8, for both forms, assert that one state name is used in the field's `value`, its `onChange` and `invite_code:`, that `error=` names `invalid_invite` and `invite_code`, and that web has `required={false}`.

3. **major**: B2, third bullet. The day line cannot be drawn from `web/tests/fixtures/plan.json` as it is. Its night is 2026-12-15. `pickCurrent` (`now.ts`) takes only today's or tomorrow's night, so `plan` is null (`Dashboard.tsx` line 92) and `RestOfToday` shows "Tonight's plan is made this evening". Fix: shift every date in the posted copy so `night` is tomorrow in the test user's zone, and give that user the fixture's zone.

4. **major**: G5 cannot run as written. (a) The child gets no `HTTP_ADDR` (`TestMain` unsets it), so it binds `127.0.0.1:8080`, which on homeserver is the shared LLM. It then exits 1 on the busy port today, not "serves until the limit". (b) The guard "`migrate` with it exit 0" fails today: the default `MIGRATIONS_DIR=../db/migrations`, read from `gateway/cmd/gateway`, does not exist, and `loadMigrations` returns the `ReadDir` error. Fix: set `HTTP_ADDR=127.0.0.1:0` and `MIGRATIONS_DIR=../../../db/migrations`. `run()` errors are slog JSON on stdout, so look for `WEB_DIR` there.

5. **minor**: G6, A4. The "full build" guard uses `write: false`, so it cannot see `web/public/`. Vite copies that folder only when it writes (`prepareOutDir`, `renderStart` in `web/node_modules/vite/dist/node/chunks/node.js`). A favicon added there passes G6 and is then not served, so "G6 fails first" is false. Fix: the guard also asserts that `web/public` is missing or empty.

6. **minor**: D3, G6. No gate calls `apiBase(v, true)` with a value set. `if (prod) return v ?? ""` passes G6 and the old test, and drops the local-only rule in production builds. Fix: in G7 assert `apiBase(undefined, true)` is `""`, `apiBase("http://localhost:18080", true)` is unchanged, and `apiBase("https://example.com", true)` throws. If `scope #1` is taken, assert `""` for any value instead.

DISPUTE scope #1: the problem is real (`Makefile` lines 2-3 export `.env` into `make build`), but "the kept value has no working use" is wrong. `vite preview` serves the built page on `localhost:5173` (`web/vite.config.ts` `preview`), and it reaches a gateway only through a set `VITE_API_URL`; with `""` it calls the preview server itself. Returning `""` for every value in prod ends that. A fix that keeps preview is for `make build` to clear the variable (`VITE_API_URL= node_modules/.bin/vite build`), with a gate on that line. That does not cover a `web/.env*` file, which the gate or the docs must name.

7. **minor**: B2, last bullet. The gateway in B2 is started with no `CORS_ORIGINS` (empty in `.env.example`), so the `web-dev` page on port 5173 is blocked by the browser. Fix: add `CORS_ORIGINS=http://localhost:5173` to the B2 gateway.

8. **minor**: Gates, "Go stubs". Only the `LoadPage` stub is named. G1, G3 and G4 also need `api.Config.Page` and `config.page` to compile. `tooMany` does not exist, so importing it makes all of `time_format.test.ts` fail on the missing export, not on behavior (`AGENTS.md`, Tests first). Fix: name these stubs: the `Page` type and both fields, and a `tooMany` that returns `""`.

### scope

1. **Medium. D3 `apiBase`, A3, the "Without Docker" line in D6.** A production build keeps a set local `VITE_API_URL`. `Makefile` lines 2-3 include and export `.env`, so `make build` bakes in a `VITE_API_URL` put there for `make web-dev` (likely on homeserver, where 8080 is the LLM). Vite also reads `web/.env*`. The served page then calls the visitor's own machine, and D1's `connect-src 'self'` blocks it. That breaks Goal 1 on the very path D6 gives the EC2 task. The kept value has no working use on the served page unless it equals the page's own origin. **Smallest fix:** `apiBase(v, true)` returns `""` whatever `v` is. Drop A3. G6 builds with a local `VITE_API_URL` set and still wants `""`, instead of hiding it with `envPrefix`.

2. **Medium. D6, what `handoff.md` records for the EC2 task.** The list covers only how to serve the page, but EC2 replaces homeserver and takes real data. It leaves out:
   - The worker and Postgres.
   - Backups. The `backup.postgres` labels in `deploy/homeserver/compose.yaml` rely on homeserver's nightly job, which will not exist on EC2.
   - The same `TOKEN_ENC_KEY` as the source of the data.
   - New Oura and Google redirect URIs for the new host (`deploy/homeserver/DEPLOY.md` lines 83-85), and SMTP.
   - The phone app's `EXPO_PUBLIC_API_URL`.
   - Caddy must run on the host. The Invariant says every compose file publishes only on 127.0.0.1, so a Caddy service publishing 80/443 would break it.
   - That Invariant names `deploy/homeserver/EDGE.md` as the edge, so changing it is a Stop-and-ask for that task. "Out of scope" notes this, but D6 does not carry it to `handoff.md`.

   **Smallest fix:** add these as one-line bullets to D6's EC2 list.

   SAME AS invariants #2, in part: the Caddy and Invariant bullets. Its port limit (publish on 127.0.0.1, `HTTP_ADDR` on loopback without Docker, only 80 and 443 open) belongs in the same D6 list.

   DISPUTE gates #6: its fix asserts that `apiBase("http://localhost:18080", true)` is unchanged, which locks in the defect in my #1. `web/src/config.ts` passes the built value to `createApi`, and D1's `connect-src 'self'` blocks a local origin on the served page. The missing gate is real, but `apiBase(v, true)` should be `""` for every `v`.

3. **Low. D6, "`BACKLOG.md` (drop the two done items)".** It is not two whole items. `BACKLOG.md` line 28 (public web app) and line 112 (invite field hand-over) are done. Line 42 is only partly done: "serve `web/dist` from the gateway" is one clause beside open ones. Line 116 ("the Oura and Google callbacks end on a gateway page") becomes wrong once they redirect to the web page. **Smallest fix:** name the four edits: drop lines 28 and 112, cut the clause in line 42, reword line 116.

## Decisions round 1

Each claim was checked against the code. 10 applied, 3 applied another way, 0 rejected. No new Stop-and-ask item.

### invariants

1. **Applied another way.** No second question: the user's U1 answer covers a public sign-in page on the API's origin, and API answers keep `default-src 'none'`. The pull request body shows the CSP and the `apiBase` change (D6).
2. **Applied.** D6's EC2 list: publish on 127.0.0.1 only, `HTTP_ADDR` on 127.0.0.1 without Docker, only 80 and 443 open.
   - DISPUTE scope #1: not taken, see scope #1.

### gates

1. **Applied.** G5 starts the real gateway with a good `WEB_DIR` on a free port and wants the file's bytes from `GET /`.
2. **Applied.** B2 submits a real invite code and wants the 503 email text (the invite check comes before the mail check in `authSignup`). G8 checks the state pair, `error=` and web's `required={false}`.
3. **Applied another way.** The claim holds: the fixture's night is 2026-12-15. B2 fixes the browser clock at 2026-12-14 15:00 Toronto, with a Toronto user, instead of rewriting every date in the fixture.
4. **Applied.** G5 sets `HTTP_ADDR` and `MIGRATIONS_DIR`, and reads stdout. The Gates header and B1 say that nothing binds 8080 on this machine.
5. **Applied.** G6 guards that `web/public` is missing or empty; Vite copies it only when it writes.
6. **Applied another way.** With scope #1 taken, G7 wants `""` for an unset, a local and a public value.
   - DISPUTE scope #1: not taken, see scope #1.
7. **Applied.** B2's gateway has `CORS_ORIGINS=http://localhost:5173`.
8. **Applied.** The Gates header names every stub.

### scope

1. **Applied.** `apiBase(v, true)` is `""` for every `v`; the old A3 is gone; G6 builds with a local value set. The two DISPUTEs are right that `vite preview` loses its use, but no make target or doc uses it, and the gateway with `WEB_DIR` shows the built page with its real CSP. Clearing the variable in `make build` would miss `web/.env*`.
2. **Applied.** D6's EC2 list has every bullet. Where the edge runs is the EC2 task's choice; the list names the invariant it meets.
   - DISPUTE gates #6: accepted.
3. **Applied.** D6 names the four `BACKLOG.md` edits.

## Review round 2

### invariants

No findings.

Round 1 fixes checked in the plan text, all present:

- invariants #1 (D6: pull request body shows the CSP and the `apiBase` change), #2 (D6: 127.0.0.1 only, `HTTP_ADDR`, ports 80 and 443).
- gates #1 to #8 (G5, G8, B2, G6, G7, Gates header, B1).
- scope #1 (D3, G6, G7, old A3 gone), #2 (D6 EC2 list), #3 (D6 `BACKLOG.md` edits).

U1, U2 and U3 under Open questions match the recorded answers.

Cross-check:

DISPUTE gates #1: the problem is real (`screens.ts` line 13 shows onboarding unless the step is `done`, and the page reads its token from `sessionStorage`), but the smallest fix is wrong. There is no PATCH; the route is `PUT /v1/users/{userID}` (`server.go` line 327), and it replaces the row. A body holding only `settings` sets `timezone` to `UTC` (`store/users.go` `Normalize`), which undoes the `America/Toronto` setup the same bullet needs, and leaves `display_name` empty. Fix: `PUT` the user with `display_name`, `timezone` `America/Toronto` and `settings` `{"onboarding_step":"done"}`. The `sessionStorage` init script stands.

### gates

1. **major**: B2, third bullet. It cannot pass as written, even after the work is done. A user from `gateway user create` has no `settings.onboarding_step`, so `stepFrom` gives `welcome` (`web/src/lib/onboarding.ts`) and `chooseScreen` shows onboarding (`web/src/lib/screens.ts`). `App.tsx` returns `<Onboarding>` before the dashboard and the banner, so there is no day line and no `/?oura=connected` banner. A CLI token also does not sign the browser in: the page reads it only from `sessionStorage`, and no screen takes a pasted token. Smallest fix: in the bullet, first mark onboarding done with `PUT /v1/users/{userID}` and the CLI token (`server.go` has no PATCH for users). PUT replaces the row, so send `display_name`, `"timezone":"America/Toronto"` (left out, it becomes UTC) and `"settings":{"onboarding_step":"done"}`. Then put the token and user id into `sessionStorage` (`TOKEN_KEY`, `USER_KEY`) with a Playwright init script before the page loads.

### scope

No findings. Checked only the parts changed in `5361f4b..807cc78`. The round 1 fixes for this lens landed, and the code claims in those parts hold.

Cross-check:

DISPUTE gates #1: the finding holds (`chooseScreen` in `web/src/lib/screens.ts` shows onboarding unless `stepFrom` is `done`; the page reads its token only from `sessionStorage`), but its fix does not run. There is no `PATCH`: the route is `PUT /v1/users/{userID}` (`gateway/internal/api/server.go` line 327). `PUT` takes a whole `UserInput`, and `Normalize()` turns a missing `timezone` into `UTC` (`gateway/internal/store/users.go` lines 38-39), so a body with only `settings` would lose the Toronto zone that B2 needs. Fix: `GET` the user, then `PUT` it back with `display_name`, `timezone`, `prep_minutes`, `default_sleep_need_minutes` and `settings.onboarding_step: "done"`. The `sessionStorage` part of the gates fix stands.

Nothing to dispute in the invariants file.

## Decisions round 2

One finding, applied. No new Stop-and-ask item.

### gates

1. **Applied.** Checked: `chooseScreen` shows onboarding until `stepFrom` is `done`, `App.tsx` returns it before the banner and the dashboard, and the page reads its token only from `sessionStorage`. B2's third bullet now finishes onboarding by `PUT` and sets `sessionStorage` before the page loads.
   - DISPUTE (invariants, scope): accepted, and the finding's own text already has it. The route is `PUT` only and replaces the user, so the body names the zone. `prep_minutes` and `default_sleep_need_minutes` are left out: `Normalize` gives them 60 and 480, which is fine for this check, so no `GET` first.

## Review round 3

Only B2's third bullet. invariants, gates, scope: no findings, so nothing to cross-check.

## Decisions round 3

Nothing to decide. The diff `8778133..e9ba735` holds only that bullet and the round 2 decisions.
