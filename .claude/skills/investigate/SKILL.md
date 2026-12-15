---
name: investigate
description: Use for read-only questions about this repo's code or behavior - "why does X happen", "is X broken", "how does X work", a failing test or an error message. Finds the cause and answers with evidence. Changes no code; a fix becomes a feature.
---

# Investigate: find the cause, change nothing

## Rules

- Read only. No edits to code, plans or docs. No commits.
- Use the test database (`sleep_planner_test`). `sleep_planner` holds the user's real data: ask before reading it.
- Never print `.env`, tokens or keys.

## Steps

1. Write the question as one line.
2. Read `handoff.md` and `docs/gotchas.md`. The answer may already be there.
3. Find the code: grep for the route, error text, function or table. Read the code, not just its name.
4. Check it by running something, not by reading alone: `make test-one RUN=TestName PKG=./internal/api`, a single worker test (`docs/project.md`), or a query on the test database. For one test with the database, pass `TEST_DATABASE_URL="postgres://localhost:5432/sleep_planner_test?sslmode=disable"`.
5. If the cause is not clear after three tries, stop and say what you know, what you ruled out, and what you would try next.

## Answer

- Lead with the answer in one or two sentences.
- Then the evidence: `file:line` links, and what you ran with what it printed.
- If something needs fixing: say what the fix is in one line, and ask whether to do it with the `feature` skill. A fix found here is one task: it stays in this session.
- Anything out of scope goes in your answer, and in `BACKLOG.md` only if the user agrees to a change.
