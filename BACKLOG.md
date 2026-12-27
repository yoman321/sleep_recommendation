# Backlog

Work not yet started. Roughly in build-plan order.

- Oura webhooks: subscriptions, GET challenge, `x-oura-signature` check. Needs the public HTTPS URL (`deploy/ec2`, `plans/ec2-stack.md`).
- Scheduled sync phase 5 (`plans/oura-scheduled-sync.md`): check a real `daily` run on the user's ring. Needs a human.
- Web app: show Oura permission errors and notices, with their `action_url` as a button.
- Disconnect that also revokes the token at Oura.
- Whoop in: same shape as Oura.
- Microsoft work calendar in: busy times only, into `busy_blocks`, like Google's (`plans/day-plan.md`, out of scope).
- Google calendars other than `primary`; a calendar step in onboarding.
- Prune Google busy blocks that end before the sync window; they are kept for now (`plans/day-plan.md` Q4b).
- One shared OAuth token helper for Oura and Google: `gcal.Client.token` copies `oura.Client.token` (`plans/day-plan.md` A7).
- The offline eval suite for LLM plans (50 to 100 cases, pass rate). Possible now that a model is wired; its own plan. Out of `plans/llm-planner.md`.
- Advice in the rule plan. A rule plan has `advice` `[]`, always (`plans/llm-planner.md`, L6; `plans/recap-advice.md`).
- Prompt caching for the planner call. One call per person per evening, so a 5-minute cache would never be hit today.
- Plan delivery: calendar events and notifications.
- More code day items: nap and dinner (F053, F059). Claude's advice covers today when AI is on (`plans/recap-advice.md`).
- Personal statistics (Layer 2) and experiments (Layer 3) for plans.
- A way to log rested ratings and caffeine (a form). `POST .../manual-logs` exists.
- The worker in `deploy/compose.yaml`. Agents may not edit it; the worker runs by hand (`make worker-run`).
- Whoop, calendar and manual-log labels on nights (strain, busy hours, caffeine, rested rating).
- Workout reconciling (`workout_links`) across sources.
- Removing the `nights` CRUD write routes; the worker owns those rows.
- Parquet export of nights.
- Write the plan back into the person's calendar.
- Webhooks from providers, with verification.
- Rate limits on failed tokens (401s), per IP, on the token routes. Tokens are 256-bit random, so guessing is hopeless; this is only about load. Out of `plans/public-api.md`.
- `CORS_ORIGINS` takes any 1 to 5 digit port, so `http://localhost:0` or `:99999` is accepted (it never matches a real `Origin`). Check 1..65535 (`plans/fe-ready.impl-review.md` 1).
- CORS for origins beyond this machine, once there is TLS (`plans/fe-ready.md` A1).
- Show `last_used_at` in `make admin ARGS='token list'` (the column exists since `plans/worker-scale.md`).
- Clean up expired and revoked `api_tokens` rows. They stay until their user is deleted.
- Per-source consent screens.
- Export all of a user's data as JSON and Parquet.
- Tables not made yet: `jobs` (`label_runs` and `plan_runs` plus a timer are enough for one worker), `deliveries`, `eval_results`.
- No endpoints yet for `workout_links` and `raw_payloads`. Add only if something needs them.

- Out of `plans/worker-scale.md`: batch the re-plans too, if real runs show most nights re-plan; `plan_due` reads every active person each minute (skip people before their `PLAN_AT_LOCAL` first); plans made only when the page is opened; webhooks instead of polling.

- Email sign-in follow-ups (out of `plans/email-auth.md`): a mail queue, so a slow SMTP server never holds a request.
- Web app follow-ups (out of `plans/web-app.md`): a "sync now" button and sync notices; deleting one's account from the page; themes.

## Found while working

- Phone layout (no long scroll, safe areas) for Settings, sign-in and onboarding; the main screen has it (`plans/phone-section-tabs.md`). Also out of that plan: the now line crossing a pill's text, the tag over a long bed-change chip, 320 px phones, remembering the tab or putting it in the URL, tablets wider than 1024 px in landscape (they get the desktop page).
- On 360–390 px phones in the evening, and in landscape, the Now tab's hero (with "Why now" open) is taller than its panel (390x844: 679 px in 589) and scrolls inside it. A shorter hero on phones (smaller title, sky) would make it fit. Out of `plans/phone-section-tabs.md`.
- The phone app (`mobile/src/ui/Dashboard.tsx`, `RestOfToday`) still puts its day line's Now tag in the line's row at `d.now`, so it can cover the wind-down and bed times (the web bug fixed by `plans/phone-section-tabs.md`). Place it at `dayline`'s `nowTag`, as the web page does now.
- The headless Chromium check for `plans/phone-section-tabs.md` lives in a session scratch folder (a fake gateway plus Playwright in Docker). A committed, CI-run browser check would keep the no-scroll and no-overlap numbers from going stale.

- Phone app (`plans/mobile-app.md`), after merge: on a phone in Expo Go, once public-api's HTTPS URL exists, check sign-in, the demo, that dashboard times match the web page's, that Privacy opens from sign-in and Settings, and that Delete my account ends on sign-in. Also check Hermes runs web's `Intl` time code (`formatToParts` with `timeZone`, `hourCycle: "h23"`); if not, `web/src/lib/time.ts` needs a change.
- Phone app: build the free Android APK (EAS free tier or a local Gradle build) and host it on GitHub Releases; host the web app at a public link for iPhone users (needs public-api).
- Phone app: connect Oura and Google Calendar from the phone (needs the gateway's callbacks reachable from a phone; I2 would then name those pages).
- Move `message` (`web/src/ui/common.tsx`) and `greeting` (`web/src/ui/Dashboard.tsx`) into `web/src/lib`, so the phone imports them instead of keeping checked copies.
- Delete my account on the web page (`api.deleteUser` exists; only the phone uses it).
- `make build` could also export the phone bundle (`expo export`).
- Push notifications for bedtime (phone).

- Real sunrise and sunset for the sky, and following the OS dark-mode preference: both left out of `plans/option-e-screen.md` (sunrise needs a location, a privacy stop-and-ask).
- Option E was not checked in a browser by the agent that built it (macOS refused the dev server's read of the Desktop folder). The main screen was checked in headless Chromium by `plans/phone-section-tabs.md` at night colours; still to look at: the sign-in sky and the Look card at dawn, noon, dusk and midnight. Out of `plans/option-e-screen.md`.
- G4 checks that each text colour's selector is listed with the right fg, but not that the bg listed is the one really behind it in the page; a selector moved to a new parent can sit on an unlisted background. Out of `plans/option-e-screen.md`.

- `isConnected`'s demo branch (`web/src/lib/demo.ts`) and its G17 case: no screen reaches them since demo users lost Settings (`plans/demo-account.md`, Change 1). Remove both if Settings stays hidden for demo users.

- The page refresh (`oura.PageTypes`) still fetches `daily_activity` and `heartrate`, which the page no longer shows: drop them to save Oura calls (gateway change). Out of `plans/sleep-focus-page.md`.
- The worker ignores `users.default_sleep_need_minutes` set in setup; the plan's need (and so the page's sleep debt) uses 8 h or the rested-night need. Out of `plans/sleep-focus-page.md`.
- A rules knob for the 7-hour nap cutoff (`NAP_CUTOFF_HOURS` in `web/src/lib/focus.ts` is the only copy). Out of `plans/sleep-focus-page.md`.
- A `kind` filter on the manual-logs list, so the page reads rested ratings only (gateway change). Out of `plans/sleep-focus-page.md`.
- A person who connects after today's morning slot gets no probe: the worker plans right after the import, maybe without last night, and with a model planner that is the night's one model answer. Fix: probe when today's only kept sweep is an import and `SleepDay` is not today. Out of `plans/oura-fetch-times.impl-review.md` (finding 1).

- Calendar warnings go stale with a model planner: a busy block added after the night's model plan makes no re-plan (one model answer a night), so `late_busy`/`early_start` stay as they were. Refreshing code-made keys without a model call touches the "never overwritten" and "one model answer" invariants. Out of `plans/short-night-warning.md`.
- Tell the model about a late block or a short get-ready time, so its advice can answer them. Out of `plans/short-night-warning.md`.
- A busy block that crosses 04:00 overnight, and shift work, get no late-busy warning. Out of `plans/short-night-warning.md`.
- The 120-minute limit on moving the wake earlier (`calendar_max_wake_earlier_minutes`) itself: `early_start` only warns about it. Out of `plans/short-night-warning.md`.

- Turning AI off after a night's second plan leaves the model's text on the page until the next night: the AI-off re-plan obeys `MAX_PLANS` and the 30-minute gap. Let an AI-off re-plan (no call) pass those limits. Out of `plans/one-plan-a-day.md` (A6).
- Google Calendar is still fetched every 15 minutes per person (`gateway/internal/providers/gcal/schedule.go`, `runEvery`), and after a person's model answer it feeds no plan. Fetch less. Out of `plans/oura-fewer-calls.md` and `plans/one-plan-a-day.md`.
- Oura webhooks instead of fetching. Out of `plans/oura-fewer-calls.md` and `plans/oura-fetch-times.md`.
- `TestCLIProcess`, "token create for an unknown user", checks only exit 1 and one stderr line, not the reason: a config error or a missing `users` table passes it. Assert the message. Out of `plans/fix-loadmail-env.md`.
- Worker (`worker/tests`) and web tests were not checked for the same `.env` leak as the gateway config tests (`PLANNER`, `PLAN_AT_LOCAL`, `RULES_FILE`, `PLANNER_BATCH` are all exported by `make test-full`). Out of `plans/fix-loadmail-env.md`.
- Page runs are stored as `sync_runs.kind` `hourly`, the old 3-date kind, so no migration was needed. Rename it (a migration on the CHECK). Out of `plans/oura-fewer-calls.md` (A3). The 18:00 run and the morning probe are `hourly` too; a `probe` kind would let `syncPersonSQL` stop telling probes apart by their 2-date span. Out of `plans/oura-fetch-times.md` (A3).
- Check with real data whether `workout` and `daily_activity` also need `end_date` one day after `to`, as `sleep` does. Out of `plans/oura-fetch-times.md` (A1).
- Start the morning probes from the person's usual wake time, not `PLAN_AT_LOCAL`: up to 14 sleep-only requests a morning when the ring syncs late. Out of `plans/oura-fetch-times.md`.
- Today's workouts (fetched at 18:00) label tomorrow's night, not tonight's plan. Let them re-plan tonight. Out of `plans/oura-fetch-times.md` (Answers Q5, A6).
- The prompt sends the whole research list: about 121,000 characters in the first real prompt-6 run, and the call took 76 s. Send only the findings a plan or advice item can cite, or a shorter form of each. Out of `plans/advice-fixes.md`.
- `CATEGORY_LABELS.light` says "Daylight", but Claude also uses `light` for an evening "dim the lights" item, so the strip can say "Daylight 20:30". Out of `plans/advice-fixes.md`.
- When Claude misses the worst recap line (`engine.advice_answered_worst` false), nothing is retried: a retry is a second paid call. Decide after a few real runs. Out of `plans/advice-fixes.md`.
- Code makes no nap item, even after a short night. Out of `plans/advice-fixes.md`.
- `PlanSetup.legend` and `prompt.load_legend` are unused since prompt-6 dropped the column legend (`plans/recap-advice.md` A8). Remove them in their own change.
- Print the difference from usual in a recap line ("70 min less"), so advice can cite it. prompt-8 forbids worked-out numbers. Out of `plans/advice-numbers.md`.
- A clockless "have your last coffee now" before the caffeine cutoff still passes; `advice_caffeine_time` reads clocks only. The same rule for exercise is not made. Out of `plans/advice-numbers.md` (A5).
- A dropped advice item's category is not stored (never its text), so a real run cannot show which item a check dropped. Out of `plans/advice-numbers.md`.
- `rule_plan.warnings_for` compares a cutoff with the plan time to the second, but the prompt shows the plan time to the minute. A cutoff at the plan's own minute needs a warning the model cannot see; a miss fails the whole LLM plan. Not seen in a real run. Out of `plans/advice-time-fixes.md`.
- A clockless deadline item at a cutoff inside a busy block ("Have your last coffee now." at 14:35) still fails `advice_free`. Out of `plans/advice-time-fixes.md` (A2).

- The worker tests W17 (`test_runner.py`) and P10 (`test_plan_runner.py`) failed once in `make test-full` on 2026-12-16 03:06 UTC (more "plan attempt" lines than expected), then passed in 4 runs in a row. `runner.run_due` plans for every user in the database, so any other user present in `sleep_planner_test` at that moment adds lines. Cause not proven. Found while building `plans/day-plan.md` phase 1.
- A generic `POST`/`PUT /v1/users/{userID}/connections` with no `status` sets a real connected row to `pending` (the default), tokens kept. Sync then answers `oura_not_connected`. Decide whether the generic route should keep `status` on a row that has tokens (`plans/fe-ready.md`, Decision 4).
- Error logs still carry two free-form values: the panic value (`withMiddleware`, `gateway/internal/api/middleware.go`) and `err` (`internalError`, `respond.go`). A database error can quote a value, and a panic value could hold an id. Decide whether to log only an error kind. Out of `plans/log-ids-localhost.md` (A1, A2).
- An Oura refresh holds a database transaction (one pool connection) open across the HTTP call to the token URL, up to its 15 s timeout. The plan asks for this (row lock), and it is fine for one person. With many users syncing at once it could use up the pool. Still open: the scheduler (2026-12-13) runs one person at a time, so it holds at most one such connection. Revisit when runs go parallel.
- A sync's 5xx and 429 retries really wait (1 s, 2 s, or `Retry-After` up to 60 s), inside the HTTP request. A sync with many failing types can take minutes, and the caller's HTTP timeout may cut it off. Found while building phase 4. Still open for the hand route: the scheduler (2026-12-13) has no HTTP caller, so there the waits are harmless, under its 10-minute run limit.
- Two gateways on one database: an undone run (`failed`, `discarded`) writes its `sync_runs` row after its rollback, so after the per-person lock is let go. In that gap a second gateway can take the lock, find the person still due, and run them again. The plan puts the row there on purpose, and accepts one gateway (A8). G18 covers only a kept run. Fix if two gateways ever run: undo the data to a savepoint inside the run's transaction, then add the row and commit, so the lock is held until the row is in. Found while building scheduled-sync phase 4.
- Daytime heart-rate gaps: v1 night flags look only at what touches the main sleep. Out of `plans/oura-nights.md`.
- `research` reason texts are not checked for numbers (`not_checked` in `engine.reason_checks`). Their text paraphrases free research text with many numbers, so an allowed set would be large. Out of `plans/reason-text-check.md`.
- `explanation_matches` reads digits only. "three hours" in an explanation passes. `checks.check_reason` reads number words; the explanation check could too. Out of `plans/reason-text-check.md`.
- An LLM plan's wind-down is not tied to `wind_down_minutes_before_bedtime`. The first real Claude plan winds down 3 hours before bed while citing the 60-minute rule. Decide whether `times_within_rules` should check it. Out of `plans/reason-text-check.md`.
- A wake after 11:30 makes the whole day plan null: `lunch_by` falls before wake, so the `in_order` day check fails. Decide whether lunch starts no earlier than wake, or the late riser gets no lunch item. Found while building `plans/day-plan.md` phase 2.
- The prompt's rule list now offers the 8 day knobs of `rules-2` as citable rules (12 in all). Harmless, as the checks accept them, but the list is longer than Claude needs. Found while building `plans/day-plan.md` phase 2.
- A day item with no reasons (no calendar block that day, last night's sleep not synced yet) has an empty `why`, so the page shows no "Why now" for it. Seen on the real plan of 2026-12-16 for `coffee_by` and `lunch_by`. Decide whether code adds a fallback reason (the rule itself). Found while testing `plans/day-plan.md` phase 3 with Google.
- Demo follow-ups (out of `plans/demo-account.md`): refresh the snapshot by itself; email sign-up inside the demo; a busy-block editor; model plans for demo users; hosting the demo beyond this machine.

- Public API follow-ups (out of `plans/public-api.md`):
  - An invite life other than 7 days (`invite create --days`).
  - Account lockout used as a DoS: a caller on many IPs can keep a known email's login locked.
  - A healthcheck for the distroless gateway container (it has no shell or curl).
  - An OAuth return deep link for the phone: the Oura and Google callbacks end on the web page (or JSON with no page), not in the app. The phone opens no consent link today.
  - TLS inside the gateway; Tailscale Funnel or Cloudflare Tunnel instead of Caddy (not chosen, U2).
- Out of `plans/ec2-stack.md`:
  - Android APK, built with `EXPO_PUBLIC_API_URL=https://<name>.duckdns.org`. Next task, once the address is live.
  - Soft delete (the user, 2026-12-26): "mark as delete insted (tombstone), and every 2 months we will run a script to delete tombstone data". Its own task: it changes the delete rule under Invariants and the phone's Privacy words with it. Those words say "at once" today, but backups already keep a deleted person's rows for up to about 30 days.
  - An alert when a nightly backup fails. Until then `deploy/ec2/BACKUP.md` says how to look.
  - Deleting the Mac's copy of the data, once the EC2 copy has run a while (`deploy/ec2/DATA-MOVE.md`).
  - Removing `deploy/homeserver/` and its tests, once EC2 is live.
- Out of `plans/public-web.md`: gzip in the gateway (until then the HTTPS edge compresses `/assets/*`); a favicon (needs `LoadPage` and its gate changed too).
