# pruhue

What color is the Pru tonight? A Go server (`backend/`) that scrapes the Prudential Tower lighting schedule
and serves a public API, plus a Next.js static web app (`web/`) and server-drawn e-ink frame images. Design
is in `plans/pruhue.md`, build plan in `plans/build.md`.

It was called prulights (at prulights.evanslack.dev). Names that live in browsers, frames and on the VPS keep
the old name on purpose: the `prulights_session` cookie, `prulights.*` localStorage keys, the `prulights.db`
file, the compose service/volume and `~/prulights`, frame SSIDs `prulights-XXXX`, `prulights_*` metrics and
ICS UIDs. Don't rename them without a migration.

## Commands
- Dev: `just start` (go on :8080 with hot reload, next on :3000 passing `/api` through to go).
  `just serve` runs the production-like build on :8080. `just` lists all recipes.
- Prod backups: `VPS=user@host just backup` (`pruhue backup -out FILE`, sqlite `VACUUM INTO`; never copy the
  live file, see `deploy/RUNBOOK.md`).
- `just check` runs exactly what CI runs:
  - Backend (from `backend/`): `gofmt -l .` (must be empty), `go vet ./...`, `./types-current.sh`,
    `go test -race ./...`
  - Web (from `web/`): `npm run type-check`, `npm run build`. No unit tests.
- Run the checks for whichever side you touched before calling it done.

## Worktrees
- Parallel work goes in worktrunk (`wt`) worktrees: `wt switch -c <branch>` makes one and moves there,
  `wt switch main` goes back, `wt list` shows them, `wt remove` (or `wt step prune` for merged ones)
  cleans up. PRs still go up with `gh stack`; don't `wt merge`.
- `.config/wt.toml` sets a new worktree up before you land in it: copies what `.worktreeinclude` lists
  (`.env`, `web/node_modules`, `e2e/node_modules`) from the main checkout, then `just install`. The dev
  db isn't copied; `just seed` fills a fresh one.
- `just e2e` installs its own chromium at the pinned `playwright-core` version (`e2e/run.sh`). Never
  `npx playwright install`: an unpinned playwright sweeps the shared browser cache. An old pin can break on
  a new Node (1.57's installer hangs on Node 26), so bump `e2e/package.json` when the install fails.
- Ports are fixed (:8080, :3000, :8099, :8097, :8096, :8095), so run `just start` or `just e2e` in one worktree at a time.

## Architecture
- `backend/config`: everything read from the environment, in one `Config`.
- `backend/store`: one sqlite file (modernc, no cgo). Schema changes are new numbered files in
  `store/migrations/`, never edits to old ones. Tests use `store.Open(ctx, ":memory:")`.
- `backend/schedule`: the domain, no I/O. `Lighting`, the palette (`ParseColors` maps the source's words
  to keys; unknown words come back for a warning, never dropped), `Tonight` (Boston, rolls at 04:00),
  `LightsOn` (source time > sunset > 5pm), `Fill` (unlisted nights are white), `Merge`, `Classify`.
- `backend/scrape`: reads prudentialcenter.com. `ParsePage` handles the yearly page
  (`date | colors for cause`) and 31 Nights (`date | cause | colors`; 2024–25 used `<p>date | cause – colors</p>`; with the site's typos). `Scraper.Run`
  reads `event-sitemap.xml`, fetches changed pages 10s apart (robots.txt), and applies them with
  `store.ApplyPage`; a page that parses empty or to under half its nights is rejected and the last
  good data kept. Tests run against saved pages in `scrape/testdata` with golden JSON
  (`go test ./scrape -update` after reviewing a diff; `just scrape-snapshot` refreshes the pages).
- `backend/history`: the schedule the site has since overwritten (2025, Dec 2024), as Wayback Machine copies
  embedded from `history/pages/` in `manifest.json`'s order. `serve` applies them once per db at startup
  (`store.Import`, marked in `imports` by `history.Name`; change the name when the manifest changes).
  `just history-fetch` downloads what the manifest lists.
- `backend/clue`: Prudle's clue ranker. An LLM orders the palette for a night from its cause, the date and the
  cause's host, with the 12 months before the night's month as `cause -> colors` examples (never the night's
  colors, and never its own cause from past years: `Exclude`, `prudle.SameCause`), on an OpenAI-style `/chat/completions` (`LLM_ENDPOINT`, OpenRouter by default; `LLM_API_KEY`,
  `LLM_MODEL`; without a key and model nothing is ranked and nights use lights par). `serve` runs `Loop`: a pass at
  startup and after each scrape (`Scraper.AfterRun`), tonight and ahead first, then the backfill newest first. Each
  night is ranked once per prompt version into `clue_rankings` (`clue.Prompt`, now 2; 1 showed the night's own
  cause; a changed cause ahead gets a new row). A reply that isn't a permutation of the 14 keys gets one retry, then
  a null row (lights par); an api error ends the pass. `ClueCutoffsV2` are set with `just clue-cutoffs` (scratch db
  of history + fixtures, prints counts only), so keep `LLM_MODEL` the same.
  Tests use a fake `Ranker`, never the network.
- `backend/metrics`: the one Prometheus registry.
- `backend/server`: chi. `/api/...` is JSON; anything else is the static export from `STATIC_DIR`
  (`/night` is served from `night.html`, unknown paths fall back to `index.html`).
  `/healthz`, `/readyz`; Prometheus on `METRICS_ADDR`, never the public port.
- Public api (`server/public.go`): `/api/v1/{tonight,lightings,lightings/{date},palette,meta,calendar.ics}`.
  Open, rate limited per client (`PUBLIC_RATE_LIMIT`, client IP from Cloudflare headers when
  `TRUST_PROXY`), ETag + `Cache-Control`, CORS `*`. Response types live in `server/apitypes.go`.
  The spec is hand-written in `server/openapi.yaml` (served as yaml and json); `TestSpecCoversRoutes`
  fails if a public route and the spec disagree, so update both together.
- `backend/render`: pure-Go e-ink frames, 480×800 portrait in the panel's six inks (text solid,
  colors Bayer-dithered from `schedule.InkRecipe`). `Render(view, data)` → `Frame` with `PNG`
  (measured or ideal palette), `PanelBin` (gzipped 4bpp, rotated to 800×480) and `SHA256`.
  The tower is pixel art drawn in code at 1:1 (`art.go`: never scaled, so windows land on whole
  pixels); the night's colors go on the crown's two rings, the setback and the spire. `Data.Look`
  is the owner's choice: `Light` (paper) or the night sky, `Scene` (tower, skyline, river) and
  `Words` (none, color, cause). Golden PNGs in `render/testdata/golden`; `just render` (with
  `-light -scene -words`), `just golden-update`. With `DEV=1` the server draws frames from the real
  schedule at `/dev/render/{view}?date=&palette=&sample=1&light=1&scene=&words=`.
- `web/` is a static export (`output: 'export'`, App Router). No API routes, SSR or middleware.
  Pages that need a parameter take it in the query string (`/night?d=2026-12-12`), not the path.
- API types: Go structs → `just types` (tygo) → `web/interfaces/*.ts`. CI fails if stale.
- Times: the tower is in Boston. All "tonight" logic uses America/New_York and rolls over at 04:00.

## UI
- Mantine (controls) + Tailwind 4 (layout, config in CSS). Utilities beat Mantine's styles (CSS layers).
- Tokens in `web/styles/index.css` (`surface`, `panel`, `raised`, `fg`, `muted`, `subtle`, `line`,
  `accent`, …) point at the Mantine theme in `web/lib/theme.ts`. Use tokens, not raw Tailwind colors.
  Three levels in both looks, in even steps: `surface` (page) < `panel` (cards, header, footer) < `raised`
  (inputs, chips). Mantine's own body and default controls are mapped onto them (`resolver`), so don't patch a
  level with `dark:`.
- Two looks: dark (night sky) and light (e-ink paper). The system's choice until the header's sun/moon
  toggle (`SchemeToggle.tsx`) picks one; both are spelled out per `data-mantine-color-scheme`, so a subtree
  can pin one (`/display` stays dark). On paper the tower is a night picture in a card. Lighting colors in
  swatches and crowns go through `soft()` (`lib/palette.tsx`, `--soften`); the api keeps the true colors.
  Plain white nights get no swatch on the calendar. Keep colors muted.
- The main user is an older reader on a phone: large type, high contrast, one obvious main action per
  screen, big tap targets. The smallest text is 14px (`--text-xs`/`--text-sm` are raised in `index.css`). The main
  action is a filled `size="lg"` Button, full width on a phone; take-backs are quiet 44px text buttons kept away
  from it. Same components and order on both sizes: one column under `lg`, wider layouts at `lg:`.

## Conventions
- Commits: short, lowercase, imperative, 3–5 words ("add scraper parsers").
- PRs: 4–6 word titles, 1–2 sentence descriptions. Work goes up as a `gh stack`.
- Credit prudentialcenter.com as the source; keep the "not affiliated" credit (the footer's info
  popover; the footer is one right-aligned row of icons: full screen, API docs, GitHub, info, with words beside
  the first three on a computer). The web tower
  (`components/Tower.tsx`, same geometry as `render/art.go`) shows the PRUDENTIAL letters on the
  crown as they are on the building; the frame leaves them out (too small). No Prudential logos.
- The web tower is a sharp svg with a printed look, not the frame's dither (`lib/print.ts`): flat colors
  from the frame's ink family (lighting colors `mute`d), gradients in hard bands (`banded`), a fine
  halftone only in the sky and the crown's glow, and paper grain (`feTurbulence`) over it all.
  Lit windows are solid inks. Its windows follow the night (`lib/windows.ts`, fixed per date: tenants of a few
  floors empty out in patches, lights left on till 11, a crew sweeping a floor, rooms in homes, the
  observatory; weekends and holidays nearly dark; three dim levels, it's smoked glass); `live` follows the clock, other nights show 9pm. `Tower`'s `sign` spells a number or short word in the shaft instead (`signWindows`, a 3×5 font 10 floors tall, floor by floor from the top, in its own svg layer; web only, for Wrapped). The frame draws its own date-seeded 9 p.m. window snapshot. The red beacons blink
  in their own svg layer (`.beacon`), so blinking never repaints the scene.
- Web pages: `/` is the whole site on one page, in sections: tonight, `#week`, `#nights` (signed in only,
  `MyNights.tsx`) and `#calendar` (`Month.tsx`, month in `?m=`, changed with `router.replace`, no scroll; your
  nights get a dot, a noted one links to `/night?d=…#note`). On a computer (`wide`, `lg:`) it's two columns under
  tonight: the week over the calendar on the left, Prudle and your nights on the right (signed out, the
  week over the Prudle card on the left, the calendar on the right). The Prudle card (`PrudleCard`) is there all
  year, right after This week on a phone. The tower scene is never cropped (the `.scene` class in `index.css` keeps 480×760), except Prudle's: on a
  phone a game (`PrudleBoard scene`, tonight's December board and practice) shows only the top (`.scene-crop`,
  spire to setback) and opens to the whole scene when the game ends; and Wrapped's (`.story-tower`, always the crown and its sign). On a computer it's
  about the window's height and sticky, so it stays in view beside long notes. In
  "This week", a run of white nights or of Prudle-hidden nights is one row. Then `/night?d=`, `/display` (always-on, no chrome, tonight only; Esc leaves),
  `/docs` (stock Swagger UI from `swagger-ui-dist`, copied to `public/swagger` by `npm run swagger` before
  dev/build; don't bundle swagger-ui through next, its OpenAPI 3.1 support breaks), `/emulator` (frame
  previews; only when `/meta` says `dev`, settings live in the url), `/claim?code=` (a frame's setup QR
  lands here), `/settings` (Prudle; your frames only once you have one, admins always), `/prudle` (Prudle's page:
  how to play, December's game and board in season, the rounds of past nights, your record; "Prudle" in the account
  menu), `/prudle/play?r=` (a practice round, below), `/leaderboard?year=` (December's Prudle board, members: a person's nights as small cells, `PrudleMonth.tsx`, a
  cell opens that game), `/person?id=` (someone's page: `GET /users/{id}`, a header that sums them up (initial ringed in their
  top color, nights · average · streak, top colors), then Sightings (`NightsLog.tsx` without its tiles: notes first,
  a "With notes" switch, then every color they've seen with its count, `Colors.tsx`: counted in the browser from
  their nights, leaving out white and Prudle-hidden nights) and in December Prudle (place and month from the leaderboard; no practice); names link there through `PersonLink`, yours is "Your page" in the menu). `/login?next=` returns to a path after signing in; `/join` signs up (the family code, or none for the public). Data via `useApi` in `web/lib/api.ts`; dates are Boston calendar strings, formatted in
  `web/lib/format.ts` at noon UTC so no time zone shifts them.
- `just e2e` loads the scraper fixtures into a fresh db and runs `e2e/*.mjs` against :8099
  (`SHOTS=dir` for screenshots). Fixture dates: Dec 2026 is known (Dec 10 = Red, Dress for Success).
  The servers' clocks and the browsers' (`open` in `lib.mjs`) are pinned in `run.sh`: `NOW` (Nov 20, 2026) on :8099,
  `DECEMBER_NOW` (Dec 10) on :8097, so no check depends on the real date; take "tonight" from `/meta`.
- `render.Render` holds a lock: the cached font faces aren't safe to share between goroutines.
- Groups (`store/groups.go`, plan in `plans/groups.md`): everyone is in one (`family`, `public`; rows in `groups`,
  `users.group_id`, null reads as family). The family code and invites (default) join family; `pruhue invite
  -group public`. Admins move people (`PUT /admin/users/{id}/group`, which resets their own visibility choices).
  `users.open` (null = the group's `open`) and `users.private` decide who sees whom: `store.Viewer`
  (`store/visibility.go`): yourself and admins always, a private person never, your own group always, another
  group when you're both open. Every query that shows other people takes a `Viewer` and adds `v.Sees("u")` on
  the person's `users` row (`viewerFrom(ctx)` in handlers; `store.Anyone` is the public api, `store.Everyone`
  admin work); a person page you can't see is 404. `TestVisibility` and `TestVisibilityRoutes` pin it: add a
  route that shows people to the latter. Adding to a sighting (react, reply) needs you and its owner to see each
  other (`sightingParam(…, write)`): 404 if you can't see it, 403 if you're private; taking your own back always works.
  Photos have one more rule (`CanSeePhotos`/`v.SeesPhotos("u")`, `users.photos`, null = the group's `open`): you
  see someone's photos when you see them and they share photos, or you're both in their closed group; so family's
  photos stay in the family unless shared, and an unshared public photo is its owner's alone. The sighting shows
  either way, without its photo (`UserSightings` takes the viewer too). `TestPhotoVisibility`, `TestPhotoSharing`.
  You choose in `/settings` ("Who sees you", `PUT /me/visibility`): the same two switches in both groups. "Show me
  to everyone" is `open` for a closed group (family, off by default) and not `private` for an open one (public, on);
  while it's on, "Include my photos" (`photos`) sits under it. Private people see no add buttons on others' nights
  (`Reactions`, `Replies`). `/admin` moves people (a group picker per person,
  `GET /admin/groups`), sets their two switches for them (`PUT /admin/users/{id}/visibility`, the same body and
  group rule as `/me/visibility`) and invites to a group.
- Sign-in (`server/auth.go`): passkeys only (go-webauthn, discoverable). Invite links, or `/join`: with
  `SIGNUP_CODE` set anyone who has it joins family (`?code=` prefills and shows it; with public signup the field
  waits behind a quiet "Have a code?" and never says family; case and spaces ignored; never an admin),
  and with `PUBLIC_SIGNUP=1` anyone joins the public with no code (a wrong code is still refused, never public).
  `GET /auth/signup` says whether it's open (`code`, `public`). Every signed-in write is rate limited per person
  (`WRITE_RATE_LIMIT`, 120/min); admins remove a person and all they logged (`DELETE /admin/users/{id}`, "Remove"
  on `/admin`, not yourself). e2e `visibility.mjs` (the :8099 server has `PUBLIC_SIGNUP=1`). `pruhue invite
  [-admin] [-for-user NAME]` / `just invite` makes a link + terminal QR; `-for-user` adds a passkey to
  that person (recovery). Session = random token in the HttpOnly `prulights_session` cookie, sha256 in
  `sessions`, 1 year, slid forward daily. Writes under `/api/v1` need an `Origin` in `RP_ORIGINS` and a
  json body (`sameOrigin`). `GET /api/v1/me` is 204 when signed out. Passkey prompts in flight
  (ceremonies) live in memory for 5 minutes. Private routes (`/me`, `/auth`, `/admin`, `/devices`, `/sightings`, `/reports`, `/photos`)
  stay out of `openapi.yaml` (`isPrivateRoute` in `public_test.go`).
- Moving domains (`MOVED_FROM`, the old origin, served by the same process): a request whose `Host` is
  the old host (`s.moved(r)`) signs in with the old passkeys (`s.oldWA`), refuses sign-ups, and
  gets `moved_to` in `/meta`. `components/Moved.tsx` (in `Shell`) offers "Move my account": `POST
  /auth/move` makes a 15-minute `ForUser` invite on `BASE_URL`, so the invite page adds a new-domain
  passkey to the same account. e2e `move.mjs` (its own server on :8096, `old.localhost` as the old
  host). Steps in `deploy/RUNBOOK.md`.
- `just seed [-names Logan,Shiv,Roman,Greg] [-public Connor,Tom,Gerri] [-open Greg] [-private Gerri] [-reset] [-seed N]` (dev only, `cmd/pruhue/seed.go`, at `DEV_NOW` when set) fills the
  dev db with Succession people (no passkeys; `-names` family, `-public` public, `-open` family who joined the
  public, `-private` public who went private) logging the last 60 nights (in each group the first most, the second
  about half, the rest a few), with some reactions and replies on the notes between people who see each other, and Prudle games for the past nights of
  the last three Decembers (`seedprudle.go`: played through `prudle`'s rules by a guesser with a chance of knowing
  each color; it applies the history first, so 2024 and 2025 have nights).
- e2e `auth.mjs` uses Chrome's virtual authenticator (CDP `WebAuthn.addVirtualAuthenticator`); `just
  e2e` sets `BASE_URL=http://localhost:8099` so passkeys accept that origin, and `BIN` for invites.
  The e2e scripts run in parallel against one db and names are unique, so each script signs up its own names.
- Sightings (`server/sightings.go`): "I saw it" + stars in halves (0.5–5, 0 for none; `half_stars` in the db, the old whole-star `rating` column is unused) + a note, open for tonight and the 7 nights before
  (`canLog`). `/me/stats` and `/me/sightings` both come from `myNights`. `Lately.tsx`, right under tonight, is one
  sideways-scrolling row of chips (crown, name, "★4 · Tue"; never wraps, fades at the edge while there's more) for everyone else's sightings in the `canLog` window (`/sightings/recent`), hidden when empty. `GET /sightings/{date}` (names,
  notes) is members only; the public sees only totals at `/lightings/{date}/stats`. Admin corrections
  (`/admin/overrides`) beat the scraped schedule. Embedded response structs use `tstype:",extends"` so
  tygo flattens them.
- Reactions (`server/reactions.go`, `components/Reactions.tsx`): emoji on a sighting from a fixed set
  (`reactionKinds`: every palette color as `c:<key>`, drawn as a swatch, then as many emoji; served at `GET /reactions`), members only, any
  night the sighting exists: `PUT|DELETE /sightings/{date}/{user_id}/reactions/{key}`. Each `Sighting` carries
  `reactions` (`addSocial`); they cascade with the sighting, so Undo warns first. On a Prudle-hidden night color
  reactions show unlit and aren't offered. The picker is a bottom `Drawer` on a phone, a `Popover` above.
- Replies (`server/comments.go`, `components/Replies.tsx`): flat comments under a sighting (`comments` table,
  cascades with it), members only, any night: `POST /sightings/{date}/{user_id}/comments`, `PUT|DELETE
  /me/comments/{id}` (your own), `DELETE /admin/comments/{id}`. 280 characters like notes. Each `Sighting` carries
  `comments`; the panel shows the last two and "N more". Edit/Delete are `Action`s (`components/Action.tsx`).
- Activity (`server/activity.go`, `components/Activity.tsx`): the header's bell, signed in only. `GET /me/activity`
  is the latest 30 reactions and replies on your sightings plus replies after yours under someone else's
  (`thread_reply`), worked out from those tables (no event table, so take-backs drop out); `unread` counts what
  came after `users.activity_seen_at`, set by `POST /me/activity/seen` when the bell opens. Items open
  `/night?d=…#s-{owner_id}` (SawIt scrolls to it like `#note`). No push or email.
- Reports (`server/reports.go`, `components/Report.tsx`): "Colors wrong?" under a night, members only, one per
  person per night, for the week before tonight and any night after (`canReport`). They change nothing on their
  own: `/admin/reports/{date}/accept` writes an override (picked colors, the night keeps its cause) and closes
  the night's open reports; `…/dismiss` just closes them. Re-reporting opens it again. The panel (`SawIt.tsx`)
  is you first, then one row per other person with their sighting and report together (`useReports`; the first 4, then "N more
  people", all of them when the url is `#s-{id}`); a report
  shows as a flag and `Swatches`. Take-backs (Undo, Clear stars, Change, Take back) are icon buttons: a word under
  `sm`, a tooltip above, found by `aria-label` in e2e.
- Audit log (`server/audit.go`, `store/audit.go`, plan in `plans/audit.md`; not the bell's activity): `s.record`, outside
  `Recoverer` so a panic is a 500 (a 500 whose browser had left is kept as 499, not an error), puts every `/api` request in `requests` with its person or frame (`noteUser`,
  `noteDevice`), full IP and Cloudflare's place (only with `TRUST_PROXY`). Rows wait in memory (1000; past that dropped and
  counted in `prulights_audit_dropped_total`) and are written every 5 seconds, at 200, and at shutdown: the store has one
  connection. Never stored: query strings, bodies, unmatched paths, and any path parameter not in `auditParams`
  (`{token}`, `{code}`); `TestAuditParams` makes a new parameter choose. Sign-ins, account changes and every admin change are
  `audit_events` (`s.did`/`s.didTo`/`s.event`, kinds in `audittypes.go`): a new admin write needs one (`TestAdminEvents`), and a
  sentence in `web/lib/audit.ts`. Events keep names beside ids, since sqlite reuses a removed person's id. Requests are kept
  30 days and at most 500k, out of backups; events a year, their IP 30 days. Read at `/admin/audit`
  (`GET /admin/audit/{people,people/{id},events,requests}`, not recorded itself). e2e `audit.mjs` (:8099 has `TRUST_PROXY`).
- Photos (`server/photos.go`, `components/Photos.tsx`): one per person per night inside `canLog`, members only.
  The browser shrinks it to a jpeg (`lib/photo.ts`, which also turns HEIC into one) and `PUT`s the raw
  `image/jpeg` body (`sameOrigin` takes json or that); the server decodes and re-encodes it (1600px + a 400px
  thumb, no EXIF) into sqlite `photos`, on the sighting's key with `on delete cascade`, so un-logging drops it.
  Served at `/photos/{sha}/{full,thumb}.jpg` (signed in, immutable). Adding one logs the night. Admins take
  one down from its viewer (`DELETE /admin/photos/{sha}`). Reports and others' photos are hidden by the
  Prudle blackout, since both give the colors away.
- Frames (`server/devices.go`): `/api/device/v1/{register,state,bundle,images/{sha}.bin.gz,events}` with a
  bearer token (no cookie, so no origin check); a 401 means "register again". `POST /events` is the
  check-in and answers with the state. A bundle is the selected display for tonight + 6 nights (plus
  one `stale` picture for the night after); an unclaimed frame gets `setup`. Both get a Wi-Fi screen. Its version hashes the pictures' hashes, so it changes exactly when a picture would;
  built bundles are cached in memory by the json of their inputs, pictures kept in `device_images` by
  sha256. A `seen` event is `MarkSeen` for the owner inside `canLog` (keeps stars and notes). Claim codes
  are `XXX-XXX` (`NormalizeClaimCode`); `DELETE /me/devices/{id}` unclaims (back to setup), the admin
  delete forgets the token. Settings choose Tonight or Week ahead, the words under the skyline, and the theme
  (`auto` default, `light`, `dark`; words default `none`, the building alone). An `auto` frame's bundle has each
  night twice, `dark` and `light` with `from`/`until` (sunrise to lights-on, `daylight`).
  `/settings` draws its choices from `GET /me/devices/{id}/preview.png?view=&light=1&words=`.
  `/api/device/compat/current.png?token=` is for upstream PhotoFrame in URL mode. KEY refreshes the selected image.
- Prudle (December only): each night, guess tonight's colors with its cause as the clue. Only tonight is
  playable. A guess is a whole set (at most 3) and wins only when it is the answer exactly; each color comes back on,
  close (same family) or off; colors found on ride along in the next guess; the count is never shown, only "more
  than"/"fewer than" each guess (`countText`), and a number once a guess was that size; 6 guesses. Every mark is a
  lamp in the color guessed (`components/Lamp.tsx`: lit, half lit, a ring), a guess a row of them best first; others'
  rows come with their colors only once the night is open to you, and the share text is only how it ended and the wrong colors (no marks, colors guessed or points). Rules in
  `backend/prudle` (pure; `testdata/games.json` pins them; the server grades every guess, `web/lib/prudle.ts` only
  draws the board and checks a guess before sending). Scoring (`backend/prudle/score.go`, mirrored by `score()` in
  `lib/prudle.ts`): a night is Easy/Medium/Hard (10/20/30) by its par (wrong colors guessing in a fixed order until
  done); lights par's order is how often each color lit the listed nights before Dec 1 of that year (all years back), cutoffs 0–2/3–5/6+;
  clue par's is the clue ranker's (`backend/clue`, prompt 2, `ClueCutoffsV2`), and counts only when the night was ranked before its
  first game ended (`FirstPrudleFinish`), so a tier never moves once seen. From `TierRuleFrom` (Dec 13, 2026) a night
  plays at `Combine` of its clue and lights tiers (between them, the harder when one apart), else lights par; nights
  before it keep the old rule (prompt 1's clue tier, cutoffs 0/1–4/5+ `ClueCutoffs`, beats lights par); new practice
  rounds are dealt by the combined rule. An admin's tier (`PUT /admin/prudle/difficulty/{date}`, `prudle_difficulty`, the closed "Prudle difficulty"
  section on `/admin`) beats it. `Score`: worth − 2 per wrong color (close too), at least 1 for a win, Called it
  (one guess) +20%, a loss or peek 0, worked out from the stored guesses and the game's kept answer. Tier and points
  come only once the game is over (`score` in `/me/prudle/{date}`, `tier` and `points` on `/prudle/{date}`).
  `server/prudle.go`: `/me/prudle`
  (summary), `/me/prudle/{date}` (never the answer before the game ends), `…/guesses`, `…/pass` ("just show me"),
  `/me/prudle/settings` (`users.prudle_off`), `/prudle/{date}` (family marks, no colors, locked until you've
  played), `/prudle/leaderboard?year=` (`server/prudleboard.go`: the month's points, a missed night 0, ties to
  fewer wrong colors then more Called its; a night counts once it's open to you as on `/prudle/{date}`, so tonight
  stays out of every total until you've finished it). The answer is kept from the first guess (`prudle_games`). The web blackout is
  (`lib/blackout.tsx`, `usePrudle().hidden(date)`): December nights from tonight on stay hidden until
  tonight's game ends, signed in or out. Out of season `/prudle` (where a hidden week row links) offers "Show December's colors" (`ShowColors`: signed out the browser's "Every night", signed in Prudle off) and takes it back. Signed out, tonight is played in the browser (`GuestBoard`, graded by
  `lib/prudle.ts` on `/tonight`'s colors, kept in `lib/guest.ts`'s `prulights.prudle.*` keys) and ends in one
  "Sign up" prompt (`GuestResult`; SawIt's "Sign in to log" stays out); sign-in sends it with `PUT /me/prudle/{date}`
  (tonight only, replayed on the server's answer, a kept game stands) before `/me/prudle` loads. "Just show me" offers
  "Every night" (this browser shows December's colors, undone by "Hide colors to play Prudle", dropped on sign-in). `/display`, admin and the public api
  always show colors. Frames follow their owner's game (`framePrudleHidden` in `server/devices.go`): a December Prudle
  night from tonight on is drawn white with its cause and "Play Prudle to reveal" (`Data.Hidden`) until tonight's game
  is over; Prudle off shows them. The board is `components/Prudle.tsx` (its small-chip `ColorGrid` is also the report picker), the game and the small Prudle card (wins, streak, tonight's family badges, the top
  of the board plus you from `components/Standings.tsx`) are `components/PrudleGame.tsx`; `/leaderboard` is a
  ranked list on a phone (tap for a person's nights), people × nights at `lg:`. e2e `prudle.mjs` runs on a second server on :8097 with `DEV_NOW` (only with
  `DEV=1`) set to Dec 10, 2026.
- Practice Prudle (`/prudle`, `server/practice.go`, `backend/prudle/practice.go`): rounds of past nights, built
  ahead (`BuildPractice`: at startup, after each scrape and after each clue pass) and only ever added to: every past
  night with a cause and 1–3 colors (`Pool`: past Decembers in, the current one once it's over), five at a time in
  date order (`Build`; fewer left wait), numbered as added (`practice_rounds`, a night in one round ever), keeping
  dates, answers and tiers. With a clue ranker it builds only up to the first night not yet ranked, so a tier is set
  from clue par. A night whose cause the coming December lists (`SameCause`, loose: typos, "/ Save the Harbor") rests
  until January (`Resting`, worked out on each read): its round plays as four; two resting and the round is hidden.
  Any round can be played. `GET /prudle/practice/rounds` (open to all) is every round that plays now as a card
  (dates, tiers, points possible, the average and best of the people you can see; signed in, yours), started rounds
  first, then unplayed easiest first, then finished; `GET …/rounds/{n}` is one with its answers. The browser grades
  with `guess()` and scores with `score()` (`lib/prudle.ts`, Go's `Guess`/`Score`); Show me is 0, there's no Skip.
  Signed in, a finished night is `PUT /me/prudle/practice/{n}/{slot}` whole (the server replays it, first result
  stands, `practice_games`; a game of a night that later rests still counts); `GET /me/prudle/practice` is your
  rounds, `next` (the list's first you haven't finished), `left` and `total`. A round's results
  (`…/rounds/{n}/results`, everyone's guesses as lamps) are locked until you've played every night it shows. Signed
  out, rounds live in localStorage (`lib/practice.ts`, also the game in progress) and are sent on sign-in. The home
  page's `PrudleCard` (`PrudleGame.tsx`, all year) has a status line (December: wins and streak; else rounds to play
  or your practice points), in December how everyone did tonight once you've played and the top of the board, then
  Learn more (`/prudle`) and Play past nights (`next`, or the list's first unplayed signed out). One tilted "Play
  now!" sticker per screen (`.sticker`, the `pop` token, the one loud color) sits on the way into the next round:
  Play past nights, the hub's top round, Next round; it's hidden in December while tonight's game is unplayed (the
  board comes first). Tonight's December board is the same big scene. e2e `practice.mjs`.
- Pruhue Wrapped: each person's December as a story. The rules are `backend/wrapped` (pure: `Build(Season)` is everyone's at
  once; badge keys in `badges.go`; a comparison is true and kind or it isn't made: percentile only with 10+ people, top three
  but never last, above average; the counts are everyone's, nobody named), the api `server/wrapped.go`: `GET /me/wrapped`
  (your years, the next to open), `GET /me/wrapped/{year}` (only ever your own; `?preview=1` for admins before it opens,
  through tonight once your Prudle is over). It opens Jan 1, is worked out live while Dec 31 can still be logged, and from
  Jan 8 is built once for everyone and kept (`wrapped` table; `POST /admin/wrapped/{year}/rebuild` to fix a bug). Your
  Prudle place is the leaderboard as you see it. The best night's note and photo are read live, not kept, and so
  are the two collages (`photos`: yours, from 3; `everyone`: all you can see, from 6 by two people; picked by `wrapped/photos.go`, 12 and
  24 at most, dealt a person at a time), which never say whose a picture is, and the most seen night (`seen_night`, `wrapped/seen.go`:
  the most people, then the most reactions and replies, then the later; at least two people), counts and up to 6 photos, nobody named. They
  count only whom you can see, by the ordinary viewer rule, for admins too (a reaction or reply needs both its author and the sighting's owner). Earned badges
  are on `GET /users/{id}` for whoever sees the page.
  On the web it's `/wrapped?year=` (the latest open year; `&preview=1` for admins), no chrome: `components/Wrapped.tsx`, up
  to fourteen slides (cover, month, top color, every color, top rated night, your photos, hour, Prudle, nemesis, badges, interactions, everyone's photos, most seen night, poster; a missing part
  is no slide), the number of each in the tower's windows (`sign`), the crown in your top color from its slide on. Tap, swipe,
  arrow keys or Back/Next; Esc leaves. Pictures (`PhotoButton`) open big in `PhotoViewer`: the date and Close, never whose it is. It's
  rendered outside `.story` and its Esc is `Story`'s key handler's, so nothing done in it moves or closes the story. Pointing a mouse at an
  earned badge says why, as a tap does. The words are all in `web/lib/wrapped.ts` (badge and color names, comparisons). The words
  are a sheet at the bottom, as tall as they need, and the scene (1.3× the width, 1× on a short screen) has the rest, slid up
  just enough to keep the sign above the sheet (`.story` in `index.css`). **Every slide fits a phone without scrolling**,
  390×660 and a small 375×550, with the longest names, notes, 14 colors, 24 badges and 24 photos (`.story-photos`) (`short:`, `sideways:` variants): check
  both after any change. A computer gets the same slide in a phone-shaped card.
  e2e `wrapped.mjs` (its own server on :8095, December 2025 seeded, its clock moved from December to February) checks the fit.
  Nights, colors, badges and lamps light one by one (`.lights`), and the nemesis keeps its color back until they have (`Slide.tells`,
  `.told`); all at once with reduced motion. The last slide is a poster of up to five facts (`factsOf`) and a
  small Share: one 1080×1920 png and nothing beside it (no text or link), in the phone's share sheet, or saved where there's none
  ("Save picture"). `lib/poster.ts` draws it as the slide opens, on a canvas from the slide's own tower svgs without their filters
  (Safari drops them), always the night look, up to six facts (`posterFactsOf`: the slide's and Prudles won) and the host at the bottom, clear of the 250px Instagram covers.
  Interactions are the reactions and replies between you and everyone else, counts only: yours on your own nights don't count
  (the Chatterbox badge does count them), and a year kept before they were counted has no slide.
  Linked from the account menu and your own page,
  which also shows everyone's earned badges.
  `WrappedCard.tsx`, on `/` right above This week (on a computer the left column, beside Prudle), says "Coming soon!" in December and all January "It's here!" to those with one;
  once this browser has opened it (`prulights.wrapped.seen.<year>`) it offers to watch again, without the sticker. Its purple sticker (`.sticker-pulse`, the `wrapped` token) is
  the one exception to one sticker per screen: it may share `/` with Play now!, never the same card.
- Frame setup: an unclaimed frame's bundle is the welcome screen (`setup`, tonight + 6) plus `wifi`; a
  claimed one adds `wifi` (empty date) to its views. A frame gets an owner by its code on `/claim`
  (signed in; signed out it offers sign in or `/join`), or from an admin: `PUT /admin/devices/{id}/owner`
  (`AssignDevice`; moving it resets name and settings), `DELETE` sends it back to setup (`ReleaseDevice`). `PUT /admin/devices/{id}/hidden` ("Hide from owner") keeps a frame out of its owner's `/me/devices` (so `/settings` has no frame section and patch, preview and unclaim are 404) while it still shows their nights; admins see their own always, letting it go clears it.
  The family's way: they sign up with the family code, you give them the frame later. Admins prepare
  frames (`POST /admin/devices` with optional `for_user_id`, or `pruhue frame new [-for-user NAME]`)
  as a config v1 json; `pruhue frame config` / `just frame-config` adds Wi-Fi locally (never sent to the server)
  and writes the SD card files. The frame's contract is `plans/firmware.md`.
- Emulator device mode (`/emulator?mode=device`, `app/emulator/Device.tsx`, `lib/frame.ts`) is a virtual
  frame on the real device api: it keeps its token, hotspot and known networks in localStorage (or loads a
  prepared `frame-<id>.json`), decodes the `.bin.gz` pictures in
  the browser with `/dev/inks` (inks, panel codes, rotation; `TestDevInksDecodeFrames` keeps that in
  step with the png), and picks the picture by its own clock (`clock=` in the url, Boston wall time).
  Battery numbers in `POWER` are guesses until the hardware is measured. e2e: `frame.mjs`.
