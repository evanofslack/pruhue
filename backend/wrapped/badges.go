package wrapped

import (
	"slices"
	"time"

	"github.com/evanofslack/pruhue/prudle"
	"github.com/evanofslack/pruhue/schedule"
)

// Keys are the badges, in the order the grid shows them. The web has their
// names (web/lib/wrapped.ts).
var Keys = []string{
	"early_bird", "night_owl", "on_a_roll", "golden_streak", "completionist", "lone_watcher", "weekend_warrior", "grand_finale", "rainbow_chaser",
	"five_star_night", "generous_soul", "tough_crowd", "poet",
	"shutterbug", "crowd_pleaser", "hype_squad", "chatterbox", "shout_out",
	"called_it", "hard_hat", "cold_read", "perfect_attendance", "perfect_week",
	"color_corrector",
}

// badges is what everyone earned, each in Keys' order.
func (c *crew) badges() map[int64][]Badge {
	generous, tough := c.critics()
	mostOnOne := 0
	for _, p := range c.people {
		mostOnOne = max(mostOnOne, p.mostOnOne)
	}
	games, weekend := 0, []schedule.Date{}
	for _, n := range c.season.Nights {
		if n.Prudle {
			games++
		}
		if d := n.Date.Time().Weekday(); d == time.Friday || d == time.Saturday {
			weekend = append(weekend, n.Date)
		}
	}
	out := map[int64][]Badge{}
	for id, p := range c.people {
		got := map[string]int{}
		// earn gives a badge when ok, with its number
		earn := func(key string, ok bool, count int) {
			if ok {
				got[key] = count
			}
		}

		early, late, lone, fives := 0, 0, 0, 0
		seen := map[schedule.Date]bool{}
		for _, x := range p.sightings {
			seen[x.Date] = true
			if c.watchers[x.Date] == 1 {
				lone++
			}
			if x.HalfStars == 10 {
				fives++
			}
		}
		for _, x := range p.sameNight() {
			if after := x.CreatedAt.Sub(c.nights[x.Date].LightsOn); after >= 0 && after <= 30*time.Minute {
				early++
			}
			if minute(x.Date, x.CreatedAt) >= 9*60 {
				late++
			}
		}
		weekends := len(weekend) > 0 && !slices.ContainsFunc(weekend, func(d schedule.Date) bool { return !seen[d] })
		earn("early_bird", early > 0, early)
		earn("night_owl", late > 0, late)
		earn("on_a_roll", p.streak >= 3, p.streak)
		earn("golden_streak", p.streak >= 7, p.streak)
		earn("completionist", len(p.sightings) > 0 && len(p.sightings) == len(c.season.Nights), len(p.sightings))
		earn("lone_watcher", lone > 0, lone)
		earn("weekend_warrior", weekends, len(weekend))
		last := len(c.season.Nights) - 1
		earn("grand_finale", last >= 0 && seen[c.season.Nights[last].Date], 0)
		earn("rainbow_chaser", len(p.colors) >= 6, len(p.colors))

		earn("five_star_night", fives > 0, fives)
		earn("generous_soul", slices.Contains(generous, id), 0)
		earn("tough_crowd", slices.Contains(tough, id), 0)
		earn("poet", p.notes >= 5, p.notes)

		earn("shutterbug", p.photos >= 3, p.photos)
		earn("crowd_pleaser", p.mostOnOne >= 3 && p.mostOnOne == mostOnOne, p.mostOnOne)
		earn("hype_squad", p.given >= 10, p.given)
		earn("chatterbox", p.replies >= 5, p.replies)
		earn("shout_out", p.mentioned, 0)

		hard, cold, played := 0, 0, 0
		var wins []schedule.Date
		for _, g := range p.games {
			if !g.Passed {
				played++
			}
			if !g.Game.Won {
				continue
			}
			wins = append(wins, g.Date)
			if g.Tier == prudle.Hard {
				hard++
			}
			if len(g.Game.Turns) > 1 && g.Game.WrongColors() == 0 {
				cold++
			}
		}
		week := longest(wins)
		earn("called_it", p.calledIts > 0, p.calledIts)
		earn("hard_hat", hard > 0, hard)
		earn("cold_read", cold > 0, cold)
		earn("perfect_attendance", games > 0 && played == games, played)
		earn("perfect_week", week >= 7, week)

		earn("color_corrector", p.accepted, 0)

		out[id] = []Badge{}
		for _, k := range Keys {
			if n, ok := got[k]; ok {
				out[id] = append(out[id], Badge{Key: k, Count: n})
			}
		}
	}
	return out
}

// best is the earned badge the fewest people have, the first of level ones; one
// that everyone has is nobody's best.
func best(earned []Badge, holders map[string]int, people int) string {
	key, few := "", 0
	for _, b := range earned {
		n := holders[b.Key]
		if people > 1 && n == people {
			continue
		}
		if key == "" || n < few {
			key, few = b.Key, n
		}
	}
	return key
}
