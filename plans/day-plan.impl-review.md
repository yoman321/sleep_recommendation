# day-plan phase 1: implementation review

Gates: no test file added by d6ef48a changed after it (`git diff d6ef48a HEAD` on the four gate files is empty). No skip or loosened gate. I ran no `make` target.

## Findings

1. **Low** - `gateway/internal/api/gcal.go:225-252` (`gcalSync`). Design 1 and C6 say a `freeBusy` 500 gives "502, `sync_runs` `failed`". The route writes no `sync_runs` row, success or failure. Only the scheduler (`schedule.go:97-110`) does. C6/C7 gates check the scheduler path only, so this is not caught. Fix: add one `SyncRuns.Add` (`window`, `ok` or `failed`) in `gcalSync`, or write the plan's line as "scheduler only" in the PR as a stated deviation.

2. **Low** - `gateway/internal/providers/gcal/gcal.go:253-264` (`checkBody`). The values of `kind`, `timeMin` and `timeMax` are not checked, only their keys. Any text there goes to `raw_payloads` unchecked, so the "nothing but start and end" guard is weaker than the plan's "by design" claim. Fix: require each to be a JSON string no longer than about 64 bytes (or `timeMin`/`timeMax` to parse as RFC 3339).

3. **Low** - `README.md` (Google Calendar paragraph). The plan (Order of work 1) asks the README to list `GCAL_*` "with `GCAL_TOKEN_URL`". The README names only `GCAL_CLIENT_ID` and `GCAL_CLIENT_SECRET` and points to `.env.example` for the rest, so it never says why the token URL is a full URL on another host. Fix: add one sentence naming `GCAL_REDIRECT_URL`, `GCAL_AUTH_URL`, `GCAL_TOKEN_URL`, `GCAL_API_URL` and `GCAL_SCHEDULER`.

4. **Low** - `BACKLOG.md` ("Found while working"). The entry about worker tests W17 and P10 flaking is outside phase 1's scope. It is logged in the allowed place, so this only notes it: it says "Cause not proven", which is fine. No fix needed beyond keeping it out of the PR's claims.

## Checked, no finding

- Security: no token, code, state, id or query in any new log line (`schedule.go` `errAttr` logs kinds only; the callback logs the HTTP status only). Tokens are sealed with `Sealer`. `busy_blocks` get start, end, `tz`, `source`, `source_id` only. The user-delete cascade is unchanged (`ON DELETE CASCADE` on all touched tables). The gcal callback is public by plan Q3, and `docs/project.md` and README are updated. The API stays on localhost. No secret in code or fixtures.
- Money: no paid API is called. No model or token default changed.
- Plan steps: routes, `ExtraParams` (adds keys only when free), scope compare as full URLs, the window, the 401 retry, the prune, scheduler (15 min), migration 0008 and `sync_runs.go` `window`, README, `.env.example`, `project.md` and smoke are all built. No file outside the plan's scope changed.

## Decisions

1. **Rejected.** `sync_runs` is the scheduler's log, as it is for Oura: Oura's hand sync route writes no row either (`api/oura.go` `ouraSync`). A route row would also reset the 15-minute timer. The plan's C6 line "`sync_runs` `failed`" is met on the scheduler path (`TestGCalScheduler`, the 500 at t+30m); the route gives the 502. Stated in the PR.
2. **Applied.** `checkBody` now requires `kind` to be exactly `calendar#freeBusy` and `timeMin`/`timeMax` to parse as RFC 3339, checked after `calendars`, so no free text reaches `raw_payloads` in any key. Gates C1–C8 still pass.
3. **Applied.** The README's Google Calendar paragraph names `GCAL_REDIRECT_URL`, `GCAL_AUTH_URL`, `GCAL_TOKEN_URL`, `GCAL_API_URL` and `GCAL_SCHEDULER`, and says why the three URLs are full URLs.
4. **No change.** The flaky-test note stays in `BACKLOG.md`; the PR says only that it happened once and its cause is not proven.
