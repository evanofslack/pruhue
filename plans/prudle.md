# Prudle, round two

Scoring, a December leaderboard, practice as finite rounds, a mobile crop and plainer wording. Planned
2026-11-29; December starts in two days.

## Decided

- The limit stays 6 guesses (at most 3 colors each). Spraying is fought in the score, not the rules: each
  wrong color costs points. No rule change, so nothing has to land before Dec 1.
- Scores are computed from stored guesses (`Replay` over `prudle_games`), so difficulty, scoring and the
  leaderboard can ship a few days into December and still score Dec 1 on.
- The mobile crop is Prudle only (tonight's December board and practice), never the sightings scene.
- Nights are Easy, Medium or Hard, worth 10, 20 or 30. Difficulty comes from an LLM reading the cause
  ("clue par"), with the lights-only par as the fallback and an admin override as the backstop.
- A night's difficulty and points show only once your game is over (won, lost or shown), never before: "Hard"
  would hint that the colors are rare.
- Getting it in one is a "Called it" badge plus 20% of the night's worth.
- The month ranks by total score, a missed night is 0.

## Why scoring has to carry it

14 colors, 3 new per guess: guesses 1–5 test the whole palette, so spraying wins every one-color night by
guess 6 and nearly every two-color one. Under the current rules spraying is the dominant strategy. Charging
wrong colors makes careful play pay; the 6-guess limit keeps careful play honest (one color at a time can run
out).

Ruled out: scoring by how unlikely your path of guesses was under random play. It ignores the cause (the whole
game), assumes all 14 colors equally likely (blue is on ~40% of December nights), scores luck the same as
skill, never charges a wrong color, and can't be explained to a player. Its good ideas are kept: rarer
answers are worth more (difficulty), and a bold right call earns a bonus (Called it).

## 1. Wording and the count (web only, small)

- Marks: ✓ Correct, ~ Close, ✗ Wrong. Shape carries the meaning (marks sit on colored swatches in a color game,
  and colorblind players need it); tints muted. Screen-reader words in `marksLabel` follow.
- Count as a range, words not `<`: `Colors: 1 to 3`, `Colors: 2 or 3`, `Colors: 2 ✓`. Work out the range
  from all turns (largest "more" + 1 to smallest "fewer" − 1, capped at `MAX_PICKS`) and show the number once
  it narrows to one, even with no guess of that size (today "More than 1, fewer than 3" never says 2).
  Display only; `countText` and `countWords` in `lib/prudle.ts`.

## 2. Mobile crop (Prudle only)

- Under `sm`, `PrudleBoard scene` shows the top of the scene only: the spire tip is at y=30, the crown's rings
  142–180, the lit setback to 192 (of 760), so crop to about 0–215 (~28%; 20% would cut the rings). ~175px
  tall on a 390px phone instead of ~617.
- When the game ends the scene opens to full height as the reveal.
- Sightings, `/`, `/night` and `/display` keep the whole scene. CLAUDE.md's "never cropped" rule gets the
  Prudle exception.

## 3. Difficulty

### Par

Par is how many wrong colors a player makes who guesses in some fixed order of colors until every answer color
is found. Pure, in `backend/prudle` (`Par(order, answer)`), pinned in `games.json`.

- **Lights par** (fallback): the order is how often each color has lit the tower on nights before Dec 1 of
  that year (ties in palette order), so a season's values never move. It prices rare colors, not clues.
  Across 2024–26's 93 December nights, size barely predicts it (mean par 4.9 / 4.1 / 5.0 for 1 / 2 / 3
  colors); rarity does.
- **Clue par** (the one used): the order is an LLM's ranking of the 14 colors for that night, given the cause
  and never the answer. Prices how much the clue gives away (an awareness ribbon color is rare but obvious),
  and isn't hindsight, since the model never sees the colors.
- Par is computed when scoring, from the stored ranking and the game's kept answer, so an admin correction of a
  night's colors needs no new ranking.

### Tiers

- Easy, Medium, Hard by par, with cutoffs set once so history splits into near thirds. Lights par gives 0–2 /
  3–5 / 6+ (28 / 32 / 33 December nights); clue par will run lower, so its cutoffs come from running it over
  history (the backfill below) before December's first score shows. Both cutoff sets live in `prudle`.
- Which par a night uses: admin override > clue par > lights par (no key, or the ranking failed).

### The ranker (`backend/clue`, new)

- Input per night: the cause, its `cause_url`'s host, the date (so Hanukkah or New Year's Eve read right), the
  palette (keys and labels), and past nights as examples of how the tower lights causes (the last year's lit
  nights, cause → colors, as a cached prefix). A cause the tower lit before shows up in the examples; that's
  fair, since the site's calendar shows past years to any player too.
- Never the night's own colors.
- Output: structured output (`output_config.format`, JSON schema), every palette key once, most likely first.
  Go checks it's a permutation of the 14 keys; one retry, then the night falls back to lights par.
- Go SDK `github.com/anthropics/anthropic-sdk-go/v2`, model `claude-opus-5-5` with low effort (a ranking, not
  a hard problem), server-side refusal fallback on. Key in `config` (`ANTHROPIC_API_KEY`); unset means no
  ranking (dev, tests, CI) and lights par everywhere.
- Runs as a loop in `serve` after each scrape run: rank any night with a cause and no ranking, a few at a time.
  The same loop is the backfill (every historical night in the practice pool and past Decembers). Each night
  ranked once and kept; it never re-ranks on its own.
- Stored in a new table (`clue_rankings`: date, cause, ranking json, model, created_at; new migration). A
  changed cause on the same date means a new ranking, while the night is still ahead.
- Metrics: ranked, failed, fell back.
- Cost: about 400 nights to backfill at a few thousand input tokens each (mostly the cached examples), then ~31
  a season plus the yearly schedule. A few dollars once, cents after; the backfill can go through the Batch API
  at half price.
- Tests use a fake ranker (an interface), never the network.
- Caveat: the model may have seen a published schedule in training. Unlikely for the current season and
  harmless for old ones (old nights only feed practice).

### Admin override

- `PUT /admin/prudle/difficulty/{date}` with a tier (or `null` to clear); beats both pars. For a giveaway or
  mispriced night.
- The admin night view shows lights par, clue par, the ranking, the tier and whether it's overridden.

### Hidden until the game is over

- `/me/prudle/{date}` returns the tier, worth and points only once the game is over, like the answer.
- `/prudle/{date}`'s family marks and the leaderboard show a night's tier and scores only once you've finished
  it (the lock tonight's family marks already have).
- Practice gets the tier with the round (past answers are public anyway) but shows it only on the result.
- Not in the public api; private routes stay out of `openapi.yaml`.

## 4. Scoring

Pure `Score(game, tier)` in `backend/prudle`, pinned in `testdata/games.json`; `lib/prudle.ts` mirrors it for
practice (as `guess()` mirrors `Guess`).

- A night is worth its tier: Easy 10, Medium 20, Hard 30.
- −2 for each wrong color, close ones included (a close color is still wrong; one rule reads easier).
- A win never scores under 1. A loss or "just show me" is 0.
- Called it (won on the first guess, so nothing wrong): a ★ badge and +20% of the worth (+2 / +4 / +6), whole
  numbers on every tier.
- On the result, with its working: `Hard night · 2 wrong −4 · 26 of 30`, or
  `Easy night · 10 of 10 · ★ Called it +2 = 12`.
- Examples: easy, right first time 12; easy, 2 wrong 6; hard, careful with 2 wrong 26; hard, sprayed with 9
  wrong 12.
- Scores use the answer the game kept at its first guess, so an admin correction later doesn't move them.

## 5. December leaderboard

- `GET /prudle/leaderboard?year=` (members): per person the total, nights played, wins, Called its, streak,
  per-night scores and tiers. Locked per night as in "Hidden until the game is over".
- Month total with what was possible so far: `Mom 412 of 610`.
- Ties go to fewer wrong colors, then more Called its.
- After a game: tonight's family scores and your rank so far, on the result.
- In the December Prudle card on `/`: the top of the board plus you. A full view: on a phone a ranked list,
  tap a person for their nights; on a computer a people × nights grid. Names link to `/person?id=`, which
  also shows that person's December score.

## 6. Practice rounds

- A round is 5 nights ramped by size (1, 1, 2, 2, 3 colors), scored with the same `Score` and tiers, out of the
  round's most. Replaces the Easy start / Random toggle and the `done` ramp in `lib/practice.ts`. Skip goes
  away inside a round; Show me is 0.
- Same nights for everyone: the server deals a round the first time anyone reaches it and keeps its dates
  (`practice_rounds`, new migration), so Round 7 is the same five nights for all. The pool logic (`pool`,
  `sameCause`) moves to Go.
- A round dealt before the 31 Nights list is out could hold a cause December then lists: check `sameCause`
  again when a round is played and swap that night for another of its size.
- Signed in: guesses are posted per night, the server replays and scores them (past answers are public, so no
  cheating to guard). Signed out: kept in localStorage, with a nudge to sign in to keep them.
- History on `/prudle` under the board, "Your rounds": `Round 3 · 112 of 150 · 2nd of 4`; tap for each night's
  points beside everyone else's. Rounds played also on `/person?id=`.

## Order (a `gh stack`)

1. Wording and the count range.
2. Mobile crop + CLAUDE.md.
3. Lights par, tiers, `Score` (Go + TS, `games.json`), on the result; admin override.
4. Clue ranker, `clue_rankings`, backfill, clue-par cutoffs from history.
5. December leaderboard.
6. Practice rounds.

Steps 3–5 should land early in December: scores fill in for nights already played, but a night's tier should
be fixed before anyone sees its points, so the ranker (4) runs before the first result shows a score, or the
first nights keep lights par.
