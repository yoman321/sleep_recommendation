# Move the real data from the Mac to homeserver

**Replaced by EC2 (2026-12-26): use `deploy/ec2/SETUP.md`. Do not run this for real data.**

You run this, not an agent. It copies the `sleep_planner` database (your real Oura data) from the Mac
into the stack's database on homeserver. Agents never read `sleep_planner`, on either machine.

Do it after `DEPLOY.md` steps 1 to 4 (the stack folder and `.env` exist) and before step 6 (the first
`deploy-app`). If the gateway already ran once, see "If the gateway already started" at the end.

## 1. Stop the Mac's gateway and worker, for good

Stop `make run` and `make worker-run` on the Mac (Ctrl-C in their tabs). Do not start them again
against `sleep_planner`. Two copies would both refresh the same Oura and Google tokens; each refresh
replaces the token, so one copy would break the other. From now on the server is the only copy that runs.

## 2. Check the migration versions

On the Mac:

```bash
psql -d sleep_planner -At -c 'SELECT max(version) FROM schema_migrations'
```

It must not be newer than the newest file in `db/migrations/` of the ref you will deploy (today `0012`;
the Mac is at `0011` or older). The dump goes in as it is, and the gateway applies the newer
migrations itself when it starts (`MIGRATE_ON_START`). You run no migration by hand.

## 3. Count the rows on the Mac

From the repo on the Mac:

```bash
install -d -m 0700 ~/sp-move
psql -d sleep_planner -At -F ' ' -f deploy/homeserver/rowcounts.sql > ~/sp-move/rowcounts-mac.txt
cat ~/sp-move/rowcounts-mac.txt
```

Every file of the move lives in a `0700` folder, `~/sp-move`, on both machines, never in `/tmp`:
homeserver has other users, and `/tmp` lets them read a file made with the default mode.

Counts only, no values.

## 4. Dump and copy

On the Mac (add `-h localhost -p 55432 -U sleep` if your database is the Docker one):

```bash
(umask 077 && pg_dump -Fc --no-owner --no-acl -d sleep_planner -f ~/sp-move/sleep_planner.dump)
ssh homeserver 'install -d -m 0700 ~/sp-move'
scp -p ~/sp-move/sleep_planner.dump ~/sp-move/rowcounts-mac.txt homeserver:sp-move/
```

The dump holds your health data and sealed tokens. `umask 077` makes it `0600`, and `scp -p` keeps that
mode. Delete both copies when you are done (step 7).

## 5. Restore into the stack's database (as failingengine)

On homeserver. The stack runs as `apps`, so every compose command runs as `apps`, in the stack folder:

```bash
cd /home/apps/stacks/sleep-planner
sudo -u apps -H docker compose up -d db
sudo -u apps -H docker compose exec -T db pg_isready -U sleep -d sleep_planner
sudo -u apps -H docker compose exec -T db pg_restore --no-owner --no-acl -U sleep -d sleep_planner < ~/sp-move/sleep_planner.dump
```

`pg_restore` reads the dump from your shell, so `apps` needs no access to `~/sp-move`. It prints nothing
when all is well.

## 6. Count the rows on the server and compare

```bash
sudo -u apps -H docker compose exec -T db psql -U sleep -d sleep_planner -At -F ' ' < deploy/homeserver/rowcounts.sql > ~/sp-move/rowcounts-server.txt
diff ~/sp-move/rowcounts-mac.txt ~/sp-move/rowcounts-server.txt && echo SAME
```

Want: `SAME`. Any line that differs names the table. Stop and look before you go on.

## 7. Clean up

```bash
rm -r ~/sp-move          # on homeserver
rm -r ~/sp-move          # on the Mac
```

Then go on with `DEPLOY.md` step 6. The Mac's database stays as it was; deleting it is your call.

After the move, one line in your `~/SERVER.md` is out of date ("The sleep planner's real Oura data
stays on the Mac"). Change it yourself; agents do not edit that file.

## If the gateway already started

Then the database already holds the schema (and maybe a demo user), and `pg_restore` would clash with it.
Stop the stack, empty the database, and restore again:

```bash
sudo -u apps -H docker compose stop gateway worker
sudo -u apps -H docker compose exec -T db psql -U sleep -d sleep_planner -c 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;'
```

This deletes everything in the server's copy only (never the Mac's). Then do steps 5 to 7 again, and
`sudo deploy-app sleep-planner <ref>`.
