# Build review: auto-merge, round 1 (alone, all checks)

`origin/main...334de66`.

1. **Medium.** `docs/project.md:103`, the phone app bullet. It matches the plan, but it does not name files, and some risky ones fit none of its words (read on `origin/mobile-app`). `mobile/src/ui/common.tsx` holds the input every password is typed into (`secureTextEntry={props.secure}`), the same thing plan round 3 rated Medium for web. `mobile/src/lib/config.ts` decides whether a token may go over plain HTTP. `mobile/src/ui/Onboarding.tsx` (writes settings), `mobile/src/ui/App.tsx`, `mobile/index.ts` and `mobile/metro.config.cjs` are the page shell or build config. An agent could rule any of these out and auto-merge it once PR 45 lands. Smallest fix, words only (G6 stays green): "The phone app: its token storage, gateway address and its HTTPS check, sign-in, account, settings and onboarding code, shared input code, app shell and entry point, lint script, TypeScript, bundler and app config, and package files."

2. **Low.** `.github/workflows/ci.yml:64`. A skipped test can leave the job green. Node counts a skipped suite (`describe.skip`, `describe(..., { skip: true })`) under `suites`, not `skipped`, so the summary still says `skipped 0` while the tests inside never run. `todo` tests (which may fail without failing the run) and pytest `xfail` also match no pattern. No web, phone or worker test uses these today. The Node behaviour is from my knowledge of its runner; it was not run here. Smallest fix: add `# SKIP|# TODO|[1-9][0-9]* xfailed` to the `grep -E` pattern and check it with one `describe.skip` in the proof branch.

3. **Low.** `docs/project.md:106`, "The check itself". New files can replace a listed one and are on no list. GNU make reads `GNUmakefile` or `makefile` before `Makefile`, `Makefile:2` includes a force-added `.env` as make code, and Vite picks `web/vite.config.js` before `vite.config.ts`. A pull request adding one could turn the check green without testing and auto-merge. Smallest fix: add to that bullet "or any new makefile, `.env` file or build config file" (write `.env` without backticks, so G6 does not look for it).

4. **Low.** `handoff.md:124-130`. Plan Design 3 says this section holds the ruleset id and the undo. It has no id, and only points to `docs/project.md` for the undo. The id does not exist until settings step b. Smallest fix: after step b, add the id (and the two undo commands, or keep the pointer) to this section.

## Decisions

Fixed in the commit that adds this file. These go past the frozen plan's text, which stays as graded.

1. **Fixed.** The bullet now names the gateway address and HTTPS check, privacy, onboarding, shared input code, app shell, entry point and bundler config.
2. **Fixed.** Run on Node 26.15 and pytest 9.2: a skipped suite prints `# SKIP` with `skipped 0`, a failing todo test prints `# TODO` and exits 0, and `xfail` prints `1 xfailed, 1 xpassed` and exits 0. The step now matches all of these.
3. **Fixed.** Any new makefile, .env file or build config file waits for the user.
4. **Open until settings step b.** The ruleset id goes into `handoff.md` once the ruleset exists.
