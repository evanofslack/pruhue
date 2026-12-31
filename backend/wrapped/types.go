package wrapped

import "github.com/evanofslack/pruhue/schedule"

// Wrapped is one person's December. A part that isn't there has nothing
// true and kind to say, and its slide is skipped.
type Wrapped struct {
	Year   int     `json:"year"`
	Month  *Month  `json:"month,omitempty"`
	Prudle *Prudle `json:"prudle,omitempty"`
	Colors *Colors `json:"colors,omitempty"`
	Best   *Best   `json:"best,omitempty"`
	Hour   *Hour   `json:"hour,omitempty"`
	Badges Badges  `json:"badges"`
	// Interactions isn't there in a year kept before it was counted, either.
	Interactions *Interactions `json:"interactions,omitempty"`
	Summary      Summary       `json:"summary"`
}

// Compare is how you stand against everyone with the same stat, never naming
// anyone and never unkind: there's none when there's nothing good to say.
type Compare struct {
	Stat string `json:"stat" tstype:"'nights' | 'streak' | 'photos' | 'notes' | 'reactions_given' | 'reactions_received' | 'points' | 'called_its' | 'fewest_wrong'"`
	// Kind: "percentile" (Value is how many percent you beat), "rank" (Value is
	// 1–3), "average" (you're better than Average) or "month" (you have more
	// than half of it).
	Kind    string  `json:"kind" tstype:"'percentile' | 'rank' | 'average' | 'month'"`
	Value   int     `json:"value"`
	Tied    bool    `json:"tied"`
	Average float64 `json:"average"`
	Mine    float64 `json:"mine"`
}

// Month is the nights you saw.
type Month struct {
	Seen    int          `json:"seen"`
	Of      int          `json:"of"`
	Streak  int          `json:"streak"` // the longest run of nights
	Nights  []MonthNight `json:"nights"` // every night, in order
	Compare *Compare     `json:"compare,omitempty"`
}

// MonthNight is one night; it has its colors only if you saw it.
type MonthNight struct {
	Date   schedule.Date       `json:"date"`
	Seen   bool                `json:"seen"`
	Colors []schedule.ColorKey `json:"colors"`
}

// Place is a place in the top three of the leaderboard as you see it.
type Place struct {
	Rank int  `json:"rank"`
	Tied bool `json:"tied"`
}

// Prudle is your games.
type Prudle struct {
	Points    int           `json:"points"`
	Place     *Place        `json:"place,omitempty"` // only a top three, and never last
	Games     int           `json:"games"`
	Wins      int           `json:"wins"`
	CalledIts int           `json:"called_its"`
	Nights    []PrudleNight `json:"nights"`
	Nemesis   *Nemesis      `json:"nemesis,omitempty"`
	Compare   *Compare      `json:"compare,omitempty"`
}

// PrudleNight is one game: each color you guessed once, with its best mark.
type PrudleNight struct {
	Date  schedule.Date `json:"date"`
	Won   bool          `json:"won"`
	Lamps []Lamp        `json:"lamps"` // on, then close, then off
}

// Lamp is a guessed color and how it was marked.
type Lamp struct {
	Key  schedule.ColorKey `json:"key"`
	Mark string            `json:"mark" tstype:"'hit' | 'close' | 'miss'"`
}

// Nemesis is the color you kept guessing wrong.
type Nemesis struct {
	Color schedule.ColorKey `json:"color"`
	Times int               `json:"times"`
	// Never is whether it wasn't on in any night you played.
	Never bool `json:"never"`
}

// Colors is what you saw most, and what few others did.
type Colors struct {
	Top    schedule.ColorKey   `json:"top"`
	Nights int                 `json:"nights"` // how many you saw it on
	Of     int                 `json:"of"`     // how many it was on
	Three  []schedule.ColorKey `json:"three"`  // your top three, or fewer
	All    []schedule.ColorKey `json:"all"`    // every color you saw, most seen first
	Rarest *Rarest             `json:"rarest,omitempty"`
}

// Rarest is the color you saw that the fewest people did, at most a third of
// those who watched.
type Rarest struct {
	Color  schedule.ColorKey `json:"color"`
	People int               `json:"people"` // with you
}

// Best is your top night. Its note and photo aren't here: they're read as they
// are now, so one that's taken down is gone.
type Best struct {
	Date   schedule.Date       `json:"date"`
	Colors []schedule.ColorKey `json:"colors"`
	Cause  string              `json:"cause"`
	Rating float64             `json:"rating"` // 0 for none
	Critic string              `json:"critic" tstype:"'' | 'generous' | 'tough'"`
}

// Hour is when you looked, from sightings logged on the night itself. Minutes
// count from noon in Boston: 300 is 5pm, 720 midnight.
type Hour struct {
	Hour     int   `json:"hour"` // of the day, 0–23
	Minutes  []int `json:"minutes"`
	LightsOn int   `json:"lights_on"`
	Earliest int   `json:"earliest"`
	Latest   int   `json:"latest"`
}

// Badges is what you earned out of Total.
type Badges struct {
	Earned  []Badge  `json:"earned"`
	Total   int      `json:"total"`
	Compare *Compare `json:"compare,omitempty"` // photos, notes or reactions
}

// Badge is one you earned; Count is its number (nights, notes, …), 0 for none.
type Badge struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

// Interactions is the reactions and replies between you and everyone else;
// yours on your own nights don't count.
type Interactions struct {
	ReactionsGot   int      `json:"reactions_got"`
	ReactionsGiven int      `json:"reactions_given"`
	RepliesGot     int      `json:"replies_got"`
	RepliesGiven   int      `json:"replies_given"`
	Compare        *Compare `json:"compare,omitempty"` // reactions
}

// Summary is the last slide's and the shared words'.
type Summary struct {
	Seen      int                 `json:"seen"`
	Of        int                 `json:"of"`
	Colors    []schedule.ColorKey `json:"colors"`
	Average   float64             `json:"average"` // stars, 0 for none
	Played    bool                `json:"played"`
	Points    int                 `json:"points"`
	Place     *Place              `json:"place,omitempty"`
	BestBadge string              `json:"best_badge"` // "" for none
}
