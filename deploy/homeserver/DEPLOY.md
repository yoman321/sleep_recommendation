# Deploy the sleep planner on homeserver

**Replaced by EC2 (2026-12-26): use `deploy/ec2/SETUP.md`. Do not run this for real data.**

You run this as `failingengine` (it needs `sudo`). Agents cannot deploy. Order:

1. `EDGE.md` steps 1 to 8 (DuckDNS, router, Caddy).
2. This file, steps 1 to 5.
3. `DATA-MOVE.md` (your real data into the stack's database).
4. This file, steps 6 to 9, then `EDGE.md` step 9.

The stack is `compose.yaml` in this folder: the gateway, the worker and Postgres. Only the gateway is
published, on `127.0.0.1:18471`. Data lives in `/data/clients/sleep-planner/`.

## 1. The stack folder, a git checkout

```bash
sudo -u apps -H git clone https://github.com/yoman321/sleep_recommendation.git /home/apps/stacks/sleep-planner
cd /home/apps/stacks/sleep-planner
sudo -u apps -H cp deploy/homeserver/root-compose.example.yaml compose.yaml
```

`deploy-app` wants a `compose.yaml` at the stack root. That file only includes
`deploy/homeserver/compose.yaml` and hands it the stack's `.env`. It is not tracked by git, so
`deploy-app`'s checkout leaves it alone. (If the repo is private, clone it the way your other stacks do.)

## 2. The data folders

```bash
sudo install -d -o apps -g apps -m 0700 /data/clients/sleep-planner
sudo install -d -o apps -g apps -m 0755 /data/clients/sleep-planner/demo
```

Postgres makes `/data/clients/sleep-planner/pg` itself on first start.

## 3. The demo snapshot (the demo is on: `plans/public-api.md`, U4)

The demo shows your own data, time-shifted, to anyone who presses "Try the demo". On the Mac, in the
repo, `make demo-snapshot` wrote `demo/snapshot.jsonl` (see the main README). Copy it over:

```bash
ssh homeserver 'install -d -m 0700 ~/sp-move' && scp demo/snapshot.jsonl homeserver:sp-move/   # on the Mac
sudo install -o apps -g apps -m 0644 ~/sp-move/snapshot.jsonl /data/clients/sleep-planner/demo/snapshot.jsonl && rm ~/sp-move/snapshot.jsonl   # on homeserver
```

The gateway runs as uid 65532, hence `0755` on the folder and `0644` on the file. With no file, the
demo is simply off.

## 4. The settings: `.env` in the stack folder

```bash
sudo -u apps -H install -m 0600 /dev/null /home/apps/stacks/sleep-planner/.env
sudo -u apps -H nano /home/apps/stacks/sleep-planner/.env
```

```
PUBLIC_URL=https://sleep-xyz.duckdns.org
# openssl rand -base64 24
DB_PASSWORD=
# The SAME value as TOKEN_ENC_KEY in the Mac's .env. Your Oura and Google tokens are sealed with it;
# a new key would leave them unreadable and you would have to connect both again.
TOKEN_ENC_KEY=
SIGNUP=invite
OURA_CLIENT_ID=
OURA_CLIENT_SECRET=
GCAL_CLIENT_ID=
GCAL_CLIENT_SECRET=
SMTP_HOST=smtp.gmail.com
SMTP_PORT=587
SMTP_USERNAME=
SMTP_PASSWORD=
SMTP_FROM=
# Optional: PLAN_AT_LOCAL=05:00, LOG_LEVEL=info, GATEWAY_PORT=18471 (then change the Caddyfile too).
# PLANNER stays unset (rule plans, no cost). PLANNER=claude bills ANTHROPIC_API_KEY per person per night,
# for every person with AI advice on: then give invite codes only to people you accept paying for.
```

Copy the Oura, Google and SMTP values from the Mac's `.env`. Without SMTP, sign-up and Forgot password
answer 503.

## 5. The OAuth return addresses

Oura and Google only send people back to addresses you registered. Add the public ones:

- Oura (developer.ouraring.com, your application): redirect URI
  `https://sleep-xyz.duckdns.org/v1/oauth/oura/callback`
- Google Cloud console, your OAuth client: authorized redirect URI
  `https://sleep-xyz.duckdns.org/v1/oauth/gcal/callback`

The gateway builds both from `PUBLIC_URL`, so `.env` needs no `OURA_REDIRECT_URL` or `GCAL_REDIRECT_URL`.
If you set one anyway on another host, the gateway refuses to start and names it.

Now do `DATA-MOVE.md`, then come back.

## 6. Deploy

```bash
sudo deploy-app sleep-planner origin/main
```

It checks out the ref, refuses any port open beyond localhost, builds, and starts the three services.
The gateway applies new migrations as it starts. Check:

```bash
cd /home/apps/stacks/sleep-planner
sudo -u apps -H docker compose ps
sudo -u apps -H docker compose logs --tail 30 gateway
curl -s http://127.0.0.1:18471/healthz; echo
```

Want: three services up, `{"status":"ok"}`.

## 7. Invite people (and yourself)

Sign-up needs an invite code. Make one per person; each works once, for 7 days:

```bash
sudo -u apps -H docker compose exec gateway /gateway invite create
sudo -u apps -H docker compose exec gateway /gateway invite list
sudo -u apps -H docker compose exec gateway /gateway invite revoke --id <id>
```

`create` prints the code once (`XXXX-XXXX-XXXX-XXXX`); the server keeps only its hash. `list` shows
which codes are open, never the codes. Send the code to the person; they type it on the sign-up form.

Your own account came over with the data. To sign in with email, give it your address, then use
Forgot password on the phone or web app:

```bash
sudo -u apps -H docker compose exec gateway /gateway user list
sudo -u apps -H docker compose exec gateway /gateway user set-email --user <your id> --email <you@example.com>
```

## 8. Check from outside

From a network that is not your home (a phone on mobile data). Replace the name.

```bash
curl -s https://sleep-xyz.duckdns.org/v1/demo; echo
```

Want `{"available":true}` (or false if you skipped step 3).

```bash
curl -s -X POST https://sleep-xyz.duckdns.org/v1/auth/signup -H 'Content-Type: application/json' \
  -d '{"email":"nobody@example.com","display_name":"x","timezone":"UTC"}'; echo
```

Want `403` with `"code":"invalid_invite"`, and no mail sent.

The rate limit, and proof that Caddy passes the real address (12 calls, each with a different fake
`X-Forwarded-For`; Caddy must throw the fakes away, so all 12 count against your one address):

```bash
for i in $(seq 1 12); do
  curl -s -o /dev/null -w '%{http_code}\n' -X POST https://sleep-xyz.duckdns.org/v1/auth/login \
    -H "X-Forwarded-For: 198.51.100.$i" -H 'Content-Type: application/json' -d '{}'
done
```

Want ten `400` lines, then `429`, `429`. Ten 400s then more 400s would mean the fake header got through:
stop and tell an agent. The signup check above shares the same budget, so wait 5 minutes after it
before this loop (or expect nine `400` lines, then three `429`).

Then, from a second network (another phone, or Wi-Fi elsewhere), once:

```bash
curl -s -o /dev/null -w '%{http_code}\n' -X POST https://sleep-xyz.duckdns.org/v1/auth/login -H 'Content-Type: application/json' -d '{}'
```

Want `400`, not `429`. A 429 here would mean everyone shares one address (the gateway sees Caddy, not
the caller): stop and tell an agent. The limit refills one try every 30 seconds.

## 9. Updating later

Merge the change on GitHub, then `sudo deploy-app sleep-planner origin/main` again. The data stays.
To see the logs: `sudo -u apps -H docker compose logs -f gateway worker` in the stack folder.
