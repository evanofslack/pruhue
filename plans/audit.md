# Audit log

Status: built 2026-12-26. Before the first deploy, do section 1.

Record every backend `/api` request and every notable account or admin event, with IP and rough location, and
show them to admins at `/admin/audit`. The first question it should answer: where does this person connect from?

Today nothing keeps an IP: `clientIP` (`backend/server/public.go`) only feeds the rate limiter, and `requestLog`
(`backend/server/server.go`) logs method, path and status at debug while prod runs at info.

## Decided
- Store the full IP. No privacy note on the site.
- Both tables, in the existing sqlite file.
- Requests kept 30 days. Events kept 1 year, their IP blanked after 30 days (location stays).
- Called "audit", not "activity": that's the bell (`/me/activity`, `components/Activity.tsx`).
- `/api` only; static files aren't recorded.

## 1. Cloudflare (Evan, in the dashboard, before PR 1 deploys)
- Turn on the managed transform "Add visitor location headers" for `pruhue.com`, and for the old domain's zone if
  it's still served (`MOVED_FROM`).
- Headers to read: `CF-Connecting-IP` (already used), `CF-IPCountry`, `CF-Region`, `CF-IPCity`. Check the names
  against Cloudflare's docs when building. Caddy should pass them through as is; check on the VPS.
- Only trust them with `TRUST_PROXY`. They can be faked by anyone who reaches the VPS directly, so check that its
  firewall takes web traffic only from Cloudflare.

## 2. Storage
New migration `backend/store/migrations/022_audit.sql` (take the next free number), queries in `store/audit.go`.

`requests`
- `id`, `at`, `user_id` (null when signed out, `on delete cascade`), `device_id` (null unless a frame),
  `method`, `route` (chi pattern), `path` (masked), `status`, `dur_ms`, `bytes`, `ip`, `country`, `region`, `city`,
  `user_agent` (raw, capped at about 300 characters)
- Indexes: `at`, `(user_id, at)`, `(ip, at)`, `device_id`

`audit_events`
- `id`, `at`, `kind`, `actor_id`, `actor_name`, `subject_id`, `subject_name`, `detail` (small json), `ip`, `country`,
  `region`, `city`, `user_agent`
- Indexes: `at`, `(actor_id, at)`, `(subject_id, at)`

Rules
- `users.id` is `integer primary key` without autoincrement, so sqlite can reuse a removed person's id. Requests
  cascade with the person. Events set the ids to null on delete and keep the names.
- A buffered row may name a person or frame removed before the flush. That must not fail the batch: resolve the id
  in the insert (`(select id from users where id = ?)`).
- Cleanup: extend `DeleteExpired` (daily, `cleanup` in `cmd/pruhue/main.go`) with the 30 day and 1 year limits and
  the IP blanking. Also trim `requests` to the newest 500k rows hourly, so a flood can't fill the disk.
- Backups: `pruhue backup` uses `VACUUM INTO`. Empty `requests` in the copy, then vacuum the copy. Keep events.
  Never touch the live file.

## 3. Collection
Recorder (`server/audit.go`), replacing `requestLog`:
- Runs for `/api`, outside `middleware.Recoverer` (today it's inside), so a panic is recorded as a 500.
- The user and frame are resolved deeper, in `withUser` and `withDevice`. Put a mutable holder in the context before
  calling next; they fill it in.
- Read chi's route pattern after next returns. No match: route `(unmatched)` and no path, since a mistyped url can
  hold a token.
- Secrets: build the path from the pattern and mask the `{token}` param (`/auth/invites/{token}`) and `{code}`
  (`/devices/claim/{code}`). Never store query strings (`/api/device/compat/current.png?token=`), cookies,
  authorization headers or bodies.
- Skip the audit page's own `GET /admin/audit/*`. Health checks are outside `/api`.
- Keep the debug log line.

Writes
- The store has one connection (`SetMaxOpenConns(1)`), so don't insert inline. Buffer in memory (about 1000 rows),
  flush in one transaction every 5 seconds or at 200 rows, and at shutdown before the store closes.
- A full buffer drops rows and counts them in a `prulights_*` metric. It never blocks a request.
- Events are rare: write them straight away. A failed write is logged and doesn't fail the request.
- Use `s.now()` for times, so `DEV_NOW` works.

Event kinds
- Accounts: `signed_up`, `signed_in`, `sign_in_failed`, `signed_out`, `passkey_added`, `moved_domain`, `renamed`,
  `visibility`
- Frames: `frame_claimed`, `frame_unclaimed`
- Admin, every change: invite made (never its token), person moved, visibility set, person removed (record the name
  before the delete), override saved or deleted, reports accepted or dismissed, photo or reply taken down, Prudle
  tier, scrape requested, Wrapped rebuilt, feedback done or deleted, frame prepared, given, released, hidden, deleted
- Most of these already have a `slog.Info` at the right place.

## 4. Admin api
Under `/api/v1/admin/audit`, inside the existing `adminOnly` group. Types in a new `server/audittypes.go`, added to
`include_files` in `backend/tygo.yaml`, then `just types`. Lists page backwards with `?before=<id>`.
- `GET /people`: last seen, usual city (the most days, not the most requests), device, requests in the last 7 days
- `GET /people/{id}`: visits (a new one after 30 idle minutes, worked out in Go), places, IPs, devices, other people
  on the same IPs, and their frames' requests kept apart
- `GET /events?user=&kind=`
- `GET /requests?user=&ip=&route=&status=` (`status=error` is 400 and up, but not 499: the browser left)

A small parser turns the user agent into "Safari, iPhone" when read; the raw string is what's stored.

## 5. Admin page
`web/app/admin/audit/page.tsx`, linked from `/admin`. Static export, so everything lives in the query string:
`/admin/audit?tab=people&user=12`.
- People (default): one row each; tap for the person's detail
- Events: plain sentences ("Logan signed in · Boston · Safari, iPhone"), filters for person and kind
- Requests: a table at `lg:`, stacked rows on a phone, filters and an errors-only switch
- A person's frames are their own section: a frame usually stays at home, so it's a strong clue to where they live.
- Location is approximate: phones, VPNs and iCloud Private Relay move it. Say so in one line on the detail view.

## 6. Tests
- Go: tokens, codes and query strings never stored; right user and frame; panic recorded as 500; proxy headers
  ignored without `TRUST_PROXY`; flush, overflow and shutdown; a removed person in the buffer; retention, row cap
  and IP blanking; backup without `requests`; non-admins refused.
- e2e `audit.mjs`: send fake Cloudflare headers, sign up, wait for a flush, then as an admin check the city, IP,
  events and filters. The :8099 server in `e2e/run.sh` needs `TRUST_PROXY=true`. Names must be unique across scripts.

## 7. Order (a `gh stack`)
1. Request table, recorder, cleanup, backups. Can deploy alone, so data collects before there's a page.
2. Events
3. Admin api and types
4. Audit page
5. e2e, `CLAUDE.md`, `deploy/RUNBOOK.md`

Run `just check` on each, and `just e2e` before the last goes up.

## Limits
- It starts empty: nothing from before the deploy can be recovered.
- It sees api calls, not reading or scrolling. Anything Cloudflare serves from its cache never reaches it.
- A crash loses up to the last 5 seconds of requests.
