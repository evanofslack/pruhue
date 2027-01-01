// Package wrapped works out Pruhue Wrapped: each person's 31 Nights as a short
// story. It's pure: Build takes a season's plain facts and returns everyone's.
//
// Its one rule of manners is that a comparison is true and kind or it isn't
// made: never a bottom rank, never "below average", nobody named.
package wrapped

import (
	"cmp"
	"slices"
	"time"

	"github.com/evanofslack/pruhue/prudle"
	"github.com/evanofslack/pruhue/schedule"
)

const (
	// crowd is how many people a percentile needs.
	crowd = 10
	// minRated is how many rated nights an average needs, and minCritics how
	// many people with one before anyone is the most generous.
	minRated, minCritics = 3, 3
	minNemesis           = 3
	minHours             = 3
)

// Night is one night of the season, as the site shows it.
type Night struct {
	Date     schedule.Date
	Colors   []schedule.ColorKey
	Cause    string
	LightsOn time.Time
	Prudle   bool // there's a game that night
}

// Sighting is a night someone logged.
type Sighting struct {
	UserID    int64
	Date      schedule.Date
	HalfStars int // 0 for none
	Note      bool
	Photo     bool
	CreatedAt time.Time
}

// Game is a finished Prudle.
type Game struct {
	UserID int64
	Date   schedule.Date
	Tier   prudle.Tier
	Game   prudle.Game
	Passed bool // "just show me"
}

// Reaction is one emoji from By on Owner's sighting of Date.
type Reaction struct {
	Owner int64
	Date  schedule.Date
	By    int64
}

// Comment is a reply from By under Owner's sighting of Date.
type Comment struct {
	Owner    int64
	Date     schedule.Date
	By       int64
	Mentions bool
}

// Season is everything Build needs.
type Season struct {
	Year int
	// Nights is every night of the season in order; Through is the last one to
	// count (the season's last, or earlier in a preview).
	Nights    []Night
	Through   schedule.Date
	Sightings []Sighting
	Games     []Game
	Reactions []Reaction
	Comments  []Comment
	// Accepted is who had a color report accepted.
	Accepted []int64
	// Places is each player's place on the leaderboard as they see it.
	Places map[int64]Standing
}

// Standing is a place on a leaderboard: how many share it, and how many are
// below it.
type Standing struct{ Rank, Level, Below int }

// spectrum is the order colors sit in, for ties.
var spectrum = []schedule.ColorKey{
	schedule.Red, schedule.Maroon, schedule.Orange, schedule.Gold, schedule.Yellow, schedule.Green, schedule.Teal,
	schedule.Blue, schedule.Purple, schedule.Pink, schedule.White, schedule.Silver, schedule.Black, schedule.Rainbow,
}

// person is one person's facts, gathered.
type person struct {
	id        int64
	sightings []Sighting // by date
	games     []Game     // by date
	colors    map[schedule.ColorKey]int
	streak    int
	notes     int
	photos    int
	rated     int
	stars     int // half stars, summed
	given     int
	received  int
	mostOnOne int
	replies   int // all they wrote, under their own nights too
	wrote     int // replies under others' nights
	answered  int // replies others wrote under theirs
	mentioned bool
	accepted  bool
	points    int
	wins      int
	calledIts int
	wrong     int
}

func (p *person) average() float64 { return float64(p.stars) / float64(p.rated) / 2 }

// crew is everyone, with what's counted across them.
type crew struct {
	season    Season
	nights    map[schedule.Date]Night
	people    map[int64]*person
	watchers  map[schedule.Date]int     // who saw each night
	sightings map[schedule.ColorKey]int // of each color, by everyone
	saw       map[schedule.ColorKey]int // people who saw each color
	so        int                       // nights so far
}

// Build is everyone's Wrapped: whoever logged a sighting or finished a game.
func Build(s Season) map[int64]Wrapped {
	c := gather(s)
	earned := c.badges()
	holders := map[string]int{}
	for _, bs := range earned {
		for _, b := range bs {
			holders[b.Key]++
		}
	}
	out := map[int64]Wrapped{}
	for id, p := range c.people {
		w := Wrapped{Year: s.Year, Month: c.month(p), Prudle: c.prudle(p), Colors: c.colors(p), Best: c.best(p), Hour: c.hour(p),
			Interactions: c.interactions(p)}
		w.Badges = Badges{Earned: earned[id], Total: len(Keys), Compare: c.social(p)}
		w.Summary = Summary{Seen: len(p.sightings), Of: len(s.Nights), Colors: []schedule.ColorKey{},
			BestBadge: best(earned[id], holders, len(c.people))}
		if w.Colors != nil {
			w.Summary.Colors = w.Colors.Three
		}
		if p.rated > 0 {
			w.Summary.Average = p.average()
		}
		if w.Prudle != nil {
			w.Summary.Played, w.Summary.Points, w.Summary.Place = true, w.Prudle.Points, w.Prudle.Place
		}
		out[id] = w
	}
	return out
}

func gather(s Season) *crew {
	c := &crew{season: s, nights: map[schedule.Date]Night{}, people: map[int64]*person{},
		watchers: map[schedule.Date]int{}, sightings: map[schedule.ColorKey]int{}, saw: map[schedule.ColorKey]int{}}
	for _, n := range s.Nights {
		if n.Date <= s.Through {
			c.nights[n.Date] = n
			c.so++
		}
	}
	of := func(id int64) *person {
		if c.people[id] == nil {
			c.people[id] = &person{id: id, colors: map[schedule.ColorKey]int{}}
		}
		return c.people[id]
	}
	for _, x := range s.Sightings {
		n, ok := c.nights[x.Date]
		if !ok {
			continue
		}
		p := of(x.UserID)
		p.sightings = append(p.sightings, x)
		c.watchers[x.Date]++
		for i, k := range n.Colors {
			if !slices.Contains(n.Colors[:i], k) {
				p.colors[k]++
				c.sightings[k]++
			}
		}
		if x.Note {
			p.notes++
		}
		if x.Photo {
			p.photos++
		}
		if x.HalfStars > 0 {
			p.rated++
			p.stars += x.HalfStars
		}
	}
	for _, g := range s.Games {
		if _, ok := c.nights[g.Date]; !ok {
			continue
		}
		p := of(g.UserID)
		p.games = append(p.games, g)
		sc := prudle.Score(g.Game, g.Tier)
		p.points += sc.Total
		p.wrong += sc.Wrong
		if g.Game.Won {
			p.wins++
		}
		if sc.CalledIt {
			p.calledIts++
		}
	}
	// someone who only reacted or replied has no Wrapped, so what they did
	// counts for the ones they did it to, not for them
	onOne := map[int64]map[schedule.Date]int{}
	for _, r := range s.Reactions {
		if _, ok := c.nights[r.Date]; !ok || r.By == r.Owner {
			continue
		}
		if p := c.people[r.By]; p != nil {
			p.given++
		}
		if p := c.people[r.Owner]; p != nil {
			p.received++
			if onOne[r.Owner] == nil {
				onOne[r.Owner] = map[schedule.Date]int{}
			}
			onOne[r.Owner][r.Date]++
			p.mostOnOne = max(p.mostOnOne, onOne[r.Owner][r.Date])
		}
	}
	for _, m := range s.Comments {
		if p := c.people[m.By]; p != nil {
			p.replies++
			p.mentioned = p.mentioned || m.Mentions
		}
		if _, ok := c.nights[m.Date]; !ok || m.By == m.Owner {
			continue
		}
		if p := c.people[m.By]; p != nil {
			p.wrote++
		}
		if p := c.people[m.Owner]; p != nil {
			p.answered++
		}
	}
	for _, id := range s.Accepted {
		if p := c.people[id]; p != nil {
			p.accepted = true
		}
	}
	for _, p := range c.people {
		slices.SortFunc(p.sightings, func(a, b Sighting) int { return cmp.Compare(a.Date, b.Date) })
		slices.SortFunc(p.games, func(a, b Game) int { return cmp.Compare(a.Date, b.Date) })
		var ds []schedule.Date
		for _, x := range p.sightings {
			ds = append(ds, x.Date)
		}
		p.streak = longest(ds)
		for k := range p.colors {
			c.saw[k]++
		}
	}
	return c
}

// longest is the longest run of consecutive dates (sorted, no repeats).
func longest(ds []schedule.Date) int {
	best, run := 0, 0
	for i, d := range ds {
		if i > 0 && ds[i-1].AddDays(1) == d {
			run++
		} else {
			run = 1
		}
		best = max(best, run)
	}
	return best
}

// compare is the first true and kind thing to say about a stat: a percentile
// in a crowd, a top three place, or better than average. of gives each
// person's number and whether they have the stat at all. low is a stat where
// less is better.
func (c *crew) compare(p *person, stat string, low bool, of func(*person) (float64, bool)) *Compare {
	mine, ok := of(p)
	if !ok {
		return nil
	}
	n, better, worse, sum := 0, 0, 0, 0.0
	for _, q := range c.people {
		v, ok := of(q)
		if !ok {
			continue
		}
		n++
		sum += v
		switch {
		case v == mine:
		case (v > mine) != low:
			better++
		default:
			worse++
		}
	}
	out := &Compare{Stat: stat, Mine: mine}
	if n >= crowd && 100*worse/n >= 50 {
		out.Kind, out.Value = "percentile", 100*worse/n
		return out
	}
	// the top three, but never the bottom of a few; the only one with any has
	// the most
	if better < 3 && (worse > 0 || (n == 1 && !low)) {
		out.Kind, out.Value, out.Tied = "rank", better+1, n-better-worse > 1
		return out
	}
	avg := sum / float64(n)
	if mine != avg && (mine > avg) != low {
		out.Kind, out.Average = "average", avg
		return out
	}
	return nil
}

// count is a stat you have once it's over zero.
func count(f func(*person) int) func(*person) (float64, bool) {
	return func(p *person) (float64, bool) { n := f(p); return float64(n), n > 0 }
}

func first(cs ...*Compare) *Compare {
	for _, c := range cs {
		if c != nil {
			return c
		}
	}
	return nil
}

func (c *crew) month(p *person) *Month {
	if len(p.sightings) == 0 {
		return nil
	}
	m := &Month{Seen: len(p.sightings), Of: len(c.season.Nights), Streak: p.streak}
	seen := map[schedule.Date]bool{}
	for _, x := range p.sightings {
		seen[x.Date] = true
	}
	for _, n := range c.season.Nights {
		mn := MonthNight{Date: n.Date, Seen: seen[n.Date], Colors: []schedule.ColorKey{}}
		if mn.Seen {
			mn.Colors = n.Colors
		}
		m.Nights = append(m.Nights, mn)
	}
	var half *Compare
	if 2*m.Seen > m.Of {
		half = &Compare{Stat: "nights", Kind: "month", Mine: float64(m.Seen)}
	}
	streak := func() *Compare {
		if p.streak < 2 {
			return nil // one night is no streak
		}
		return c.compare(p, "streak", false, count(func(p *person) int { return p.streak }))
	}
	m.Compare = first(c.compare(p, "nights", false, count(func(p *person) int { return len(p.sightings) })), half, streak())
	return m
}

var markOrder = []prudle.Mark{prudle.Hit, prudle.Close, prudle.Miss}

func (c *crew) prudle(p *person) *Prudle {
	if len(p.games) == 0 {
		return nil
	}
	out := &Prudle{Points: p.points, Games: len(p.games), Wins: p.wins, CalledIts: p.calledIts}
	if s, ok := c.season.Places[p.id]; ok && s.Rank <= 3 && s.Below > 0 {
		out.Place = &Place{Rank: s.Rank, Tied: s.Level > 1}
	}
	wrong := map[schedule.ColorKey]int{}
	last := map[schedule.ColorKey]int{} // when each was last guessed wrong
	on := map[schedule.ColorKey]bool{}
	i := 0
	for _, g := range p.games {
		marks := map[schedule.ColorKey]prudle.Mark{}
		var keys []schedule.ColorKey
		for _, t := range g.Game.Turns {
			for _, pk := range t.Picks {
				was, ok := marks[pk.Key]
				if !ok {
					keys = append(keys, pk.Key)
				}
				if !ok || slices.Index(markOrder, pk.Mark) < slices.Index(markOrder, was) {
					marks[pk.Key] = pk.Mark
				}
				if pk.Mark != prudle.Hit {
					i++
					wrong[pk.Key]++
					last[pk.Key] = i
				}
			}
		}
		slices.SortStableFunc(keys, func(a, b schedule.ColorKey) int {
			return slices.Index(markOrder, marks[a]) - slices.Index(markOrder, marks[b])
		})
		n := PrudleNight{Date: g.Date, Won: g.Game.Won, Lamps: []Lamp{}}
		for _, k := range keys {
			n.Lamps = append(n.Lamps, Lamp{Key: k, Mark: string(marks[k])})
		}
		out.Nights = append(out.Nights, n)
		for _, k := range g.Game.Answer {
			on[k] = true
		}
	}
	for k, n := range wrong {
		if n < minNemesis {
			continue
		}
		if b := out.Nemesis; b == nil || n > b.Times || (n == b.Times && last[k] > last[b.Color]) {
			out.Nemesis = &Nemesis{Color: k, Times: n, Never: !on[k]}
		}
	}
	played := func(p *person) (float64, bool) { // enough games for few wrong colors to mean something
		return float64(p.wrong), 2*len(p.games) > c.so
	}
	// your place already says how your points stand
	var points *Compare
	if out.Place == nil {
		points = c.compare(p, "points", false, count(func(p *person) int { return p.points }))
		if points != nil && points.Kind == "rank" {
			points = nil // everyone's rank could disagree with the board you see
		}
	}
	out.Compare = first(c.compare(p, "called_its", false, count(func(p *person) int { return p.calledIts })), points,
		c.compare(p, "fewest_wrong", true, played))
	return out
}

func (c *crew) colors(p *person) *Colors {
	if len(p.colors) == 0 {
		return nil
	}
	keys := make([]schedule.ColorKey, 0, len(p.colors))
	for k := range p.colors {
		keys = append(keys, k)
	}
	// most seen first, a tie to the rarer color
	slices.SortFunc(keys, func(a, b schedule.ColorKey) int {
		return cmp.Or(p.colors[b]-p.colors[a], c.sightings[a]-c.sightings[b],
			slices.Index(spectrum, a)-slices.Index(spectrum, b))
	})
	out := &Colors{Top: keys[0], Nights: p.colors[keys[0]], Three: slices.Clone(keys[:min(3, len(keys))]), All: keys}
	for _, n := range c.nights {
		if slices.Contains(n.Colors, out.Top) {
			out.Of++
		}
	}
	watchers := 0
	for _, q := range c.people {
		if len(q.sightings) > 0 {
			watchers++
		}
	}
	rare := slices.MinFunc(keys, func(a, b schedule.ColorKey) int {
		return cmp.Or(c.saw[a]-c.saw[b], c.sightings[a]-c.sightings[b], slices.Index(spectrum, a)-slices.Index(spectrum, b))
	})
	if 3*c.saw[rare] <= watchers { // a color many saw is no catch
		out.Rarest = &Rarest{Color: rare, People: c.saw[rare]}
	}
	return out
}

func (c *crew) best(p *person) *Best {
	var top *Sighting
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	for i := range p.sightings {
		x := &p.sightings[i]
		if x.HalfStars == 0 && !x.Note && !x.Photo {
			continue
		}
		// in date order, so level goes to the later
		if top == nil || cmp.Or(x.HalfStars-top.HalfStars, b2i(x.Photo)-b2i(top.Photo), b2i(x.Note)-b2i(top.Note)) >= 0 {
			top = x
		}
	}
	if top == nil {
		return nil
	}
	n := c.nights[top.Date]
	out := &Best{Date: top.Date, Colors: n.Colors, Cause: n.Cause, Rating: float64(top.HalfStars) / 2}
	generous, tough := c.critics()
	switch {
	case slices.Contains(generous, p.id):
		out.Critic = "generous"
	case slices.Contains(tough, p.id):
		out.Critic = "tough"
	}
	return out
}

// critics are whoever gives the most and the fewest stars on average, among
// enough people who rated enough nights. Nobody when they all agree.
func (c *crew) critics() (generous, tough []int64) {
	var rs []*person
	for _, p := range c.people {
		if p.rated >= minRated {
			rs = append(rs, p)
		}
	}
	if len(rs) < minCritics {
		return nil, nil
	}
	byAverage := func(a, b *person) int { return cmp.Compare(a.average(), b.average()) }
	hi, lo := slices.MaxFunc(rs, byAverage).average(), slices.MinFunc(rs, byAverage).average()
	if hi == lo {
		return nil, nil
	}
	for _, p := range rs {
		switch p.average() {
		case hi:
			generous = append(generous, p.id)
		case lo:
			tough = append(tough, p.id)
		}
	}
	return generous, tough
}

// minute is a time as minutes from noon on a night.
func minute(d schedule.Date, t time.Time) int {
	return int(t.Sub(d.Time().Add(12*time.Hour)) / time.Minute)
}

// sameNight are the sightings logged on the night itself: only those say when
// someone looked.
func (p *person) sameNight() []Sighting {
	var out []Sighting
	for _, x := range p.sightings {
		if schedule.Tonight(x.CreatedAt) == x.Date {
			out = append(out, x)
		}
	}
	return out
}

func (c *crew) hour(p *person) *Hour {
	xs := p.sameNight()
	if len(xs) < minHours {
		return nil
	}
	out := &Hour{}
	hours := map[int]int{} // from noon
	for _, x := range xs {
		m := minute(x.Date, x.CreatedAt)
		out.Minutes = append(out.Minutes, m)
		hours[floorDiv(m, 60)]++
	}
	slices.Sort(out.Minutes)
	out.Earliest, out.Latest = out.Minutes[0], out.Minutes[len(out.Minutes)-1]
	last := xs[len(xs)-1]
	out.LightsOn = minute(last.Date, c.nights[last.Date].LightsOn)
	top, most := 0, 0
	for h, n := range hours {
		if n > most || (n == most && h < top) {
			top, most = h, n
		}
	}
	out.Hour = (top + 12 + 24) % 24
	return out
}

func floorDiv(a, b int) int {
	if a < 0 {
		return -((-a + b - 1) / b)
	}
	return a / b
}

// interactions is the reactions and replies between someone and everyone else.
func (c *crew) interactions(p *person) *Interactions {
	out := &Interactions{ReactionsGot: p.received, ReactionsGiven: p.given, RepliesGot: p.answered, RepliesGiven: p.wrote}
	if *out == (Interactions{}) {
		return nil
	}
	out.Compare = first(
		c.compare(p, "reactions_received", false, count(func(p *person) int { return p.received })),
		c.compare(p, "reactions_given", false, count(func(p *person) int { return p.given })))
	return out
}

// social is the best thing to say about your photos, notes and reactions.
func (c *crew) social(p *person) *Compare {
	return first(
		c.compare(p, "photos", false, count(func(p *person) int { return p.photos })),
		c.compare(p, "notes", false, count(func(p *person) int { return p.notes })),
		c.compare(p, "reactions_received", false, count(func(p *person) int { return p.received })),
		c.compare(p, "reactions_given", false, count(func(p *person) int { return p.given })))
}
