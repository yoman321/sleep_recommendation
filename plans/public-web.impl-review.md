# public-web: build review, round 1

Three lenses, cross-checked, each finding verified against the code. CONFIRMED 7 (one of them found by two lenses), REJECTED 0, disputes 0.

### security

1. **Low.** `gateway/internal/api/page.go:63-64`. `LoadPage` refuses a symlinked `index.html` and symlinked files in `assets/`, but not `assets/` itself: `os.ReadDir` follows a symlinked folder, and `readRegular`'s `Lstat` resolves every part of the path but the last. So if `assets` is a link, the `.js` and `.css` files of a folder outside `WEB_DIR` are served with no token. That breaks the new invariant ("only files read from that folder at start") and D1's "no symlink". Smallest fix: before `ReadDir`, `os.Lstat(folder)` and return an error naming it unless `fi.IsDir()`.

   CONFIRMED: `gateway/internal/api/page.go:57-58` joins `assets` and calls `os.ReadDir`, which follows a link, with no `Lstat` on the folder first; `readRegular` (`page.go:86`) only Lstats the last path part. In a scratch folder with `web/assets` linked to an outside folder, `stat` (no `-L`) reports `web/assets` as `symbolic link` and `web/assets/a.js` as `regular file`, so it passes `IsRegular()`. No G2 case links the folder itself (`page_test.go:173-179` links only `index.html` and `assets/x.js`). Needs someone who controls `WEB_DIR`'s contents, so Low stands.

Cross-check: read the `gates-plan` and `rules` files. Nothing to add, nothing disputed, and neither repeats #1.

### gates-plan

1. **Low (gates).** `web/tests/build.test.ts:34-40`, against gates commit `7d41609`. A gate file changed after the gates commit (in `8e7bc79`): `existsSync(pub) ? readdirSync(pub) : []` became a `try` with a bare `catch`. The bare `catch` takes every error for "no such folder", not only a missing one (`web/public` being a file, or unreadable, now passes the guard), so the gate is a little looser. `plans/public-web.md`, "Build notes", says "None changes a gate", and note 3 is such a change. Smallest fix: in the `catch`, rethrow unless the error's `code` is `"ENOENT"`, and have the Build notes (and the PR body) say that the G6 guard changed after the gates commit, and why.

   CONFIRMED: `git diff 7d41609 HEAD -- web/tests/build.test.ts` shows `existsSync(pub) ? readdirSync(pub) : []` replaced by `try { readdirSync(..., { recursive: true }) } catch {}`, and `git log origin/main..HEAD` on that file names `8e7bc79` after the gates commit. `web/tests/build.test.ts:35-39` swallows every error, so an unreadable or non-folder `web/public` gives `[]` and passes. `plans/public-web.md`, "Build notes", says "None changes a gate", while note 3 there describes this edit. (`recursive: true` makes the listing no looser; only the bare `catch` does.)

2. **Low (plan, D6 handoff).** `handoff.md:41` ("Auto-merge is on for the repo") and "Needs the user". The rewrite dropped two items from `origin/main`'s handoff that are still open on this base: (a) the user has to run `cp /home/dev/agent-kit/AGENTS.md AGENTS.md`, and "until that line is on `main`, auto-merge stays off". `AGENTS.md:40` still lacks the auto-merge words (the only difference from the kit's copy). (b) Add `Auto-merge` to the "read this file by heading" line in `docs/project.md`; line 174 still lacks it, and `BACKLOG.md` does not hold it. As written, the next session reads that auto-merge is simply on, while `AGENTS.md` does not yet let an agent turn it on. Smallest fix: put both items back in `handoff.md` under "Needs the user" / "Open work", and reword line 41 to say the repo setting is on but agents keep it off until `AGENTS.md` has the line.

   SAME AS rules #1.

   CONFIRMED: `git show origin/main:handoff.md` has both items under "Auto-merge" (the `cp /home/dev/agent-kit/AGENTS.md AGENTS.md` line with "auto-merge stays off", and "add `Auto-merge` to the read-by-heading line"). `diff AGENTS.md /home/dev/agent-kit/AGENTS.md` still differs at line 40 (no auto-merge words here); the "Agents and skills" line in `docs/project.md` still lists no Auto-merge; `grep -i auto-merge BACKLOG.md` finds nothing; the new `handoff.md` says only "Auto-merge is on for the repo".

### rules

#### 1. Medium. `handoff.md` (rewrite; line 41 of the new file): two open items are lost

The old handoff (`git show origin/main:handoff.md`, lines 101 and 104) held two things still to do:

- The user runs `cp /home/dev/agent-kit/AGENTS.md AGENTS.md`. "Until that line is on `main`, auto-merge stays off."
- Add `Auto-merge` to the "read this file by heading" line in `docs/project.md`.

Neither is done: `AGENTS.md` still differs from the kit copy in its Boundaries line, and the heading line in `docs/project.md` ("Agents and skills") does not name Auto-merge. Neither is in the new handoff or `BACKLOG.md`. The new text says only "Auto-merge is on for the repo", so the next session thinks nothing is pending. `AGENTS.md` asks for a handoff the next session can pick up from.

Smallest fix: put both back, one line under "Needs the user" (the `cp`) and one under "Open work" (the heading line).

SAME AS gates-plan #2. Its added point holds too: line 41 should say the repo setting is on, but agents keep it off until `AGENTS.md` has the line.

CONFIRMED: `git show origin/main:handoff.md` lines 101 (the `cp`, "auto-merge stays off") and 104 (heading line); neither is in the new `handoff.md` (line 41 says only "Auto-merge is on for the repo") nor in `BACKLOG.md`; `diff AGENTS.md /home/dev/agent-kit/AGENTS.md` still differs at line 40; `docs/project.md:174` heading list has no Auto-merge.

#### 2. Low. `README.md:152-158` and `docs/project.md:70`, `:83`: docs still send real data to homeserver

The user's decision, recorded in `handoff.md`, is "Real data goes there [EC2], not to homeserver", and "Do not follow the homeserver runbooks for real data". `README.md` "Run it on homeserver (public)" still tells the reader to follow three runbooks in order, the third being `DATA-MOVE.md` (real data into the homeserver stack). `docs/project.md` Databases still says the data lives there after that runbook. Only the Stack line at `:84` mentions EC2. `AGENTS.md` (Sessions): a change of direction updates what it invalidated.

Smallest fix: one sentence at the top of the README section and on `docs/project.md:70`: EC2 replaces homeserver; do not run `DATA-MOVE.md`; wait for the EC2 guide.

CONFIRMED: `README.md:152-158` still lists `DATA-MOVE.md` (real data into the homeserver stack) as step 3 and `docs/project.md:70` says the data lives there after it, while `handoff.md` says "Do not follow the homeserver runbooks for real data". Note: the `AGENTS.md` Sessions list sends a change of direction to `handoff.md` (done) and setup changes to `README.md`; `plans/public-web.md` "Out of scope" already says the homeserver runbooks go stale once EC2 replaces it.

#### 3. Low. `docs/project.md:99` (Style): "`web/tests/build.test.ts` fails first" is not true for all it lists

The new sentence says a new image, font, `data:` URI or inline style makes `build.test.ts` fail first. The test checks output file names, `web/public`, the HTML, and `url(`/`@import` in CSS. Vite inlines an imported asset under 4096 bytes as a `data:` URI in the JS (`web/vite.config.ts` sets no `assetsInlineLimit`), and a `data:` URI written in TSX stays in the JS too. No new file appears, the test passes, and the page CSP (`img-src 'self'`) blocks it in the browser. A reader would trust a guard that is not there.

Smallest fix: reword to what the test catches: a new output file, a `web/public` file, an inline style or handler in the HTML, `url(`/`@import` in CSS. Say that an asset inlined into the JS (`data:`) is not caught and needs the CSP checked by hand. (The test file is a gate and stays as is.)

CONFIRMED: `docs/project.md:99` lists "an image, a font, a `data:` URI, an inline style"; `web/tests/build.test.ts:33-54` reads no JS content, `web/vite.config.ts` sets no `assetsInlineLimit`, and the installed Vite has `DEFAULT_ASSETS_INLINE_LIMIT = 4096` (`web/node_modules/vite/dist/node/chunks/node.js:829`), so a small imported asset or a `data:` URI in TSX passes the test.

#### 4. Low. `README.md:204`, `:208` (API table): the 303 is tied to `WEB_APP_URL` being set

Both callback rows say the 303 happens "With `WEB_APP_URL` set". The setup this change recommends (`with-web` image plus `PUBLIC_URL`) leaves it unset and still redirects. `README.md:150` says so; the table contradicts it.

Smallest fix: in both rows, "With `WEB_APP_URL` set, or `WEB_DIR` and `PUBLIC_URL` set".

CONFIRMED: `README.md:204` and `:208` tie the 303 to `WEB_APP_URL` being set; `gateway/cmd/gateway/main.go:108-112` and `loadWebAppURL` (empty value returns `pageOrigin`, i.e. `PUBLIC_URL` with `WEB_DIR`) redirect with it unset, as `README.md:150` says.

#### Cross-check

No new finding and no dispute. A note for security #1: its bug also makes `docs/architecture.md` ("a symlink, a folder or any other file stops the start") untrue for a symlinked `assets/`. The fix in `page.go` makes the sentence true, so no doc edit is needed.

## Decisions

Fixes are in the commit named "public-web: build review round 1 and its fixes".

- **security #1: Fixed.** `LoadPage` checks `assets` itself with `Lstat` before reading it. New G2 case "assets a symlink", seen failing first (the linked folder was served).
- **gates-plan #1: Fixed.** The guard rethrows every error but `ENOENT`; the build note says the guard changed and why.
- **gates-plan #2, rules #1: Fixed.** Both items are back in `handoff.md`, and the auto-merge line says agents keep it off for now.
- **rules #2: Fixed.** README's homeserver section and `docs/project.md` "Databases" say EC2 replaces homeserver and not to run `DATA-MOVE.md`. `deploy/homeserver/` itself is the EC2 task's.
- **rules #3: Fixed.** `docs/project.md` says what the test catches and what it does not.
- **rules #4: Fixed.** Both callback rows name the `WEB_DIR` and `PUBLIC_URL` case.
