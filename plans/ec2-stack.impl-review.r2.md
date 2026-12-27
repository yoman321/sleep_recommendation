# ec2-stack: build review, round 2 (2026-12-26)

Reviewed `50c5ba6..03fae90`, fresh reviewers. All three lenses found the same main fault by themselves, and two of them the second one, so there was no cross-check or verifier round: the build session reproduced the first by running the guide's own commands. 2 confirmed (0 high, 1 medium, 1 low), 0 rejected.

### security

Read `50c5ba6..HEAD`. The round 1 security fixes 2 to 6 landed. Fix 1 landed but brought finding 1.

#### 1. Medium. A half-made safety copy counts as done, and the guide then empties the live database
`deploy/ec2/BACKUP.md:78-79`, `:85-103`.

Why: `> safety.dump` makes the file before `pg_dump` runs. If the dump stops (SSH drops, Ctrl-C, disk full, `db` not running), an empty or part `safety.dump` stays. On the second try `noclobber` says `cannot overwrite existing file`, and the guide says "you did this step already ... they are your way back. Run only the `stop`, then go to step 2". Step 2 runs `DROP SCHEMA` with no usable safety copy. Everything since the backup is gone, and the "go back" restore of `safety.dump` fails. The folder copy has the same fault: a `cp -a` cut off half way leaves `pg`, the next run skips the copy without a word (`[ ! -e pg ] && ...; sp start db`), and the user goes on.

Smallest fix: give a safety copy its name only when it is whole: `[ ! -e safety.dump ] && sp exec -T db pg_dump ... >| safety.part && mv safety.part safety.dump && echo SAVED`; the same for the folder (`cp -a ... pg.part && mv pg.part pg && echo KEPT`, after `rm -rf pg.part`). Say: go to step 2 only if you saw `SAVED` or `KEPT`, now or on an earlier try; "cannot overwrite" or silence alone is not proof.

#### 2. Low. The demo file step fails on a new machine, and nothing removes the copy it leaves
`deploy/ec2/BACKUP.md:165`; `deploy/ec2/DATA-MOVE.md:108`, `:141`.

Why: after a restore on a new machine, the guide says to do `DATA-MOVE.md` part 6 again. Part 6 sends to `ubuntu@ADDRESS:sp-move/`, a folder that only part 3 makes, so `scp` fails. A user who makes the folder to get past it leaves `snapshot.jsonl` (health data) in `/home/ubuntu/sp-move`: `BACKUP.md` step 6 removes only `sleep-restore` and `sp-restore`, and part 8 is not named.

Smallest fix: in `BACKUP.md` step 6, say: first run part 3's `install -d -m 0700 ~/sp-move` command, and after part 6 run `rm -r /home/ubuntu/sp-move`.

### gates-plan

1. **Low.** `deploy/ec2/BACKUP.md:89-90` (with `:98` and `:107`).
   Why: the round 1 fix for security 1 says `cannot overwrite existing file` means step 1 was done and the files are "your way back". The shell creates `safety.dump` before `pg_dump` runs, so a first try that failed (for example a full disk, or `db` not running) leaves an empty or part file. On the second try the person sees that message, goes to step 2 and runs `DROP SCHEMA` with no usable safety copy.
   Smallest fix: "This holds only if the first try printed `SAVED`, or you kept the folder. If not, the files are broken: `rm safety.dump before.txt` and do step 1 again."

### rules

#### 1. Low. The new "second try" note can send someone to empty the database with no good safety copy
`deploy/ec2/BACKUP.md:91-92`, with `:98` and `:107`.

Why: `> safety.dump` makes the file even when `pg_dump` fails (full disk, `db` not running), and a failed `cp -a` leaves a part `pg` folder. If the person stops there, fixes the cause and starts again, the redirect says `cannot overwrite existing file`. The guide then says they did this step, the files are their way back, go to step 2. Step 2 runs `DROP SCHEMA`. `safety.dump` is empty. Line 107 also skips the part `pg` folder and prints nothing.

Smallest fix: make the note say: "You did this step only if you saw `SAVED`, or the folder copy ended with no error. If not, and step 2 never ran: `rm -r safety.dump before.txt pg` (an error for a missing one is fine), and do step 1 again."

#### 2. Low. The demo step for a new machine fails: the folder it copies into is not there
`deploy/ec2/BACKUP.md:180`, `deploy/ec2/DATA-MOVE.md:103`.

Why: after a restore on a new machine the guide says to do only `DATA-MOVE.md` part 6 again. Part 6 runs `scp ... demo/snapshot.jsonl ubuntu@ADDRESS:sp-move/`, but `sp-move` is made only in part 3, so on a new machine `scp` fails and the demo stays off. (Missed in round 1; the line is older than `50c5ba6`.)

Smallest fix: in part 6, put `ssh -i ~/.ssh/sleep-planner ubuntu@ADDRESS 'install -d -m 0700 ~/sp-move' &&` in front of the `scp`, and in `BACKUP.md` step 6 say to remove it after (`rm -r /home/ubuntu/sp-move`).

## Decisions

- security 1, gates-plan 1, rules 1 **Fixed another way.** Step 1 writes to `safety.part` and `pg.part` and gives the real name only to a whole copy; a copy that exists is never written over, and `noclobber` is gone. The guide stops before step 2 when neither copy is there. The exact commands ran against real Postgres: a failed dump leaves no `safety.dump`; the next try makes it; a third leaves its hash unchanged; a half-made folder is replaced and a whole one kept.
- security 2, rules 2 **Fixed.** Part 6 of `DATA-MOVE.md` makes the folder itself, and `BACKUP.md` step 6 removes it.
