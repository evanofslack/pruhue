# Deploy runbook

pruhue runs as one container (`evanofslack/pruhue`) on the amd64 VPS. Caddy sits in front
and handles HTTPS, and Cloudflare handles DNS. Data is a single SQLite file in the `prulights-data` volume.

## One-time setup

1. **Docker Hub secrets.** In GitHub, go to repo → Settings → Secrets and variables → Actions, and add
   `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN`. `publish.yml` pushes `latest` on every merge to `main`, and
   semver tags on `v*` tags.
2. **Cloudflare DNS.** In the `pruhue.com` zone, add an `A` record for the apex (`@`) pointing to the VPS IP.
   - **Proxied** (orange cloud) is fine. Set SSL/TLS mode to **Full (strict)**, so Cloudflare
     talks HTTPS to Caddy and Caddy's certificate is checked.
   - If Caddy fails to get a certificate through the proxy, switch the record to DNS-only (grey cloud) once until the
     certificate is issued, then turn the proxy back on.
   - **Visitor location.** In Rules → Settings → Managed Transforms, turn on **Add visitor location headers**, in this
     zone and in the old domain's while `MOVED_FROM` is served. The audit log reads the city from them.
   - **Firewall.** The server believes Cloudflare's address and location headers (`TRUST_PROXY`), so ports 80 and 443
     should only accept [Cloudflare's ranges](https://www.cloudflare.com/ips/). Docker's published ports go around `ufw`,
     so check from outside: `curl -m 5 --resolve pruhue.com:443:<VPS IP> https://pruhue.com/readyz` should time out.
3. **On the VPS:**
   ```sh
   mkdir -p ~/prulights && cd ~/prulights
   # copy docker-compose.yaml from the repo here
   # if caddy's docker network isn't called "caddy":
   echo "CADDY_NETWORK=<name>" > .env
   docker compose pull && docker compose up -d
   ```
4. **Caddy.** Add `deploy/Caddyfile.snippet` to the Caddyfile and reload Caddy.
5. **Check:** `curl https://pruhue.com/readyz` should return `{"status":"ok"}`.
6. **First admin.** Passkeys are tied to `pruhue.com`, so do this on the real domain:
   ```sh
   docker compose exec prulights ./pruhue invite --admin
   ```
   Open the printed link (or scan the QR code) on your phone and register a passkey.

## Every deploy

```sh
VPS=user@host just deploy   # docker compose pull && up -d
VPS=user@host just logs
```

## Backups

The database is `/data/prulights.db` inside the volume, photos included. From your machine:
```sh
VPS=user@host just backup   # writes backups/pruhue-<date>.db
```
It runs `pruhue backup -out FILE` in the container (sqlite's `VACUUM INTO`, a consistent copy while the
server runs) and copies the result down. Don't `docker cp` the live file: it can miss writes still in the WAL.
The scraped schedule can always be rebuilt: `pruhue backfill` for what the site shows now, and the archived
2025 and Dec 2024 nights load themselves on the next start. Sightings, users and devices can't, so back them up.

The copy leaves out the audit log's requests (addresses are only kept 30 days). Its events stay in.

## Audit log

`/admin/audit` shows who connects from where, account and admin events, and every api request (`plans/audit.md`).
Requests are kept 30 days and at most 500k, events a year with their address for 30 days. No places showing up means the
location headers aren't on, or aren't getting through Caddy. `prulights_audit_dropped_total` counts requests it had to
leave out.

## Settings (environment variables)

| Variable | Default | Notes |
|---|---|---|
| `BASE_URL` | `http://localhost:8080` | Public origin. Also sets the passkey RP ID and origin. |
| `TRUST_PROXY` | `false` | `true` behind Caddy/Cloudflare, so client IPs are read from the proxy headers |
| `DATABASE_PATH` | `/data/prulights.db` (image) | |
| `SCRAPE_ENABLED` / `SCRAPE_INTERVAL` | `true` / `6h` | |
| `METRICS_ADDR` | `:2112` | Prometheus; not published by compose |
| `LOG_LEVEL` | `info` | `debug`, `warn`, `error` |
| `PUBLIC_RATE_LIMIT` | `60` | Public api requests per minute per client |
| `AUTH_RATE_LIMIT` | `30` | Sign-in attempts per minute per client |
| `MOVED_FROM` | empty | The site's old origin while people move to `BASE_URL` (below). Old passkeys still sign in there, with a "Move my account" banner; no new accounts. |
| `SIGNUP_CODE` | empty | The family code: anyone with it joins family at `/join` (or `/join?code=…`). Set it in `.env`; empty is invite only. Case and spacing don't matter. |
| `PUBLIC_SIGNUP` | false | Anyone can sign up at `/join` with no code, into the public group (`plans/groups.md`). |
| `WRITE_RATE_LIMIT` | 120 | Changes (sightings, reactions, replies, photos…) per minute per signed-in person. |
| `RP_ID` / `RP_ORIGINS` | from `BASE_URL` | Only for unusual setups |

## Moving to a new domain

Passkeys belong to one domain, so a new domain needs a new passkey for everyone. The old address keeps
signing people in with their old passkey and shows "Move my account": a 15-minute link that adds a passkey
for the new address to the same account, so everything they've logged comes along.

1. **DNS.** Add the new domain to Cloudflare with an `A` record for the VPS (same settings as above). Keep the
   old record.
2. **Caddy.** Copy the site block for the new domain, so both domains proxy to `prulights:8080`.
   Caddy passes `Host` through, which is how the server tells the two apart.
3. **Switch.** In `~/prulights/.env` on the VPS set
   ```sh
   BASE_URL=https://NEW-DOMAIN
   MOVED_FROM=https://prulights.evanslack.dev
   ```
   then `VPS=user@host just deploy`. Check that `curl https://prulights.evanslack.dev/api/v1/meta` has
   `moved_to` and `https://NEW-DOMAIN/readyz` is ok.
4. **Move yourself first:** open the old address, tap Move my account, make the passkey, and check that `/admin` still
   works on the new domain.
5. **Everyone else** does the same. Each move logs `moving to the new address` and then
   `passkey added … reinvite=true`. Anyone stuck gets `pruhue invite -for-user NAME`, which works without the old
   address.
6. **Retire the old address** once everyone has moved: remove `MOVED_FROM`, deploy, then remove the old Caddy block
   and DNS record. Frames prepared before the switch have the old `server` in their config, so prepare them again.
