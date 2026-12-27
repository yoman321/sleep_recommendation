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

On the machine, work as root, in a private folder outside the backups. `noclobber` stops a second try from writing over
your safety copy:

```bash
sudo -i
```

```bash
umask 077; set -o noclobber; mkdir -p /root/sleep-restore && cd /root/sleep-restore
```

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

**Is this a second try?** If a command here says `cannot overwrite existing file`, you did this step already. Leave those
files alone: they are your way back. Run only the `stop`, then go to step 2.

```bash
sp stop gateway worker
```

```bash
sp exec -T db pg_dump -Fc --no-owner --no-acl -U sleep -d sleep_planner > safety.dump && echo SAVED
```

```bash
sp exec -T db psql -U sleep -d sleep_planner -At -F ' ' -c 'SELECT id, created_at FROM users ORDER BY 1' > before.txt && wc -l before.txt
```

No `SAVED`, and another error, because the database is damaged? Then keep its folder instead, and go on:

```bash
sp stop db && [ ! -e pg ] && cp -a /var/lib/sleep-planner/pg /root/sleep-restore/pg; sp start db
```

(To put that folder back: `sp stop db`, move `/var/lib/sleep-planner/pg` aside, `cp -a` the saved one there, `sp start db`.)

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

- You got `SAVED` in step 1: run the first two again with `COPY=/root/sleep-restore/safety.dump`, leave out
  `after-restore.sql`, then `sp up -d`.
- You kept the folder: put it back, as step 1 says, then `sp up -d`.

### 3. People who had deleted their account

The copy may bring back someone who left after it was made. This shows the accounts that are in the copy but were not
in the database before:

```bash
sp exec -T db psql -U sleep -d sleep_planner -At -F ' ' -c 'SELECT id, created_at FROM users ORDER BY 1' >| after.txt; diff before.txt after.txt | grep '^>'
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

### 5. Tell people

- Everyone signs in again. Open invites are closed: make new ones.
- A password changed after the copy is the **old one** again. If you changed yours because someone knew it, change it now.
- Someone with no email on their account needs one: `sp exec gateway /gateway user set-email --user ID --email ADDRESS`.
- Oura or Google may ask to be connected again.

### 6. Clean up

On a new machine, do `DATA-MOVE.md` part 6 again: the demo's file is in no backup. When all is well for a day, delete the
private folder. It is health data:

```bash
rm -r /root/sleep-restore
```

If you sent a copy from the Mac, delete it here, and the two files on your Mac too:

```bash
rm -r /home/ubuntu/sp-restore
```
