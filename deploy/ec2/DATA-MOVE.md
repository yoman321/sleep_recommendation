# Move the real data from the Mac to EC2

You run this, not an agent. It copies the `sleep_planner` database (your real Oura data) from the Mac into the
machine's database. Agents never read it, on either side. Do it at step 7 of `SETUP.md`, when steps 1 to 6 are proven.

Every file of the move holds health data. They live in a private folder, `~/sp-move`, on both sides, never in `/tmp`,
and are deleted at the end.

## 1. Stop the Mac's gateway and worker, for good

Stop `make run` and `make worker-run` on the Mac (Ctrl-C in their tabs). Do not start them on `sleep_planner` again.
Oura and Google give a new token at each refresh and drop the old one, so two running copies would break each other.
From now on the machine is the only copy that runs.

## 2. On the Mac: check, count, dump

In the repo, with the newest `main`. Add `-h localhost -p 55432 -U sleep` to each command if your database is the
Docker one.

```bash
psql -d sleep_planner -At -c 'SELECT max(version) FROM schema_migrations'
```

It must not be newer than the newest file in `db/migrations/` (today `0012`). Older is fine: the gateway brings it up
to date when it starts.

Count the rows with `deploy/ec2/rowcounts.sql` (counts only, it reads no value), then dump:

```bash
install -d -m 0700 ~/sp-move && psql -X -q -d sleep_planner -At -F ' ' -f deploy/ec2/rowcounts.sql > ~/sp-move/mac.counts && cat ~/sp-move/mac.counts
```

```bash
(umask 077 && pg_dump -Fc --no-owner --no-acl -d sleep_planner -f ~/sp-move/sleep_planner.dump)
```

## 3. Copy them over

```bash
ssh -i ~/.ssh/sleep-planner ubuntu@ADDRESS 'install -d -m 0700 ~/sp-move'
```

```bash
scp -p -i ~/.ssh/sleep-planner ~/sp-move/sleep_planner.dump ~/sp-move/mac.counts ubuntu@ADDRESS:sp-move/
```

## 4. On the machine: put it in

```bash
sudo sp stop gateway worker
```

Look before you empty anything. This must print `0`: nobody has an account here yet. If it does not, stop, unless you
know the account is one you made as a test.

```bash
sudo sp exec -T db psql -U sleep -d sleep_planner -At -c 'SELECT count(*) FROM users'
```

Empty this machine's database (never the Mac's), then restore. It is all or nothing: a failure leaves it empty, and
you can run both again. It prints nothing when all is well.

```bash
sudo sp exec -T db psql -U sleep -d sleep_planner -v ON_ERROR_STOP=1 -c 'DROP SCHEMA public CASCADE' -c 'CREATE SCHEMA public'
```

```bash
sudo sp exec -T db pg_restore --single-transaction --exit-on-error --no-owner --no-acl -U sleep -d sleep_planner < ~/sp-move/sleep_planner.dump
```

## 5. Compare the counts, before anything starts

```bash
sudo sp exec -T db psql -X -q -U sleep -d sleep_planner -At -F ' ' < /opt/sleep-planner/deploy/ec2/rowcounts.sql > ~/sp-move/ec2.counts
```

```bash
diff ~/sp-move/mac.counts ~/sp-move/ec2.counts && echo SAME
```

Want `SAME`. A line that differs names the table: stop and look.

The Mac's old sign-ins and open invites came along, and would now work from the whole internet. Bring the database up
to date, then close them all. This deletes nothing; you sign in fresh in part 7:

```bash
sudo sp run --rm gateway migrate && sudo sp exec -T db psql -U sleep -d sleep_planner -v ON_ERROR_STOP=1 < /opt/sleep-planner/deploy/ec2/after-restore.sql && echo CLOSED
```

Only after `CLOSED`, start:

```bash
sudo sp up -d
```

```bash
sudo sp logs --tail 20 gateway
```

## 6. The demo's data (optional)

The demo shows your own data, moved in time, to anyone who presses "Try the demo". `make demo-snapshot` made
`demo/snapshot.jsonl` on the Mac. Skip this and the demo stays off. On the Mac:

```bash
ssh -i ~/.ssh/sleep-planner ubuntu@ADDRESS 'install -d -m 0700 ~/sp-move' && scp -p -i ~/.ssh/sleep-planner demo/snapshot.jsonl ubuntu@ADDRESS:sp-move/
```

On the machine (the gateway is not root, so it must be able to read the file):

```bash
sudo install -m 0644 /home/ubuntu/sp-move/snapshot.jsonl /var/lib/sleep-planner/demo/snapshot.jsonl && sudo sp restart gateway
```

`curl -s https://NAME.duckdns.org/v1/demo` now says `{"available":true}`.

## 7. Your own way in

Your account came over with the data. Give it your email address, then use Forgot password on the page:

```bash
sudo sp exec gateway /gateway user list
```

```bash
sudo sp exec gateway /gateway user set-email --user YOUR_ID --email YOU@example.com
```

Sign in, and see last night. Oura and Google Calendar stay connected: they use the same `TOKEN_ENC_KEY`.

## 8. Clean up

On the machine, and on the Mac:

```bash
rm -r ~/sp-move
```

The Mac's database stays as it was; deleting it is your call. One line in your `~/SERVER.md` is now out of date ("The
sleep planner's real Oura data stays on the Mac"). Change it yourself; agents do not edit that file.
