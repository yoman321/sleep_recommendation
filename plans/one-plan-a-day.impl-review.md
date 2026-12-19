# one-plan-a-day: build review

Checked: gates unchanged since 97ec7c1 (`git diff 97ec7c1 HEAD -- worker/tests` empty); every plan step built; scope held; no log, token, secret or paid-call change; `make test-full` passes (252 worker tests).

1. **low**, `.env.example:80`: "the prompt goes to the Claude API once a night per person" is stricter than the build. A skipped or rule-only night can still get one paid re-plan (A3), and a late batch can bill twice (worker-scale A3). Fix: say "at most one model answer a night per person; a night with no answer yet may get one re-plan call".

## Decisions

1. **Applied.** `.env.example:80` now says "at most one model answer a night per person (a night with no answer yet may get one re-plan call)", which matches A3. The late-batch double bill is worker-scale A3, already in `BACKLOG.md`.
