package wrapped

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/evanofslack/pruhue/prudle"
	"github.com/evanofslack/pruhue/schedule"
)

type keys = []schedule.ColorKey

func day(d int) schedule.Date { return schedule.Date(fmt.Sprintf("2026-12-%02d", d)) }

// at is a time on a December night; hours past 23 are after midnight.
func at(d, hour, min int) time.Time { return time.Date(2026, 12, d, hour, min, 0, 0, schedule.Boston) }

// season is a white December with a Prudle every night, but for the nights given.
func season(colors map[int]keys) Season {
	s := Season{Year: 2026, Through: day(31), Places: map[int64]Standing{}}
	for d := 1; d <= 31; d++ {
		c := colors[d]
		if c == nil {
			c = keys{schedule.White}
		}
		s.Nights = append(s.Nights, Night{Date: day(d), Colors: c, Cause: fmt.Sprintf("Cause %d", d), LightsOn: at(d, 17, 0), Prudle: true})
	}
	return s
}

// saw logs nights at 6pm, unrated.
func (s *Season) saw(id int64, days ...int) {
	for _, d := range days {
		s.Sightings = append(s.Sightings, Sighting{UserID: id, Date: day(d), CreatedAt: at(d, 18, 0)})
	}
}

func (s *Season) rated(id int64, halves ...int) {
	for i, h := range halves {
		s.Sightings = append(s.Sightings, Sighting{UserID: id, Date: day(i + 1), HalfStars: h, CreatedAt: at(i+1, 18, 0)})
	}
}

func (s *Season) played(t *testing.T, id int64, d int, tier prudle.Tier, answer keys, guesses ...keys) {
	t.Helper()
	g, err := prudle.Replay(answer, guesses)
	if err != nil {
		t.Fatal(err)
	}
	s.Games = append(s.Games, Game{UserID: id, Date: day(d), Tier: tier, Game: g, Passed: len(guesses) == 0})
}

func span(from, to int) (out []int) {
	for d := from; d <= to; d++ {
		out = append(out, d)
	}
	return out
}

func has(w Wrapped, key string) bool {
	return slices.ContainsFunc(w.Badges.Earned, func(b Badge) bool { return b.Key == key })
}

func TestWatchingBadges(t *testing.T) {
	log := func(d, hour, min int) Sighting { return Sighting{UserID: 1, Date: day(d), CreatedAt: at(d, hour, min)} }
	weekends := []int{4, 5, 11, 12, 18, 19, 25, 26}
	six := map[int]keys{1: {schedule.Red, schedule.Green}, 2: {schedule.Blue, schedule.Gold}, 3: {schedule.Pink}}
	for _, c := range []struct {
		name  string
		badge string
		want  bool
		make  func(s *Season)
	}{
		{"half past is early", "early_bird", true, func(s *Season) { s.Sightings = []Sighting{log(3, 17, 30)} }},
		{"a minute later isn't", "early_bird", false, func(s *Season) { s.Sightings = []Sighting{log(3, 17, 31)} }},
		{"before lights-on isn't", "early_bird", false, func(s *Season) { s.Sightings = []Sighting{log(3, 16, 59)} }},
		{"the next day isn't early", "early_bird", false, func(s *Season) {
			s.Sightings = []Sighting{{UserID: 1, Date: day(3), CreatedAt: at(4, 17, 5)}}
		}},
		{"nine is an owl", "night_owl", true, func(s *Season) { s.Sightings = []Sighting{log(3, 21, 0)} }},
		{"before nine isn't", "night_owl", false, func(s *Season) { s.Sightings = []Sighting{log(3, 20, 59)} }},
		{"2am is still that night", "night_owl", true, func(s *Season) { s.Sightings = []Sighting{log(3, 26, 0)} }},
		{"the next evening isn't an owl", "night_owl", false, func(s *Season) {
			s.Sightings = []Sighting{{UserID: 1, Date: day(3), CreatedAt: at(4, 22, 0)}}
		}},
		{"three in a row", "on_a_roll", true, func(s *Season) { s.saw(1, 4, 5, 6) }},
		{"three with a gap", "on_a_roll", false, func(s *Season) { s.saw(1, 4, 5, 7) }},
		{"seven in a row", "golden_streak", true, func(s *Season) { s.saw(1, span(4, 10)...) }},
		{"six in a row", "golden_streak", false, func(s *Season) { s.saw(1, span(4, 9)...) }},
		{"every night", "completionist", true, func(s *Season) { s.saw(1, span(1, 31)...) }},
		{"all but one", "completionist", false, func(s *Season) { s.saw(1, span(2, 31)...) }},
		{"alone on a night", "lone_watcher", true, func(s *Season) { s.saw(1, 1, 2); s.saw(2, 1) }},
		{"never alone", "lone_watcher", false, func(s *Season) { s.saw(1, 1); s.saw(2, 1) }},
		{"every weekend", "weekend_warrior", true, func(s *Season) { s.saw(1, weekends...) }},
		{"a Saturday missed", "weekend_warrior", false, func(s *Season) { s.saw(1, weekends[:7]...) }},
		{"the last night", "grand_finale", true, func(s *Season) { s.saw(1, 31) }},
		{"the night before the last", "grand_finale", false, func(s *Season) { s.saw(1, 30) }},
		{"six colors", "rainbow_chaser", true, func(s *Season) { s.saw(1, 1, 2, 3, 4) }},
		{"five colors", "rainbow_chaser", false, func(s *Season) { s.saw(1, 1, 2, 3) }},
	} {
		s := season(six)
		c.make(&s)
		if got := has(Build(s)[1], c.badge); got != c.want {
			t.Errorf("%s: %s = %v", c.name, c.badge, got)
		}
	}
}

func TestOpinionAndPeopleBadges(t *testing.T) {
	s := season(nil)
	s.rated(1, 10, 9, 8)
	s.rated(2, 4, 4, 4)
	s.rated(3, 6, 6, 6)
	s.rated(4, 10, 10) // too few to count
	for i := range s.Sightings[:3] {
		s.Sightings[i].Photo = true
	}
	s.saw(5, 1, 2, 3, 4, 5)
	for i := range s.Sightings {
		if s.Sightings[i].UserID == 5 {
			s.Sightings[i].Note = true
		}
	}
	for by := int64(2); by <= 4; by++ {
		s.Reactions = append(s.Reactions, Reaction{Owner: 1, Date: day(1), By: by}, Reaction{Owner: 5, Date: day(2), By: by})
	}
	for i := 0; i < 10; i++ {
		s.Reactions = append(s.Reactions, Reaction{Owner: 5, Date: day(i%4 + 1), By: 5}) // your own don't count
	}
	for i := 0; i < 7; i++ { // with the two above, not ten yet for 2; ten for 3
		s.Reactions = append(s.Reactions, Reaction{Owner: 9, Date: day(1), By: 2}, Reaction{Owner: 9, Date: day(1), By: 3})
	}
	s.Reactions = append(s.Reactions, Reaction{Owner: 9, Date: day(1), By: 3})
	for i := 0; i < 5; i++ {
		s.Comments = append(s.Comments, Comment{By: 3, Mentions: i == 0})
	}
	s.Accepted = []int64{2}
	ws := Build(s)
	for key, want := range map[string][]int64{
		"five_star_night": {1, 4}, "generous_soul": {1}, "tough_crowd": {2}, "poet": {5}, "shutterbug": {1},
		"crowd_pleaser": {1, 5}, "hype_squad": {3}, "chatterbox": {3}, "shout_out": {3}, "color_corrector": {2},
	} {
		var got []int64
		for id := int64(1); id <= 5; id++ {
			if has(ws[id], key) {
				got = append(got, id)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
	if _, ok := ws[9]; ok {
		t.Error("someone with no sightings or games has a Wrapped")
	}
	if ws[1].Best.Critic != "generous" || ws[2].Best.Critic != "tough" || ws[3].Best.Critic != "" {
		t.Errorf("critics = %q %q %q", ws[1].Best.Critic, ws[2].Best.Critic, ws[3].Best.Critic)
	}

	// everyone agreeing is nobody's badge
	s = season(nil)
	for id := int64(1); id <= 3; id++ {
		s.rated(id, 6, 6, 6)
	}
	if w := Build(s)[1]; has(w, "generous_soul") || has(w, "tough_crowd") {
		t.Error("level critics earned a badge")
	}
}

func TestInteractions(t *testing.T) {
	s := season(nil)
	s.Through = day(20)
	s.saw(1, 1, 2)
	s.saw(2, 1)
	s.saw(3, 1)
	s.saw(4, 1)
	s.Reactions = []Reaction{
		{Owner: 1, Date: day(1), By: 2}, {Owner: 1, Date: day(1), By: 2}, {Owner: 1, Date: day(2), By: 9}, // 9 has no Wrapped
		{Owner: 2, Date: day(1), By: 1},
		{Owner: 1, Date: day(1), By: 1}, {Owner: 1, Date: day(21), By: 2}, {Owner: 2, Date: day(21), By: 1},
	}
	s.Comments = []Comment{
		{Owner: 1, Date: day(1), By: 2}, {Owner: 1, Date: day(2), By: 9},
		{Owner: 2, Date: day(1), By: 1}, {Owner: 2, Date: day(1), By: 1}, {Owner: 2, Date: day(1), By: 1},
		{Owner: 1, Date: day(1), By: 1}, {Owner: 1, Date: day(1), By: 1}, {Owner: 4, Date: day(1), By: 4},
		{Owner: 1, Date: day(21), By: 2}, {Owner: 2, Date: day(21), By: 1},
	}
	ws := Build(s)
	got := ws[1].Interactions
	if got == nil || got.ReactionsGot != 3 || got.ReactionsGiven != 1 || got.RepliesGot != 2 || got.RepliesGiven != 3 {
		t.Fatalf("1's = %+v", got)
	}
	// reactions got come first
	if c := got.Compare; c == nil || c.Stat != "reactions_received" || c.Kind != "rank" || c.Value != 1 {
		t.Errorf("1's compare = %+v", c)
	}
	if got := ws[2].Interactions; got == nil || got.ReactionsGot != 1 || got.ReactionsGiven != 2 || got.RepliesGot != 3 || got.RepliesGiven != 1 {
		t.Errorf("2's = %+v", got)
	} else if c := got.Compare; c == nil || c.Stat != "reactions_given" {
		t.Errorf("2's compare = %+v, want the reactions they gave: the fewest got isn't kind", c)
	}
	if ws[3].Interactions != nil || ws[4].Interactions != nil {
		t.Errorf("none = %+v, only their own = %+v", ws[3].Interactions, ws[4].Interactions)
	}
	// the Chatterbox counts every reply they wrote, on their own nights too
	if !has(ws[1], "chatterbox") || has(ws[2], "chatterbox") {
		t.Error("chatterbox changed")
	}
}

func TestPrudleBadges(t *testing.T) {
	red, green, both := keys{schedule.Red}, keys{schedule.Green}, keys{schedule.Red, schedule.Green}
	for _, c := range []struct {
		name, badge string
		want        bool
		make        func(s *Season)
	}{
		{"one guess", "called_it", true, func(s *Season) { s.played(t, 1, 1, prudle.Easy, red, red) }},
		{"two guesses", "called_it", false, func(s *Season) { s.played(t, 1, 1, prudle.Easy, red, green, red) }},
		{"a hard win", "hard_hat", true, func(s *Season) { s.played(t, 1, 1, prudle.Hard, red, red) }},
		{"a hard pass", "hard_hat", false, func(s *Season) { s.played(t, 1, 1, prudle.Hard, red) }},
		{"found bit by bit", "cold_read", true, func(s *Season) { s.played(t, 1, 1, prudle.Easy, both, red, green) }},
		{"one wrong on the way", "cold_read", false, func(s *Season) {
			s.played(t, 1, 1, prudle.Easy, both, keys{schedule.Blue}, both)
		}},
		{"in one is Called it", "cold_read", false, func(s *Season) { s.played(t, 1, 1, prudle.Easy, both, both) }},
		{"every game", "perfect_attendance", true, func(s *Season) {
			for d := 1; d <= 31; d++ {
				s.played(t, 1, d, prudle.Easy, red, red)
			}
		}},
		{"one of them a pass", "perfect_attendance", false, func(s *Season) {
			for d := 1; d <= 30; d++ {
				s.played(t, 1, d, prudle.Easy, red, red)
			}
			s.played(t, 1, 31, prudle.Easy, red)
		}},
		{"seven wins", "perfect_week", true, func(s *Season) {
			for d := 3; d <= 9; d++ {
				s.played(t, 1, d, prudle.Easy, red, red)
			}
		}},
		{"a pass between", "perfect_week", false, func(s *Season) {
			for d := 3; d <= 10; d++ {
				if d == 6 {
					s.played(t, 1, d, prudle.Easy, red)
				} else {
					s.played(t, 1, d, prudle.Easy, red, red)
				}
			}
		}},
	} {
		s := season(nil)
		c.make(&s)
		if got := has(Build(s)[1], c.badge); got != c.want {
			t.Errorf("%s: %s = %v", c.name, c.badge, got)
		}
	}
}

// TestCompare walks the rungs with people who each saw some nights.
func TestCompare(t *testing.T) {
	nights := func(counts ...int) func(int64) *Compare {
		s := season(nil)
		for i, n := range counts {
			s.saw(int64(i+1), span(1, n)...)
		}
		ws := Build(s)
		return func(id int64) *Compare { return ws[id].Month.Compare }
	}
	is := func(name string, c *Compare, kind string, value int, tied bool) {
		t.Helper()
		if kind == "" {
			if c != nil {
				t.Errorf("%s = %+v, want nothing", name, *c)
			}
			return
		}
		if c == nil || c.Stat != "nights" || c.Kind != kind || c.Value != value || c.Tied != tied {
			t.Errorf("%s = %+v, want %s %d", name, c, kind, value)
		}
	}
	few := nights(17, 14, 4, 2, 1)
	is("most", few(1), "rank", 1, false)
	is("second", few(2), "rank", 2, false)
	is("third", few(3), "rank", 3, false)
	is("fourth of five", few(4), "", 0, false)
	is("last", few(5), "", 0, false)

	tied := nights(9, 9, 1)
	is("tied for the most", tied(1), "rank", 1, true)
	is("last of three", tied(3), "", 0, false)
	is("last of two", nights(9, 5)(2), "", 0, false)
	is("everyone level", nights(5, 5, 5)(1), "", 0, false)
	is("the only one", nights(5)(1), "rank", 1, false)
	is("bottom but over half", nights(20, 18)(2), "month", 0, false)

	avg := nights(20, 20, 20, 15, 1, 1)(4)
	if avg == nil || avg.Kind != "average" || avg.Average >= 15 {
		t.Errorf("above average = %+v", avg)
	}

	crowd := nights(12, 11, 10, 9, 8, 7, 6, 5, 4, 1)
	is("top of a crowd", crowd(1), "percentile", 90, false)
	is("half a crowd", crowd(5), "percentile", 50, false)
	if c := crowd(6); c != nil && c.Kind == "percentile" {
		t.Errorf("under half = %+v", c)
	}
	is("bottom of a crowd", crowd(10), "", 0, false)
}

func TestFewestWrong(t *testing.T) {
	s := season(nil)
	red, blue := keys{schedule.Red}, keys{schedule.Blue}
	for d := 1; d <= 16; d++ {
		s.played(t, 1, d, prudle.Easy, red, blue, red)
		s.played(t, 2, d, prudle.Easy, red, blue, keys{schedule.Green}, red)
	}
	s.played(t, 3, 1, prudle.Easy, red, blue, red) // one game means little
	ws := Build(s)
	if c := ws[1].Prudle.Compare; c == nil || c.Stat != "fewest_wrong" || c.Value != 1 {
		t.Errorf("fewest = %+v", c)
	}
	for _, id := range []int64{2, 3} {
		if c := ws[id].Prudle.Compare; c != nil && c.Stat == "fewest_wrong" {
			t.Errorf("%d = %+v", id, c)
		}
	}
}

func TestTopColorTies(t *testing.T) {
	// 1 sees red and blue once each; blue is rarer over everyone
	s := season(map[int]keys{1: {schedule.Red}, 2: {schedule.Blue}, 3: {schedule.Red}, 4: {schedule.Green}})
	s.saw(1, 1, 2)
	s.saw(2, 1, 3)
	s.saw(3, 1)
	w := Build(s)[1]
	if c := w.Colors; c.Top != schedule.Blue || c.Nights != 1 || c.Of != 1 || !slices.Equal(c.Three, keys{schedule.Blue, schedule.Red}) || !slices.Equal(c.All, c.Three) {
		t.Errorf("rarer wins = %+v", c)
	}
	if r := w.Colors.Rarest; r == nil || r.Color != schedule.Blue || r.People != 1 {
		t.Errorf("rarest = %+v", r)
	}
	// two of three seeing it is no catch
	s.saw(3, 2)
	if r := Build(s)[1].Colors.Rarest; r != nil {
		t.Errorf("two of three = %+v", r)
	}
	// level everywhere: spectrum order; and what everyone saw is no catch
	s = season(map[int]keys{1: {schedule.Blue}, 2: {schedule.Red}})
	s.saw(1, 1, 2)
	s.saw(2, 1, 2)
	if c := Build(s)[1].Colors; c.Top != schedule.Red || c.Rarest != nil {
		t.Errorf("spectrum = %+v", c)
	}
}

func TestPrudleSlide(t *testing.T) {
	s := season(nil)
	red, blue, green, pink := schedule.Red, schedule.Blue, schedule.Green, schedule.Pink
	for d := 1; d <= 3; d++ {
		s.played(t, 1, d, prudle.Easy, keys{red}, keys{green}, keys{blue}, keys{red})
	}
	s.played(t, 1, 4, prudle.Easy, keys{red}, keys{pink}, keys{red})
	s.Places[1] = Standing{Rank: 2, Level: 1, Below: 1}
	p := Build(s)[1].Prudle
	// green and blue are level at three; blue was wrong last
	if n := p.Nemesis; n == nil || n.Color != blue || n.Times != 3 || !n.Never {
		t.Errorf("nemesis = %+v", n)
	}
	if p.Place == nil || p.Place.Rank != 2 || p.Games != 4 || p.Wins != 4 {
		t.Errorf("prudle = %+v", p)
	}
	if l := p.Nights[3].Lamps; !slices.Equal(l, []Lamp{{red, "hit"}, {pink, "close"}}) {
		t.Errorf("lamps, best first = %+v", l)
	}
	// it was on once after all
	s.played(t, 1, 5, prudle.Easy, keys{blue}, keys{blue})
	if n := Build(s)[1].Prudle.Nemesis; n.Never {
		t.Errorf("never there, but it was: %+v", n)
	}
	for name, st := range map[string]Standing{"last": {Rank: 2, Level: 1}, "fourth": {Rank: 4, Level: 1, Below: 3}} {
		s.Places[1] = st
		if w := Build(s)[1]; w.Prudle.Place != nil || w.Summary.Place != nil {
			t.Errorf("%s place shows: %+v", name, w.Prudle.Place)
		}
	}
	// two wrong isn't a nemesis
	s = season(nil)
	s.played(t, 1, 1, prudle.Easy, keys{red}, keys{green}, keys{red})
	s.played(t, 1, 2, prudle.Easy, keys{red}, keys{green}, keys{red})
	if n := Build(s)[1].Prudle.Nemesis; n != nil {
		t.Errorf("nemesis = %+v", n)
	}
}

func TestBestNight(t *testing.T) {
	x := func(d, halves int, note, photo bool) Sighting {
		return Sighting{UserID: 1, Date: day(d), HalfStars: halves, Note: note, Photo: photo, CreatedAt: at(d, 18, 0)}
	}
	for _, c := range []struct {
		name string
		xs   []Sighting
		want schedule.Date
	}{
		{"stars first", []Sighting{x(1, 9, false, false), x(2, 8, true, true)}, day(1)},
		{"then a photo", []Sighting{x(1, 8, false, true), x(2, 8, true, false)}, day(1)},
		{"then a note", []Sighting{x(1, 8, true, false), x(2, 8, false, false)}, day(1)},
		{"then the latest", []Sighting{x(1, 8, false, false), x(2, 8, false, false)}, day(2)},
		{"a note will do", []Sighting{x(1, 0, true, false), x(2, 0, false, false)}, day(1)},
		{"nothing said", []Sighting{x(1, 0, false, false)}, ""},
	} {
		s := season(nil)
		s.Sightings = c.xs
		b := Build(s)[1].Best
		if (b == nil) != (c.want == "") || (b != nil && b.Date != c.want) {
			t.Errorf("%s = %+v", c.name, b)
		}
	}
}

func TestHour(t *testing.T) {
	s := season(nil)
	add := func(d int, when time.Time) {
		s.Sightings = append(s.Sightings, Sighting{UserID: 1, Date: day(d), CreatedAt: when})
	}
	add(1, at(1, 17, 10))
	add(2, at(2, 18, 20))
	add(3, at(4, 18, 0)) // the next evening says nothing
	if h := Build(s)[1].Hour; h != nil {
		t.Errorf("two logs = %+v", h)
	}
	add(5, at(5, 25, 30)) // half past one
	h := Build(s)[1].Hour
	if h == nil || h.Hour != 17 || h.LightsOn != 300 || h.Earliest != 310 || h.Latest != 810 || len(h.Minutes) != 3 {
		t.Errorf("ties go earlier = %+v", h)
	}
	add(6, at(6, 18, 5))
	if h := Build(s)[1].Hour; h.Hour != 18 {
		t.Errorf("mode = %+v", h)
	}
}

func TestSkippedParts(t *testing.T) {
	s := season(nil)
	s.played(t, 1, 1, prudle.Easy, keys{schedule.Red}, keys{schedule.Red})
	s.saw(2, 1)
	ws := Build(s)
	if w := ws[1]; w.Month != nil || w.Colors != nil || w.Best != nil || w.Hour != nil || w.Prudle == nil || !w.Summary.Played {
		t.Errorf("a player's = %+v", w)
	}
	if w := ws[2]; w.Month == nil || w.Colors == nil || w.Prudle != nil || w.Best != nil || w.Summary.Played {
		t.Errorf("a watcher's = %+v", w)
	}
	if len(Build(season(nil))) != 0 {
		t.Error("nobody did anything, but someone has a Wrapped")
	}
}

// TestThrough: a preview counts nothing after its night, and gives away no
// color of a night you didn't see.
func TestThrough(t *testing.T) {
	s := season(map[int]keys{5: {schedule.Red}, 20: {schedule.Red}})
	s.saw(1, 5, 20)
	s.Through = day(10)
	w := Build(s)[1]
	if w.Month.Seen != 1 || w.Colors.Of != 1 || len(w.Month.Nights) != 31 {
		t.Errorf("through the 10th = %+v %+v", w.Month, w.Colors)
	}
	for _, n := range w.Month.Nights {
		if !n.Seen && len(n.Colors) > 0 {
			t.Errorf("%s has colors", n.Date)
		}
	}
}

func TestBestBadge(t *testing.T) {
	earned := []Badge{{Key: "early_bird"}, {Key: "poet"}, {Key: "called_it"}}
	if k := best(earned, map[string]int{"early_bird": 3, "poet": 1, "called_it": 2}, 3); k != "poet" {
		t.Errorf("best = %s", k)
	}
	if k := best(earned[:1], map[string]int{"early_bird": 3}, 3); k != "" {
		t.Errorf("everyone's = %s", k)
	}
	if len(Keys) != 24 {
		t.Errorf("%d badges", len(Keys))
	}
}
