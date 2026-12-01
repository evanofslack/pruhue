# Handoff: groups and visibility (2026-11-30)

Read first: `CLAUDE.md`. This plan is for making the site public: anyone can sign up, and people only see
the people they should. Everything under "Decided" is settled with the user; don't reopen it. Nothing is
built yet.

## Decided
- **Groups are generic** (a table), starting with two: `family` and `public`. A user is in exactly one.
- **Who lands where:** everyone already in the db → `family`. Signing up with the family code → `family`.
  Signing up without a code → `public`. Invites carry a group (default `family`).
- **Family default:** sees family, doesn't see public, isn't seen by public.
- **Family's one switch: "Join the public".** On, they see public *and* public sees them. There's
  deliberately no "see but not be seen" half-state (it would let family reply under a public sighting the
  owner can't read).
- **Public default:** sees public, is seen by public.
- **Public's switch: "Private".** On, nobody sees them, but they still see public (and family who joined).
- **Later (groups-photos):** both groups get the same switch, "Show me to everyone" (family's `open`, public's not
  `private`), and under it "Include my photos": off, family's photos stay in the family and public's are the
  owner's alone. Defaults: family off, public on (`users.photos`, null = the group's `open`).
- **Admins see everything** and can move anyone to another group.
- **Stats only count people you can see.** The anonymous public api (`/lightings/{date}/stats`) counts
  only people visible to the public (public who aren't private, plus family who joined). Family-only
  sightings never show up in public numbers.

## The rule
One function decides everything: `canSee(viewer, author)`:

1. viewer is author, or viewer is admin → yes
2. author is private → no
3. same group → yes
4. different groups → `viewer.open AND author.open`

`open` is the user's override if set, otherwise their group's default (`family` false, `public` true).
"Join the public" sets `open`. Because `open` is symmetric, visibility is always mutual except for
private users, who see others without being seen. The anonymous viewer (public api) counts as a member
of no group with `open = true`, which means it sees everyone who is open and not private.

**Writes need mutual visibility.** Reacting, replying, or doing anything else on someone's sighting is
allowed only if `canSee(me, owner) && canSee(owner, me)`. So private users can read but can't interact
with anyone else's sightings. (This is the agent's call, not the user's; check it with them when you
build step 3.)

Visibility is computed when data is read, never stored per row. A settings change applies to everything
already posted, the same way the bell (`store.Activities`) already handles take-backs.

## Schema: migration 015

```sql
create table groups (
    id          integer primary key,
    slug        text    not null unique,     -- 'family', 'public'
    name        text    not null,
    open        integer not null default 0,  -- default for members' "open"
    created_at  text    not null
);
insert into groups (id, slug, name, open, created_at) values
    (1, 'family', 'Family', 0, strftime('%Y-%m-%dT%H:%M:%SZ','now')),
    (2, 'public', 'Public', 1, strftime('%Y-%m-%dT%H:%M:%SZ','now'));

alter table users add column group_id integer;          -- see note
update users set group_id = 1;
alter table users add column open    integer;           -- null = group default; family's "Join the public"
alter table users add column private integer not null default 0;
alter table invites add column group_id integer;        -- null = family
```

- SQLite won't let `alter table … add column` carry a `REFERENCES` clause with a non-null default while
  foreign keys are on. So `group_id` has no FK at the db level: treat null as family on reads and always
  set it on writes (`createUser` takes a group id).
- Signup codes: `SIGNUP_CODE` stays the family code; no code is public. Per-group codes (a
  `groups.signup_code`) can come when a third group does.
- Names: `users_name` is unique across everyone (case-insensitive), so a public signup learns that "Logan"
  exists. Keep it as it is for now (one namespace makes `PersonLink` and admin simpler); revisit if it
  matters.

## Implementation: a SQL predicate in `store`
Filter inside the queries, not in Go afterwards, or the `limit` on Lately and on the bell returns short
pages. Add one helper that returns a `where` fragment plus its args for "author column `x` is visible to
viewer V", e.g. `visibleTo(v Viewer, col string) (string, []any)`, where `Viewer{ID, GroupID, Open,
Admin}` is loaded once per request (put it in context next to `userFrom`). For the anonymous viewer use
`Viewer{Anon: true}`. Sketch:

```sql
-- author alias u (joined on users), viewer params
( u.id = :me or :admin
  or ( u.private = 0 and (
         coalesce(u.group_id,1) = :group
      or ( :viewer_open and coalesce(u.open, g.open) = 1 ) ) ) )
-- g = the author's group (join groups g on g.id = coalesce(u.group_id,1))
```

Pin it down in `store` with a table test over every viewer × author × setting combination (family/
public, open on/off, private on/off, admin, anon). That test is the heart of the change.

## Where it applies
Reads (filter by the author):
| Place | Code | Notes |
|---|---|---|
| A night's sightings | `store.NightSightings`, `/sightings/{date}` | |
| Lately | `store.RecentSightings`, `/sightings/recent` | inside the query, before `limit` |
| Person page | `getPerson`, `/users/{id}` | **404** if you can't see them, never 403 |
| Reactions on a sighting | `store.Reactions` (`addSocial`) | also drop reactions *by* hidden people |
| Replies on a sighting | `store.Comments` (`addSocial`) | also drop replies *by* hidden people |
| The bell | `store.Activities` | filter on `a.user_id` (the actor) and on the owner, before `limit` |
| Photos | `servePhoto`, `/photos/{sha}/…` | today any signed-in user gets any sha; look up the owner and check |
| Reports panel | `store.NightReports`, `/reports/{date}` | admin's `/admin/reports` sees all |
| Prudle marks | `store.PrudleNight`, `/prudle/{date}` | |
| Prudle leaderboard | `/prudle/leaderboard`, `server/prudleboard.go` | and the person page's Prudle section |
| Practice results | `/prudle/practice/rounds/{n}/results` | others' finished rounds |
| Signed-in stats | wherever a night's totals reach a member | count people you can see only |
| Public stats | `store.NightStats`, `/lightings/{date}/stats` | anonymous viewer; ETag/cache stay as they are |
| Admin | `/admin/users` and friends | sees all; add group, open, private columns |

Writes (403 unless visibility is mutual): `putReaction`, `deleteReaction` (your own are always fine),
`postComment`. `HasSighting` is the natural place for the check: when you can't see the sighting it
should answer "not found".

Unaffected: your own nights (`/me/...`), frames and the device api, the public schedule api, `/display`.

## API and settings
- `GET /me` gains `group` (slug + name), `open`, `private`, plus the group's default so the UI can show
  the effective value.
- `PUT /me/visibility` `{open?: bool, private?: bool}`: family may set `open`, public may set
  `private`. Reject the other combinations (keep it to what the UI offers; generic groups can loosen it).
- `PUT /admin/users/{id}/group` `{group: "family"|"public"}` resets `open` to null (group default).
- `/auth/signup` and `/join`: a code is optional now. With a code you join that code's group, without one
  you join public. `GET /auth/signup` keeps saying whether a code exists; signup is always open.
- `prulights invite -group public` / `just invite`.
- These are all private routes: keep them out of `openapi.yaml` (`isPrivateRoute`).
- Types: `just types` after changing `authtypes.go` / `apitypes.go`.

## Web
- `/settings`: a "Who sees you" section near the top. Family: one switch, **Join the public** ("Public
  members can see your nights and you can see theirs"). Public: one switch, **Private** ("No one sees
  your nights, photos or notes; you still see everyone else"). Large type, plain words, one switch.
- `/join`: the code field becomes optional (a quiet "Have a code?" that opens it; never "family"). Signed-out pages need a plain
  "Sign up" next to "Sign in".
- `/admin`: a group picker per user.
- Copy that says "family" when it means "people you can see" (Prudle's family badges, Lately, the
  `/join` text): use neutral words ("everyone", "your people") or the group's name.
- A private user's own pages could show a small "Private" chip so it's clear why no one reacts.

## Before removing the code requirement
Strangers can sign up once public signup is open. Land these before step 5's switch:
- Rate limits per user on `register/begin`, replies, reactions, sightings and photo PUTs (the public api
  already has per-client limiting in `public.go` to copy from).
- A photo quota: photos live in sqlite.
- An admin way to remove a person. `store.DeleteUser` exists but has no admin route; check. Everything
  cascades.
- Optional: a minimum name length, plus a blocklist.

## Seed, tests, e2e
- `just seed` puts the four default names in family and adds a few public names (one of them private,
  one family member who joined the public), so the dev site shows every case.
- Go tests: the store table test above, plus route tests that check each row of "Where it applies" leaks
  nothing (a hidden sighting doesn't appear in Lately, the bell, a person page, a photo fetch or reports;
  a write to a hidden sighting is 403/404; the public stats leave family out).
- `e2e/visibility.mjs`: sign up family (with the code) and public (without one); check they can't see each
  other; family joins the public; check they see each other; public goes private; check they vanish but
  can still see the rest. Unique names per script (the scripts share a db).

## Suggested stack (one PR each, `wt` worktree, `gh stack`)
1. **Add groups and signup** — migration 013, `createUser` with group, code → group lookup, admin group
   override, invites with a group. Signup still needs a code for now.
2. **Filter reads by visibility** — the `Viewer`, the predicate, its table test, every read row above.
3. **Guard writes by visibility** — reactions and replies.
4. **Visibility settings and copy** — `/me/visibility`, `/settings` switches, admin picker, wording, seed.
5. **Open public signup** — rate limits, photo quota, admin remove, optional code on `/join`, e2e.

Steps 1–4 are safe to ship while signup is still code-only. Run `just check` (both sides from step 4 on)
and `just e2e` before calling each one done. Update `CLAUDE.md` (sign-in, Sightings, Lately, Prudle
marks, Photos) in the PR that changes each.
