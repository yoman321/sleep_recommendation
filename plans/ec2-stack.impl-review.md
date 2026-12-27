# ec2-stack: build review, round 1 (2026-12-26)

Reviewed `origin/main..50c5ba6`. Three lenses, cross-checked, then each finding tested by a verifier: 21 confirmed (0 high, 6 medium, 15 low), 0 rejected, 0 disputes. Same finding in two lenses: security 2 = gates-plan 8 = rules 1; gates-plan 7 = rules 2 (with security 6 on names); security 6 = rules 5.

### security

#### 1. Medium. A second try at a restore overwrites the only safety copy
`deploy/ec2/BACKUP.md:77` and `:81`.

Why: `> safety.dump` and `> before.txt` use fixed names in a fixed folder, and `>` empties the file first. If a restore fails after `DROP SCHEMA`, or the person picked the wrong copy, and they start again at step 1, the live database (now empty or old) is written over the safety dump. Everything made since the backup is then gone. `before.txt` is replaced too, so step 3 can no longer show who had deleted their account.

Smallest fix: put `set -o noclobber` in the first block after `sudo -i`, and say: if a file is already there, do not redo step 1; go on from step 2, or move to a new folder only to keep both.

CONFIRMED: `deploy/ec2/BACKUP.md:77` `> safety.dump`, `:81` `> before.txt`, in the fixed folder of `:57`; no `noclobber` and no "skip step 1 on a second try" anywhere in the guide. `:111` covers only a retry from step 2, not one that starts again at step 1. (With `noclobber` the failed redirect prints no `SAVED`, which `:84` reads as a damaged database, so the added sentence is needed too.)

#### 2. Medium. Health dumps uploaded for a restore stay on the machine for good
`deploy/ec2/BACKUP.md:48`, `:61`, `:162-166`.

Why: the guide sends `THE.dump` and `THE.counts` to `/home/ubuntu` (`ubuntu@ADDRESS:`), but clean-up removes only `/root/sleep-restore`. A full copy of the health data and password hashes stays with no expiry, past the 7 and 30 day limits, and still holds accounts deleted later. Also `COPY=` names only `/var/backups/sleep-planner/`, where an uploaded copy is not.

Smallest fix: upload into `sp-move/` made with `install -d -m 0700` (as `DATA-MOVE.md` part 3 does), give the `COPY=/home/ubuntu/sp-move/THE.dump` line for that case, and add `rm -r /home/ubuntu/sp-move` to step 6.

SAME AS gates-plan #8. SAME AS rules #1.

CONFIRMED: `deploy/ec2/BACKUP.md:48` sends to `ubuntu@ADDRESS:` (`/home/ubuntu`), the only `COPY=` is `:61` under `/var/backups/sleep-planner/`, and the only removal is `:166` `rm -r /root/sleep-restore`.

#### 3. Low. The data move makes the Mac's old tokens and invite codes work on the public server
`deploy/ec2/DATA-MOVE.md:78-84` (parts 5 to 7).

Why: the dump carries every `api_tokens` row and every open invite from a local database where tokens were made by hand for development (`make admin ARGS='token create ...'`). After `sp up -d` they open the real health data from anywhere, and a copy left in a shell history or a script now counts.

Smallest fix: after `SAME` and before `sp up -d`, run `after-restore.sql` as `BACKUP.md` step 2 does (`-v ON_ERROR_STOP=1`). It deletes no row; part 7 already signs in with Forgot password.

CONFIRMED, narrower than written: `deploy/ec2/DATA-MOVE.md` parts 4-5 restore every table and run `sp up -d` with no `after-restore.sql`; open invites stay usable for up to 7 days (`store/invites.go:13`), tokens for up to 90 days (`store/api_tokens.go:16`, `:85`). But for the account that does part 7's Forgot password, the reset revokes all its old tokens (`api/email_auth.go:392` `RevokeAll`), so "a script that left a copy now counts" holds only until then, or for other accounts in the Mac's database.

#### 4. Low. Some copies of `.env` and of the EC2 settings are still committable
`.gitignore:2-7`.

Why: `git check-ignore` with the global excludes off does not match `#.env#` or `.#.env` (Emacs auto-save and lock), `prod.env`, `deploy/ec2/env.bak` or `deploy/ec2/backup.env.bak`. Goal 5 of the plan is that copies of `.env` cannot reach this public repo. `.dockerignore` has the same gap for all but the two `deploy/ec2` names, which hold settings too.

Smallest fix: add `*.env`, `*.env.*`, `#*.env*#`, `.#*.env*` and `/deploy/ec2/env*`, then `!.env.example` and `!/deploy/ec2/env.example` after them; the same `**/` patterns in `.dockerignore`.

CONFIRMED: `git -c core.excludesFile=/dev/null check-ignore -v --no-index` says not ignored for `#.env#`, `.#.env`, `prod.env`, `deploy/ec2/env.bak`, `deploy/ec2/backup.env.bak`; `.gitignore` has only `.env*`, `*.env.local` and the two exact `deploy/ec2` names. G8 (`ec2_test.go:1087`) lists none of these. Plan D5 names today's patterns, but goal 5 says copies of `.env`.

#### 5. Low. A backup cut off by a power loss or kill leaves a dump that is never pruned
`deploy/ec2/backup.sh:19` and `:61`.

Why: the half-made pair is `.new-<stamp>-<pid>.dump`. Only the `EXIT` trap removes it, which does not run on SIGKILL, out of memory or a power loss. The pruning `ls -1` skips hidden names, so health data stays past the retention the invariant states.

Smallest fix: after line 33, `rm -f "${dir:?}"/.new-*` (the unit cannot run twice at once).

CONFIRMED: `deploy/ec2/backup.sh:19` `new="$dir/.new-$stamp-$$"`; only `trap clean EXIT` (`:26`) removes it; `:61` uses `ls -1` (no hidden names) and a pattern that needs the name to start with the stamp. No other line removes `.new-*`.

#### 6. Low (money). A restore on a new machine leaves the old pieces billing, and "Turn it all off" misses the new ones
`deploy/ec2/BACKUP.md:43-45`; `deploy/ec2/SETUP.md:441` and `:453`.

Why: "the old one is gone" never says to end the old instance and release its fixed address, which bills each month and, for a broken but running machine, keeps refreshing the same Oura tokens. The new pieces are named `sleep-planner-2`, but the turn-off commands hard-code `sleep-planner` for the key pair, role and instance profile, so the new role that can write to the bucket stays.

Smallest fix: in "On a new machine", say to run "Turn it all off" for the old machine and address (keeping the old bucket until restored); in `SETUP.md`, say to use the `NAME` you gave `aws-create.sh` in those two commands.

SAME AS rules #5 (old pieces still billing). The `NAME` half is also in rules #2.

CONFIRMED: `deploy/ec2/BACKUP.md:43-45` says nothing about ending the old machine or releasing its address; `deploy/ec2/SETUP.md:441` and `:453` hard-code `sleep-planner`, while `aws-create.sh:170-209` names the key pair, role and profile `$NAME`.

#### Cross-check

No finding of the other two lenses is disputed, and none adds a new security finding here.

### gates-plan

The 15 EC2 tests pass at HEAD. "Survives" below means: in a temp copy, the named breakage was made and `go test -run EC2 ./cmd/gateway` still passed. Any gate change asked for here is a change after the gates commit: log it and grade it again, as for `a0a1a37`.

1. **Medium. `gateway/cmd/gateway/ec2_test.go:900-941` (G6): the upload's `--body` is never checked.**
   Why: survives with `backup.sh` sending the `.counts` file under both keys, and with `--body /dev/null`. S3 would then hold no dump at all, and nothing says so until the disk is lost (goal 3).
   Smallest fix: for each `put-object` call, assert `opt(u, "--body")` is `filepath.Join(dir, path.Base(key))`.

   CONFIRMED: both mutations made in a temp copy (with `git init`; base `go test -count=1 -run EC2 ./cmd/gateway` = ok) still print `ok`: `--body "$dir/$stamp.counts"` and `--body /dev/null` in `deploy/ec2/backup.sh:67`. `ec2_test.go` G6 checks bucket, key, if-none-match and region of each upload, never `--body`.

2. **Medium. `gateway/cmd/gateway/ec2_test.go:757-771` (G5): undo lines are matched by operation name only.**
   Why: survives with `release-address --allocation-id $ip`, `delete-security-group --group-id $vpc`, `modify-instance-attribute` with no `--instance-id`, and `terminate-instances` with no `--region`. Each printed line fails when pasted, and the paid piece keeps billing. The plan names "an undo line for every piece made before it"; only the hand run B5 checked that the lines work.
   Smallest fix: per operation, assert the line holds the id this run got back (`sg-new`, `eipalloc-new`, `i-new`, the name or bucket) and, except for `iam`, `--region ca-central-1`.

   CONFIRMED: four mutations of the `made` lines in `deploy/ec2/aws-create.sh` made in a temp copy (with `git init`; base `go test -count=1 -run EC2 ./cmd/gateway` = ok) each print `ok`: release-address with `$ip`, delete-security-group with `$vpc`, modify-instance-attribute without `--instance-id`, terminate-instances without `--region`. `TestEC2CreateUndo` matches `aws <service> <operation>` only, plus the string `--no-disable-api-termination`.

3. **Low. `gateway/cmd/gateway/ec2_test.go:643-676` (G5): tags and the disk's delete flag are not checked.**
   Why: D2 says every piece is tagged `NAME`, and the "is it already there" look finds the machine and the address by `tag:Name` only. Survives with the instance or the Elastic IP left untagged: a second run then makes a second paid machine or address. Also survives with `DeleteOnTermination:false`: the disk with the health data stays, and bills, after "Turn it all off".
   Smallest fix: assert `--tag-specifications` with `Key=Name,Value=sleep-planner` on `run-instances` (instance and volume) and `allocate-address`, and `DeleteOnTermination` true in the mapping.

   CONFIRMED: three mutations made in a temp copy (with `git init`; base `go test -count=1 -run EC2 ./cmd/gateway` = ok) each print `ok`: no `--tag-specifications` on run-instances, none on allocate-address, `DeleteOnTermination:false`. The test's `mapping` struct has no such field, and the script's second-run look finds both by `tag:Name` (`aws-create.sh`, `found "machine"` and `found "fixed address"`).

4. **Low. `gateway/cmd/gateway/ec2_test.go:982` and `:1043` (G7): which dump is restored is not checked.**
   Why: the stub's `pg_restore` throws its input away and the counts come from the stub. Survives with `</dev/null` in place of `<"$dump"`, and with the `[dump]` argument ignored. `BACKUP.md` proves a chosen copy with `restore-check.sh $COPY` before emptying the live database; with the argument ignored it would prove the newest one instead.
   Smallest fix: the stub saves what `pg_restore` reads and the test wants the newest dump's bytes (`new`); one more case passes the older dump as the argument, with counts that match it.

   CONFIRMED: `</dev/null` in place of `<"$dump"`, and `dump=""` in place of `dump="${1:-}"`, made in a temp copy (with `git init`; base `go test -count=1 -run EC2 ./cmd/gateway` = ok) each print `ok`. `dockerRestoreStub` runs `cat > /dev/null` for pg_restore, and `TestEC2RestoreCheck` never passes a dump argument.

5. **Low. `gateway/cmd/gateway/ec2_test.go:340` (G2, D1): the `sp` build limit can be commented out.**
   Why: the test looks for the text `COMPOSE_PARALLEL_LIMIT=1` anywhere. Survives with `# export COMPOSE_PARALLEL_LIMIT=1`; two image builds then run at once on 2 GB.
   Smallest fix: the docker stub logs `$COMPOSE_PARALLEL_LIMIT` and the test wants `1`.

   CONFIRMED: `# export COMPOSE_PARALLEL_LIMIT=1` in `deploy/ec2/sp:7` made in a temp copy (with `git init`; base `go test -count=1 -run EC2 ./cmd/gateway` = ok) prints `ok`. `TestEC2Sp` uses `strings.Contains` on the file text.

6. **Low. `gateway/cmd/gateway/ec2_test.go:1158-1165`: a gate changed after the gates commit (`a0a1a37`).**
   Why: the rule is that no gate file changes after `b81f6e5`. Read against the old text, it is not relaxed: `list-objects-v2` became `aws s3 ls s3://$B/db/`, and a refusal of `s3api list-` was added. The plan logs it (round 4), but that round's gates grader says it could not read the old test.
   Smallest fix: no code change; name it in the pull request, with this diff check.

   CONFIRMED: `git diff b81f6e5 HEAD -- '*_test.go'` shows the one hunk in `ec2_test.go` (`list-objects-v2` to `aws s3 ls s3://$B/db/`, plus a refusal of `s3api list-`); `~/.claude/agents/build-reviewer.md:14` makes any changed gate a finding. It is not relaxed, and `plans/ec2-stack.md:404-408` logs it; only naming it in the pull request is left.

7. **Low. `deploy/ec2/SETUP.md:192`, `:309`, `:408`, `:412`, `:423`: the guide offers `us-east-1` but hardcodes `ca-central-1`.**
   Why: line 82 says to add `REGION=us-east-1` (D2). The later commands then write `BACKUP_REGION=ca-central-1` and look for the firewall, machine and address in Canada, where they are not. "Turn it all off" would fail and the pieces keep billing.
   Smallest fix: one line at step 2: "If you chose `us-east-1`, type it wherever `ca-central-1` appears below."
   SAME AS rules #2. Cross-check adds from rules #2 and security #6: `NAME` is hardcoded the same way. After a restore with `NAME=sleep-planner-2`, "Turn it all off" removes the old key pair and role and leaves the new ones. Say "use the `NAME` you gave `aws-create.sh`" there.

   CONFIRMED: `deploy/ec2/SETUP.md:82` offers `REGION=us-east-1`; lines 192, 309, 408, 412 and 423 hard-code `ca-central-1`, and no line says to change them. "Turn it all off" also hard-codes `sleep-planner` for the key pair, role and profile.

8. **Low. `deploy/ec2/BACKUP.md:48` and `:61`: a copy sent from the Mac has no working path and is never deleted.**
   Why: `scp ... ubuntu@ADDRESS:` puts the pair in `/home/ubuntu`, but the only `COPY=` line points at `/var/backups/sleep-planner`. That is the only way on a new machine (D4). Step 6 deletes `/root/sleep-restore` only, so a full health-data dump stays in `/home/ubuntu` for good, past the 7 and 30 day limits.
   Smallest fix: add `COPY=/home/ubuntu/THE.dump` for a sent copy, and in step 6 `rm /home/ubuntu/*.dump /home/ubuntu/*.counts`.
   SAME AS security #2. SAME AS rules #1.

   CONFIRMED: `deploy/ec2/BACKUP.md:48` sends the pair to `ubuntu@ADDRESS:` (the home folder); the only `COPY=` for a picked copy is `BACKUP.md:61`, under `/var/backups/sleep-planner`; the only clean-up is `rm -r /root/sleep-restore` (`BACKUP.md:166`).

9. **Low. `deploy/ec2/aws-create.sh:177-180` and `:206`: two pieces are not tagged.**
   Why: D2 says "Every piece is new, named and tagged `NAME`". The bucket and the instance profile get no tag.
   Smallest fix: `--tags "Key=Name,Value=$NAME"` on `create-instance-profile` and a `put-bucket-tagging` call after `create-bucket`; or correct D2's sentence.

   CONFIRMED: `plans/ec2-stack.md:45` says every piece is named and tagged `NAME`; `deploy/ec2/aws-create.sh:177-180` (create-bucket) and `:206` (create-instance-profile) pass no tags, and the file has no `put-bucket-tagging`.

10. **Low. `deploy/ec2/SETUP.md:21-24`: the cost table leaves "who can reach it" empty.**
    Why: D4 asks for reason, cost and reach for each piece. The fixed address, budget alert and DuckDNS rows have none.
    Smallest fix: fill the cells (the address: everyone, through the firewall).

   CONFIRMED: `deploy/ec2/SETUP.md:21`, `:23` and `:24` have an empty "Who can reach it" cell (fixed address; firewall, role, key pair, budget alert; DuckDNS and certificate); `plans/ec2-stack.md:87` asks for reason, cost and reach for each piece.

### rules

1. **Medium.** `deploy/ec2/BACKUP.md:47-61` and `:160-166` (restore from a copy fetched through the Mac).
   Why: `scp ... ubuntu@ADDRESS:` puts the two files in `/home/ubuntu`, but the only `COPY=` line shown is `/var/backups/sleep-planner/THE.dump`, and no step says to change it. A person with little server experience runs it and `restore-check.sh` says "no dump found", on a new machine always. Also, step 6 deletes only `/root/sleep-restore`: the health data stays in `/home/ubuntu` and in the Mac's download folder.
   Smallest fix: after the `scp` line add "then `COPY=/home/ubuntu/THE.dump`". In step 6 add `rm /home/ubuntu/*.dump /home/ubuntu/*.counts` and "delete the two files on your Mac".

   SAME AS security #2
   SAME AS gates-plan #8

   CONFIRMED: `BACKUP.md:48` sends the pair to `ubuntu@ADDRESS:` (`/home/ubuntu`); the only `COPY=` (`:61`) is `/var/backups/sleep-planner/THE.dump`, so `restore-check.sh:18` fails with "no dump found"; step 6 (`:166`) removes only `/root/sleep-restore`. The Mac half is partly covered by `:37` ("delete it when you are done"); the `/home/ubuntu` copy is covered nowhere.

2. **Medium.** `deploy/ec2/SETUP.md:82`, `:192`, `:309`, `:408-412`, `:423-453`; `deploy/ec2/BACKUP.md:43`.
   Why: step 2 offers `REGION=us-east-1`, but later commands hard-code `ca-central-1`. Copied as written, a US East user sends backups to the wrong region, and "Turn it all off" and the SSH change fail on ids that are not found. The values are not in capitals, so line 7 does not tell the reader to change them. The same for names: a restore on a new machine uses `NAME=sleep-planner-2`, but "Turn it all off" deletes the key pair, role and profile named `sleep-planner`, the old ones, and leaves the new ones.
   Smallest fix: write `REGION` in capitals in those commands (or say at step 2 "US East: put `us-east-1` wherever this guide says `ca-central-1`"), and write `NAME` in "Turn it all off" with "`sleep-planner` unless you set `NAME`".

   SAME AS gates-plan #7
   SAME AS security #6 (the names part)

   CONFIRMED: `SETUP.md:82` offers `REGION=us-east-1`, yet `:192`, `:309`, `:408`, `:412`, `:423` keep `ca-central-1` in lower case (`:7` only marks capitals as yours to fill in); `BACKUP.md:43` sets `NAME=sleep-planner-2`, but `SETUP.md:441` and `:453` delete the key pair, role and profile `sleep-planner`, while `aws-create.sh:159-208` names them `$NAME`.

3. **Low.** `deploy/ec2/BACKUP.md:111-112` against `:84-90` (undo when the database was damaged).
   Why: when `pg_dump` failed there is no usable `safety.dump` (at most a broken part file); the copy is the folder `/root/sleep-restore/pg`. The "No `RESTORED` or no `CLOSED`?" line still says to run `DROP SCHEMA` again and restore `safety.dump`, which fails and leaves the live database empty, "back where you were" being untrue.
   Smallest fix: add "No `SAVED` in step 1? Do not do this: put the folder back instead (step 1)."

   Cross-check, seen through security #1: the folder copy also breaks on a second try. `cp -a /var/lib/sleep-planner/pg /root/sleep-restore/pg` (`BACKUP.md:87`) with `pg` already there puts the new folder inside the old one, so "put that folder back" restores the wrong one. Add to the fix: if `safety.dump` or `pg` is already there, do not redo step 1.

   CONFIRMED: `BACKUP.md:77` `> safety.dump` leaves an empty or part file when `pg_dump` fails; `:111-112` then says to run `DROP SCHEMA` (`:97`) and restore it, with no exception for the folder copy of `:84-90`, so the live database stays empty. `:87` `cp -a ... pg /root/sleep-restore/pg` run twice nests `pg/pg`.

4. **Low.** `deploy/ec2/SETUP.md:362` and `deploy/ec2/BACKUP.md:22` (`journalctl ... -n 3`, "Want `stored here and in S3`").
   Why: after a good run of a system unit, systemd writes "Deactivated successfully.", "Finished ..." and, when the run used more than about 1 s of CPU (two `aws` calls on a `t4g.small`), "Consumed ... CPU time". Those are the last 3 lines, so the line the reader is told to look for is not shown and a good backup looks failed. Line 294 uses `-n 5`, which is enough. (Order read from systemd behaviour; not run as a system unit here.)
   Smallest fix: `-n 6` in both places.

   CONFIRMED: `BACKUP.md:22` and `SETUP.md:362` use `-n 3`. This machine's journal (systemd 259) shows a short oneshot test unit ending `backup: X stored here and in S3`, `Finished ...`, `...: Consumed 2.979s CPU time ..., 2M memory peak.`; a system unit also logs `Deactivated successfully.` before `Finished`, which pushes the `stored` line out of the last 3. That system-unit line is from systemd behaviour: the system journal is not readable as `dev`.

5. **Low.** `deploy/ec2/BACKUP.md:43-45` (restore on a new machine).
   Why: "the old one is gone" says nothing about its other pieces. The old fixed address keeps billing about $3.65 a month once it has no machine (`SETUP.md`, "Turn it all off", says the address bills until released), and the old firewall, key pair and role stay.
   Smallest fix: one line: "Then, in CloudShell, release the old address (`aws ec2 release-address --allocation-id OLD_ADDRESS_ID`). Keep the old bucket until the restore is checked."

   SAME AS security #6 (the old address part)

   CONFIRMED: `BACKUP.md:43-45` says nothing about the old address, firewall, key pair or role, and `grep -rniE 'release' deploy/ec2/*.md` finds only `SETUP.md:437`, inside "Turn it all off", whose `:434` says the address bills until released.

## Decisions

All fixed in fd23d38, except gates-plan 6. Gates first, in the commit before it.

- security 1 **Fixed.** `noclobber`, a "second try" note, and `>|` only for `after.txt`.
- security 2, gates-plan 8, rules 1 **Fixed.** A 0700 `sp-restore` folder, its `COPY=` line, and its removal here and on the Mac.
- security 3 **Fixed another way.** `gateway migrate` runs first: a Mac at 0011 has no `invite_codes` table, and `after-restore.sql` would fail on it.
- security 4 **Fixed another way.** One pattern, `*.env*`, covers every name listed; `git ls-files -ci` shows no tracked file caught.
- security 5 **Fixed**, and the same for the container's `/tmp`.
- security 6, rules 5 **Fixed.** `BACKUP.md` says to end the old machine and let its address go, and to keep the old bucket; "Turn it all off" says to use your own `NAME`.
- gates-plan 1 to 5 **Fixed.** Each named breakage is now caught (13 mutations).
- gates-plan 6 **No code change.** Named in the pull request; `git diff b81f6e5 a0a1a37 -- gateway/cmd/gateway/ec2_test.go` shows it is not looser.
- gates-plan 7, rules 2 **Fixed.** The top of `SETUP.md` and step 2 say to type `us-east-1` everywhere.
- gates-plan 9 **Fixed.** Both pieces tagged. gates-plan 10 **Fixed.** Cells filled.
- rules 3 **Fixed.** One way back for each kind of safety copy; a second folder copy is not nested. rules 4 **Fixed.** `-n 10`.
