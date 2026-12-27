# Handoff

_Last updated: 2026-12-26 (ec2-stack built and checked locally, pull request open). Older detail: `git show c673a08:handoff.md` (public-web and everything before)._

## Direction: EC2 replaces homeserver

The user, 2026-12-26, through the top session: "I plan to run this as an ec2 instance, normally fe and be can be on the instance, but the phone app might not be able to be there" and "EC2 replaces homeserver. I start the build for EC2. Real data goes there, not to homeserver". Nothing runs in AWS yet.

Three `feature` tasks, one after another:
1. **public-web**: merged (#50).
2. **ec2-stack** (this one): `deploy/ec2/`, the guides, `.env` copies ignored.
3. **Android APK**, once the address is live. iPhone users open the web page.

## Current work: ec2-stack (branch `claude/ec2-stack-372e5b`, plan `plans/ec2-stack.md`, risk high)

- `deploy/ec2/`: compose stack, Caddyfile, `sp`, `env.example`, `aws-create.sh`, nightly backup to disk and S3, restore check, and three guides: `SETUP.md`, `DATA-MOVE.md`, `BACKUP.md`. No Dockerfile and no app code changed.
- User answers: Caddy on the machine; a free DuckDNS name; S3 backups the machine may only add to; `deploy/homeserver/` kept and marked replaced; SSH only from listed addresses, like phonetic chess; soft delete is its own later task (`BACKLOG.md`).
- Gates G1-G9 seen red, then green (`gateway/cmd/gateway/ec2_test.go`). Local checks B1-B6 pass; results at the end of the plan.
- Build review: three rounds, 0 high; every finding fixed (`plans/ec2-stack.impl-review.md`, `.r2.md`, `.r3.md`). No fresh reviewer read the last fix: the folder rename in `BACKUP.md` step 4.
- Never run on real AWS: S3 refusing the machine (`SETUP.md` step 6 proves it before data moves), the arm64 build, the Let's Encrypt certificate, real mail, Oura and Google consent.
- Auto-merge: off (Invariants, `gateway/`, `deploy/`, and Stop-and-ask items). The user merges.

### What the user does by hand, in this order

1. Merge the pull request (the guide clones `main`).
2. `deploy/ec2/SETUP.md` steps 1-6: account check, CloudShell script, DuckDNS name, install, settings, start, checks from outside, backup proof. About $20 a month.
3. `deploy/ec2/DATA-MOVE.md`: stop the Mac's gateway and worker for good, move the data, compare counts, set your email, Forgot password.
4. Change the `~/SERVER.md` line "the sleep planner's real Oura data stays on the Mac".

### What the Android APK task needs

- The live address: `EXPO_PUBLIC_API_URL=https://<name>.duckdns.org`, a build setting. It must answer `/healthz` over https first.
- `SIGNUP=invite`: each new person needs a code (`sudo sp exec gateway /gateway invite create`).
- SMTP working on the machine, or nobody can sign up or reset a password.
- The phone's Privacy words say deletion is "at once"; backups keep rows up to about 30 days. The soft-delete task owns that text.

## Decisions still in force

- Default model `claude-haiku-5-5`, effort `high`, `max_tokens` 32000 (`plans/llm-prompt-3.md`).
- `PLANNER` unset or `none` → rule plans only. Per person, `settings.ai_advice` false → rule plans, nothing sent.
- `PLANNER_BATCH` on by default: the night's first plan goes in a batch (stored by ~90 min after `PLAN_AT_LOCAL` at worst).
- `sleep_planner` holds the user's real Oura data; tests use `sleep_planner_test`. A paid test run uses its own scratch database (`sleep_planner_try`).
- Phone app: Expo; others get an Android APK, iPhone users the web page from a link (no paid Apple account).
- Auto-merge: the repo setting is on, with the `checks` job required on `main` (`docs/project.md`, "Auto-merge"). Agents keep it off until `AGENTS.md` has the line that allows it (Needs the user, 9).
- Shared skills and agents live in the agent kit, not this repo. A change to them is made there, never by PR here.
- homeserver has no Go or Node: run the toolchain in Docker (`docs/gotchas.md`, last entry). The Mac's sandbox notes are there too.

## Local branches on the Mac: prompt-test-9, prompt-size-test, prompt-test-8 (not pushed)

- `prompt-test-9` = `advice-time-fixes` (prompt-9) plus `scripts/prompt_size_test.py`. The user wants a model call near 10 s (it is ~80 s, mostly thinking). Paid run not done yet: `run --paid --variants A --runs 5 --effort off,low` (`plans/prompt-size-test.md` on that branch).
- `prompt-test-8` has the real prompt-8 results. `prompt-size-test` is the older copy on prompt-7.

## Needs the user

- The four steps above. Do not follow the homeserver runbooks.
1. `make demo-snapshot` once in the main folder on the Mac, if the demo should work on EC2 (`DATA-MOVE.md` part 6 copies it). The Mac's database needs no `make migrate` first: the EC2 gateway does it.
2. The paid speed run on `prompt-test-9` (above).
3. An untracked `.env.swp` was seen in the Mac's repo root. It may hold secrets. Git now ignores it. Delete it if vim is closed.
4. No real mail has been sent yet: the `SMTP_*` settings are needed on EC2.
5. Google Calendar in Testing mode ends every 7 days (last known reconnect date: about 2026-12-23).
6. On or after 2026-12-22: claim the Max plan's API credits.
7. Old merged branches on GitHub may be deleted.
8. The phone app was never tried on a real phone: Expo Go (README, "Phone app"), and check its clock times there.
9. Auto-merge: `cp /home/dev/agent-kit/AGENTS.md AGENTS.md` on a branch, then merge it (agents are denied that file). Until that line is on `main`, auto-merge stays off.

## Open work

- Add `Auto-merge` to the "read this file by heading" line in `docs/project.md`, "Agents and skills".
- `BACKLOG.md`. Phase 4 of `plans/day-plan.md`: the real run against the real calendar.
- The worker checks once a minute (`TICK_SECONDS = 60`); a direct model call takes ~80 s.
