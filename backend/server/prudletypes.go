package server

import (
	"github.com/evanofslack/pruhue/schedule"
)

// Bodies for Prudle, December's game (backend/prudle). Signed in only; not in
// the public spec.

// PrudleResult is how one of your nights went.
type PrudleResult struct {
	Date schedule.Date `json:"date"`
	// Status is "playing", "won", "lost" or "passed" ("just show me").
	Status string `json:"status"`
	Turns  int    `json:"turns"`
}

// PrudleSummary is GET /api/v1/me/prudle: whether you play tonight, and
// your December so far.
type PrudleSummary struct {
	Tonight schedule.Date `json:"tonight"`
	// Season is whether tonight is in December, when Prudle runs.
	Season bool `json:"season"`
	// Playable is whether tonight has a Prudle: in season and listed with a
	// cause and colors.
	Playable bool `json:"playable"`
	// Off is whether you turned Prudle off and see every color.
	Off bool `json:"off"`
	// Done is whether tonight's game is over (won, lost or passed).
	Done bool `json:"done"`
	// Games are this December's, oldest first.
	Games  []PrudleResult `json:"games"`
	Won    int            `json:"won"`
	Streak int            `json:"streak"` // nights won in a row, through tonight or last night
}

// PrudlePick is one color of a guess and what it was: "hit", "close" or "miss".
type PrudlePick struct {
	Key     schedule.ColorKey `json:"key"`
	Mark    string            `json:"mark"`
	Carried bool              `json:"carried,omitempty"` // found on before this guess
}

// PrudleTurn is one guess: the whole set (colors already found first), its
// size and the count: "fewer", "more" or "exact".
type PrudleTurn struct {
	Picks []PrudlePick `json:"picks"`
	Size  int          `json:"size"`
	Count string       `json:"count"`
}

// PrudleState is GET /api/v1/me/prudle/{date}: your game of a night. The
// answer only comes once the game is over or the night is past.
type PrudleState struct {
	Date     schedule.Date       `json:"date"`
	Cause    string              `json:"cause"`
	Tries    int                 `json:"tries"`     // guesses allowed; the last wrong one loses
	MaxPicks int                 `json:"max_picks"` // the most colors in one guess
	Status   string              `json:"status"`
	CanPlay  bool                `json:"can_play"` // tonight, and not over
	Turns    []PrudleTurn        `json:"turns"`
	Found    []schedule.ColorKey `json:"found"`
	// Out are the colors guessed and not on, with their mark.
	Out    []PrudlePick        `json:"out"`
	Answer []schedule.ColorKey `json:"answer,omitempty"`
	// Score is the night's difficulty and your points, only once the game is
	// over (like the answer): a tier would hint at the colors.
	Score *PrudleScore `json:"score,omitempty"`
}

// PrudleScore is a game's points with their working: the night's worth, less
// 2 for each wrong color, at least 1 for a win, plus Called it's bonus. A loss
// or "just show me" is 0.
type PrudleScore struct {
	Tier     string `json:"tier"` // "easy", "medium" or "hard"
	Worth    int    `json:"worth"`
	Wrong    int    `json:"wrong"` // wrong colors, close ones included
	CalledIt bool   `json:"called_it"`
	Bonus    int    `json:"bonus"`
	Points   int    `json:"points"`
}

// PrudleGuess is POST /api/v1/me/prudle/{date}/guesses: the new colors of a
// guess (the ones already found ride along on their own).
type PrudleGuess struct {
	Colors []schedule.ColorKey `json:"colors"`
}

// PrudleGameBody is PUT /api/v1/me/prudle/{date}: tonight's game as played
// signed out in the browser, sent on sign-in. The server replays it on its own
// answer; a game already kept stands.
type PrudleGameBody struct {
	Guesses [][]schedule.ColorKey `json:"guesses"`
	Shown   bool                  `json:"shown"` // "Just show me"
}

// PrudleSettings is PUT /api/v1/me/prudle/settings.
type PrudleSettings struct {
	Off bool `json:"off"`
}

// PrudleRow is one guess, good news first: its marks (for sharing, which
// names no colors), the same picks with their colors (for drawing it; sent
// only once the night is open to you, so you know the answer), and the count.
type PrudleRow struct {
	Marks []string     `json:"marks"`
	Picks []PrudlePick `json:"picks"`
	Size  int          `json:"size"`
	Count string       `json:"count"`
}

// PrudlePlayer is someone's finished game of a night.
type PrudlePlayer struct {
	UserID   int64       `json:"user_id"`
	Name     string      `json:"name"`
	Mine     bool        `json:"mine"`
	Status   string      `json:"status"`
	Rows     []PrudleRow `json:"rows"`
	Points   int         `json:"points"`
	CalledIt bool        `json:"called_it"`
}

// PrudleNight is GET /api/v1/prudle/{date}: how everyone did. Locked (and
// empty) until your own game of the night is over, or the night is past.
type PrudleNight struct {
	Date    schedule.Date  `json:"date"`
	Locked  bool           `json:"locked"`
	Players []PrudlePlayer `json:"players"`
	// Tier and Worth are the night's, once unlocked.
	Tier  string `json:"tier,omitempty"`
	Worth int    `json:"worth,omitempty"`
}

// AdminPrudleNight is a December night's difficulty: its lights par, the tier
// it plays at, and where that comes from: "override" or "lights".
type AdminPrudleNight struct {
	Date     schedule.Date       `json:"date"`
	Cause    string              `json:"cause"`
	CauseURL string              `json:"cause_url,omitempty"`
	Colors   []schedule.ColorKey `json:"colors"` // the answer
	// LightsTier and ClueTier are each par's own tier; Tier is what the night
	// plays at (prudle.TierRuleFrom says how they make it).
	LightsPar  int    `json:"lights_par"`
	LightsTier string `json:"lights_tier"`
	// CluePar is from a clue ranking made before anyone finished the night;
	// Ranking and Model are the ranking shown (backend/clue).
	CluePar  *int                `json:"clue_par,omitempty"`
	ClueTier string              `json:"clue_tier,omitempty"`
	Ranking  []schedule.ColorKey `json:"ranking,omitempty"`
	Model    string              `json:"model,omitempty"`
	Late     bool                `json:"late,omitempty"`   // ranked only after the night's first game ended
	Failed   bool                `json:"failed,omitempty"` // the ranker gave up on it
	Tier     string              `json:"tier"`
	Source   string              `json:"source"`             // "override", "combined", "clue" or "lights"
	Override string              `json:"override,omitempty"` // the admin's tier, if set
	Auto     string              `json:"auto"`               // the tier without it
}

// AdminPrudle is GET /api/v1/admin/prudle?year=: a December's nights.
type AdminPrudle struct {
	Year   int                `json:"year"`
	Nights []AdminPrudleNight `json:"nights"`
}

// PrudleDifficultyBody is PUT /api/v1/admin/prudle/difficulty/{date}: a tier,
// or null to go back to the pars.
type PrudleDifficultyBody struct {
	Tier *string `json:"tier"`
}

// PrudleLeaderboard is GET /api/v1/prudle/leaderboard?year=: a December's
// standings. Nights and points come only for nights open to you: past ones,
// and tonight once your game of it is over.
type PrudleLeaderboard struct {
	Year     int                `json:"year"`
	Tonight  schedule.Date      `json:"tonight"`
	Nights   []PrudleBoardNight `json:"nights"`   // the Prudle nights counted so far, oldest first
	Possible int                `json:"possible"` // their worth summed
	People   []PrudleStanding   `json:"people"`   // best first
}

// PrudleBoardNight is a counted night and what it was worth.
type PrudleBoardNight struct {
	Date  schedule.Date `json:"date"`
	Tier  string        `json:"tier"`
	Worth int           `json:"worth"`
}

// PrudleStanding is one person's December: everyone who played a counted night.
// Ties go to fewer wrong colors, then more Called its; level people share a rank.
type PrudleStanding struct {
	UserID    int64             `json:"user_id"`
	Name      string            `json:"name"`
	Mine      bool              `json:"mine"`
	Rank      int               `json:"rank"`
	Total     int               `json:"total"`
	Possible  int               `json:"possible"`
	Played    int               `json:"played"`
	Wins      int               `json:"wins"`
	CalledIts int               `json:"called_its"`
	Wrong     int               `json:"wrong"` // wrong colors, the first tie-break
	Streak    int               `json:"streak"`
	Nights    []PrudleBoardGame `json:"nights"` // the nights played, oldest first; a missed one is 0
}

// PrudleBoardGame is how one counted night went for someone, without colors.
type PrudleBoardGame struct {
	Date     schedule.Date `json:"date"`
	Tier     string        `json:"tier"`
	Status   string        `json:"status"` // "won", "lost" or "passed"
	Turns    int           `json:"turns"`
	Points   int           `json:"points"`
	CalledIt bool          `json:"called_it"`
}

// PracticeRound is GET /api/v1/prudle/practice/rounds/{round}: a practice
// round's past nights, colors and all (past answers are public). Five, or four
// while one rests until January.
type PracticeRound struct {
	Round    int             `json:"round"`
	Possible int             `json:"possible"` // the most its nights are worth
	Nights   []PracticeNight `json:"nights"`
}

// PracticeRounds is GET /api/v1/prudle/practice/rounds: every round that
// plays now, rounds you've started first, then ones you haven't played
// (easiest first), then the ones you've finished.
type PracticeRounds struct {
	Rounds []PracticeRoundCard `json:"rounds"`
}

// PracticeRoundCard is a round in the list: its dates and nights' tiers, how
// everyone you see did, and, signed in, how you did.
type PracticeRoundCard struct {
	Round    int                 `json:"round"`
	From     schedule.Date       `json:"from"`
	To       schedule.Date       `json:"to"`
	Nights   []PracticeNightTier `json:"nights"`
	Possible int                 `json:"possible"`
	Finished int                 `json:"finished"` // people who finished it
	Average  int                 `json:"average"`  // their points, rounded
	Best     int                 `json:"best"`
	Played   int                 `json:"played"` // yours: nights played of those shown
	Points   int                 `json:"points"` // yours so far
	Rank     int                 `json:"rank,omitempty"`
}

// PracticeNightTier is a night in the list, without its cause or colors.
type PracticeNightTier struct {
	Slot  int           `json:"slot"`
	Date  schedule.Date `json:"date"`
	Tier  string        `json:"tier"`
	Worth int           `json:"worth"`
}

// PracticeNight is one night of a round. The page shows its tier only on the result.
type PracticeNight struct {
	Slot   int                 `json:"slot"`
	Date   schedule.Date       `json:"date"`
	Cause  string              `json:"cause"`
	Colors []schedule.ColorKey `json:"colors"`
	Tier   string              `json:"tier"`
	Worth  int                 `json:"worth"`
}

// PracticeGameBody is PUT /api/v1/me/prudle/practice/{round}/{slot}: a
// finished game, sent whole. The server replays it; the first one kept stands.
type PracticeGameBody struct {
	Date    schedule.Date         `json:"date"` // the night played, as a check
	Guesses [][]schedule.ColorKey `json:"guesses"`
	Shown   bool                  `json:"shown"` // "Show me": 0 points
}

// PracticeSlotResult is how one night of a round went.
type PracticeSlotResult struct {
	Slot     int           `json:"slot"`
	Date     schedule.Date `json:"date"`
	Tier     string        `json:"tier"`
	Worth    int           `json:"worth"`
	Status   string        `json:"status"` // "won", "lost" or "passed"
	Turns    int           `json:"turns"`
	Points   int           `json:"points"`
	CalledIt bool          `json:"called_it"`
	Rows     []PrudleRow   `json:"rows"` // the guesses, colors and all (past answers are public)
}

// PracticeRoundResult is one of your rounds: its points so far, and once
// finished your place among everyone who finished it.
type PracticeRoundResult struct {
	Round    int                  `json:"round"`
	Points   int                  `json:"points"`
	Possible int                  `json:"possible"` // the worth of the nights played
	Rank     int                  `json:"rank,omitempty"`
	Players  int                  `json:"players,omitempty"`
	Done     bool                 `json:"done"`   // every night shown played
	Nights   []PracticeSlotResult `json:"nights"` // by slot
}

// PracticeSummary is GET /api/v1/me/prudle/practice (and the answer to a
// PUT): your rounds, newest first, the round to play (the list's first you
// haven't finished, 0 for none), how many you haven't finished and your points.
type PracticeSummary struct {
	Next   int                   `json:"next"`
	Left   int                   `json:"left"`
	Total  int                   `json:"total"`
	Rounds []PracticeRoundResult `json:"rounds"`
}

// PracticePlayer is someone's finished round.
type PracticePlayer struct {
	UserID   int64                `json:"user_id"`
	Name     string               `json:"name"`
	Mine     bool                 `json:"mine"`
	Rank     int                  `json:"rank"`
	Points   int                  `json:"points"`
	Possible int                  `json:"possible"`
	Nights   []PracticeSlotResult `json:"nights"`
}

// PracticeResults is GET /api/v1/prudle/practice/rounds/{round}/results:
// everyone who finished a round, best first. Locked until you've finished it.
type PracticeResults struct {
	Round   int              `json:"round"`
	Locked  bool             `json:"locked"`
	Players []PracticePlayer `json:"players"`
}
