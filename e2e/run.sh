#!/usr/bin/env bash
# Browser checks against a static build on :8099: all scripts, or the named ones.
# Run from the repo root (just e2e). See e2e/README.md.
set -euo pipefail
! curl -s localhost:8099 >/dev/null || { echo "port 8099 is already in use"; exit 1; }
! curl -s localhost:8097 >/dev/null || { echo "port 8097 is already in use"; exit 1; }
! curl -s localhost:8096 >/dev/null || { echo "port 8096 is already in use"; exit 1; }
! curl -s localhost:8095 >/dev/null || { echo "port 8095 is already in use"; exit 1; }
# install when missing or when the pinned playwright-core changed (worktrees copy node_modules)
(cd e2e && { [ "$(node -p "require('./node_modules/playwright-core/package.json').version" 2>/dev/null)" = \
    "$(node -p "require('./package.json').devDependencies['playwright-core']")" ] || npm ci; })
# the browser for the pinned playwright-core (the cache is shared, so another playwright may have
# swept it); a no-op when it's already there
[ -n "${CHROMIUM_PATH:-}" ] || (cd e2e && node node_modules/playwright-core/cli.js install --only-shell chromium)
(cd web && npm run build)
dir="$(mktemp -d)"
(cd backend && go build -o "$dir/pruhue" ./cmd/pruhue)
# serve the scraper fixtures and load them into a fresh database
python3 -m http.server 8098 -d backend/scrape/testdata >/dev/null 2>&1 &
fixtures=$!
trap 'kill $fixtures' EXIT
for _ in $(seq 50); do curl -sf localhost:8098 >/dev/null && break; sleep 0.2; done
# BASE_URL makes passkeys accept this origin; BIN lets scripts make invites; an empty LLM_API_KEY
# (set, so .env can't fill it) keeps the clue ranker off the network
export DATABASE_PATH="$dir/e2e.db" METRICS_ADDR= SCRAPE_ENABLED=false LLM_API_KEY= BASE_URL=http://localhost:8099 BIN="$dir/pruhue"
"$dir/pruhue" scrape -delay 0 -url http://localhost:8098/2026-tower-lightings.html -url http://localhost:8098/31-nights-of-light.html >/dev/null
# the servers' clocks (and the browsers', lib.mjs) are pinned, so no check depends on the real date: a
# November night here, outside December's blackout
export NOW=2026-11-20T20:00:00-05:00 DECEMBER_NOW=2026-12-10T20:00:00-05:00
DEV=1 DEV_NOW="$NOW" PORT=8099 STATIC_DIR=web/out PUBLIC_RATE_LIMIT=10000 AUTH_RATE_LIMIT=10000 TRUST_PROXY=true SIGNUP_CODE="back bay lights" PUBLIC_SIGNUP=1 "$dir/pruhue" serve >/dev/null 2>&1 &
server=$!
# prudle.mjs gets its own server and database, its clock set to a December night
cp "$dir/e2e.db" "$dir/prudle.db"
DEV=1 DEV_NOW="$DECEMBER_NOW" DATABASE_PATH="$dir/prudle.db" BASE_URL=http://localhost:8097 PORT=8097 STATIC_DIR=web/out PUBLIC_RATE_LIMIT=10000 AUTH_RATE_LIMIT=10000 SIGNUP_CODE="back bay lights" "$dir/pruhue" serve >/dev/null 2>&1 &
december=$!
trap 'kill $fixtures $server $december' EXIT
for _ in $(seq 50); do curl -sf localhost:8099/readyz >/dev/null && curl -sf localhost:8097/readyz >/dev/null && break; sleep 0.2; done
cd e2e && node run.mjs "$@"
