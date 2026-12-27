# Run the sleep planner on one EC2 machine

You do this yourself; agents create nothing in AWS. It goes from your AWS account to a working page at
`https://<name>.duckdns.org`. Do the steps in order. Nothing real is on the machine until step 7: steps 1 to 6
prove the page, the locks and the backup on an empty database first.

Words in capitals are yours to fill in: `NAME.duckdns.org`, `ADDRESS`, `BUCKET`, and so on. The commands say
`ca-central-1` (Canada). If you pick US East in step 2, type `us-east-1` everywhere instead.

**On the machine:** Caddy (the HTTPS door) runs on the machine itself. Behind it, Docker runs the gateway
(page and API), the worker and Postgres (`deploy/ec2/compose.yaml`). Docker opens nothing to the internet:
the gateway listens on `127.0.0.1:18471` only, and the database on no port at all.

## What it costs, and who can reach it

AWS prices read on 2026-12-26, before tax. Prices change: the links have today's.

| Piece | Why | Canada (Central), a month | Who can reach it |
|---|---|---|---|
| Machine, `t4g.small`, 2 GB | runs everything | $13.43 ([prices](https://aws.amazon.com/ec2/pricing/on-demand/)) | web: everyone, on 80 and 443. SSH: only your addresses, on 22 |
| Disk, 30 GB gp3, encrypted | system, database, 7 backups | $2.64 ([prices](https://aws.amazon.com/ebs/pricing/)) | only the machine |
| Fixed address (Elastic IP) | the name always finds the machine | $3.65 ([prices](https://aws.amazon.com/vpc/pricing/)) | everyone, but the firewall decides what gets in |
| Backup bucket (S3) | nightly copies, 30 days | cents: $0.025 per GB ([prices](https://aws.amazon.com/s3/pricing/)) | only your AWS sign-in; the machine may only add |
| Firewall, role, key pair, budget alert | locks and a warning | free | only your AWS sign-in |
| DuckDNS name, Let's Encrypt certificate | the address and its https | free | everyone can look them up |

**About $19.70 a month** in Canada, or $18.30 in US East (N. Virginia).

AWS gives each account 750 free hours a month of `t4g.small`, until 2027-12-31
([the offer](https://aws.amazon.com/ec2/faqs/)). That is one machine's worth, shared by the whole account.
Phonetic chess already runs on a `t4g.small`, so it likely uses them up. In an account with no other
`t4g.small`, this one costs about $6.30 a month until then.

2 GB is enough: the image builds peak at about 0.7 GB, and the three services use about 0.2 GB. `t4g.medium`
(4 GB) costs about $33.20.

## 1. Check your AWS account

1. **The plan.** You have an account already (phonetic chess). Open Billing and Cost Management and look at the
   account plan. It must be the **Paid plan**. A "Free plan" account closes itself after 6 months, or when its
   credits run out, and you lose the machine and the data
   ([AWS on this](https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/free-tier-plans.html)). A new
   account gets the same credits on the Paid plan.
2. **MFA.** Turn on two-step sign-in for the AWS user you use: whoever has that sign-in has your health data.
3. **A budget alert.** Billing → Budgets → Create budget → monthly cost budget, a few dollars above what you pay
   now plus $20, with your email. Alerts are free. They warn you; they do not stop the spending.

## 2. Make the AWS pieces

On your Mac, make a key pair for this machine only. Give it a passphrase: this key opens the machine.

```bash
ssh-keygen -t ed25519 -f ~/.ssh/sleep-planner -C sleep-planner
```

Copy the public half, and look up the address you log in from:

```bash
pbcopy < ~/.ssh/sleep-planner.pub
```

```bash
curl -s https://checkip.amazonaws.com
```

In the AWS console, open CloudShell (the `>_` button at the top; it is free). Then:

```bash
git clone --depth 1 https://github.com/yoman321/sleep_recommendation.git
```

```bash
cat > ~/sleep-planner.pub
```

Paste the public key, press Enter, then Ctrl-D. Pick a bucket name nobody else has: `sleep-planner-` and some
random letters. Then run `deploy/ec2/aws-create.sh`:

```bash
SSH_FROM=YOUR.HOME.IP SSH_PUBLIC_KEY=~/sleep-planner.pub BUCKET=sleep-planner-XXXXXX ~/sleep_recommendation/deploy/ec2/aws-create.sh
```

More than one address may log in: `SSH_FROM=1.2.3.4,5.6.7.8` (up to 5). For US East add `REGION=us-east-1`
(and use it in every later command too); for 4 GB add `SIZE=t4g.medium`.

It shows what it will make and the cost, and does nothing until you type `yes`. It only makes new pieces named
`sleep-planner`; it does not touch phonetic chess. If it stops half way, it prints the commands that remove what it
made. **Write down the five things it prints at the end.**

What it sets, so you can check it in the console:

- **Firewall** (security group): 80 and 443 from anyone, because phones and Let's Encrypt come from anywhere. 22
  only from your addresses. Nothing else.
- **Disk:** encrypted, and gone when the machine is ended.
- **Machine:** protected from being ended by mistake. "Standard" CPU credits: the AWS default can bill extra.
  Programs inside the containers cannot use the machine's AWS role.
- **Bucket:** closed to the public, encrypted, https only. Files under `db/` are deleted after 30 days.
- **Role:** the machine may only add new files under `db/`. It cannot read, list, overwrite or delete them, so a
  break-in on the machine cannot wipe your backups.

### The name

Sign in at duckdns.org, add a sub-domain, type `ADDRESS` (the one the script printed) in its IP box and press
"update ip". The address is fixed, so you do this once, and the DuckDNS token never goes on the machine. Check from
your Mac; it must print `ADDRESS`:

```bash
dig +short NAME.duckdns.org
```

## 3. Get the machine ready

```bash
ssh -i ~/.ssh/sleep-planner ubuntu@ADDRESS
```

All the rest of steps 3 to 6 is on the machine. First 2 GB of swap, for the image builds:

```bash
sudo fallocate -l 2G /swapfile && sudo chmod 600 /swapfile && sudo mkswap /swapfile && sudo swapon /swapfile && echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab
```

Updates, Docker and the AWS command:

```bash
sudo apt update && sudo apt -y upgrade
```

```bash
sudo apt install -y docker.io docker-compose-v2 docker-buildx awscli git curl gnupg
```

Caddy, from Caddy's own site ([their steps](https://caddyserver.com/docs/install)), because Ubuntu's copy is years old:

```bash
curl -1sLf https://dl.cloudsmith.io/public/caddy/stable/gpg.key | sudo gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
```

```bash
curl -1sLf https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt | sudo tee /etc/apt/sources.list.d/caddy-stable.list
```

```bash
sudo chmod o+r /usr/share/keyrings/caddy-stable-archive-keyring.gpg /etc/apt/sources.list.d/caddy-stable.list && sudo apt update && sudo apt install -y caddy
```

Restart once, for the updates, then log in again:

```bash
sudo reboot
```

The code, owned by root, and the `sp` command (`deploy/ec2/sp`, a short name for "docker compose for this app"):

```bash
sudo git clone https://github.com/yoman321/sleep_recommendation.git /opt/sleep-planner && sudo ln -s /opt/sleep-planner/deploy/ec2/sp /usr/local/bin/sp
```

## 4. Settings, then start

### The secrets file

It lives at `/etc/sleep-planner/env`, outside the code, so it can never get into git or an image. Only root can read
it. Docker gives each service only the settings it needs. Do not run `sudo sp config` with someone watching: it
prints every secret.

```bash
sudo install -d -m 0700 /etc/sleep-planner && sudo install -d -m 0755 /var/lib/sleep-planner /var/lib/sleep-planner/demo && sudo install -m 0600 /opt/sleep-planner/deploy/ec2/env.example /etc/sleep-planner/env
```

```bash
openssl rand -hex 24
```

```bash
sudo nano /etc/sleep-planner/env
```

- `PUBLIC_URL`: `https://NAME.duckdns.org`.
- `DB_PASSWORD`: what `openssl` just printed.
- `TOKEN_ENC_KEY`: **the same value as in the Mac's `.env`.** Your Oura and Google tokens are locked with it. Put a
  copy in your password manager now: it is in no backup.
- `OURA_*`, `GCAL_*`: from the Mac's `.env`.
- `SMTP_*`: from the Mac's `.env`. Do not skip these. Without them sign-up and Forgot password answer 503, and after
  the data move you could not sign in.
- Leave `PLANNER` blank for now: rule plans, no cost.

### The backup file

It holds no secret, only where to send the backups:

```bash
printf 'BACKUP_BUCKET=BUCKET\nBACKUP_REGION=ca-central-1\n' | sudo install -m 0600 /dev/stdin /etc/sleep-planner/backup.env
```

### The return addresses

Oura and Google only send people back to addresses you registered. Add these; the gateway builds the same ones from
`PUBLIC_URL`:

- Oura (developer.ouraring.com, your application): `https://NAME.duckdns.org/v1/oauth/oura/callback`
- Google Cloud console, your OAuth client: `https://NAME.duckdns.org/v1/oauth/gcal/callback`

### Start

The first build is slow (maybe 10 minutes or more): this machine starts with no saved-up CPU time.

```bash
sudo sp build
```

```bash
sudo sp up -d
```

```bash
sudo sp ps
```

Want three services up, `db` healthy, and only the gateway with a port, on `127.0.0.1`. Then
`curl -s http://127.0.0.1:18471/healthz` prints `{"status":"ok"}`. If not: `sudo sp logs --tail 30 gateway`.

### Caddy

This puts `deploy/ec2/Caddyfile` in place with your name in it. Caddy gets the certificate by itself.

```bash
sed 's/^PUBLIC_HOST/NAME.duckdns.org/' /opt/sleep-planner/deploy/ec2/Caddyfile | sudo tee /etc/caddy/Caddyfile
```

```bash
sudo caddy validate --config /etc/caddy/Caddyfile && sudo systemctl reload caddy
```

If the page does not come up in a minute: `sudo journalctl -u caddy -n 20`. These logs hold no paths or addresses of
visitors.

## 5. Check from outside

From your Mac:

```bash
curl -sI https://NAME.duckdns.org/healthz
```

Want `HTTP/2 200` and one `strict-transport-security: max-age=31536000`.

```bash
curl -sI http://NAME.duckdns.org/healthz
```

Want a `308` to `https://`, never a 200.

```bash
curl -s https://NAME.duckdns.org/v1/demo
```

Want `{"available":false}`: the demo's data comes in step 7.

```bash
curl -s -X POST https://NAME.duckdns.org/v1/auth/signup -H 'Content-Type: application/json' -d '{"email":"nobody@example.com","display_name":"x","timezone":"UTC"}'
```

Want `"code":"invalid_invite"`: nobody signs up without a code from you.

Wait 5 minutes (the call above counts too), then the sign-in limit. Each call lies about its address; Caddy must
throw the lie away, so all 12 count as you:

```bash
for i in $(seq 1 12); do curl -s -o /dev/null -w '%{http_code}\n' -X POST https://NAME.duckdns.org/v1/auth/login -H "X-Forwarded-For: 198.51.100.$i" -H 'Content-Type: application/json' -d '{}'; done
```

Want ten `400`, then two `429`. Twelve `400` means the lie got through: stop, and tell an agent. Then run the same
line once from another network (a phone's hotspot) with `seq 1 1`: want `400`. A `429` there means everyone shares
one limit: stop, and tell an agent.

Last, open `https://NAME.duckdns.org` in a browser. Want the sign-in page.

## 6. Turn on backups, and prove them

On the machine. `deploy/ec2/sleep-backup.timer` starts `deploy/ec2/sleep-backup.service` every night at 08:30 UTC
(3:30 or 4:30 in Toronto). `BACKUP.md` says what it does.

```bash
sudo systemctl link /opt/sleep-planner/deploy/ec2/sleep-backup.service /opt/sleep-planner/deploy/ec2/sleep-backup.timer
```

```bash
sudo systemctl daemon-reload && sudo systemctl enable --now sleep-backup.timer
```

A first one now, then its last lines. Want `stored here and in S3`:

```bash
sudo systemctl start sleep-backup.service; sudo journalctl -u sleep-backup.service -n 10 --no-pager
```

Prove it can be restored. Want `SAME`:

```bash
sudo /opt/sleep-planner/deploy/ec2/restore-check.sh
```

### Check that the machine cannot harm the backups

Six commands. The first works; **each of the other five must be refused.** If one is not, stop before step 7 and tell
an agent. Set your bucket's name first:

```bash
export B=BUCKET AWS_REGION=ca-central-1
```

```bash
aws s3api put-object --bucket $B --key db/check --if-none-match '*'
```

Works: prints an `ETag`. The same again is refused with `PreconditionFailed`, because the name exists:

```bash
aws s3api put-object --bucket $B --key db/check --if-none-match '*'
```

Now an overwrite without that header. It must say `AccessDenied`. This is the one that proves nobody on the machine
can blank an old backup:

```bash
aws s3api put-object --bucket $B --key db/check
```

Reading, listing and deleting must say `AccessDenied` too:

```bash
aws s3api get-object --bucket $B --key db/check /tmp/check
```

```bash
aws s3 ls s3://$B/db/
```

```bash
aws s3api delete-object --bucket $B --key db/check
```

The empty `db/check` file goes by itself after 30 days.

The containers must not reach the machine's AWS role at all. Want `timed out` or an error, never `200`:

```bash
sudo sp exec worker python -c "import urllib.request as u; print(u.urlopen(u.Request('http://169.254.169.254/latest/api/token', method='PUT', headers={'X-aws-ec2-metadata-token-ttl-seconds':'60'}), timeout=5).status)"
```

Last, see that the next night is planned:

```bash
systemctl list-timers sleep-backup.timer
```

## 7. Move your data in

Do `DATA-MOVE.md`, all of it. Then make a backup of the real data and prove it, and look at the disk:

```bash
sudo systemctl start sleep-backup.service; sudo journalctl -u sleep-backup.service -n 10 --no-pager
```

```bash
sudo /opt/sleep-planner/deploy/ec2/restore-check.sh; df -h /
```

## 8. Living with it

### Invite people

Each code makes one account, for 7 days, and is shown once:

```bash
sudo sp exec gateway /gateway invite create
```

`invite list` shows which are open, `invite revoke --id ID` closes one. The person types the code on the sign-up form.

`PLANNER=claude` in the settings file bills your Anthropic key per person per night, for everyone with AI advice on.
Then give codes only to people you accept paying for. After any change in the settings file: `sudo sp up -d`.

### Update the app

A backup first, then the new code. The gateway updates the database by itself as it starts:

```bash
sudo systemctl start sleep-backup.service && sudo git -C /opt/sleep-planner pull --ff-only && sudo sp build && sudo sp up -d && sudo docker image prune -f
```

The page answers 502 for a few seconds. If `deploy/ec2/Caddyfile` changed, do step 4's Caddy part again.

### Update the machine

Ubuntu installs its own security fixes every day. Caddy and Docker need you, about once a month:

```bash
sudo apt update && sudo apt -y upgrade && [ ! -f /var/run/reboot-required ] || sudo reboot
```

### Your home address changed, and SSH hangs

Your internet provider can give you a new address. In CloudShell, with the firewall id from step 2, add the new one,
then take the old one away. Never use `0.0.0.0/0` here: that opens SSH to the world.

```bash
aws ec2 authorize-security-group-ingress --group-id FIREWALL --protocol tcp --port 22 --cidr NEW.IP/32 --region ca-central-1
```

```bash
aws ec2 revoke-security-group-ingress --group-id FIREWALL --protocol tcp --port 22 --cidr OLD.IP/32 --region ca-central-1
```

## Turn it all off

**For a while:** in the console, stop the instance. You still pay for the disk and the address, about $6.30 a month.

**For good.** This deletes the database and every backup. First get a last copy off the machine if you want to keep
the data (`BACKUP.md`, "Get a copy to your Mac"). Then, in CloudShell, with the ids from step 2, in this order.
The commands say `sleep-planner`: if you gave the script another `NAME`, type that one (key pair and role).

```bash
export AWS_REGION=ca-central-1
```

```bash
aws ec2 modify-instance-attribute --instance-id MACHINE --no-disable-api-termination
```

```bash
aws ec2 terminate-instances --instance-ids MACHINE && aws ec2 wait instance-terminated --instance-ids MACHINE
```

The disk is gone with it. The address bills until you let it go:

```bash
aws ec2 release-address --allocation-id ADDRESS_ID
```

```bash
aws ec2 delete-security-group --group-id FIREWALL && aws ec2 delete-key-pair --key-name sleep-planner
```

The backups, all of them, then the bucket. Read the name twice:

```bash
aws s3 rm s3://BUCKET --recursive && aws s3api delete-bucket --bucket BUCKET
```

The role:

```bash
aws iam remove-role-from-instance-profile --instance-profile-name sleep-planner --role-name sleep-planner && aws iam delete-instance-profile --instance-profile-name sleep-planner && aws iam delete-role-policy --role-name sleep-planner --policy-name add-backups && aws iam delete-role --role-name sleep-planner
```

Then remove the DuckDNS name and the two return addresses. Look at the bill a few days later: it should have stopped.
