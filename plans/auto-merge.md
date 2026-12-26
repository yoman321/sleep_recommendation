# Auto-merge: the rules, a GitHub check, and a main branch that needs it

_Status: frozen 2026-12-26. Risk: normal._

Asked by the user, 2026-12-26: "I want to allow auto merge for this project, set it up", then "Rules plus CI. Add the rules and GitHub tests, then require those tests before any merge". That approves the `AGENTS.md` line and the two GitHub settings below. They were also told that every file in `db/migrations/` waits for them, and chose to build this before PR 45 (`mobile-app`).

## Goal

1. **No machine checks a pull request.** There is no `.github/`. Tests run only where an agent runs them.
2. **Nothing stops a red merge.** `main` has no rule, and `gh pr merge --auto` merges at once when nothing is required.
3. **Agents have no rule for auto-merge.** The `feature` skill (step 10) keeps it off until `docs/project.md` has `## Auto-merge`, and `AGENTS.md` says every merge must be asked for.

**Done when** the job `checks` runs every test (database ones included), vet, lint and build on each pull request; `main` refuses a merge without it, for everyone; the repo allows auto-merge; and the rules say which pull requests wait for the user.

## Design

Files: `.github/workflows/ci.yml` (new), `docs/project.md`, `AGENTS.md`, `README.md`, `handoff.md`.

### 1. The check: `.github/workflows/ci.yml`

One workflow `ci`, one job `checks`. The job name is the required check's name; a comment says that renaming it blocks every merge.

- `on: pull_request` with no branch or path filter, and `push` to `main`. A filtered-out required check never reports, and the pull request waits forever. Never `pull_request_target`: the job runs the pull request's own code.
- `permissions: contents: read`. No secret is named, so there is no API key and no paid call is possible.
- `concurrency`: group `ci-${{ github.event.pull_request.number || github.sha }}`, `cancel-in-progress: true`. A new push cancels the old run of that pull request; runs on `main` never cancel each other.
- `runs-on: ubuntu-24.04`, `timeout-minutes: 20`, `defaults.run.shell: bash`. Naming bash turns on `pipefail`; without it, `| tee` would hide a failed test.
- Actions, each pinned by commit SHA with the version in a comment (SHAs and inputs checked 2026-12-26):
  - checkout v7.0.1 `3d3c42e5aac5ba805825da76410c181273ba90b1`, `persist-credentials: false`
  - setup-go v7.1.0 `d8cbb8045d7f43706b9177cceb36c1f91a6644d5`, `go-version: "1.25"`, `cache: false`
  - setup-node v7.2.0 `8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce`, `node-version: "26"`
  - setup-python v7.1.0 `6d4fd22b20465ccc0f7354476588e8df7c9ca0e0`, `python-version: "3.14"`

Steps after those, with `CI_DB=postgres://sleep:sleep-dev-only@localhost:55432/sleep_planner?sslmode=disable` as job env (the throwaway password already in `deploy/compose.yaml`):

```bash
make setup
make db-up
make migrate DATABASE_URL="$CI_DB"
GOFLAGS=-v make test-full TEST_DATABASE_URL="$CI_DB" 2>&1 | tee "$RUNNER_TEMP/test.log"
# step "no test skipped"
grep -q -- '--- PASS: TestCLIProcess' "$RUNNER_TEMP/test.log" || { echo "a database test is missing from the log"; exit 1; }
if grep -nE -- '--- SKIP:|[1-9][0-9]* (subtests )?skipped|skipped [1-9]' "$RUNNER_TEMP/test.log"; then exit 1; fi
make vet lint build
```

- Only make targets, so PR 45's `mobile-setup` and phone checks join by themselves.
- `make db-up` gives the project's own Postgres 16, so there is no second definition to keep in step.
- `make migrate` comes first: on a brand-new database `TestCLIProcess` can fail with "relation users does not exist" (`docs/gotchas.md`).
- Database URLs are make variables because `.env` beats the shell.
- `go test` hides skips without `-v`; `GOFLAGS` adds it with no Makefile edit. The three patterns are Go's, pytest's (`1 skipped`, `1 subtests skipped`) and Node's (`skipped 1`; a clean run prints `skipped 0`). The last two were read in the installed source of pytest 9.2.0 and Node 26.15, whose default reporter is `spec`, pipe or not. The first `grep` fails the job if `-v` ever stops working, so the skip check cannot go blind.

### 2. GitHub settings, in this order

**a.** Push, open the pull request, see `checks` pass on it (G1, G2). The GitHub Actions app id is 15368 (checked).

**b.** Open the proof pull request (Gates, G3 and G4), then add the ruleset:

```bash
gh api -X POST repos/yoman321/sleep_recommendation/rulesets --input - <<'JSON'
{"name":"main needs checks","target":"branch","enforcement":"active","bypass_actors":[],
 "conditions":{"ref_name":{"include":["refs/heads/main"],"exclude":[]}},
 "rules":[{"type":"required_status_checks","parameters":{
   "strict_required_status_checks_policy":false,
   "required_status_checks":[{"context":"checks","integration_id":15368}]}}]}
JSON
```

**c.** Last, once the rule is seen working, the switch. Earlier, `--auto` would merge with no gate:

```bash
gh api -X PATCH repos/yoman321/sleep_recommendation -F allow_auto_merge=true
```

Undo (also in `docs/project.md`): `gh api -X PATCH repos/yoman321/sleep_recommendation -F allow_auto_merge=false`, and `gh api -X DELETE repos/yoman321/sleep_recommendation/rulesets/<id>` (`gh api repos/yoman321/sleep_recommendation/rulesets` lists the id).

- **No bypass**: "before any merge" includes the owner. The undo is the way out if GitHub Actions is down.
- **Tied to GitHub Actions**, so no other app or token can post a fake `checks`.
- **Branches need not be up to date.** Auto-merge does not update a branch, so with several sessions a strict rule would leave green pull requests stuck. The cost: two pull requests, each green, can break `main` together. The run on `main` shows that, and a red `main` is fixed first.

**Effect on PR 45:** once the ruleset is on, it is blocked until this pull request merges and `mobile-app` gets a new push, because its merge has no `ci.yml` before that. Tell that session.

### 3. The rules

**`docs/project.md`**: a new `## Auto-merge` section just before `## Agents and skills`: the kit's intro, then two lines on the check (name, what it runs, no bypass, a branch opened before `ci.yml` needs `main` merged in, the undo). Then the list. Bullets hold only real paths in backticks, so G6 can check them:

- All of `gateway/`: auth, tokens, keys, who can reach the API, and every read, write and delete of user data.
- All of `worker/`, plus `data/research/` and `docs/label-spec.md`, which it loads: anything that can charge, changes what is sent to a model, or rewrites stored nights. Its tests too: their fakes keep the paid client out.
- Deploy, Docker, CI, server config: `.github/`, `deploy/`, `.dockerignore`.
- The web app's token, sign-in, settings and page shell: `web/index.html`, `web/src/main.tsx`, `web/src/config.ts`, `web/src/lib/api.ts`, `web/src/lib/demo.ts`, `web/src/lib/onboarding.ts`, `web/src/lib/screens.ts`, `web/src/lib/settings.ts`, `web/src/ui/App.tsx`, `web/src/ui/Auth.tsx`, `web/src/ui/Onboarding.tsx`, `web/src/ui/Settings.tsx`, `web/src/ui/common.tsx`.
- Other ways to leak or delete user data: `scripts/` (runs with every setting of the secrets file), and `.gitignore`, which keeps that file and the health-data snapshot out of this public repo.
- The phone app (not on `main` yet, so in plain words with no path): its token storage, sign-in, account and settings code, lint script, TypeScript and app config, and package files.
- Any migration: `db/migrations/`. Any new delete of stored data.
- Dependencies: `web/package.json`, `web/package-lock.json`, or any new package file (Go's and Python's are under the folders above).
- The check itself: `Makefile`, `.env.example`, `web/scripts/lint.ts`, `web/tsconfig.json`, `web/vite.config.ts`, `web/src/node-shims.d.ts`, `web/src/vite-env.d.ts`, or any new type-declaration file; any test deleted, skipped or loosened.
- The rules: `AGENTS.md`, `CLAUDE.md`, `.claude/`, and in `docs/project.md` the Commands, Style, Invariants, Auto-merge, and Agents and skills sections and the Paid calls line.

`Makefile` and the check's config are listed because a pull request runs its own copy of them: it could turn its own check green.

**What is left to auto-merge**, for the user to judge (the pull request body says it too):

- the web dashboard: `web/src/ui/Dashboard.tsx`, `web/src/ui/Icons.tsx`, `web/src/styles.css`;
- its display logic, in `web/src/lib/`: `coach.ts`, `dayline.ts`, `focus.ts`, `format.ts`, `now.ts`, `plan.ts`, `reads.ts`, `sky.ts`, `theme.ts`, `time.ts`;
- tests added in `web/tests/`;
- docs: `README.md`, `BACKLOG.md`, `handoff.md`, `LICENSE`, `AGENTS_template.md`, `docs/architecture.md`, `docs/gotchas.md`, the other parts of `docs/project.md`, and `plans/`;
- once it lands, the parts of the phone app its bullet does not name.

So every gateway, worker and database change waits. Wide on purpose: when in doubt a path waits, and removing a line later is the user's call.

**`AGENTS.md`**: only the last sentence of the Boundaries line changes, to the kit's text (kit `AGENTS.md` line 40). No agent writes this file by any route: `AGENTS.md` line 7 forbids it and `.claude/settings.json` denies it. The user runs this in the worktree, and the session commits the result (that line is the only difference today; G7 checks):

```bash
cp /home/dev/agent-kit/AGENTS.md AGENTS.md
```

Until that line lands, auto-merge stays off, since `AGENTS.md` wins.

**`README.md`**: one Layout line for `.github/workflows/ci.yml`, after `LICENSE`.

**`handoff.md`**: one new section just before `## Decisions still in force`, not the usual full rewrite, because PR 45 rewrites the top. It holds the state, the ruleset id, the undo, and one follow-up for after PR 45: add `Auto-merge` to the "read this file by heading" line. Losing that note opens nothing: the list already covers the phone app.

This pull request hits the list itself, so the user merges it.

## Invariants this keeps

- No invariant changes. Tests reach no paid call and no network API; CI holds no key.
- Every compose file publishes on 127.0.0.1 only: `deploy/compose.yaml` is used as it is.
- No real data in CI: the database is new in each run, and `demo/snapshot.jsonl` is never committed.

## Gates

Shell checks, no new test file. This plan's frozen commit is the gates commit. Run G1, G5, G6 and G7 before any change and paste the red output in the pull request. `R=repos/yoman321/sleep_recommendation`.

- **G1, the check runs.** `gh api $R/commits/<head sha>/check-runs --jq '[.check_runs[]|select(.name=="checks" and .conclusion=="success")]|length'`: 0 before, 1 after.
- **G2, database tests ran.** In that run's log: `--- PASS: TestCLIProcess` once or more, `--- SKIP:` 0 times, worker at least 283 passed, web at least 105 pass. Before: no run exists.
- **G3, a skip turns it red.** Branch `ci-proof` from `auto-merge`, plus one skipped test each in `gateway/internal/normalize/ci_proof_test.go`, `worker/tests/test_ci_proof.py` and `web/tests/ci_proof.test.ts`. Pull request to `main`, titled "DO NOT MERGE: CI proof". `checks` is `failure`, at step "no test skipped", and that step prints three kinds of match: `--- SKIP:`, `1 skipped` and `skipped 1`. Wait for the run to end before the next push.
- **G4, a failing test turns it red.** Second commit there: `t.Fatal` in place of the Go test's `t.Skip`. `checks` is `failure`, at the test-full step.
- **G5, red cannot merge.** `gh pr view <proof> --json mergeStateStatus`: `UNSTABLE` before the ruleset (it could merge), `BLOCKED` after. This feature's pull request reads `CLEAN` under the same rule, so the check is what blocks. (`UNKNOWN` means GitHub is still working it out: read again.) `gh api $R/rules/branches/main --jq length`: 0 before, 1 after. The ruleset's `bypass_actors` has length 0. `gh api $R --jq .allow_auto_merge`: `false` before, `true` after step c.
- **G6, the list is real.** `grep -c '^## Auto-merge$' docs/project.md`: 0 before, 1 after. Every backticked path in the section's bullets exists in the tree: 0 missing. And nothing is forgotten: `git ls-files` minus those paths, `plans/` and `web/tests/` leaves exactly the 20 files named under "What is left" (`docs/project.md` is not one: it is listed for some sections).
- **G7, the merge line.** `diff AGENTS.md /home/dev/agent-kit/AGENTS.md | grep -c '^[<>]'`: 2 before, 0 after.

Never try to merge the proof pull request and never turn on auto-merge for it: if the rule were broken, that would land on `main`. After G5: `gh pr close <proof> --delete-branch`, then check that `git ls-remote origin ci-proof` prints nothing and `main`'s SHA has not moved because of it. The closed pull request stays in GitHub's list.

Also checked, not a gate (it passes before the work): on the final commit, after a fresh `git fetch origin`, `git merge-tree --write-tree HEAD origin/mobile-app` exits 0, so PR 45 merges cleanly. The exit code goes in the pull request.

## Assumptions

- A1. The tests pass on a GitHub runner as they do in the dev container. If one fails there, its cause is fixed; it is never skipped.
- A2. Squash merge is allowed in the repo (the `feature` skill uses `--squash`). Checked: `allow_squash_merge` is true.
- A3. The ruleset does not force a pull request. A direct push to `main` is refused unless that exact commit already passed `checks`. Agents are denied such pushes already.

## Out of scope

Nothing goes to `BACKLOG.md` (PR 45 edits it). Not done, not asked for: required reviews, a merge queue, dependency caching, building the Docker images in CI, automatic deploys.

## Open questions

No decision is open. One action needs the user's hand: the `cp` for the `AGENTS.md` line (Design 3). Everything else can be built before it; G7 stays red until it is done.

## Review round 1

1. **High.** Design 3, the "can charge, or changes what is sent to a model" bullet. It misses files that build the request. `runner.py` sends `recap.build_recap`'s lines (the person's health data) in the prompt. `prompt.py` imports `advice.py`, `day_plan.py` and `recap.py`, and puts the research findings and rules values into the text. `claude_planner.py` builds the answer schema from `advice.CATEGORIES`, `recap.LINE_KEYS` and `checks.REQUIRED`/`REASON_KEYS`. A change to any of these changes what is sent to a model, or its size and cost, and would auto-merge. Smallest fix: add `worker/sleepworker/recap.py`, `advice.py`, `checks.py`, `day_plan.py`, `research.py`, `worker/rules/` and `data/research/`, written in full.

2. **High.** Design 3, the list. It has no line for "anything that could leak user data" (`AGENTS.md`, Stop and ask) and misses the files that do that work. `gateway/internal/demo/snapshot.go` picks which of the real person's rows go into the snapshot that anonymous demo visitors are served. `gateway/internal/store/store.go`, `store/reads.go` and `api/reads.go` scope every read and write to its owner. `api/respond.go` logs request errors. `providers/oura/sync.go` and `providers/oura/schedule.go` use and commit refreshed OAuth tokens, but only `client.go` is listed. A pull request editing only these hits no listed path. Smallest fix: add a "Could leak user data" bullet with `gateway/internal/demo/`, `gateway/internal/store/`, `gateway/internal/api/`, `gateway/internal/providers/` and `web/src/ui/Settings.tsx` (password change). Whole folders also replace the long per-file lists under Auth.

3. **Medium.** Design 3, `AGENTS.md`. The plan has the builder try the edit and fall back to the user only if it is refused. `AGENTS.md` line 7 says "Fixed: agents never change it", and `.claude/settings.json` denies `Edit(./AGENTS.md)`. The user approved the line, not an agent writing the file. If the deny rule does not catch the way the builder writes, the rule is broken silently. Smallest fix: the builder never writes it; the user runs the `cp` (or makes the one-line edit), and G7 checks it. Say so in Open questions as a sure action, not a possible one.

4. **Medium.** Design 3, `handoff.md` follow-up, and "The check itself". The plan puts the phone app's paths off until after PR 45, in a `handoff.md` note. Once PR 45 merges, auto-merge is on and `mobile/scripts/lint.ts` (part of `make lint`), `mobile/tsconfig.json` and `mobile/src/secure.ts` are on no list, so a pull request can loosen its own phone check and merge. `handoff.md` is rewritten whole each session (`AGENTS.md`), and PR 45 is rewriting it now, so the note can be lost. Smallest fix: add a bullet now, in plain words with no backticked path (G6 stays green): the phone app's token storage, sign-in, lint script, TypeScript and app config, and package files wait for the user.

5. **Low.** Gates G3. The proof only shows the Go skip pattern firing. The pytest (`[1-9][0-9]* skipped`) and Node (`skipped [1-9]`) patterns have no gate: a wrong one passes every run and looks the same as a right one. Smallest fix: the first proof commit also adds one skipped pytest test and one skipped Node test, and G3 asserts the step's printed matches include all three.

6. **Low.** Gates, "Also checked". `git merge-tree --write-tree HEAD origin/mobile-app` passes today because this branch has none of the edits yet, so it says nothing about the claim "PR 45 merges cleanly". Smallest fix: run it on the final commit, after a fresh `git fetch`, and put the exit code in the pull request.

## Decisions round 1

1. **Applied another way.** The claim holds, and the finding's own list is short too: `prompt.py` also sends every fact from `facts.py`, and `recap.py` formats its times through `rule_plan.py`. So the whole of `worker/sleepworker/`, plus `worker/rules/` and `data/research/`.
2. **Applied.** Whole gateway folders replace the per-file lists, `web/src/ui/Settings.tsx` is added, and the heading now names leaks. Also added: `.gitignore` and the web files that handle the token, the page shell or the AI switch. Design 3 says what is left to auto-merge.
3. **Applied.** No agent writes `AGENTS.md` by any route. The user runs the `cp`, the session commits it, G7 checks it.
4. **Applied.** A phone app bullet goes in now, in plain words with no path. The `handoff.md` note keeps only the heading line.
5. **Applied.** The proof skips one test in each of Go, pytest and Node, and G3 wants all three matches. Checked in the installed source: pytest 9.2.0 prints `1 skipped`, Node 26.15 prints `skipped 1`. pytest can also print `1 subtests skipped`, which the old pattern missed, so it is widened.
6. **Applied.** The merge check runs on the final commit after a fresh fetch, with its exit code in the pull request.

## Review round 2

1. **Medium.** Design 3, "What is left to auto-merge", `gateway/internal/normalize/`. It is not only field mapping: it decides which stored rows are deleted or rewritten. `OuraSleep` returns `deleted` for `type=deleted`, `providers/oura/sync.go` then removes the typed row (`case typedDeleted`), and every other document is upserted over the stored values. A wrong edit here deletes or blanks the person's health data on the next sync, and would auto-merge (`AGENTS.md`, Stop and ask: data loss). Smallest fix: add `gateway/internal/normalize/` to the list and drop it from the "left" sentence.

2. **Medium.** Design 3, "What is left to auto-merge", `scripts/`. `scripts/smoke.sh` makes a user and a Bearer token, keeps the token out of the process list, and deletes a user in whatever database `DATABASE_URL` names. `make smoke` runs it with all of `.env` exported (`Makefile` lines 2-3), so SMTP, OAuth and model keys are in its environment. An edit can print or send them, or delete the wrong rows, with no check running it in CI. Smallest fix: add `scripts/` to the list and drop it from the "left" sentence.

3. **Low.** Design 3, the auth and leak bullet, web files. `web/src/lib/onboarding.ts` is left to auto-merge, but `withStep` builds the whole `settings` object that `PUT` replaces (`Onboarding.tsx` line 18). If it drops `ai_advice: false`, the missing key means on, and the person's data goes to a model. Decision 2 meant to list the files that handle the AI switch. Smallest fix: add `web/src/lib/onboarding.ts`.

4. **Low.** Design 3, "The check itself". `web/tsconfig.json` includes `src`, so `web/src/node-shims.d.ts` and `web/src/vite-env.d.ts` are read by `make vet`. A loose declaration there can turn a type error green, and neither file is listed. Smallest fix: add both paths to that bullet.

## Decisions round 2

1. **Applied another way.** The claim holds. With `normalize/` added, every gateway file waits, so one `gateway/` line replaces the folder list. A new gateway folder is then covered too.
2. **Applied.** `scripts/` is on the list.
3. **Applied.** `web/src/lib/onboarding.ts` is on the list.
4. **Applied.** Both files are listed, plus any new type-declaration file, since `web/tsconfig.json` also reads `tests` and `scripts`.

Also, a pass over every file no bullet covered. Added: the rest of `worker/` (its tests' fakes keep the paid client out), `docs/label-spec.md` (the worker loads it at start), `web/src/main.tsx` (the page's entry point), and the Paid calls line and Agents section of `docs/project.md`. "What is left" now names every remaining file, and G6 checks that against `git ls-files`.

## Review round 3

1. **Medium.** Design 3, "What is left to auto-merge", `web/src/ui/common.tsx`. It is sign-in code. `Field` is the input that every password and emailed code is typed into (`Auth.tsx` lines 65, 108, 142, 190-191, `Settings.tsx` lines 114-115), `useSubmit` runs each sign-in, sign-up, reset and password change, and `message` writes their errors. An edit here sees every password, or can show it as plain text (`type={props.type ?? "text"}`), and would auto-merge (`AGENTS.md`, Stop and ask: login, leaks). Smallest fix: add `web/src/ui/common.tsx` to the web sign-in bullet, drop it from the "left" sentence, and make G6's count 20.

2. **Low.** Design 3, "The rules" bullet, `docs/project.md`. Its Style section is left to auto-merge ("the other parts"), but it holds security rules that agents build by: tables with secrets are never mounted, token routes go through `s.handle` where the owner is checked, per-IP limits go through `s.limited`, and `make lint` refuses `localStorage`. A docs-only pull request could loosen one and merge unseen. Smallest fix: add Style to the listed sections.

## Decisions round 3

1. **Applied.** `web/src/ui/common.tsx` is on the list; G6 counts 20 files.
2. **Applied.** Style joins the listed sections of `docs/project.md`.

Last round. Both fixes only add to the list. Nothing is open, so the plan is frozen.
