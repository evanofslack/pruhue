package main

import (
	"context"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/evanofslack/pruhue/prudle"
	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
)

// seedDecembers is how many Decembers get Prudle games: this one (its past
// nights) and the ones before, as far as the schedule (history) goes.
const seedDecembers = 3

// seedPlayers is how likely each seeded person is to play a night and to
// know a color: the first most, the second less, the rest (last) least.
var seedPlayers = []struct{ plays, skill float64 }{{0.9, 0.25}, {0.65, 0.15}, {0.3, 0.1}}

// seedPrudle plays the people's Prudle games for past December nights, so the
// leaderboard has seasons to show: the first plays most nights and plays best.
func seedPrudle(ctx context.Context, st *store.Store, ids []int64, ranks []int, out []seedSummary, rng *rand.Rand, now time.Time) error {
	tonight := schedule.Tonight(now)
	year := tonight.Time().Year()
	for y := year - seedDecembers + 1; y <= year; y++ {
		from := schedule.DateOf(time.Date(y, time.December, 1, 12, 0, 0, 0, schedule.Boston))
		last := min(from.AddDays(30), tonight.AddDays(-1))
		if last < from {
			continue // this December hasn't started
		}
		listed, err := st.Lightings(ctx, from, last)
		if err != nil {
			return err
		}
		for _, l := range schedule.Fill(from, last, listed) {
			if !l.Scheduled || l.Cause == "" || len(l.Colors) == 0 {
				continue // no Prudle that night (as on the leaderboard)
			}
			for i, id := range ids {
				p := seedPlayers[min(ranks[i], len(seedPlayers)-1)]
				if rng.Float64() >= p.plays {
					continue
				}
				guesses, status := seedPlay(l.Colors, p.skill, rng)
				started := seedTime(l.Date, rng, now)
				finished := started.Add(time.Duration(1+rng.IntN(15)) * time.Minute)
				if finished.After(now) {
					finished = now
				}
				if err := st.SavePrudleGame(ctx, store.PrudleGame{UserID: id, Date: l.Date, Answer: l.Colors,
					Guesses: guesses, Status: status, CreatedAt: started, FinishedAt: finished}); err != nil {
					return err
				}
				out[i].Games++
				if status == store.PrudleWon {
					out[i].Wins++
				}
			}
		}
	}
	return nil
}

// seedPlay plays one game the way a person might: each new color is the
// right one with the chance of skill, else one near a close mark, else any
// color not yet ruled out; the size follows the more/fewer hints. Now and
// then they give up and ask to be shown.
func seedPlay(answer []schedule.ColorKey, skill float64, rng *rand.Rand) ([][]schedule.ColorKey, store.PrudleStatus) {
	var keys []schedule.ColorKey
	for _, c := range schedule.Palette() {
		keys = append(keys, c.Key)
	}
	g := prudle.New(answer)
	lo, hi := 1, prudle.MaxPicks
	guesses := [][]schedule.ColorKey{}
	for tries := 0; !g.Over() && tries < 50; tries++ {
		if len(guesses) > 1 && rng.Float64() < 0.02 {
			return guesses, store.PrudlePassed
		}
		size := max(lo, len(g.Found))
		if hi > size {
			size += rng.IntN(hi - size + 1)
		}
		var picks []schedule.ColorKey
		open := func(k schedule.ColorKey) bool {
			_, out := g.Out[k]
			return !out && !slices.Contains(g.Found, k) && !slices.Contains(picks, k)
		}
		for len(g.Found)+len(picks) < size {
			var pool []schedule.ColorKey
			if rng.Float64() < skill {
				pool = filter(g.Answer, open)
			}
			if len(pool) == 0 {
				pool = filter(keys, func(k schedule.ColorKey) bool {
					return open(k) && slices.ContainsFunc(keys, func(c schedule.ColorKey) bool {
						return g.Out[c] == prudle.Close && prudle.IsClose(c, k)
					})
				})
			}
			if len(pool) == 0 {
				pool = filter(keys, open)
			}
			if len(pool) == 0 {
				break
			}
			picks = append(picks, pool[rng.IntN(len(pool))])
		}
		next, err := g.Guess(picks)
		if err != nil {
			continue // a set already tried: pick again
		}
		g = next
		guesses = append(guesses, picks)
		switch t := g.Turns[len(g.Turns)-1]; t.Count {
		case prudle.Fewer:
			hi = t.Size - 1
		case prudle.More:
			lo = t.Size + 1
		case prudle.Exact:
			lo, hi = t.Size, t.Size
		}
	}
	switch {
	case g.Won:
		return guesses, store.PrudleWon
	case g.Lost():
		return guesses, store.PrudleLost
	}
	return guesses, store.PrudlePassed // stuck, which shouldn't happen
}

func filter(keys []schedule.ColorKey, keep func(schedule.ColorKey) bool) []schedule.ColorKey {
	var out []schedule.ColorKey
	for _, k := range keys {
		if keep(k) {
			out = append(out, k)
		}
	}
	return out
}
