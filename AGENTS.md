# AGENTS.md

Read fully before writing code.

## Files

- `AGENTS.md` — these rules. Fixed: agents never change it.
- `docs/project.md` — commands, stack, style, invariants. Read it fully. Agents keep it current.
- `plans/<feature>.md` — spec for the current work. Plan findings go in the same file, under `## Review`. What was done with each finding goes under `## Decisions`, after it.
- `handoff.md` — where the work stands, next step. Overwritten each session.
- `BACKLOG.md` — work not yet started.
- `README.md` — human setup.
- `docs/gotchas.md` — known issues, symptom → fix. Read it if it exists. Delete entries whose cause is fixed.
- `~/.claude/skills/` and `~/.claude/agents/` — the shared step-by-step workflows and agents, linked from the agent kit. `triage` starts every request. `feature` takes one feature from plan to pull request. This file wins if they disagree. A skill for one project only goes in its `.claude/skills/`, with a name no shared skill uses.

## Sessions

Start every request with the `triage` skill. Build with the `feature` skill: it holds the steps, in order. Do not stop between steps. Stop only for "Stop and ask" below.

- Read `handoff.md` first. Write all output to disk as you go: a session can stop at a usage limit. Rewrite `handoff.md` whole before ending, so the next session can pick up. Never append to it.
- Graders are fresh subagents. Give them file paths, not your reasoning. Never grade in the context that wrote the work.
- Every finding is applied or rejected with a reason, under `## Decisions`. A finding that hits "Stop and ask" goes to the user. The plan freezes only when every finding is decided, from every grading round. After that, it changes only to fix a defect found while building; the fix is graded again and logged.
- Tasks that edit different files run at the same time, each in its own session and worktree. Tasks that edit the same files run one after another. A plan that touches a file another running task owns → stop and ask.
- Before ending any session, update what your work invalidated:
  - a decision, a plan change, or a change of direction, scope or rules → `handoff.md`
  - setup, commands, routes or settings → `README.md`
  - commands, stack, style or invariants → `docs/project.md`, and any doc it names for the part you changed
  - something that cost over ten minutes for a non-obvious reason → `docs/gotchas.md`, one line, symptom → fix. Create the file if it doesn't exist.

## Stop and ask

Stop and ask the user before any of these. Say what you need and why, in one message. Everything else: decide, log it, go on.

- Security: login, auth, sessions, permissions, OAuth tokens, keys, encryption, CORS, anything that could leak user data, anything that makes the API reachable beyond localhost.
- Money: anything that can charge. A paid API call (`docs/project.md`, Stack, names them). A costlier model or a higher token limit as a default. A new paid service.
- Dependencies: add, upgrade or remove one.
- Data loss: a migration that drops or rewrites columns or rows, or deleting data.
- Invariants: changing or removing any rule under "Invariants" in `docs/project.md`.
- Product direction: a choice the plan does not settle and a user would notice. A small assumption is not one: state it, log it, go on.
- Boundaries: pushing to `main`, merging, tagging, force-pushing, rewriting git history, writing to `AGENTS.md`, touching production data or non-local environments. Never do these on your own: ask. Committing, pushing a feature branch and opening a pull request need no ask.

## Tests first

- After the plan freezes, the first code written is its gates. Commit them alone, before any implementation.
- Derive gates from the plan's invariants, not from an implementation.
- Run each gate. Show it failing. Confirm it fails for missing behavior — not a typo, missing import, or unbuilt fixture.
- A gate that passes before the work exists is not a gate. Treat it as a plan defect: fix the plan, re-grade, log it.
- Never relax, skip, or delete a gate to reach green.
- Assert the invariant, not the shape. Assert on numbers: widths, counts, timings, actual output. Never on whether something looks right.

## Verification

Done requires all of:

- gates observed failing before the change;
- the verify commands in `docs/project.md` (`test-full`, `typecheck`, `lint`, `build`) pass;
- the docs your work changed are updated (Sessions, "Before ending").

A clean review is not verification. Handing off with a failure: name it, paste the output.

When all of that passes: push the feature branch and open a pull request. Its body lists what changed, every finding with its decision, every assumption made, and what is still open. The pull request is where the user checks the work.

**Without asking:** read files, read-only diagnostics, any command under "Commands" in `docs/project.md`, start or restart the dev server.

**Ask first:** writes outside the repo, spending money, publishing (except pushing a feature branch and opening a pull request), deploying, production data.

## Scope

- No product-direction change without a user decision. Need an assumption → state it, continue.
- Smallest change that fully satisfies the task.
- No drive-by renames, unrelated refactors, or reformatting.
- Match surrounding idiom, naming, and comment density.
- No new dependency where ~20 lines of local code would do.
- Secrets stay server-side. Never in client code, bundles, or logs.
- Out-of-scope findings → `BACKLOG.md`, under "Found while working".
- Check the lockfile and read the installed source, vendored docs, or `--help` before calling any library API. Never write a call from memory.
