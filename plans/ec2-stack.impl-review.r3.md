# ec2-stack: build review, round 3, the last (2026-12-26)

Reviewed `03fae90..26bf54a`, two guide files, fresh reviewers. No verifier round: the lenses agree on the main fault and the gates-plan reviewer reproduced it with stub commands. 2 distinct faults (0 high, 1 medium, 1 low), 0 rejected.

### security

#### 1. Medium. A safety copy left from an earlier restore passes step 1, and step 2 then empties the database
`deploy/ec2/BACKUP.md:93`, `:96`, `:102`, `:105-115`.

Why: an earlier restore used the folder copy, and `/root/sleep-restore` was not deleted (step 6 says to wait a day, so this is easy to forget). At the next restore, line 96 skips the dump because `pg` is there, and prints only that `safety.dump` is missing. The "see step 6" warning needs an old `safety.dump` line, so it never shows. The person goes to line 109, which also skips, and prints a line ending in `pg`: what the guide wants. Its date tells nothing, since `cp -a` keeps the live folder's date. Step 2 runs `DROP SCHEMA`. All data since the earlier restore is in no safety copy. An old `before.txt` is also reused with no warning (line 102), so step 3 does not show someone who deleted their account since then and is brought back by the copy. The same happens with a second restore on the same day: today's date passes line 93.

Smallest fix: before line 92, say: "Run `ls`. It must show nothing, unless you are trying this same restore again. Files from an earlier restore: keep them elsewhere with `mv /root/sleep-restore /root/sleep-restore-old`, then run the `mkdir ... && cd` command again. Delete that folder too in step 6." Drop the date hint on line 93.

### gates-plan

#### 1. Low. A `pg` folder left from an earlier restore passes as today's safety copy

`deploy/ec2/BACKUP.md:96`, `:105-115`.

Why: the old-date warning covers only `safety.dump`. Suppose an earlier restore took the folder path (damaged database) and step 6 was not done. On the next restore, line 96 skips the dump because `pg` exists, even with a healthy database, and `ls` says there is no `safety.dump`. The guide then sends the person to line 109, which skips the copy and prints the old `pg`: "a line that ends in `pg`". The "Stop here" rule is met, so step 2 empties the database, and everything since the old restore has no safety copy. The date cannot give it away as written: `cp -a` keeps the source folder's time, and no date is asked for. Tried with stub `sp` in a temp folder: an old `pg` plus a healthy database gives no dump and no new copy.

Smallest fix: after the `mkdir` line (`:68`), say: run `ls`. If it shows files from an earlier restore that is finished, do step 6's `rm -r /root/sleep-restore` first (then run the `mkdir` line again). Keep them only if they are from this same restore.

### rules

#### 1. Low. The demo step on a new machine fails when done from the restore's root shell
`deploy/ec2/BACKUP.md:190-191`, with `deploy/ec2/DATA-MOVE.md:112`.

Why: the restore runs inside `sudo -i` (`BACKUP.md` "work as root"), and nothing says to leave it. Step 6 sends the person to part 6, whose machine command is `sudo install -m 0644 ~/sp-move/snapshot.jsonl ...`. In the root shell `~` is `/root`, but the `scp` put the file in `/home/ubuntu/sp-move`. It fails with `cannot stat '/root/sp-move/snapshot.jsonl'`, the gateway is not restarted, and the demo stays off. The next line, `rm -r /home/ubuntu/sp-move`, then deletes the file that was sent.

Smallest fix: in `DATA-MOVE.md:112`, write `/home/ubuntu/sp-move/snapshot.jsonl` in place of `~/sp-move/snapshot.jsonl`.

#### 2. Low. "An old date is from an old restore" can lead to deleting the only way back
`deploy/ec2/BACKUP.md:92-93`, with `:108-112` and step 6.

Why: a `safety.dump` also has an old date when this same restore is tried again the next day, or after midnight UTC. Say step 2 emptied the database and `pg_restore` failed, and the person starts over the next day. The note says the file is from an old restore and sends them to step 6, which has `rm -r /root/sleep-restore`. That deletes the only copy of the data from before the restore. In the other direction, a `pg` folder left from a real old restore gets no date warning: the dump is skipped, `ls -ld pg` prints a line that ends in `pg`, and stale data passes as the way back.

Smallest fix: replace the bracket with: "(An old date, on this or on `pg`? If that restore ended well, run `rm -r /root/sleep-restore`, then start again at `sudo -i`. If it did not end well, keep it: it is your way back.)"

## Decisions

- security 1, gates-plan 1, rules 2 **Fixed another way.** A date cannot tell, as the lenses show. A restore that ends well now renames its folder (`BACKUP.md` step 4), so `/root/sleep-restore` always means an unfinished one, and the first command lists what is in it and says what to do. Step 6 deletes only the renamed folders.
- rules 1 **Fixed.** `DATA-MOVE.md` part 6 names `/home/ubuntu/sp-move`.

Three rounds is the limit, so no fresh reviewer read these last lines. The build session ran them in a scratch folder.
