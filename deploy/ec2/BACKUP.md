# Backups, and getting the data back

Every night at 08:30 UTC, `deploy/ec2/backup.sh` copies the whole database into one file, `<time>.dump`, and counts the
rows of each table at the same moment, `<time>.counts`.

- The 7 newest good pairs stay on the machine, in `/var/backups/sleep-planner` (root only, encrypted disk).
- Each pair goes to your S3 bucket, under `db/` (private, encrypted). S3 deletes it after 30 days.
- The machine may only add new files to the bucket. It cannot read, change or delete one.

**Not in a backup:** the settings in `/etc/sleep-planner/env`. Keep `TOKEN_ENC_KEY` in your password manager. Without it
the data comes back, but Oura and Google must be connected again.

A person who deletes their account is gone from the database at once, but is still in the copies made before that, until
the copies expire.

## Is it working?

Nothing warns you when a backup fails. Look now and then, and always before an update. Want `stored here and in S3`,
with last night's date:

```bash
sudo journalctl -u sleep-backup.service -n 10 --no-pager
```

About once a month, prove that the newest one can be restored. It uses a throwaway database, never the live one. Want
`SAME`:

```bash
sudo /opt/sleep-planner/deploy/ec2/restore-check.sh
```

`No space left on device`: `df -h /`, then `sudo docker system prune -f`.

## Get a copy to your Mac

In the AWS console: S3, your bucket, `db/`, tick a `.dump` and its `.counts`, Download. This uses your own AWS sign-in;
the machine cannot do it. It is health data: keep it in a private folder, and delete it when you are done.

## Restore for real

For when data is lost or broken. Everything since the copy is lost. Read it all once before you start.

**On a new machine** (the old one is gone): do `SETUP.md` steps 2 to 6 first, with `NAME=sleep-planner-2` and a new
`BUCKET` in step 2, and the same `TOKEN_ENC_KEY`. Point the DuckDNS name at the new address. Then come here. Of
step 1, do only the first command, the `stop`.

The old pieces still cost money, and an old machine that still runs would fight the new one over your Oura sign-in. In
CloudShell, end the old machine and let go of the old address (`SETUP.md`, "Turn it all off", with the old ids). **Keep
the old bucket** until the restore is done and checked: your copies are in it.

Pick a copy. On the machine they are in `/var/backups/sleep-planner`. For an older one, or on a new machine, get it to
your Mac (above), then send both files from the Mac:

```bash
ssh -i ~/.ssh/sleep-planner ubuntu@ADDRESS 'install -d -m 0700 ~/sp-restore' && scp -p -i ~/.ssh/sleep-planner THE.dump THE.counts ubuntu@ADDRESS:sp-restore/
```

On the machine, work as root, in a private folder outside the backups:

```bash
sudo -i
```

```bash
umask 077; mkdir -p /root/sleep-restore && cd /root/sleep-restore && ls -l
```

Want `total 0`. Files there are the safety copy of a restore that did not finish.

- Trying that same restore again? Leave them alone: they are your way back.
- That restore did end well, and only its last part of step 4 was forgotten? Then they are old, and must not pass for
  today's. Run that `mv` now, then the command above again.

Name your copy. One from this machine:

```bash
COPY=/var/backups/sleep-planner/THE.dump
```

Or one you sent from the Mac:

```bash
COPY=/home/ubuntu/sp-restore/THE.dump
```

Prove the copy first. Want `SAME`:

```bash
/opt/sleep-planner/deploy/ec2/restore-check.sh $COPY
```

### 1. Stop, and keep what is there now

```bash
sp stop gateway worker
```

A safety copy of the database as it is now. It gets its name only when it is whole, and a second try never writes over
it. Want a line that ends in `safety.dump`:

```bash
[ -e safety.dump ] || [ -e pg ] || { sp exec -T db pg_dump -Fc --no-owner --no-acl -U sleep -d sleep_planner > safety.part && mv safety.part safety.dump; }; ls -l safety.dump
```

The list of who has an account now. Want a number and `before.txt`:

```bash
[ -e before.txt ] || { sp exec -T db psql -U sleep -d sleep_planner -At -F ' ' -c 'SELECT id, created_at FROM users ORDER BY 1' > before.part && mv before.part before.txt; }; wc -l before.txt
```

No `safety.dump`? If the disk is full or `db` is not running, fix that and try again. If the database is damaged, keep
its folder instead. Want a line that ends in `pg`:

```bash
sp stop db; [ -e pg ] || { rm -rf pg.part; cp -a /var/lib/sleep-planner/pg pg.part && mv pg.part pg; }; sp start db; ls -ld pg
```

(To put that folder back: `sp stop db`, move `/var/lib/sleep-planner/pg` aside, `cp -a` the saved one there, `sp start db`.)

**Stop here if you have neither `safety.dump` nor `pg`.** Step 2 empties the database, and one of them is your only way
back. Only a new machine, with nothing in it yet, needs neither.

### 2. Put the copy in

This empties the live database. Go on to the next command only when the one before it said nothing bad:

```bash
sp exec -T db psql -U sleep -d sleep_planner -v ON_ERROR_STOP=1 -c 'DROP SCHEMA public CASCADE' -c 'CREATE SCHEMA public' && echo EMPTY
```

```bash
sp exec -T db pg_restore --single-transaction --exit-on-error --no-owner --no-acl -U sleep -d sleep_planner < $COPY && echo RESTORED
```

An old copy also brings back sign-ins that were ended and codes that were used. `deploy/ec2/after-restore.sql` closes
all of them. It deletes nothing:

```bash
sp exec -T db psql -U sleep -d sleep_planner -v ON_ERROR_STOP=1 < /opt/sleep-planner/deploy/ec2/after-restore.sql && echo CLOSED
```

No `RESTORED` or no `CLOSED`? Do not start the app. To go back to where you were:

- You have `safety.dump`: run the first two again with `COPY=/root/sleep-restore/safety.dump`, leave out
  `after-restore.sql`, then `sp up -d`.
- You have `pg`: put it back, as step 1 says, then `sp up -d`.

### 3. People who had deleted their account

The copy may bring back someone who left after it was made. This shows the accounts that are in the copy but were not
in the database before:

```bash
sp exec -T db psql -U sleep -d sleep_planner -At -F ' ' -c 'SELECT id, created_at FROM users ORDER BY 1' > after.txt; diff before.txt after.txt | grep '^>'
```

Each one was either deleted by its owner, or lost: maybe the very loss you are repairing. **Delete only those you know
left on purpose.** It removes all their data:

```bash
sp exec -T db psql -U sleep -d sleep_planner -c "DELETE FROM users WHERE id = 'THE-ID'"
```

With no `before.txt`, nobody can tell from the copy who left after it.

### 4. Start

An AI switch turned off after the copy is on again. So first set `PLANNER=none` in the settings, and turn `claude` back
on only when people have checked their switch:

```bash
nano /etc/sleep-planner/env
```

Use `up`, not `start`: `start` keeps the old settings.

```bash
sp up -d
```

This must print `none`:

```bash
sp exec worker printenv PLANNER
```

Sign in on the page and look at your last nights. All there? Then this restore is finished: rename its folder, so that its
safety copy can never pass for a newer one:

```bash
cd /root && mv sleep-restore sleep-restore-done-$(date +%s)
```

### 5. Tell people

- Everyone signs in again. Open invites are closed: make new ones.
- A password changed after the copy is the **old one** again. If you changed yours because someone knew it, change it now.
- Someone with no email on their account needs one: `sp exec gateway /gateway user set-email --user ID --email ADDRESS`.
- Oura or Google may ask to be connected again.

### 6. Clean up

On a new machine, do `DATA-MOVE.md` part 6 again: the demo's file is in no backup. Then
`rm -r /home/ubuntu/sp-move`.

When all is well for a day, delete the folder with the safety copy. It is health data:

```bash
rm -r /root/sleep-restore-done-*
```

If you sent a copy from the Mac, delete it here, and the two files on your Mac too:

```bash
rm -r /home/ubuntu/sp-restore
```
