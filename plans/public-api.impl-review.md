# public-api build review, round 1

Three lenses (security, gates-plan, rules), cross-checked, then each file verified. Reviewers: security `a8b91bcb085449c57`, gates-plan `af64d5c6da02da637`, rules `a4b3038ec7e8289c9`. Verifiers: `a6a92d29ad4267b8d`, `ada16ef935f9997dc`, `ad30671e047867888`. Base origin/main, gates commit 04bfc22, since origin/main.

The CONFIRMED findings follow; duplicates are kept once. 1 finding was REJECTED: rules #1 (= security #3). It asked for a 403 instead of a 400 for an invite code over 64 characters. Plan D7 sets the 400 naming `invite_code`, and gate G11 asserts it. The length of a code is public, so the 400 says nothing about accounts or codes.

### security

1. **Medium.** `deploy/homeserver/DATA-MOVE.md` steps 3–7 and `DEPLOY.md` step 3 put the dump (health data and sealed tokens), the row counts and the demo snapshot in `/tmp` on the Mac and on homeserver, with the default mode. homeserver has other users, who could read the dump while it is there. Fix: a `0700` folder, `umask 077` for the dump, no `/tmp`.
   CONFIRMED: DATA-MOVE.md:43-44,57,75 and DEPLOY.md:40 write and scp to /tmp with no umask or chmod. (gates-plan #3 says the same.)

2. **Low.** `DEPLOY.md` `.env` template: with `PLANNER=claude`, every invited person costs money. Nothing says to give codes only to people you accept paying for.
   CONFIRMED: DEPLOY.md:72 states the cost, but no line says invites should go only to people you accept paying for.

### gates-plan

1. **Low.** `DEPLOY.md` step 8 runs one signup, then 12 logins, and says "Want ten `400` lines, then `429`, `429`". Signup and login share the `auth` bucket (burst 10), so a correct deploy gives nine 400s. The runbook would then send the owner to "stop and tell an agent".
   CONFIRMED: DEPLOY.md step 8 runs signup (auth group) then 12 logins; ratelimit.go:30 auth burst 10 shared by all sign-in routes.

2. **Low.** `docs/architecture.md` says both auth 429s carry `Retry-After`. `takeSlot` sets none. (rules #3 says the same.)
   CONFIRMED: email_auth.go:85-93 takeSlot sets no Retry-After; only ratelimit.go:68 does.

### rules

2. **Low.** `.env.example` sets `OURA_REDIRECT_URL` and `GCAL_REDIRECT_URL` to localhost. `make setup` copies it to `.env`, so anyone who then sets `PUBLIC_URL` gets a startup error ("not on PUBLIC_URL").
   CONFIRMED: `.env.example:62,83` set localhost URLs; `main.go:136-140` errors when a set redirect URL is not on PUBLIC_URL.

## Decisions

- security 1: **Fixed** in be1723d. Every file of the move goes in `~/sp-move` (`install -d -m 0700`) on both machines. The dump is made under `umask 077` and copied with `scp -p`. The demo snapshot goes through the same folder. No `/tmp` is left in `deploy/homeserver/`.
- security 2: **Fixed** in be1723d. The `.env` template's PLANNER line now says to give invite codes only to people you accept paying for once `PLANNER=claude`.
- gates-plan 1: **Fixed** in be1723d. Step 8 says to wait 5 minutes after the signup check, or to expect nine 400s and then three 429s. Checked live on the gateway image: 10 logins from one address give 401 (wrong password) or 400 (empty body), and the 11th gives 429 with `Retry-After: 29`.
- gates-plan 2: **Fixed** in be1723d. architecture.md now says only the per-IP 429s carry `Retry-After`. `takeSlot` is unchanged, as the plan asks.
- rules 2: **Fixed** in be1723d. Both lines in `.env.example` are commented out, with a note to leave them unset when `PUBLIC_URL` is set. Unset, the code's default is the same localhost URL, so local runs do not change.

Nothing high was confirmed. One medium (security 1) was fixed, so round 2 reviews the fix commit.
