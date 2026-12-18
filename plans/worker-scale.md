# worker-scale

_Status: frozen 2026-12-18._ Asked by the user, 2026-12-18: "it seems like it's not very cost effective to fetch like that, and have a worker running always running for many clients, which could end up being in the 10k". Then: "implement these ideas for our worker". They picked "Skip inactive people" (14 days; a "last used" time on API tokens, approved knowing it touches an auth table), "Yes, stop fetches too", "Fewer re-plans" (2 a night, only on sleep or calendar change) and "Batch API for 05:00 plans". Not picked: plans on open, webhooks, prompt caching.

## Goal

1. **Inactive people cost the same as active ones.** Every person is fetched (Oura hourly, Google every 15 min), built hourly and planned nightly, with a model call, whether they open the app or not. At 10k people that is most of the bill.
2. **Up to 6 plans a night, any input change re-plans.** Each re-plan is a full-price model call.
3. **Every model call is full price.** The 05:00 plans are not urgent; the Message Batches API costs 50% less.

**Done when** a person whose newest token use is over 14 days old gets no Oura or Google fetch, no night build, no plan; a night has at most 2 plans, and only a sleep or calendar change re-plans; the first plan made in the hour after `PLAN_AT_LOCAL` goes through one batch per pass and is stored after a later pass, with the same checks as today.

## Design

### 1. Activity

- Migration `0010_worker_scale.up.sql`: `ALTER TABLE api_tokens ADD COLUMN last_used_at timestamptz NOT NULL DEFAULT now()`. `now()` is stable, so Postgres stores one value in the catalog, no table rewrite. Every existing token counts as used at migration time: 14 days of grace, nobody drops off at deploy. New tokens get their creation time.
- `store.APITokens.Lookup` (`gateway/internal/store/api_tokens.go`) becomes one statement, in the `Revoke` CTE idiom: `WITH t AS (SELECT id, user_id ... live token), u AS (UPDATE api_tokens a SET last_used_at = now() FROM t WHERE a.id = t.id AND a.last_used_at < now() - interval '1 hour') SELECT user_id::text FROM t`. Same rows match as today; signature unchanged. Why hourly: activity is judged in days, so an hour of error is nothing, while a write per request would be the gateway's main write load (the page calls the API on every view). A second request in the same hour re-checks the `WHERE` under the row lock and writes nothing.
- One rule, judged by the database clock (as token expiry is): **active** = some `api_tokens` row of the user with `last_used_at > now() - interval '14 days'`, revoked or not (a logout is still a use). No token at all: inactive.
- Gateway: `syncPersonSQL` (`store/sync_runs.go`) adds that `EXISTS`, constant `inactiveAfter = "14 days"` spliced like `tokenLife`. `Due` and `State` both use it, so Oura and Google schedulers skip inactive people, and a person who goes inactive between list and lock is skipped by `AfterLock`. The hand route `POST .../sync` needs a token, so it is untouched.
- Worker: `runner.ACTIVE_SQL`, the same `EXISTS` with `INACTIVE_AFTER = "14 days"`, added to the user lists of `run_due` and `plan_due`. Why night builds too: with fetches stopped no new data arrives, so the hourly rebuild is pure waste.
- Coming back: one request stamps the token; the next Oura pass is due and rule 4 reaches back to the anchor, so the whole gap is fetched (max 180 days). A `recent` night build covers only 14 days, so `runner.read_state` widens `last_import_started` to the newest kept Oura run that is an import **or** has `to_day - from_day >= schedule.RECENT_DAYS`; a catch-up run then makes one `full` build. Field name kept; comment updated.

### 2. Fewer re-plans

- `plan_schedule.MAX_PLANS = 2`.
- Migration adds `plan_runs.replan_hash text` (null on old rows: unchanged, as A6 of `plans/day-plan.md`).
- `runner.read_day_inputs` also returns `replan_hash`: SHA-256 of canonical `{"busy": [...], "last_night": ...}`, plus `"ai_advice": false` only when off. Turning AI off still re-plans: it costs no model call and removes model text (`test_g7_turned_off_replans` keeps passing). `inputs_hash` keeps its formula and is still stored; it guards batch answers (3).
- `_plan_runs` reads `replan_hash` as the third column; `due_night` compares it. Changing `inputs_hash` itself instead would re-plan everyone once at deploy.
- `_store` and `_plan_run_row` take `replan_hash` next to `inputs_hash` and write it on every `ok` and `skipped` row, the batch-applied row included (from the fresh read at apply). `failed` rows keep both null, as today: `due_night` reads only `ok`/`skipped` hashes.

### 3. Batch for the 05:00 plans

**Which plans.** `plan_schedule.in_batch_window(tz, now, plan_at)`: local time in `[plan_at, plan_at + 1 h)`. A plan goes to the batch when: `setup.batch`, `pl.kind == "claude"`, the person's AI is on, it is the night's first plan (no ok or skipped run), no `plan_batch_requests` row exists for the night, and the window is open. Everything else is the sync path of today. **Re-plans stay sync**: a re-plan exists because sleep or the calendar just changed for today, and its value is arriving now; the cap already bounds them to 1 a night. Worst case per active person per night: 0.5 + 1 = 1.5 calls' cost, against 6 today.

**Setting.** `PLANNER_BATCH` (`on` default, or `off`; else `SystemExit`), `config.planner_batch()`, into new field `PlanSetup.batch: bool = False`. Only `load_plan_setup` sets it from the environment, so existing tests keep the sync path. `off` lets a paid test run (`make worker-once`) store its plan in one pass.

**Table.** `plan_batch_requests`: `id` identity, `user_id ... ON DELETE CASCADE`, `night date`, `batch_id text` (null until sent), `custom_id text NOT NULL UNIQUE`, `plan_time timestamptz NOT NULL`, `inputs_hash text NOT NULL`, `state text CHECK IN ('pending','used','superseded','failed','late','stale')`, `submitted_at`, `settled_at`, `created_at`, `updated_at` + trigger, `UNIQUE (user_id, night)`: a night batches once. Not mounted (worker-only, as `plan_runs`).

**Submit** (`runner.plan_due`, after the loop). Each batch candidate: `_make` is split into `_prepare` (facts, skip reason, rule plan, recap, prompt) and the rest; a skip reason goes the sync path (no call). Then each candidate is claimed under its own `PLAN_LOCK`, taken with `pg_try_advisory_lock` (busy → another worker is planning them; skip this pass, so a slow sync call never stalls the batch pass): re-run `_due` and the first-plan check inside the lock, then `INSERT ... ON CONFLICT (user_id, night) DO NOTHING RETURNING` (two workers: one wins), then unlock. A sync attempt already past `_due` holds the lock, so it stores first and the claim then sees a run; a claim made first makes the sync attempt's in-transaction `_due` return None. `custom_id = uuid4().hex`: random, never the user id, which never leaves the machine. Then `pl.submit([(custom_id, text)])` once, then `UPDATE ... SET batch_id`. Submit raises → rows `failed` → sync on the next pass.

**SDK** (`claude_planner.py`, checked against the installed `anthropic/resources/messages/batches.py`): `params(text)` is the exact dict `propose` sends today (model, `max_tokens` 32000, adaptive thinking, `output_config` effort high + json schema, messages); `propose` calls `messages.create(**self.params(text))`. All these keys are in `MessageCreateParamsBase`; the batch `Request` is `{"custom_id", "params": MessageCreateParamsNonStreaming}`, no `stream`. `submit` → `messages.batches.create(requests=...).id`; `batch_status(id)` → `retrieve(id).processing_status`; `batch_results(id)` → `{item.custom_id: item.result}` over `results(id)` (any order); `cancel(id)`. `_answer(message)`, split out of `propose`, sets `last_call` and returns the text or raises `ModelAnswerUnusable`. `BatchAnswer(planner.Planner)`: `kind "claude"`, `name` = model, `propose` returns `_answer(message)` with `last_call["batch"] = True`.

**Poll** (`runner.poll_batches(conn, now, pl, setup)`, called by `__main__.one_pass` before `plan_due` whenever `pl.kind == "claude"`, `PLANNER_BATCH` on or off: rows sent before a switch to `off` are still read and settled). Per pending batch id:
- `ended` → each pending row of it, under `PLAN_LOCK`, state re-read: not `succeeded` → `failed`. Night no longer `candidate_night` → `stale` (nothing made late). Person no longer active (`ACTIVE_SQL`) → `superseded`. The night already has an `ok` or `skipped` run (only possible after a `PLANNER=none` pass) → `superseded`. Fresh `read_day_inputs`: `inputs_hash` differs or AI now off → `superseded`. Else `_make(..., now=row.plan_time, pl=BatchAnswer(...))` (checks use the time the prompt said), then in one transaction `_store` (plan_runs `started_at` = `submitted_at`) and state `used`. A paid answer is used even if read after the deadline.
- not ended and `now - submitted_at >= BATCH_WAIT` (90 min) → `cancel` (errors ignored), rows `late`. Rows with null `batch_id` follow the same deadline.
- A retrieve error: logged by class, tried next pass.

`failed`, `late`, `superseded` rows no longer block: `plan_due` in the same pass finds the night due and, since a row exists, takes the sync path (`PersonOff` when AI is off). A pending row makes `_due` return None (inside the lock too) whenever the planner is claude, batching on or off, so a sent request is never paid for twice. With `PLANNER=none` nothing polls; a pending row does not block, the rule plan is made, and a later claude pass marks the row `superseded` (rule above). Why sync as fallback, not a rule plan: the person then gets what they get today, at today's price, and only when the batch failed.

**Logs** (no id of any kind, no text): `plan batch sent` {`requests`}, `plan batch ended` {count per state}, `plan batch late` {`requests`}; `plan attempt` gets `batch: true`.

## Invariants this keeps

- **Re-plan inserts a new row; never overwritten**: a batch answer is one more `_store` insert; superseded answers insert nothing.
- **`settings.ai_advice` gate**: only AI-on people are claimed; AI off at apply → `superseded` → rule plan.
- **Tokens never logged or returned**; `last_used_at` is in no reply and no log.
- **Request logs hold no IDs**: no gateway line added; worker lines hold no user, batch or custom id.
- **UTC `timestamptz`**, **missing stays null** (`batch_id`, `settled_at`, old `replan_hash`), **delete cascades** (`plan_batch_requests`), **tests never call the network** (`batch_fakes.FakeBatchClient`).

New invariants (PR states them): an inactive person gets no fetch, build or plan; a night is batched at most once.

## Gates

Go needs `TEST_DATABASE_URL`; each gate first fails on the missing column, then is run once more with only the uncommitted 0010 applied to show it fails on its asserted number.

- **G1** `gateway/internal/db/migrate_0010_test.go`, database: a token inserted at 0009 has a non-null `last_used_at` after 0010; `replan_hash` and `plan_batch_requests` exist; down removes all three, `api_tokens` row count equal before and after (`migrationsUpTo`). After up, deleting a user who holds a `plan_batch_requests` row → 0 rows left for them.
- **G2** `gateway/internal/api/activity_test.go`, database: `last_used_at = now() - 2 h`, `GET /v1/me` 200 → `now() - last_used_at < 5 s`. Set to `now() - 30 min`, 3 requests → value and `updated_at` exactly unchanged. Bad token: 401, no row changed. Revoked token: `ErrNotFound`, value unchanged.
- **G3** same file, `schedScratchDB`: Oura users A (`last_used_at` = now − 14 d 1 min), B (now − 13 d 23 h), C (token created at pass time, `last_used_at` left at its default); one `RunDue` → A: 0 data requests, 0 `sync_runs`; B, C: 1 import each. Stamp A now, pass at +1 min → A: 1 import. Google: same for A and B, 0 vs 1 `freeBusy` call.
- **G4** `worker/tests/test_worker_scale.py` database: at 05:00, seeded users active / inactive (14 d 1 min) / no token, ClaudePlanner on `FakeClient`, batch off → `messages.create` 1 call; `recommendations` 1/0/0; `plan_runs` 1/0/0. `run_due` on Oura sleep users active / inactive → `label_runs` 1/0.
- **G5** same file, database: `read_state.last_import_started` = `started_at` of a kept daily run with `to_day - from_day = 40`; a kept daily run with 13 → None.
- **G6** `test_day_runner.py` D6 moved: 05:00 → 1 row; `prep_minutes` changed at 05:40 → 1; block added at 05:40 → 2; last night's row at 06:20 → 2; `plan_runs` ok × 2. `replan_hash` = SHA-256 of `{"busy":[...],"last_night":null}` exactly. A run with `inputs_hash` set and `replan_hash` null, then a block → 0 new rows. `test_d6_cap_counts_skipped`: runs `skipped, skipped`; last night's row at 06:00 adds none; 0 plans. Every `ok` and `skipped` row written has `replan_hash` equal to the hash worked out in the test; `failed` rows null.
- **G7** unit: `params("P")` equals the kwargs `FakeClient` saw for `propose("P")`; each batch request's `params` equals it, has no `stream`; `custom_id` matches `^[0-9a-f]{32}$` and is no user id.
- **G8** database, `PlanSetup(batch=True)`, `batch_fakes`: P1, P2 AI on, P3 off, 05:00. Pass 1: `batches.create` 1 call, 2 requests; `messages.create` 0; P3 1 rule plan (`ai_off_for_person`); P1, P2 0 plans; 2 rows `pending`. Pass at 05:01, `in_progress`: no new call, 0 plans. Ended, P1 succeeded, P2 errored; pass at 05:20 on a new connection and a new `ClaudePlanner`: P1 1 plan, `engine.kind` llm, `model_call.batch` true, its `plan_runs.started_at` = 05:00; P2 1 plan via 1 `messages.create`; states `used`, `failed`; P1's `plan_runs.replan_hash` non-null and equal to the test's own hash. A second claim `INSERT` for P1's night → still 1 row; `batches.create` stays 1.
- **G9** database: hash change after submit → the batch answer's sentinel text in 0 rows, 1 sync call, `superseded`. AI off after submit → 0 model calls, `ai_off_for_person`. `in_progress` at 06:30 → `cancel` 1, `late`, 1 sync call; a succeeded result after → still 1 plan. Yesterday's night ended → 0 plans, `stale`. First plan at 06:00 → `batches.create` 0, `messages.create` 1. Re-plan after `used` → sync, `batches.create` stays 1. Two threads apply one result → 1 plan. Person's tokens set 15 d old after submit → 0 plans, `superseded`. Pending rows, pass with `PlanSetup(batch=False)` and claude → result used, 1 plan, `messages.create` 0. Pending rows, `PLANNER=none` pass → 1 rule plan; then a claude pass with a succeeded result → still 1 plan, `superseded`. Two workers: a sync attempt (`batch=False`) held at `after_due_check` while a batch pass runs → 0 claimed rows for that person; released → 1 plan; next batch pass → `batches.create` 0. Reverse order (claim first, then the sync pass) → 0 `messages.create`, 1 plan after apply.
- **G10** logs in G8, G9: no UUID, batch id, custom id or prompt text; `plan batch sent` has `requests` 2.
- **G11** unit: `config.planner_batch()` unset → True, `off` → False, `maybe` → `SystemExit`.

## Assumptions

- A1 No token at all means inactive; every real person signs in, which makes one.
- A2 A prep-minutes or zone change no longer re-plans (the user's "only when last night's sleep or today's calendar changes"). Turning AI off still does (free).
- A3 `BATCH_WAIT` 90 min, window 1 h: with 05:00, the plan lands by about 06:30 at worst. No rule-plan placeholder meanwhile: it would use one of the 2 plans. Known worst case (the PR says so): a cancelled `late` batch may still bill requests it finished before the cancel, and the sync fallback pays again for that plan.
- A4 Nights missed while inactive are built on return; Oura's refresh token is assumed to survive 14+ days idle; if not, the person reconnects, as today.
- A5 Batch results are kept 29 days; a worker down longer marks rows `stale` without results.

## Out of scope (to `BACKLOG.md`)

Batch re-plans, if real runs show most nights re-plan; `plan_due` reads every active person each minute (skip before `PLAN_AT_LOCAL` first); `last_used_at` in `token list`; plans on open; webhooks; prompt caching.

## Order of work

Gates (G1–G11, D6 moved, `conftest.make_user` gives each user a fresh token; the Go scheduler fixtures `newSchedUser` and `gcalEnv.newUser` already call `addToken`, and no other Go test reaches `syncPersonSQL`, so no Go fixture changes) → 0010 → gateway → activity and `read_state` → re-plan hash and cap → batch → docs (`docs/project.md` Stack and invariants, and the Style "never mounted" exception gains the worker-only tables `plan_runs` and `plan_batch_requests`; `README.md`, `.env.example` `PLANNER_BATCH`, `BACKLOG.md`).

## Overlap

Edits none of `planner.py`, `prompt.py`, `advice.py` or their tests. Edits `runner.py`, `claude_planner.py`, `plan_schedule.py`, `config.py`, `__main__.py`, `tests/conftest.py`, `tests/test_day_runner.py`; new `tests/batch_fakes.py`, `tests/test_worker_scale.py`. Check them against `git diff origin/main...advice-time-fixes` before building.

## Open questions

- Q1 (Review 5): answered by the user 2026-12-18, "On by default". See Decisions 5.

## Review

1. **Medium** - Design 1 / Order of work. "No token = inactive" makes every existing fixture user with no token inactive. Existing Go tests that build people without a token (`oura`/`gcal` schedule tests, `sync_runs` tests) would start failing, and only `conftest.make_user` is listed as changed. Fix: list the Go fixtures to give a fresh token (or a `last_used_at` stamp), or state that those tests are edited in the gates commit.
2. **Medium** - Design 3 Submit. The submit step does not take `PLAN_LOCK` per person. A worker already past `_due` in `_plan_person` can store a sync plan while another worker claims the batch row, so a night gets a sync plan and a batch plan, and the 2-plan cap is broken. Fix: say submit takes the person's `PLAN_LOCK`, re-runs `_due` inside it, then claims. Add a two-worker gate.
3. **Medium** - Design 2. `read_day_inputs` returns `replan_hash`, but nothing says `_store` / `_plan_run_row` write it, including for skipped rows, failed rows and the batch-applied row. Left null, `due_night` treats the newest row as unchanged and never re-plans. Fix: say `_plan_run_row` takes and writes `replan_hash` on every ok and skipped row, and add a G6/G8 assertion that the stored value is non-null after a batch plan.
4. **Medium** - Design 3 Poll. `poll_batches` runs only when `setup.batch and pl.kind == "claude"`. If `PLANNER_BATCH=off` or `PLANNER=none` is set while rows are `pending`, nothing polls or settles them. `_due` stops blocking, a sync plan is made, and the paid batch answer is never read or marked. Fix: poll whenever pending rows exist and the planner is claude, or mark the rows `late` and cancel when batching is off. Add a gate.
5. **Medium** - Design 3 / A5 (Stop and ask: user data). Batch requests carry the health recap and Anthropic keeps batch inputs and results for 29 days. The plan sets `PLANNER_BATCH` to `on` by default without asking whether that retention is acceptable. Fix: put it to the user, or default `PLANNER_BATCH` to `off` until they agree.
6. **Low** - Design 3 Poll. A person who goes inactive between submit and apply still gets the batch plan stored, against the new invariant "an inactive person gets no plan". Fix: in the fresh-read step, also treat an inactive person as `superseded` and store nothing. Add a G9 case.
7. **Low** - Gates. The invariant "deleting a user deletes every row they own" has no gate for `plan_batch_requests`. "A night is batched at most once" is gated only through a re-plan; the `UNIQUE (user_id, night)` conflict is not. Fix: G1 deletes a user holding a row and asserts 0 rows left; G8 adds a second `INSERT` for the same night and asserts 1 row and 1 `batches.create`.
8. **Low** - Design 3 Poll (`late`). A cancelled batch may still bill requests already processed, and the sync fallback then pays again for the same plan. The plan does not say so. Fix: state it in A3 and the PR as a known worst case.
9. **Low** - G3. Person C is described as "no stamp change, token made now", which is unclear about what C's `last_used_at` is. Fix: say C's token is created at pass time with the default `last_used_at`.
10. **Low** - Docs step. `docs/project.md` Style allows an unmounted user-owned table only for secret tables, and `plan_batch_requests` is neither one. Fix: add the worker-only tables (`plan_runs`, `plan_batch_requests`) to that exception in the docs step.

## Decisions

1. **Applied another way**: checked the code, and the risk is not there. The only Go tests that reach `syncPersonSQL` (`Due`/`State`) are the scheduler tests, and their fixtures (`newSchedUser`, `gcalEnv.newUser`) already call `addToken`. All worker users come from `conftest.make_user`, which is already listed. Order of work now says so.
2. **Applied**: Submit claims each person under `PLAN_LOCK` taken with `pg_try_advisory_lock`, so a slow sync call never stalls the pass. It re-runs `_due` and the first-plan check, then inserts. Two-worker G9 cases were added for both orders.
3. **Applied**: Design 2 now says `_store`/`_plan_run_row` write `replan_hash` on every `ok` and `skipped` row, including the batch-applied one. `failed` rows stay null. G6 and G8 assert the stored value.
4. **Applied**: `poll_batches` runs whenever the planner is claude, with batching on or off. A pending row blocks `_due` whenever the planner is claude. With `PLANNER=none` the rule plan is made, and a later claude pass marks the row `superseded`, because the night already has a run. Two G9 cases were added.
5. **Applied another way** (user decision, 2026-12-18): asked, the user chose "On by default (Recommended)": their own key and data, 50% saved. `PLANNER_BATCH` stays `on` by default. The docs step adds to `README.md` that Anthropic keeps batch inputs and results for 29 days, and that `PLANNER_BATCH=off` turns batching off.
6. **Applied**: an inactive person at apply → `superseded`, nothing stored. A G9 case was added.
7. **Applied**: G1 deletes a user who holds a `plan_batch_requests` row and wants 0 rows. G8 makes a second claim insert and wants 1 row and `batches.create` still 1.
8. **Applied**: A3 states the double-bill worst case, and the PR will state it too.
9. **Applied**: G3 now says C's token is created at pass time, with `last_used_at` left at its default.
10. **Applied**: the docs step adds `plan_runs` and `plan_batch_requests` to the Style "never mounted" exception.
