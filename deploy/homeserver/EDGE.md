# The HTTPS edge: Caddy on a DuckDNS name

**Replaced by EC2 (2026-12-26): use `deploy/ec2/SETUP.md`. Do not run this for real data.**

You run this once, as `failingengine` on homeserver (it needs `sudo`). It puts the sleep planner on
`https://<name>.duckdns.org`. Caddy ends TLS on homeserver and passes each request to the gateway,
which listens only on `127.0.0.1:18471` (`compose.yaml`). Nothing else on the machine is opened.

Why this way (`plans/public-api.md`, U2): you have a DuckDNS name. Tailscale Funnel (needs no domain)
and Cloudflare Tunnel (Cloudflare would see the health data in clear) were considered, not chosen.

Do the steps in order. Do `DEPLOY.md` after step 8, then come back for step 9.

## 1. DuckDNS name

Sign in at duckdns.org, add a sub-domain (for example `sleep-xyz`), and keep the token it shows.
The token is a password: never put it in this repo, a chat, or a command line.

## 2. Keep the name pointed at your home

Your home IP can change. A root cron job tells DuckDNS every 5 minutes. The token goes only in a file
that root alone can read, and `curl` reads it from there, so it never shows in `ps` or in syslog:

```bash
sudo install -m 0600 -o root -g root /dev/null /root/duckdns.curl
sudo nano /root/duckdns.curl
```

Put one line in it (your name and token):

```
url = "https://www.duckdns.org/update?domains=sleep-xyz&token=YOUR-TOKEN&ip="
```

Then add the job and run it once:

```bash
echo '*/5 * * * * root curl -s -o /dev/null -K /root/duckdns.curl' | sudo tee /etc/cron.d/duckdns
sudo curl -s -K /root/duckdns.curl; echo
```

The last command prints `OK`. `KO` means the name or token is wrong.

## 3. Check that your line can take incoming connections (CGNAT)

```bash
curl -s https://api.ipify.org; echo
```

Compare it with the WAN (internet) address on your router's status page. If they differ, your provider
puts you behind CGNAT and port forwarding cannot work. Stop here: the edge needs another plan
(Tailscale Funnel is the usual way out).

Also check the name resolves to that address: `getent hosts sleep-xyz.duckdns.org`.

## 4. Forward ports 80 and 443 on the router

In the router's port-forwarding page, forward TCP 80 and TCP 443 to homeserver's LAN address
(`ip -4 addr show` on homeserver). Port 80 is needed for the certificate check and the redirect to https.

## 5. Open the firewall for Caddy

```bash
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
```

Docker goes around ufw, but every Docker port on homeserver is on 127.0.0.1, so only Caddy answers.

## 6. Install Caddy

```bash
sudo apt install caddy
caddy version
```

Ubuntu's package runs Caddy as a service, as its own `caddy` user.

## 7. Install the Caddyfile

From a checkout of this repo (the stack's, `/home/apps/stacks/sleep-planner`, works once `DEPLOY.md` step 1 is done):

```bash
sed 's/PUBLIC_HOST/sleep-xyz.duckdns.org/' deploy/homeserver/Caddyfile | sudo tee /etc/caddy/Caddyfile
sudo caddy validate --config /etc/caddy/Caddyfile
```

It has one site: HSTS (`Strict-Transport-Security: max-age=31536000`) and `reverse_proxy 127.0.0.1:18471`.
Caddy gets the Let's Encrypt certificate itself and sends plain http to https.

What Caddy logs: the file sets no access log. Caddy's own messages go to the journal
(`journalctl -u caddy`) and can hold a caller's IP in error and TLS lines; the journal rotates on its own.
The rule "no IP in logs" is the gateway's; the gateway never logs one.

## 8. Start Caddy

```bash
sudo systemctl reload caddy
sudo systemctl status caddy --no-pager
```

Until the stack runs (`DEPLOY.md`), the site answers 502. That is fine.

## 9. Check from outside

Do these from a machine that is not on your home network (a phone on mobile data with a terminal app,
or a laptop on another network). Replace the name.

```bash
curl -sI https://sleep-xyz.duckdns.org/healthz
```

Want: `HTTP/2 200`, `strict-transport-security: max-age=31536000`, `x-content-type-options: nosniff`,
`cache-control: no-store`, `referrer-policy: no-referrer`, `x-frame-options: DENY`,
`content-security-policy: default-src 'none'; frame-ancestors 'none'`.

```bash
curl -sI http://sleep-xyz.duckdns.org/healthz
```

Want: a `308` redirect to `https://`. Never a 200 over plain http.

`DEPLOY.md` step 8 has the rate-limit checks, which prove Caddy passes the real caller's address.
