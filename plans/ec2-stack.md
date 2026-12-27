# ec2-stack

_Status: frozen 2026-12-26. Risk: high._

Asked by the user, 2026-12-26: "I plan to run this as an ec2 instance, normally fe and be can be on the instance, but the phone app might not be able to be there"; "EC2 replaces homeserver. I start the build for EC2. Real data goes there, not to homeserver"; "Start EC2 setup. I start it now, and it also makes git ignore copies like .env.swp".

**User decisions, 2026-12-26**
- **U1** Caddy runs on the machine, from Caddy's own apt repo. Compose files still publish on 127.0.0.1 only. The Invariants line only swaps the guide it names.
- **U2** A free DuckDNS name, left blank in the guide.
- **U3** A nightly copy to a private, encrypted S3 bucket. The machine may add copies, not read, list or delete them. S3 copies expire after 30 days; 7 days stay on the encrypted disk.
- **U4** `deploy/homeserver/` stays, each guide marked as replaced. Its tests stay.
- **U5** Asked what the phone should say about deleted data that backups still hold: "mark as delete insted (tombstone), and every 2 months we will run a script to delete tombstone data". That changes the schema and an Invariant, so it is its own task ("Soft delete"), with the phone's words. This task leaves deletion as it is.
- **U6** Asked how to log in: "do what we're doing for phonetic chess, we open specific ports for specific addresses". Read as: port 22 only from the addresses the user lists, 80 and 443 from anyone (phones and Let's Encrypt need them).

## Goal

1. No stack runs page, API, worker and Postgres on one small machine, so the planner works only near the Mac.
2. A hand-clicked AWS setup is easy to get wrong (open SSH, public bucket, surprise bill), and clicks cannot be tested.
3. EC2 has no backup: a lost disk loses the health data for good.
4. No guide goes from the user's AWS account to a working page with the real data. That account already runs another app, phonetic chess, which must not be touched.
5. `.env.swp` and other copies of `.env` can be committed to this public repo or sent into an image build.

**Done when** G1-G9 and B1-B6 pass, verify exits 0, and the D6 docs are updated. Agents create nothing in AWS.

## Design

New files go in `deploy/ec2/`. Scripts are `#!/bin/bash` and work in bash 3.2 (the Mac's).

### D1 The stack (goal 1)
- **`compose.yaml`**, project `sleep-planner`: `gateway` (`target: with-web`), `worker`, `db`. Settings by name, no `env_file`, split as on homeserver: no `ANTHROPIC_API_KEY` in the gateway; no SMTP, OAuth secret or `TOKEN_ENC_KEY` in the worker. `TRUSTED_PROXIES` is left out: its default covers Docker's bridge.
  - One fixed port, `127.0.0.1:18471:8080`, so it cannot drift from the Caddyfile.
  - Data mounts, exactly two: `/var/lib/sleep-planner/pg:/var/lib/postgresql/data` and `/var/lib/sleep-planner/demo:/demo:ro`, with `DEMO_SNAPSHOT: /demo/snapshot.jsonl` in the gateway. No file there: the demo is off.
  - `restart: unless-stopped` on all 3, so a reboot brings the app back. The gateway and the worker wait for `db` to be `service_healthy`.
  - gateway 256m / 0.5 cpu, worker 768m / 1.0, db 512m / 0.5: 1536m and 2.0 in all, leaving the system about 0.5 GB.
  - `json-file` logs, 3 files of 10m. Healthcheck `pg_isready -h 127.0.0.1`: Postgres's first-start server listens on the socket only and must not count as ready.
- **`env.example`** is copied to `/etc/sleep-planner/env` (root, 0600), outside the checkout, so never in git or a build. It says: `openssl rand -hex 24` for `DB_PASSWORD` (base64's `/` and `+` break the URL); single quotes around a value with `$` or `#`, which Compose would change.
- **`sp`** sets `COMPOSE_PARALLEL_LIMIT=1` (one image build at a time on 2 GB) and runs `docker compose --env-file /etc/sleep-planner/env -f /opt/sleep-planner/deploy/ec2/compose.yaml "$@"`. `SP_ENV` and `SP_DIR` move both paths for tests. Linked from `/usr/local/bin/sp`.
- **`Caddyfile`**: site `PUBLIC_HOST`, `encode /assets/* gzip`, the HSTS `header`, one `reverse_proxy 127.0.0.1:18471` with `header_down -Strict-Transport-Security` inside. Caddy adds the gateway's HSTS to its own; dropping the gateway's leaves exactly one, on Caddy's own 502 too. `protocols h1 h2`, since UDP 443 is closed. No `trusted_proxies`, access log, CSP or `Cache-Control`.
  - Caddy also logs each failed proxy call (every 502 during an update) with its path, query, headers and address: user ids and OAuth codes. So the global options hold `log default { output stderr` and `format filter { wrap json`, `fields { request delete } } }`. It drops the whole request and keeps the status and the cause (tested on 2.11.9, 2026-12-26).

### D2 `aws-create.sh` (goal 2)
The user runs it in AWS CloudShell.
- **Inputs:** `SSH_FROM` (1 to 5 different public IPv4 addresses, commas between), `SSH_PUBLIC_KEY` (file), `BUCKET`, `REGION` (`ca-central-1`, or `us-east-1`), `SIZE` (`t4g.small`, or `t4g.medium`), `NAME` (`sleep-planner`). Only regions and sizes whose price was checked. Bad input stops before any AWS call.
- **First** it stops if a piece named `NAME` or the bucket exists, or there is no default VPC. Then it prints the monthly cost and needs a typed `yes`. For a `t4g.small` it prints both prices, since AWS's 750 free hours are shared by the whole account and phonetic chess's `t4g.small` likely uses them up: about $19.70 in Canada or $18.30 in US East; about $6.30 or $6.05 until 2027-12-31 only if no other `t4g.small` runs. A `t4g.medium`: about $33.20 or $30.60.
- **It touches nothing it did not make.** Every piece is new, named and tagged `NAME`. A writing call names only an id this run got back, `NAME` or `BUCKET`.
- **Makes**, the paid pieces last:
  1. Security group: TCP 80 and 443 from `0.0.0.0/0`, TCP 22 from each `SSH_FROM` address as `/32` (U6), nothing else.
  2. Key pair, from the public key.
  3. Bucket: public access blocked, SSE-S3, TLS-only policy (only a `Deny`), lifecycle (D3). No versioning.
  4. Role, for `ec2.amazonaws.com` only, and instance profile: one inline policy, `s3:PutObject` on `arn:aws:s3:::<bucket>/db/*`, only with the `s3:if-none-match` header (D3). No attached policy.
  5. Instance: Ubuntu 26.04 arm64 from its SSM parameter (phonetic chess uses Amazon Linux; Ubuntu stays, as U1's apt repo and the package checks rest on it); encrypted 30 GB gp3 on the image's own root device name; IMDSv2 required, hop limit 1, so containers cannot take the role's keys; `CpuCredits=standard`, as T4g's default can bill extra; termination protection. A new profile takes seconds to appear: only that error is retried, 6 tries in all, with one `--client-token` so two machines can never start.
  6. Elastic IP, attached to that instance.
- **On failure** it stops and prints the undo command for each piece made, newest first, so nothing bills unnoticed. The instance's undo is three lines: protection off, terminate, `aws ec2 wait instance-terminated`. AWS refuses to terminate a protected instance, and to delete its security group before it is gone.

### D3 Backups (goal 3)
- **`backup.sh`**, run by `sleep-backup.service` from `sleep-backup.timer` (08:30 UTC daily). systemd passes `BACKUP_BUCKET` and `BACKUP_REGION` from `/etc/sleep-planner/backup.env`. The script never opens the secrets file: it uses `docker exec sleep-planner-db-1` and the database's own socket. Copies live in `BACKUP_DIR`, default `/var/backups/sleep-planner`; `restore-check.sh` reads it too. Only tests set it, never the units.
  1. One `docker exec -i ... psql -v ON_ERROR_STOP=1` reads one SQL text: `BEGIN` (`REPEATABLE READ READ ONLY`); `SELECT pg_export_snapshot() AS snap \gset`; `\setenv SNAP :snap`, as `\!` fills in no psql variable; `\!` runs `pg_dump -Fc --snapshot="$SNAP"` into a 0600 temp file in the container; `\if :SHELL_ERROR`, `SELECT 1/0;`, `\endif`, as `\q` would exit 0 after a failed dump; then `rowcounts.sql`; then `COMMIT`. The transaction stays open while `pg_dump` runs, so both see the same moment and a restore must match exactly. Proved on Postgres 16: a good run exits 0, a failed `pg_dump` 3.
  2. The dump is copied out to a temp file on the host, and removed from the container, always.
  3. `pg_restore --list` must read the dump. Both files are renamed to `<UTC stamp>.dump` and `.counts` (0600, folder 0700).
  4. Now that a good new pair is on disk, all but the 7 newest pairs are deleted: 7 days of nightly runs. This comes before the upload, so a broken S3 cannot make old health data pile up. While dumps fail, the last good copies stay on purpose.
  5. Both are uploaded to `s3://<bucket>/db/` with `aws s3api put-object --if-none-match '*'` (one request, up to 5 GB).

  Any failure exits non-zero and removes temp files, in the container too. A failure before step 4 deletes no older copy. No count or value is printed.
- **S3 life:** a copy expires at 30 days (S3 deletes it within a day or so), unfinished uploads at 7 days. `s3:PutObject` alone also allows overwriting, so an intruder on the machine could blank every copy. The role's condition `Null: {"s3:if-none-match": "false"}` makes S3 refuse a write to a name that exists (https://docs.aws.amazon.com/AmazonS3/latest/userguide/conditional-writes-enforce.html). Versioning was not chosen: old versions would keep health data past U3's 30 days. Object Lock was not chosen: the user could not easily empty their own bucket.
- **`rowcounts.sql`** builds its list from `pg_tables` with `\gexec`, sorted `COLLATE "C"`, plus the newest migration. homeserver's hand-written list misses `invite_codes`.
- **`restore-check.sh [dump]`** (default: the newest) restores into a throwaway `postgres:16-alpine` with `--network none`, compares counts, prints `SAME` or the tables that differ, and always runs `docker rm -f -v` (`-v` drops the volume with the data).
- **`after-restore.sql`**, which the user runs in a real restore before the gateway starts. An old copy brings signed-out tokens and used codes back to life. In one transaction, closing them but deleting no row and leaving passwords alone:
  ```sql
  UPDATE api_tokens SET revoked_at = now() WHERE revoked_at IS NULL;
  UPDATE oauth_states SET expires_at = now() WHERE expires_at > now();
  UPDATE auth_emails SET used_at = now() WHERE code_hash IS NOT NULL AND used_at IS NULL;
  UPDATE invite_codes SET expires_at = now() WHERE used_at IS NULL AND expires_at > now();
  ```
  Everyone signs in again, and open invites are made again.

### D4 Guides (goal 4)
- **`SETUP.md`** proves everything on an empty database before the real data moves in:
  1. The AWS account, check or make: the **Paid plan** (the free plan closes itself after 6 months and the data is lost), MFA, a free budget alert.
  2. `aws-create.sh`; the DuckDNS name pointed at the Elastic IP, once.
  3. 2 GB swap, updates, the apt packages (`docker.io docker-compose-v2 docker-buildx awscli`), Caddy's repo, a root-owned checkout in `/opt/sleep-planner`.
  4. The two settings files: `/etc/sleep-planner/env`, and `/etc/sleep-planner/backup.env` (0600) with its two lines, `BACKUP_BUCKET=` and `BACKUP_REGION=`. The `SMTP_*` values come from the Mac's `.env`: without them sign-up and Forgot password answer 503, and the user could not sign in after the move. The Oura and Google return addresses, build, start, Caddy.
  5. Checks from outside: headers, http 308, 403 without an invite, the 12-call limit test, `GET /v1/demo` says `false`.
  6. The backup: link the two units into `/etc/systemd/system`, `systemctl daemon-reload`, `systemctl enable --now sleep-backup.timer`; a first run with `systemctl start sleep-backup.service`; `restore-check.sh`; then the permission check from the machine, with a scratch object under `db/`: `put-object --if-none-match '*'` works; the same again is refused, as the name exists; `put-object` on that name **without** the header must say `AccessDenied` (only this proves the role's condition); so must `get-object`, `aws s3 ls s3://$B/db/` (the same `s3:ListBucket` right; Ubuntu 26.04's `aws s3api list-objects-v2` breaks before it asks AWS, see round 4) and `delete-object`. End with `systemctl list-timers sleep-backup.timer`.
  7. `DATA-MOVE.md`, then a backup and `restore-check.sh` again.
  8. Invite codes, updating (backup first), changing the SSH addresses, turning it off (termination protection off, then end the instance, which deletes its disk; release the address, which bills until then; empty and delete the bucket).

  A table gives each piece's reason, cost and who can reach it, dated, with AWS's URLs and D2's two prices, plus cents for S3. The first build is slow: standard credits start at zero.
- **`DATA-MOVE.md`**: homeserver's steps with `sudo sp` and the new `rowcounts.sql` on both sides. The Mac's gateway and worker stop for good; the server's still-empty schema is dropped; `pg_restore --single-transaction --exit-on-error`, so a failure leaves nothing half in. Same `TOKEN_ENC_KEY`. Last, `demo/snapshot.jsonl` (real health data, staged in a 0700 folder) goes to `/var/lib/sleep-planner/demo/`: folder 0755, file 0644, as the gateway runs as uid 65532. Restart the gateway; `GET /v1/demo` says `true`. Then the user's own way in: `gateway user list`, `gateway user set-email --user <id> --email <address>`, Forgot password.
- **`BACKUP.md`**: see that last night's ran; restore for real, here or on a new machine (new `NAME` and `BUCKET`), fetching from S3 with the user's own sign-in. `TOKEN_ENC_KEY` is not in a backup: keep it in a password manager. The order of a real restore:
  1. Stop the gateway and the worker. If the live database answers, save a safety `pg_dump` and, with `psql`, `SELECT id, created_at FROM users` (`user list` stops at 1000), both 0600 in a 0700 folder outside `BACKUP_DIR`. If the dump fails (a damaged database), stop `db` and copy `/var/lib/sleep-planner/pg` there instead; the guide says how to put it back.
  2. Drop and create `public`; `pg_restore --single-transaction --exit-on-error`; `psql -v ON_ERROR_STOP=1` with `after-restore.sql`. Go on only if each exits 0; if not, the safety dump goes back in the same way.
  3. Show the restored ids the saved list lacks. They were deleted since, or lost: maybe the reason for the restore. Run `DELETE FROM users WHERE id = '<id>';` only for those the user knows were deleted on purpose. With no saved list, later deletions cannot be known, and the guide says so.
  4. Set `PLANNER=none`, then `sudo sp up -d` (never `sp start`, which keeps the old settings), and see that `sudo sp exec worker printenv PLANNER` prints `none`. An AI opt-out made after the copy is lost: `claude` goes back on only once people have checked that setting.
  5. Tell people: sign in again; a password changed after the copy is the old one again, so reset it. A user with no email needs `user set-email` or `token create`. Oura or Google may need connecting again.
  6. On a new machine, copy the demo file as in `DATA-MOVE.md`. Once all is well, delete the safety folder: it is health data.

### D5 Copies of `.env` (goal 5)
- `.gitignore`: `.env*`, `!.env.example`, `/deploy/ec2/env`, `/deploy/ec2/backup.env`.
- `.dockerignore`: `**/.env*` and `demo`. Its patterns start at the root, so today `COPY gateway/` takes `gateway/.env`; `demo` leaves `gateway/internal/demo` in.

### D6 Docs
- `README.md`: "Run it on EC2 (public)" replaces the homeserver section; Layout, `HTTP_ADDR`. Privacy says the truth about deletion: the live rows go at once; backups still hold them, in the last 7 good nightly copies on the machine and for about 30 days in S3 (U5).
- `docs/project.md`: Stack, Databases, and Invariants, where `deploy/homeserver/EDGE.md` becomes `deploy/ec2/SETUP.md` (U1). One new rule: "The EC2 machine's role may only add new objects (never overwrite, read, list or delete) under the backup bucket's `db/`; backups are private and encrypted; S3 drops each after about 30 days, and the machine keeps the 7 newest (`plans/ec2-stack.md`)."
- `docs/architecture.md`, `.env.example` comments, `BACKLOG.md`, `handoff.md`; a "Replaced by EC2" line on top of homeserver's 3 guides.

## Invariants this keeps

- Every port on 127.0.0.1, reached only through the HTTPS edge. Caddy sets `X-Forwarded-For` from the real caller.
- OAuth tokens are sealed in the dump too, without the key. No secret in git, an image or a log.
- No id, query or address in a log: Caddy's error lines drop the request.
- Deleting a user removes their rows at once, as today; backups keep them until they expire (U3, U5).
- After a real restore, every old token, email code and invite stays closed (`after-restore.sql`), and `PLANNER=none` protects lost AI opt-outs.
- `SIGNUP=invite`. `PLANNER` defaults to `none`, so nothing bills a model.

## Gates

`gateway/cmd/gateway/ec2_test.go`: unit, standard library, `compose_test.go`'s scanners; no Docker, network or skip. Scripts run under `/bin/bash` with stub `aws`, `docker` and `sleep` first on `PATH`, which log their arguments. The gates commit adds the scripts as stubs that `exit 0`. *Guard* = passes today.

- **G1 compose:** exactly 3 services and 1 port, `127.0.0.1:18471:8080`; `target: with-web`; memory sum ≤ 1536m, cpu sum ≤ 2.0, both on all 3; `max-size: 10m`, `max-file: "3"`, `restart: unless-stopped` on all 3; the volume items are exactly D1's two, and there is no named volume; `DEMO_SNAPSHOT: /demo/snapshot.jsonl`; gateway and worker wait on `db`, `service_healthy`; healthcheck `-h 127.0.0.1`; no `env_file` or `network_mode`; D1's split; `${SIGNUP:-invite}`, `${PLANNER:-none}`; `:?` on `PUBLIC_URL`, `DB_PASSWORD`, `TOKEN_ENC_KEY`.
- **G2 settings:** `env.example`'s names equal `compose.yaml`'s variables, both ways (19). Blank: `DB_PASSWORD`, `TOKEN_ENC_KEY`, `*_SECRET`, `SMTP_PASSWORD`, `ANTHROPIC_API_KEY`, `PLANNER`. `SIGNUP` is blank or `invite`. No file in `deploy/ec2` holds `sk-ant-`, `AKIA` + 16, `slp_` + a token, a PEM header, 44-character base64 or 48-character hex. `sp ps` calls `docker` once, with D1's exact arguments.
- **G3 Caddyfile:** `checkCaddyfile` passes; 1 `reverse_proxy`, 1 HSTS `header`, 1 `header_down -Strict-Transport-Security`, 1 `encode`, exactly `/assets/* gzip`; 1 `log`, D1's global block with `request delete`, and none in the site; 0 `Content-Security-Policy`, `Cache-Control`.
- **G4 `aws-create.sh` refuses:** exit 2 and 0 `aws` calls for `SSH_FROM` empty, `0.0.0.0`, `0.0.0.0/0`, `1.2.3.4/0`, `1.2.3`, `256.1.1.1`, `10.0.0.5`, `192.168.1.4`, each of these also as the second item after a good one, 6 addresses, the same one twice; `SIZE` `t4g.large`, `t3.small`; `REGION` `eu-west-1`; a private key; bucket `Bad_Name`. Each kind of taken name, no default VPC, and any answer but `yes`: non-zero, 0 writing calls. On the last, the output holds `19.70` and `6.30` (Canada, small), `18.30` and `6.05` (US East), `33.20` (Canada, medium).
- **G5 `aws-create.sh` makes**, from the logged calls:
  - with 2 addresses, exactly 4 inbound rules: 80 and 443 from `0.0.0.0/0`, 22 from each `/32`.
  - 1 `put-role-policy`, 0 `attach-role-policy`; 1 statement, `Allow`, action exactly `s3:PutObject`, resource exactly `arn:aws:s3:::<bucket>/db/*`, condition exactly `{"Null":{"s3:if-none-match":"false"}}`; the trust policy names only `ec2.amazonaws.com`.
  - bucket: 4 of 4 public-access blocks true, `AES256`, no versioning call; 1 lifecycle rule, `Enabled`, filter prefix `db/`, `Expiration.Days` 30, `DaysAfterInitiation` 7; 1 `put-bucket-policy`, no `Allow`, whose `Deny` has the condition `{"Bool":{"aws:SecureTransport":"false"}}`. `us-east-1` sends no `LocationConstraint`.
  - 1 instance: type `SIZE`; image from the 26.04 arm64 SSM parameter; this run's group, key and profile; 1 block mapping, on the odd root device name the stub returns, encrypted gp3 30; tokens required, hop 1, credits standard, termination protection. Then 1 Elastic IP, attached to that instance.
  - The stub account also holds another instance, group and address: no writing call or undo line names them.
  - Profile error twice, then success: 3 tries, one client token. Always: 6 tries, non-zero. Any other error: 1 try.
  - Each writing call failed in turn: non-zero, no later writing call, an undo line for every piece made before it, newest first. When the address fails: protection off, terminate, `wait instance-terminated`, all before the security group's delete.
- **G6 `backup.sh`**, 9 old pairs in a temp `BACKUP_DIR`:
  - Good run: exit 0; the 7 newest pairs left; files 0600, folder 0700; 2 uploads under `db/`, each with `--if-none-match *`; the SQL text has, in this order, `REPEATABLE READ`, `pg_export_snapshot`, `\gset`, `\setenv SNAP`, `pg_dump` with `--snapshot="$SNAP"`, `\if :SHELL_ERROR`, `1/0`, `rowcounts.sql`'s text, `COMMIT`, and no `\q`; no count in the output.
  - `psql` (a failed dump or count ends it non-zero), the copy-out or `pg_restore --list` fails: non-zero, 0 `aws` calls, 9 pairs. Either upload fails: non-zero, the 7 newest pairs. In every case, the good one too: the container's temp file is removed, 0 temp files on the host. Bucket or region unset: exit 2, 0 `docker` calls.
  - It never names `/etc/sleep-planner/env`; both scripts' default is `/var/backups/sleep-planner`, and no unit names `BACKUP_DIR`. Units: `OnCalendar=*-*-* 08:30:00 UTC`, `Persistent=true`, `Type=oneshot`, `EnvironmentFile=/etc/sleep-planner/backup.env`.
- **G7 `restore-check.sh`:** equal counts: 0 and `SAME`. One count off, a failed restore, no dump or no `.counts`: non-zero. Each started container gets 1 `rm -f -v`. `--network none`; no call names `sleep-planner-db-1`.
- **G8 ignore files:** `git -c core.excludesFile=/dev/null check-ignore --no-index` exits 0 (and with `-v` names `.gitignore` as the source, not the machine's own ignore files) for `.env`, `.env.swp`, `.env.bak`, `.env~`, `web/.env.local`, `gateway/.env.swp`, `deploy/ec2/env`, `deploy/ec2/backup.env`; 1 for `.env.example`, `deploy/ec2/env.example`. `.dockerignore` has `**/.env*` and `demo`, and no `!` line.
- **G9 guides:** every `deploy/ec2/` file the 3 guides name exists; homeserver's 3 guides name `deploy/ec2/SETUP.md` in their first 3 lines. `SETUP.md` holds, before the step that runs `DATA-MOVE.md`: `enable --now sleep-backup.timer`, two `put-object` commands with `--if-none-match` and one without, `AccessDenied`, `get-object`, `aws s3 ls s3://$B/db/`, `delete-object`, and no `s3api list-` command. `BACKUP.md` holds, in this order: the stop, `pg_dump`, `DROP SCHEMA`, `pg_restore` with both flags, `ON_ERROR_STOP=1` with `after-restore.sql`, `PLANNER=none`, `sp up -d`.
- *Guard* `TestEC2Scanners`: a good copy passes G1-G3's checks; one broken copy per rule fails. homeserver's tests pass unchanged.

**Build checks**, local Docker, made-up data. An override file in scratch changes the data paths and takes a free 127.0.0.1 port, never 8080.
- **B1** The stack behind real Caddy 2.11 (`tls internal`): page 200; assets gzipped, API answers not; 1 HSTS header on page, API and 502; http 308; 12 logins with fake `X-Forwarded-For` give ten 400, two 429, and a second address 400. With the gateway stopped, a call from a named address that is not loopback, with a marker id, query and header, gives 502; Caddy's output holds `502` but none of the three markers, nor that address.
- **B2** From an empty data folder: the gateway starts only once `db` is healthy, and a worker pass finishes.
- **B3** `backup.sh` while rows are being written, then `restore-check.sh`: `SAME`. With real Postgres, 9 old pairs and a `pg_dump` that fails: non-zero, 0 uploads, all 9 left.
  The restore in `BACKUP.md`: before the copy there are two tokens, two open invites, a reset code and an `oauth_states` row good for a day. After it, that code is used, one user logs out, one invite is used, one user deletes the account, and one user's rows are lost by mistake. After the restore: both old tokens give 401, the reset code the bad-code 400, the used invite and an open one 403; 0 live rows in `oauth_states`; the password from before the copy signs in, as the guide warns; the deleted user, once chosen, has 0 rows; the lost user's rows are back.
- **B4** Data move from a second Postgres at migration 0011: equal counts, then the gateway applies 0012.
- **B5** `aws-create.sh` against moto, next to another instance (a shim answers the Ubuntu 26.04 image look-up, which moto does not have). Then once more with the Elastic IP call forced to fail: running the printed undo lines leaves only that other instance.
- **B6** In `ubuntu:26.04`: the apt packages and Caddy 2.11 install, `systemd-analyze verify` passes. A marker in `gateway/.env` is in no image, build stage or log.

## Assumptions

- A1 The account has its default VPC, as new ones do.
- A2 Base images and pinned wheels exist for arm64 (checked 2026-12-26), so no Dockerfile changes. The arm64 run is first seen on the real machine.
- A3 S3 enforces the `s3:if-none-match` condition as its docs say, and Ubuntu 26.04's `aws` (2.31.35) sends the header. moto does not check policies; `SETUP.md` step 6 proves it before the data moves, above all by an overwrite without the header that must be `AccessDenied`.
- A4 Eight dumps at once (7 kept and a new one) fit in 30 GB. The real size is not known here (agents never read that data); `SETUP.md` step 7 shows it with `df -h`.
## Out of scope

To `BACKLOG.md`:
- "Soft delete" (U5), its own task: mark an account as deleted, remove marked data every 2 months, and change the delete Invariant and the phone's Privacy words with it. Those words say "at once" today, which backups already make untrue.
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

## Decisions round 1

22 of 23 applied (3 of them another way), 1 rejected. invariants #3 and #5 were Stop-and-ask items; the user answered both (U5, U6).

### invariants

1. **Applied.** D1 has the global `log` filter, tested by the main session on Caddy 2.11.9. G3 wants exactly that block; B1 looks for marker values in Caddy's output.
2. **Applied another way.** D3's `after-restore.sql` runs before the gateway starts. It also closes open email codes and clears every password, because the copy cannot show whose password changed (A5). B3 proves it.
3. **Applied another way.** Asked: the user wants soft delete, as its own task (U5), and the phone's words change there. Here deletion stays as it is, README Privacy states the backup delay, and `BACKLOG.md` gets the soft-delete line.
4. **Applied.** Old local copies are deleted once the new pair is verified, before the upload. G6: 7 pairs after a failed upload. The old A4 is gone.
5. **Applied.** Asked: U6. `SSH_FROM` takes 1 to 5 public addresses, each opened as `/32`; G4 refuses a bad one anywhere in the list.
   - DISPUTE (`## Cross-check`): settled by the user's answer, which keeps port 22 from named addresses.

### gates

1. **Applied.** `BACKUP_DIR`, read by both scripts, default checked, never set by a unit.
2. **Applied.** D3 names `\gset`, `\setenv`, `\if :SHELL_ERROR` and the failing `SELECT 1/0;`. G6 checks each; B3 forces a failed dump on real Postgres.
3. **Applied.** G5 pins the effect, the whole condition, the trust policy, 0 attached policies and a `Deny`-only bucket policy.
4. **Applied.** The stub returns an odd root device name; the one block mapping must use it.
5. **Applied.** G2: `SIGNUP` blank or `invite`.
6. **Applied.** G1 pins the exact volume items and the `service_healthy` waits.
7. **Applied.** G5 checks `AES256`, type, image, group, key, profile and the address's instance.
8. **Applied.** G4 has the no-VPC case and the printed prices.
9. **Applied.** D2 and G5: protection off, then terminate, newest first. B5 runs the printed lines.
10. **Applied.** Every G6 case, with a failed copy-out added, wants the container's temp file removed.
11. **Applied.** G8 turns the global excludes off and wants `.gitignore` as the source.
12. **Applied.** G9 wants the five commands ahead of `DATA-MOVE.md`.

### scope

1. **Applied another way.** `DEMO_SNAPSHOT` is in D1 and G1. The copy step is in `DATA-MOVE.md`, not `SETUP.md` step 5, because the file is real health data; `GET /v1/demo` is checked before (`false`) and after (`true`).
2. **Applied.** D4 step 6 installs and starts the timer, step 4 gives `backup.env`'s two lines, and G9 wants the `enable --now` line.
3. **Applied.** `BACKUP.md` has the order, the saved `user list` and the exact `DELETE`, with the gateway stopped. It says plainly when later deletions cannot be known.
4. **Applied.** `restart: unless-stopped` on all 3, in D1 and G1.
5. **Applied.** D4 step 8 turns protection off first.
6. **Rejected.** The user already runs phonetic chess in AWS in a region we do not know (its docs show us-east-1), so the region stays an input. The cost is one branch, with its own check in G5.

### Also changed, not from a finding

- D2 and D4 print both prices: the account's 750 free `t4g.small` hours are likely used by phonetic chess.
- D2 and G5: the script names only pieces it made, so phonetic chess's are never touched.

## Review round 2

### invariants

Round 1 invariants fixes #1 to #5 are all in the plan body.

1. **Medium.** D3 `after-restore.sql`, A5.
   Why: on its own, the plan deletes every `api_tokens` and `oauth_states` row and erases every password. Deleting data, passwords and sessions are all on "Stop and ask". U1 to U6 do not cover it, and round 1 #2 did not ask to clear passwords. The user would notice: everyone needs a working `SMTP_*` to get back in, and a user with no `user_logins` email loses every token with no Forgot password path.
   Smallest fix: ask the user and record the answer as a U item. In `BACKUP.md`, say that a user with no email needs `user set-email` or `token create`.

2. **Medium.** D4 `BACKUP.md`, restore order, steps 1 and 3.
   Why: "Every id in the restored `users` that the saved list lacks was deleted since" is not true. A restore is often done because rows were lost by mistake or by an intruder. The saved list lacks those users too, so the guide's `DELETE` removes again, with all their rows, the data the restore brought back. `gateway user list` also stops at 1000 rows, oldest first (`cli.go` `userList`, `users.go` `List`), so newer users would look deleted. The list is saved before the gateway stops, so an account deleted in between comes back.
   Smallest fix: stop the gateway and the worker first, then save the ids. Show the missing ids, and delete only those the user knows were deleted on purpose. Say not to do step 3 from a list that hits 1000 rows.
   SAME AS scope #2.

3. **Medium.** D3 `after-restore.sql`, D4 `BACKUP.md`, restore order, step 2.
   Why: "Restore, then run `after-restore.sql`" names no command. `psql` exits 0 after a failed, rolled back transaction unless `ON_ERROR_STOP` is set, and step 4 then starts the gateway with old tokens, codes and passwords live. That breaks "`POST /v1/me/logout` revokes exactly the calling token" and the reset and invite rules. A `pg_restore` over the existing schema also fails part way. Only `DATA-MOVE.md` says to drop the schema and use `--single-transaction --exit-on-error`.
   Smallest fix: name the steps in D4: empty schema `public`, `pg_restore --single-transaction --exit-on-error`, `psql -v ON_ERROR_STOP=1` for `after-restore.sql`, and start only if both exit 0.
   SAME AS scope #3. Cross-check adds to the fix: emptying `public` deletes the only current copy, which is on "Stop and ask" (data loss). If the live database answers, dump it to a separate 0600 file first, and delete that file when the restore is checked.

4. **Low.** D3 `after-restore.sql`.
   Why: the restore also rewinds `users.settings`. A person who turned `ai_advice` off after the copy has it on again, and with `PLANNER=claude` is sent to a model. This goes against "A person whose `settings.ai_advice` is not missing or `true` is never sent to a model".
   Smallest fix: the restore guide keeps `PLANNER=none` until people have checked that setting, or says plainly that opt-outs made after the copy are lost and must be set again before `claude` is turned back on.

5. **Low.** D3 step 4, D6 README Privacy.
   Why: pruning keeps 7 pairs, not 7 days, and runs only after a good dump. If the dump fails every night (database down, disk full), the old pairs, with deleted accounts' health data, stay with no time limit. U3 and the planned Privacy line say 7 days.
   Smallest fix: at the start of each run, also delete pairs older than 7 days except the newest one. Or have README say "the last 7 good copies".

### gates

1. **Medium. B3, D3 `after-restore.sql`: nothing checks that old email codes are closed.** B3 looks at tokens, passwords, invites and the deleted user. Drop `UPDATE auth_emails SET used_at = now() ...` and every check still passes, G9 included, while a reset code that was used after the copy works again. This breaks the plan's own "used codes stay final after a real restore". B3's password reset can also pass with the code requested after the copy, so the restored table never holds it.
   Smallest fix: in B3, request the reset code before the copy and use it after. After the restore, that code gets the bad-code 400. Also assert 0 rows in `oauth_states`.

2. **Medium. G5, bucket lifecycle: "30 and 7 days" passes on a rule that deletes nothing.** A rule with `Status: Disabled`, or with a filter prefix other than `db/`, has both numbers. S3 then keeps the health data for good, which breaks the new rule "gone after about 30 days". moto expires nothing and `SETUP.md` does not check it.
   Smallest fix: G5 asserts one rule with `Status: Enabled`, a filter that covers `db/`, `Expiration.Days` 30 and `AbortIncompleteMultipartUpload.DaysAfterInitiation` 7.

3. **Medium. D2 "On failure", G5, B5: the undo lines can pass the gates and fail on AWS.** `terminate-instances` returns while the instance is still shutting down, and AWS refuses `delete-security-group` until it is gone. G5 asks only for protection off, then terminate, newest first. moto in B5 terminates at once, so it cannot show this. The user is then left with pieces the printed lines did not remove.
   Smallest fix: D2 prints `aws ec2 wait instance-terminated` after the terminate line. G5 asserts it comes before the security group's delete line.

4. **Low. G5, bucket policy: "only `Deny` statements (TLS)" is an absence check.** It passes with no `put-bucket-policy` call, or with a `Deny` that has nothing to do with TLS.
   Smallest fix: G5 asserts 1 `put-bucket-policy` whose `Deny` has the condition `{"Bool":{"aws:SecureTransport":"false"}}`, and no `Allow`.

5. **Low. B1, "nor the caller's address": it depends on where the call comes from.** Caddy's 502 line keeps the cause, `dial tcp 127.0.0.1:<port>`. A caller on 127.0.0.1 makes the check fail with a correct Caddyfile, and the builder may then weaken it.
   Smallest fix: B1 makes the marker call from a named non-loopback address and asserts that address is absent.

6. **Low. B3, failed `pg_dump`: "no copy deleted" can pass with nothing to delete.** Only pairs past the 7 newest are ever deleted. With the one or two copies B3 has made, a script that prunes before it checks the dump deletes nothing either.
   Smallest fix: B3 puts 9 old pairs in `BACKUP_DIR` before the forced failure and wants all of them left.

7. **Medium. D4 step 6, A3, G9: the live permission check passes on a role with no `s3:if-none-match` condition.** SAME AS scope #1. G9 asks for two `put-object` lines that both carry `--if-none-match`. The second is refused because the name exists, whatever the role allows. The write the condition must stop, one without the header, is never tried, so A3 stays unproven before the real data moves.
   Smallest fix: `SETUP.md` adds a `put-object` on the same name without `--if-none-match` that must answer `AccessDenied`. G9 requires that line ahead of `DATA-MOVE.md`.

### scope

1. **high** | D4 step 6 (the permission check), A3, G9 | The second upload carries `--if-none-match '*'` on a name that exists, so S3 refuses it whatever the role's policy says. The overwrite the condition must stop is a `put-object` without the header, and it is never tried. A role with no condition passes all five checks, and an intruder can blank every copy. | Add a `put-object` on the same name without `--if-none-match` that must answer `AccessDenied`. Say so in A3, and have G9 require that line.

2. **medium** | D4 `BACKUP.md`, restore steps 1 and 3 | Step 3 deletes every restored id that the saved list lacks, and calls each one deleted since the copy. A restore is often made because the live database lost rows. It still answers, with a short or empty list, and step 3 then deletes the recovered accounts and all their rows. `user list` also stops at 1000 rows (`store.MaxLimit`), and it is saved while sign-ups are still open. | Stop the gateway and the worker first, then save the ids with `psql` (`SELECT id, created_at FROM users`). In step 3, show the missing ids and delete only those the person knows were deleted by their owner. Never delete them all when the list is empty or the loss is what is being repaired.

   SAME AS invariants #2

3. **medium** | D4 `BACKUP.md`, restore step 2 | "Restore" does not say how to restore over a database that already holds the schema and data. `pg_restore` clashes with them. The obvious way, dropping the schema as `DATA-MOVE.md` does for an empty one, destroys the only current copy, including everything since last night, before the old dump is known to load. | In step 1, after stopping the gateway and the worker, dump the live database to a separate 0600 file if it answers. Then name the commands: drop and create `public`, `pg_restore --single-transaction --exit-on-error`, `after-restore.sql`. Delete the separate file when done, as it holds health data.

   SAME AS invariants #3 (which adds `ON_ERROR_STOP`; the copy of the live database is only here)

4. **low** | D4 `BACKUP.md`, restore on a new machine; `DATA-MOVE.md` demo copy | The demo snapshot is copied only during the data move and is in no backup. After a restore on a new machine the demo is silently off. | One line in `BACKUP.md`: copy `demo/snapshot.jsonl` again as `DATA-MOVE.md` says, or make a new one, and check `GET /v1/demo`.

5. **medium** | D4 `SETUP.md` steps 7 and 8, `DATA-MOVE.md` (seen through invariants #1) | No step gives the moved account a login email. That step is in homeserver's `DEPLOY.md` step 7, not in its `DATA-MOVE.md`, whose steps the plan reuses. Without it the user cannot sign in to their own data on EC2, and after a real restore a user with no email has no way back in. | After the move, `sudo sp exec gateway /gateway user list`, then `user set-email --user <id> --email <address>`, then Forgot password.

## Decisions round 2

All 17 applied, 2 of them another way. No new Stop-and-ask item: nothing is erased now but by the user's own hand, in a restore the guide explains first.

### invariants

1. **Applied another way.** Passwords are left alone, so nothing needed asking. `after-restore.sql` now deletes no row: it revokes tokens and expires states, codes and invites, the way the gateway itself does (`api_tokens.go`, `oauth_states.go`, `invites.go`). `BACKUP.md` step 5 says that a password changed after the copy is the old one again, and gives a user with no email `user set-email` or `token create`. This replaces round 1 invariants #2's password clearing; A5 is gone.
2. **Applied.** Stop first, then save the ids with `psql`. Missing ids are shown, and only those the user knows were deleted on purpose are deleted. With `psql` there is no 1000-row stop.
3. **Applied.** D4 names each command and its flags. A safety dump comes before `DROP SCHEMA`, and it goes back in if a step fails.
4. **Applied.** The restore sets `PLANNER=none`; the guide says that later opt-outs are lost.
5. **Applied**, the second fix: README says "the last 7 good nightly copies". Deleting by age while dumps fail would throw away copies just when they are needed.

### gates

1. **Applied another way.** B3 asks for the reset code before the copy, uses it after, and wants the bad-code 400. `oauth_states` must have 0 live rows, not 0 rows, as rows are expired and not deleted.
2. **Applied.** G5 pins the one lifecycle rule: `Enabled`, `db/`, 30, 7.
3. **Applied.** D2 prints `wait instance-terminated`; G5 wants it before the security group's delete.
4. **Applied.** G5 wants 1 `put-bucket-policy` with the exact TLS condition.
5. **Applied.** B1 calls from a named address that is not loopback.
6. **Applied.** B3 starts the forced failure with 9 old pairs and wants 9.
7. **Applied.** See scope #1.

### scope

1. **Applied.** `SETUP.md` step 6 overwrites without the header and wants `AccessDenied`; A3 and G9 say so.
2. **Applied.** See invariants #2.
3. **Applied.** See invariants #3. The safety folder is deleted once all is well.
4. **Applied.** `BACKUP.md` step 6.
5. **Applied.** `DATA-MOVE.md` ends with `user list`, `user set-email` and Forgot password.

## Review round 3

### invariants

1. **Medium.** D4 `BACKUP.md`, restore order, step 4 ("Set `PLANNER=none`, then start").
   Why: step 1 stops the gateway and the worker but keeps their containers, and "start" names no command. `sp start` (`docker compose start`) restarts the old containers with the environment they were made with, so editing `/etc/sleep-planner/env` changes nothing. The worker then runs with `PLANNER=claude` and can send a person whose opt-out was lost to a model. That breaks "A person whose `settings.ai_advice` is not missing or `true` is never sent to a model", the case `PLANNER=none` was added for. G9 asks only for "`PLANNER=none`, the start".
   Smallest fix: step 4 names `sudo sp up -d` (which recreates a container whose settings changed), never `sp start`, and checks `sudo sp exec worker printenv PLANNER` prints `none`. G9 requires `up -d` as the start.

### gates

1. **Medium. B3, D3 `after-restore.sql`: two of the closing statements can be missing and B3 still passes.**
   Why: only the reset code is said to exist before the copy. No `oauth_states` row is ever made, so "0 live rows in `oauth_states`" holds with no `UPDATE oauth_states` at all. The invites are listed under "After it" ("one invite is used"; "an open one" has no time). An invite made after the copy is not in the restored database, so it gets 403 with no `UPDATE invite_codes`. A token made after the copy gets 401 the same way.
   Smallest fix: B3 makes both tokens, both invites and one `oauth_states` row with `expires_at` well after the end of the run before the copy. After the copy it only logs out, uses one invite and uses the code. The checks after the restore stay as written.

### scope

1. **low** | D4 `BACKUP.md`, restore order, step 1 | "Go on only if both worked" blocks the restore when the live database answers but cannot be dumped (a damaged table or page makes `pg_dump` fail). That is one of the cases a restore is for, and the guide gives no other way on. | Add one line: if either fails, stop `db`, copy `/var/lib/sleep-planner/pg` into the safety folder as the safety copy (and say how to put it back), then go on. Say there is then no saved list unless the `SELECT` worked.

2. **low** | D4 `SETUP.md` step 4, `DATA-MOVE.md` last step | The new login step ends with Forgot password, which answers 503 without SMTP (`deploy/homeserver/DEPLOY.md` step 4). `compose.yaml` does not require the `SMTP_*` values (G1's `:?` list), and no step of D4 says to fill them or checks that mail arrives. The user can finish the move and have no way to sign in to their own data. | In `SETUP.md` step 4, say to copy the `SMTP_*` values from the Mac's `.env`, and that without them sign-up and Forgot password answer 503.

## Decisions round 3

Decided by the building session, not the planner: four small fixes that do not overlap, so no cross-check round either. Round 3 is the last.

- invariants #1 **Applied.** Step 4 names `sudo sp up -d` and the `printenv` check; G9 wants `sp up -d`.
- gates #1 **Applied.** B3 makes the tokens, invites, code and `oauth_states` row before the copy.
- scope #1 **Applied.** A failed safety dump falls back to a copy of the data folder.
- scope #2 **Applied.** `SETUP.md` step 4 fills `SMTP_*` and says why.

## Defect found while building (graded in round 4)

B3 and B6 ran the guide's commands with Ubuntu 26.04's own `aws` (2.31.35, on Python 3.14.4). Every paged `s3api` command stops with "badly formed help string" and exit 255 before it asks AWS: Python 3.14 checks the help texts of the arguments, and one has a bare `%`. So step 6's `list-objects-v2` would never say `AccessDenied`. `put-object`, `get-object`, `delete-object` and `aws s3 ls` work. The change: D4 step 6 and G9 use `aws s3 ls s3://$B/db/`, which needs the same right (`s3:ListBucket`), and G9 refuses any `s3api list-` command before step 7. `aws-create.sh` and "Turn it all off" run in CloudShell, which has AWS's own build; both ran whole in B5 on `amazon/aws-cli` 2.44.8.

## Review round 4

The defect fix above only. invariants: no findings. gates: no findings (it had no shell to read the old test; the change swaps one required string and adds one refusal, `git show a0a1a37 -- gateway/cmd/gateway/ec2_test.go`). scope: no findings.

## Decisions round 4

Nothing to decide. The changed gate was seen failing on the old guide, then passing.

## Build check results (2026-12-26, dev's rootless Docker, made-up data)

- **B1** pass: real Caddy 2.11.9 with its own test certificate. One HSTS on page, asset, API and 502; http gives 308; asset gzipped, API not; sign-up without a code refused; 12 logins with a false `X-Forwarded-For` give ten 400 and two 429, a second address gets 400; the 502 log holds no path and no caller address.
- **B2** pass: from an empty folder the database is healthy before the gateway starts; migrations 0001 to 0012 applied; a worker pass exits 0.
- **B3** pass: 1229 of 2400 `manual_logs` rows were in the copy taken mid-write, and the restored copy matched its counts (`SAME`). Failed `pg_dump`: non-zero, 0 uploads, 18 of 18 old files left. After the real restore: old tokens 401, reset code 400, used and open invites 403, 0 live `oauth_states`, old password signs in, new one does not, only the deleted user listed, their rows 0, the lost user's 300 rows back.
- **B4** pass: a source at 0011, equal counts, then the gateway applied 0012.
- **B5** pass against moto (`amazon/aws-cli` 2.44.8): with the fixed address refused, the 10 printed lines left only the other machine; the whole run made every piece; a second run was refused; "Turn it all off" left only the other machine.
- **B6** pass: the guide's install steps in `ubuntu:26.04` (Docker 29.1.3, Compose 2.40.3, Caddy 2.11.9), `caddy validate`, `systemd-analyze verify`; the `.env` marker is in no image, build stage or log.
- **Not checked, no AWS here:** S3 really refusing the machine (`SETUP.md` step 6 does it before the data moves), the arm64 build on the machine, Let's Encrypt, real mail, Oura and Google consent.

## Changes after build review round 1

`plans/ec2-stack.impl-review.md` has the findings and decisions. What changed against the text above:
- **D2:** the bucket and the instance profile are tagged too.
- **D3:** `backup.sh` first removes half-made copies a power loss left, on disk and in the container; the throwaway Postgres runs with `--rm`.
- **D4:** `DATA-MOVE.md` runs `gateway migrate` and `after-restore.sql` before the first start, so the Mac's old tokens and open invites never work on the public address. `BACKUP.md` has a private folder and a path for a copy sent from the Mac, `noclobber`, a way back for each kind of safety copy, and what to do with the old machine's pieces.
- **D5:** `*.env*` in place of `.env*` and `*.env.local`; `/deploy/ec2/env*` but `env.example`; the same in `.dockerignore`.
- **Gates, only tighter:** G2 the build limit as `docker` sees it; G5 tags, the disk going with the machine, whole undo lines; G6 what each upload sends, leftovers; G7 which copy is restored; G8 nine more names; G9 the order in `DATA-MOVE.md`. Red before the fix where behaviour was missing; the rest shown by 13 mutations, all caught.
- B3, B4 and B5 ran again on the fixed files and pass; in B4 a token made on the Mac gives 401 after the move.
