# ec2-stack

_Status: draft 2026-12-26. Risk: high._

Asked by the user, 2026-12-26: "I plan to run this as an ec2 instance, normally fe and be can be on the instance, but the phone app might not be able to be there"; "EC2 replaces homeserver. I start the build for EC2. Real data goes there, not to homeserver"; "Start EC2 setup. I start it now, and it also makes git ignore copies like .env.swp".

**User decisions, 2026-12-26**
- **U1** Caddy runs on the machine, from Caddy's own apt repo. Compose files still publish on 127.0.0.1 only. The Invariants line only swaps the guide it names.
- **U2** A free DuckDNS name, left blank in the guide.
- **U3** A nightly copy to a private, encrypted S3 bucket. The machine may add copies, not read, list or delete them. S3 copies expire after 30 days; 7 days stay on the encrypted disk.
- **U4** `deploy/homeserver/` stays, each guide marked as replaced. Its tests stay.
- **U5** Asked what the phone should say about deleted data that backups still hold: "mark as delete insted (tombstone), and every 2 months we will run a script to delete tombstone data". That changes the delete behaviour, the schema and an Invariant, so it is its own task (proposed to the user as "Soft delete"), and the phone's words change there. This task leaves deletion as it is.
- **U6** Asked how to log in: "do what we're doing for phonetic chess, we open specific ports for specific addresses". Read as: port 22 only from the addresses the user lists, 80 and 443 from anyone (phones and Let's Encrypt need them), like phonetic chess's EC2 machine.

## Goal

1. No stack runs page, API, worker and Postgres on one small machine, so the planner works only near the Mac.
2. A hand-clicked AWS setup is easy to get wrong (open SSH, public bucket, surprise bill), and clicks cannot be tested.
3. EC2 has no backup: a lost disk loses the health data for good.
4. No guide goes from an empty AWS account to a working page with the real data.
5. `.env.swp` and other copies of `.env` can be committed to this public repo or sent into an image build.

**Done when** G1-G9 and B1-B6 pass, verify exits 0, and the D6 docs are updated. Agents create nothing in AWS.

## Design

New files go in `deploy/ec2/`. Scripts are `#!/bin/bash` and work in bash 3.2 (the Mac's).

### D1 The stack (goal 1)
- **`compose.yaml`**, project `sleep-planner`: `gateway` (`target: with-web`), `worker`, `db`. Settings by name, no `env_file`, split as on homeserver: no `ANTHROPIC_API_KEY` in the gateway; no SMTP, OAuth secret or `TOKEN_ENC_KEY` in the worker. `TRUSTED_PROXIES` is left out: its default covers Docker's bridge.
  - One fixed port, `127.0.0.1:18471:8080`, so it cannot drift from the Caddyfile.
  - Data in `/var/lib/sleep-planner/pg`, and `/var/lib/sleep-planner/demo` read-only.
  - gateway 256m / 0.5 cpu, worker 768m / 1.0, db 512m / 0.5: 1536m and 2.0 in all, leaving the system about 0.5 GB.
  - `json-file` logs, 3 files of 10m. Healthcheck `pg_isready -h 127.0.0.1`: Postgres's first-start server listens on the socket only and must not count as ready.
- **`env.example`** is copied to `/etc/sleep-planner/env` (root, 0600), outside the checkout, so never in git or a build. It says: `openssl rand -hex 24` for `DB_PASSWORD` (base64's `/` and `+` break the URL); single quotes around a value with `$` or `#`, which Compose would change.
- **`sp`** sets `COMPOSE_PARALLEL_LIMIT=1` (one image build at a time on 2 GB) and runs `docker compose --env-file /etc/sleep-planner/env -f /opt/sleep-planner/deploy/ec2/compose.yaml "$@"`. `SP_ENV` and `SP_DIR` move both paths for tests. Linked from `/usr/local/bin/sp`.
- **`Caddyfile`**: site `PUBLIC_HOST`, `encode /assets/* gzip`, the HSTS `header`, one `reverse_proxy 127.0.0.1:18471` with `header_down -Strict-Transport-Security` inside. Caddy adds the gateway's HSTS to its own; dropping the gateway's leaves exactly one, on Caddy's own 502 too. `protocols h1 h2`, since UDP 443 is closed. No `trusted_proxies`, access log, CSP or `Cache-Control`.

### D2 `aws-create.sh` (goal 2)
The user runs it in AWS CloudShell.
- **Inputs:** `HOME_IP`, `SSH_PUBLIC_KEY` (file), `BUCKET`, `REGION` (`ca-central-1`, or `us-east-1`), `SIZE` (`t4g.small`, or `t4g.medium`), `NAME` (`sleep-planner`). Only regions and sizes whose price was checked. Bad input stops before any AWS call.
- **First** it stops if a piece named `NAME` or the bucket exists, or there is no default VPC. Then it prints the monthly cost and needs a typed `yes`.
- **Makes**, the paid pieces last:
  1. Security group: TCP 80 and 443 from `0.0.0.0/0`, TCP 22 from `HOME_IP/32`, nothing else.
  2. Key pair, from the public key.
  3. Bucket: public access blocked, SSE-S3, TLS-only policy, lifecycle (D3). No versioning.
  4. Role and instance profile: only `s3:PutObject` on `arn:aws:s3:::<bucket>/db/*`, and only with the `s3:if-none-match` header (D3).
  5. Instance: Ubuntu 26.04 arm64 from its SSM parameter; encrypted 30 GB gp3 on the image's own root device name; IMDSv2 required, hop limit 1, so containers cannot take the role's keys; `CpuCredits=standard`, as T4g's default can bill extra; termination protection. A new profile takes seconds to appear: only that error is retried, 6 tries in all, with one `--client-token` so two machines can never start.
  6. Elastic IP.
- **On failure** it stops and prints the undo command for each piece made, newest first, so nothing bills unnoticed.

### D3 Backups (goal 3)
- **`backup.sh`**, run by `sleep-backup.service` from `sleep-backup.timer` (08:30 UTC daily). systemd passes `BACKUP_BUCKET` and `BACKUP_REGION` from `/etc/sleep-planner/backup.env`. The script never opens the secrets file: it uses `docker exec sleep-planner-db-1` and the database's own socket.
  1. One `docker exec -i ... psql -v ON_ERROR_STOP=1` reads one SQL text: `BEGIN` (`REPEATABLE READ READ ONLY`), `pg_export_snapshot()` into a variable, then psql's `\!` runs `pg_dump -Fc --snapshot=<id>` into a 0600 temp file in the container, `:SHELL_ERROR` stops on a failed dump, then `rowcounts.sql`, then `COMMIT`. The transaction stays open while `pg_dump` runs, so both see the same moment and a restore must match exactly. No background process, so nothing can hang.
  2. The dump is copied out to a temp file on the host, and removed from the container, always.
  3. `pg_restore --list` must read the dump. Both files are renamed to `/var/backups/sleep-planner/<UTC stamp>.dump` and `.counts` (0600, folder 0700).
  4. Both are uploaded to `s3://<bucket>/db/` with `aws s3api put-object --if-none-match '*'` (one request, up to 5 GB).
  5. Only then, all but the 7 newest pairs are deleted.

  Any failure exits non-zero, removes temp files and deletes no older copy. No count or value is printed.
- **S3 life:** a copy expires at 30 days (S3 deletes it within a day or so), unfinished uploads at 7 days. `s3:PutObject` alone also allows overwriting, so an intruder on the machine could blank every copy. The role's condition `Null: {"s3:if-none-match": "false"}` makes S3 refuse a write to a name that exists (https://docs.aws.amazon.com/AmazonS3/latest/userguide/conditional-writes-enforce.html). Versioning was not chosen: old versions would keep health data past U3's 30 days. Object Lock was not chosen: the user could not easily empty their own bucket.
- **`rowcounts.sql`** builds its list from `pg_tables` with `\gexec`, sorted `COLLATE "C"`, plus the newest migration. homeserver's hand-written list misses `invite_codes`.
- **`restore-check.sh [dump]`** (default: the newest) restores into a throwaway `postgres:16-alpine` with `--network none`, compares counts, prints `SAME` or the tables that differ, and always runs `docker rm -f -v` (`-v` drops the volume with the data).

### D4 Guides (goal 4)
- **`SETUP.md`** proves everything on an empty database before the real data moves in:
  1. AWS account on the **Paid plan** (the free plan closes itself after 6 months and the data is lost), MFA, a free budget alert.
  2. `aws-create.sh`; the DuckDNS name pointed at the Elastic IP, once.
  3. 2 GB swap, updates, the apt packages (`docker.io docker-compose-v2 docker-buildx awscli`), Caddy's repo, a root-owned checkout in `/opt/sleep-planner`.
  4. The two settings files, the Oura and Google return addresses, build, start, Caddy.
  5. Checks from outside: headers, http 308, 403 without an invite, the 12-call limit test.
  6. First backup and `restore-check.sh`. Then `DATA-MOVE.md`, then both again.
  7. Invite codes, updating (backup first), a new SSH IP, turning it off (the address bills until released; ending the instance deletes its disk; empty and delete the bucket).

  A table gives each piece's reason, cost and who can reach it, dated, with AWS's URLs: about $6.30 a month in Canada until 2027-12-31, about $20 after. The first build is slow: standard credits start at zero.
- **`DATA-MOVE.md`**: homeserver's steps with `sudo sp` and the new `rowcounts.sql` on both sides. The Mac's gateway and worker stop for good; the server's still-empty schema is dropped; `pg_restore --single-transaction --exit-on-error`, so a failure leaves nothing half in. Same `TOKEN_ENC_KEY`.
- **`BACKUP.md`**: see that last night's ran; restore for real, here or on a new machine (new `NAME` and `BUCKET`), fetching from S3 with the user's own sign-in. `TOKEN_ENC_KEY` is not in a backup: keep it in a password manager. Accounts deleted after the copy was made must be deleted again.

### D5 Copies of `.env` (goal 5)
- `.gitignore`: `.env*`, `!.env.example`, `/deploy/ec2/env`, `/deploy/ec2/backup.env`.
- `.dockerignore`: `**/.env*` and `demo`. Its patterns start at the root, so today `COPY gateway/` takes `gateway/.env`; `demo` leaves `gateway/internal/demo` in.

### D6 Docs
- `README.md`: "Run it on EC2 (public)" replaces the homeserver section; Layout, `HTTP_ADDR`, Privacy.
- `docs/project.md`: Stack, Databases, and Invariants, where `deploy/homeserver/EDGE.md` becomes `deploy/ec2/SETUP.md` (U1). One new rule: "The EC2 machine's role may only add new objects (never overwrite, read, list or delete) under the backup bucket's `db/`; backups are private, encrypted, and gone after about 30 days (`plans/ec2-stack.md`)."
- `docs/architecture.md`, `.env.example` comments, `BACKLOG.md`, `handoff.md`; a "Replaced by EC2" line on top of homeserver's 3 guides.

## Invariants this keeps

- Every port on 127.0.0.1, reached only through the HTTPS edge. Caddy sets `X-Forwarded-For` from the real caller.
- OAuth tokens are sealed in the dump too, without the key. No secret in git, an image or a log.
- Deleting a user removes their rows at once; backups keep them until they expire.
- `SIGNUP=invite`. `PLANNER` defaults to `none`, so nothing bills a model.

## Gates

`gateway/cmd/gateway/ec2_test.go`: unit, standard library, `compose_test.go`'s scanners; no Docker, network or skip. Scripts run under `/bin/bash` with stub `aws`, `docker` and `sleep` first on `PATH`, which log their arguments. The gates commit adds the scripts as stubs that `exit 0`. *Guard* = passes today.

- **G1 compose:** exactly 3 services and 1 port, `127.0.0.1:18471:8080`; `target: with-web`; memory sum ≤ 1536m, cpu sum ≤ 2.0, both on all 3; `max-size: 10m`, `max-file: "3"` on all 3; host paths only under `/var/lib/sleep-planner/`; healthcheck `-h 127.0.0.1`; no `env_file` or `network_mode`; D1's split; `${SIGNUP:-invite}`, `${PLANNER:-none}`; `:?` on `PUBLIC_URL`, `DB_PASSWORD`, `TOKEN_ENC_KEY`.
- **G2 settings:** `env.example`'s names equal `compose.yaml`'s variables, both ways (19). Blank: `DB_PASSWORD`, `TOKEN_ENC_KEY`, `*_SECRET`, `SMTP_PASSWORD`, `ANTHROPIC_API_KEY`, `PLANNER`. No file in `deploy/ec2` holds `sk-ant-`, `AKIA` + 16, `slp_` + a token, a PEM header, 44-character base64 or 48-character hex. `sp ps` calls `docker` once, with D1's exact arguments.
- **G3 Caddyfile:** `checkCaddyfile` passes; 1 `reverse_proxy`, 1 HSTS `header`, 1 `header_down -Strict-Transport-Security`, 1 `encode`, exactly `/assets/* gzip`; 0 `log`, `Content-Security-Policy`, `Cache-Control`.
- **G4 `aws-create.sh` refuses:** exit 2 and 0 `aws` calls for `HOME_IP` empty, `0.0.0.0`, `0.0.0.0/0`, `1.2.3.4/0`, `1.2.3`, `256.1.1.1`, `10.0.0.5`, `192.168.1.4`; `SIZE` `t4g.large`, `t3.small`; `REGION` `eu-west-1`; a private key; bucket `Bad_Name`. Each kind of taken name, and any answer but `yes`: non-zero, 0 writing calls.
- **G5 `aws-create.sh` makes**, from the logged calls:
  - exactly D2's 3 inbound rules; 1 policy with 1 statement, action exactly `s3:PutObject`, resource exactly `arn:aws:s3:::<bucket>/db/*`, the `s3:if-none-match` condition; 4 of 4 public-access blocks true; lifecycle 30 and 7 days; the TLS-only policy; no versioning call.
  - 1 instance: encrypted gp3 30, tokens required, hop 1, credits standard, termination protection; then 1 Elastic IP. `us-east-1` sends no `LocationConstraint`.
  - Profile error twice, then success: 3 tries, one client token. Always: 6 tries, non-zero. Any other error: 1 try.
  - Each writing call failed in turn: non-zero, no later writing call, an undo line for every piece made before it.
- **G6 `backup.sh`**, 9 old pairs on disk:
  - Good run: exit 0; the 7 newest pairs left; files 0600, folder 0700; 2 uploads under `db/`, each with `--if-none-match *`; the SQL text has, in this order, `REPEATABLE READ`, `pg_export_snapshot`, `pg_dump` with `--snapshot`, the `SHELL_ERROR` stop, `rowcounts.sql`'s text, `COMMIT`; the container's temp file is removed; no count in the output.
  - `pg_dump`, `psql`, the counts or `pg_restore --list` fails: non-zero, 0 `aws` calls, 9 pairs, 0 temp files. Either upload fails: non-zero, 10 pairs. Bucket or region unset: exit 2, 0 `docker` calls.
  - It never names `/etc/sleep-planner/env`. Units: `OnCalendar=*-*-* 08:30:00 UTC`, `Persistent=true`, `Type=oneshot`, `EnvironmentFile=/etc/sleep-planner/backup.env`.
- **G7 `restore-check.sh`:** equal counts: 0 and `SAME`. One count off, a failed restore, no dump or no `.counts`: non-zero. Each started container gets 1 `rm -f -v`. `--network none`; no call names `sleep-planner-db-1`.
- **G8 ignore files:** `git check-ignore --no-index` exits 0 for `.env`, `.env.swp`, `.env.bak`, `.env~`, `web/.env.local`, `gateway/.env.swp`, `deploy/ec2/env`, `deploy/ec2/backup.env`; 1 for `.env.example`, `deploy/ec2/env.example`. `.dockerignore` has `**/.env*` and `demo`, and no `!` line.
- **G9 guides:** every `deploy/ec2/` file the 3 guides name exists; homeserver's 3 guides name `deploy/ec2/SETUP.md` in their first 3 lines.
- *Guard* `TestEC2Scanners`: a good copy passes G1-G3's checks; one broken copy per rule fails. homeserver's tests pass unchanged.

**Build checks**, local Docker, made-up data. An override file in scratch changes the data paths and takes a free 127.0.0.1 port, never 8080.
- **B1** The stack behind real Caddy 2.11 (`tls internal`): page 200; assets gzipped, API answers not; 1 HSTS header on page, API and 502; http 308; 12 logins with fake `X-Forwarded-For` give ten 400, two 429, and a second address 400.
- **B2** From an empty data folder: the gateway starts only once `db` is healthy, and a worker pass finishes.
- **B3** `backup.sh` while rows are being written, then `restore-check.sh`: `SAME`. The full restore in `BACKUP.md` works.
- **B4** Data move from a second Postgres at migration 0011: equal counts, then the gateway applies 0012.
- **B5** `aws-create.sh` against moto; its undo lines leave nothing.
- **B6** In `ubuntu:26.04`: the apt packages and Caddy 2.11 install, `systemd-analyze verify` passes. A marker in `gateway/.env` is in no image, build stage or log.

## Assumptions

- A1 The account has its default VPC, as new ones do.
- A2 Base images and pinned wheels exist for arm64 (checked 2026-12-26), so no Dockerfile changes. The arm64 run is first seen on the real machine.
- A3 S3 enforces the `s3:if-none-match` condition as its docs say, and Ubuntu 26.04's `aws` (2.31.35) sends the header. moto does not check policies; `SETUP.md` step 6 does it for real before the data moves: the first upload works, and the same upload again, a read, a list and a delete from the machine are all refused.
- A4 Dumps are small, so nights of failed uploads do not fill 30 GB.

## Out of scope

To `BACKLOG.md`:
- The phone's Privacy text says deletion is "at once"; backups keep deleted data up to about 30 days. It needs one line (`mobile/src/lib/privacy.ts`, pinned by the phone app's G13).
- An alert when a backup fails; until then `BACKUP.md` says how to look.
- The Android APK with the new address (next task); deleting the Mac's copy of the data.

## Open questions

None.

## Review round 1

### invariants

1. **High.** D1 `Caddyfile`, G3, B1.
   Why: "no access log" does not stop Caddy's error log. By default, a failed `reverse_proxy` (every 502 while the gateway is down or updating) is logged with the request's URI and caller address. The URI holds user ids (`/v1/users/{userID}`) and query strings, including the OAuth callback's `code` and `state`, and goes to the machine's journal. This breaks the Invariant "Request logs hold method, route pattern, status and duration. Never bodies, IDs, query strings or health values."
   Smallest fix: in D1, add a global log filter that drops the request's URI, address and headers (or excludes `http.log.error`), checked against Caddy 2.11's docs. Change G3's "0 `log`" to require exactly that block. In B1, call the 502 with a marker id and query string and assert neither appears in Caddy's output.

2. **Medium.** D3 `BACKUP.md` in D4, restore for real.
   Why: a restore brings back more than deleted accounts. Tokens revoked by logout or password reset work again, old passwords return, and used or revoked invite codes become usable. This undoes the Invariants "`POST /v1/me/logout` revokes exactly the calling token", "A password reset revokes every other token of that user" and "verify uses the code up". The guide only says to delete accounts again.
   Smallest fix: the real-restore steps delete all `api_tokens` rows and revoke all open invite codes before the gateway starts, and say that a password changed after the copy must be reset again. Check this in B3.

3. **Medium.** "Invariants this keeps" (deletion bullet), D6, Out of scope (phone Privacy line).
   Why: the plan decides on its own that backups keep a deleted person's data for up to 30 days while the app keeps promising "removes your account and every row linked to it at once" (`mobile/src/lib/privacy.ts:69`). That narrows what the Invariant "Deleting a user deletes every row they own" tells people, and it is a change a user would notice. U3 sets the expiry, but does not settle what people are told. Both are on "Stop and ask" (Invariants, product direction). A `BACKLOG.md` line lets real data reach backups while the text is false.
   Smallest fix: ask the user. Then either change that line (and its G13 pin) in this task, citing the new backup rule, or record the user's yes to ship it later, before real data moves.

4. **Medium.** D3 step 5 and "Any failure ... deletes no older copy", A4, G6, D6 new rule.
   Why: old local dumps are deleted only after both uploads succeed. If S3 keeps refusing (A3 wrong, role or bucket changed), every night adds a dump and none is ever removed, so deleted accounts' health data stays on the disk with no time limit and no alert. This contradicts U3 ("7 days stay on the encrypted disk") and the new rule's "gone after about 30 days".
   Smallest fix: once step 3 has verified the new local pair, prune to the 7 newest, then upload (an upload failure still exits non-zero). Change G6's "Either upload fails: 10 pairs" to 7 pairs.

5. **Low.** D2 step 1 and 2 (TCP 22 from `HOME_IP/32`, key pair).
   Why: opening a remote shell on the machine that holds the health data and `TOKEN_ENC_KEY` is a security choice (access, keys), on "Stop and ask". U1-U4 cover ports 80 and 443 and the backup permission, not SSH. The plan decides it on its own.
   Smallest fix: ask the user (SSH from one home address, or no port 22 and AWS's browser or Session Manager access) and record the answer as a U item.

### gates

1. **High. D3, G6, G7: no way to point the scripts at test folders.** `backup.sh` writes `/var/backups/sleep-planner/`, and `restore-check.sh` takes its newest dump from there. Only `sp` has overrides (`SP_ENV`, `SP_DIR`). "9 old pairs on disk" cannot be set up by a test with no root, so G6 and G7 cannot be written, or would fail on permissions before and after the work. Fix: name an override in D3 (for example `BACKUP_DIR`) that both scripts read. G6 also checks that the units do not set it, and that the script text holds the default path.

2. **High. G6 (D3 step 1): the backup's core is checked only as text.** Two broken scripts pass it. (a) psql does no variable interpolation in `\!` arguments, so `\! pg_dump ... --snapshot=:snap` passes the literal `:snap`; the id has to go through `\setenv`. (b) A `SHELL_ERROR` stop written with `\q` leaves psql with exit 0, so a failed dump goes on to upload. The stub `docker` cannot see either, and B3 runs only the good path. Fix: say in D3 how the id reaches `pg_dump` and how the stop exits non-zero (`\if :SHELL_ERROR`, then a failing SQL statement under `ON_ERROR_STOP`). Add to B3: a forced `pg_dump` failure against real Postgres gives non-zero, no upload and no deleted copy.

3. **High. G5, the new "may only add" invariant: the gate passes with a role that can do more.** "1 policy with 1 statement" says nothing about `attach-role-policy` (a managed S3 or admin policy) or an `Allow` in the bucket policy. "the `s3:if-none-match` condition" can be met by the key alone, so `Null: "true"` passes, which allows exactly the overwrites it should stop. moto checks no policy. Fix: G5 asserts `Effect: Allow` and the whole condition equal to `{"Null":{"s3:if-none-match":"false"}}`, 0 `attach-role-policy` calls, 1 `put-role-policy`, only `Deny` statements in the bucket policy, and a trust policy naming only `ec2.amazonaws.com`.

4. **High. G5: "encrypted gp3 30" passes while the root disk is unencrypted.** D2.5 needs the image's own root device name, but G5 does not check it. A hard-coded wrong name adds a second encrypted disk and leaves the root, which holds the database and dumps, as the image has it. Fix: the stub image lookup returns an unusual root device name; G5 asserts the one block mapping uses it.

5. **High. G2: `SIGNUP=invite` can be undone by `env.example`.** G1 checks only the compose default `${SIGNUP:-invite}`. G2 lists which names must be blank, and `SIGNUP` is not one, so `env.example` with `SIGNUP=open` passes every gate and opens a public sign-up. Fix: G2 asserts `SIGNUP` in `env.example` is blank or `invite`.

6. **Medium. G1: the data mounts are an absence check.** "host paths only under `/var/lib/sleep-planner/`" passes with no `volumes:` at all, or with a named volume. Both move the data off the path D1 names. The demo mount's `:ro` is not checked. homeserver's scanner demands the exact list and a non-empty path set (`compose_test.go`, lines 247-257). Fix: assert the exact volume items (`/var/lib/sleep-planner/pg:/var/lib/postgresql/data`, `/var/lib/sleep-planner/demo:/demo:ro`), and `depends_on` db `service_healthy` for gateway and worker, which only B2 covers now.

7. **Medium. G5: parts of D2 have no assert.** Not checked: SSE-S3 on the bucket (U3 and the new invariant say encrypted); the instance's type equals `SIZE`, its image comes from the 26.04 arm64 SSM parameter, and it gets the new security group, key and instance profile; the Elastic IP is associated with that instance, not only allocated. A script that leaves these out passes. Fix: add each to G5.

8. **Medium. G4: two of D2's "First" steps have no gate.** No case for "no default VPC", and nothing checks that the monthly cost is printed before the `yes` (the money step). Fix: G4 adds a no-VPC stub giving non-zero and 0 writing calls, and asserts the cost figure is on output when the answer is not `yes`.

9. **Medium. G5: an undo line that cannot work passes.** The instance has termination protection, so a plain `terminate-instances` undo is refused and the machine keeps billing. G5 asks only for "an undo line", newest-first order (D2) is not asserted, and B5 does not say it forces a failure with the instance made. Fix: when the Elastic IP call fails, G5 asserts the instance's undo turns protection off before it terminates, and checks the order; B5 runs those printed lines.

10. **Medium. G6: temp-file cleanup in the container is gated only on a good run.** D3 says the container's dump is removed "always"; the failure cases count only host temp files. A full health-data dump could stay in the container after a failed copy. A failed copy-out is not a case at all. Fix: every failure case, plus a failed copy-out, asserts the container removal call.

11. **Low. G8: can pass before the work on the user's machine.** `git check-ignore --no-index` also reads the global excludes file and `.git/info/exclude`, which often hold `*.swp`, `*~` or `*.bak`. Fix: run it with `-c core.excludesFile=/dev/null` and `-v`, and assert the matching source is `.gitignore`.

12. **Low. G9, A3: the only real check of the backup permission has no gate.** moto checks no policy, so `SETUP.md` step 6 (the first upload works; a second upload of the same name, a read, a list and a delete are refused) is the one proof of the new invariant before real data moves. G9 checks only file names, so a guide without those checks, or with `DATA-MOVE.md` before them, passes. Fix: G9 asserts `SETUP.md` holds the five commands (`put-object` with `--if-none-match` run twice, `get-object`, `list-objects-v2`, `delete-object`) ahead of its step that names `DATA-MOVE.md`.

### scope

1. **medium** | D4 (`SETUP.md`, `DATA-MOVE.md`), D1 | Nothing says to copy `demo/snapshot.jsonl` to `/var/lib/sleep-planner/demo/`, or that the gateway sets `DEMO_SNAPSHOT=/demo/snapshot.jsonl`. Homeserver does both (`DEPLOY.md` step 3, `compose.yaml` line 38), and `DATA-MOVE.md` alone, whose steps the plan reuses, has neither. Without them the demo is silently off: the image has no file at the default path. | Add the setting to D1 and G1. Add the copy step to `SETUP.md` (folder 0755, file 0644, since the gateway runs as uid 65532; staged through a 0700 folder) and a `GET /v1/demo` check to step 5.

2. **medium** | D3, D4 steps 4 and 6 | No step installs `sleep-backup.service` and `.timer`, runs `systemctl daemon-reload` and `enable --now sleep-backup.timer`, or writes `/etc/sleep-planner/backup.env`. No example of that file is listed, and "The two settings files" does not say what goes in it. Step 6's first backup can pass by hand while no nightly one ever runs. G9 only checks that named files exist. | Name these steps in D4, with the contents of `backup.env`, and end step 6 with `systemctl list-timers sleep-backup.timer`. Have G9 require the `enable --now` line in `SETUP.md`.

3. **medium** | D4 `BACKUP.md`, "Accounts deleted after the copy was made must be deleted again" | The operator cannot do this. `internal/cli` has `user create|list|set-email` and no delete, request logs hold no IDs, and the restored database does not show who had left. A restore brings deleted health data back with no stated way to remove it. | State the procedure in `BACKUP.md`: before restoring, save `user list` from the live database if it is readable; afterwards delete each missing account with exact SQL (`DELETE FROM users WHERE id = ...`, which cascades), with invites and sign-ups paused. If the live database is lost, say plainly that the deletions cannot be known from the backup. No new CLI command is needed.

4. **low** | D1 `compose.yaml`, G1 | No restart policy is stated. Homeserver has `restart: unless-stopped` on all three services. Without it the app stays down after a reboot of the machine, and G1 would still pass. | Add `restart: unless-stopped` on all 3 to D1 and G1.

5. **low** | D4 step 7, "turning it off" | D2 turns termination protection on, but the turn-off steps do not say to turn it off first, so ending the instance is refused and it keeps billing. | Add that step before "end the instance" in `SETUP.md`.

6. **low** | D2 `REGION` (`ca-central-1`, or `us-east-1`) | The task needs one region, and the user was given the Canada price. The second adds a `LocationConstraint` branch, cases in G4 and G5, and a second set of prices to keep dated. | Fix the region to `ca-central-1` and drop `us-east-1`.

## Cross-check

DISPUTE invariants #5: the use of SSH is not the plan's own decision. The task it was given asks for safe SSH, and D2 step 1 does the narrow form of that: port 22 from `HOME_IP/32` only, with a key pair made from the user's public key, and G4 refuses `0.0.0.0/0`. Replacing it with browser or Session Manager access would change what was asked and add AWS pieces.
