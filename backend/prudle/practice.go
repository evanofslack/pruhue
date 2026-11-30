package prudle

import (
	"errors"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/evanofslack/pruhue/schedule"
)

// Practice: Prudle on past nights, in rounds of five ramped by size. The
// server deals each round once and keeps it, so Round 7 is the same five
// nights for everyone. A night whose cause is coming up this December is never
// dealt: the family would see its colors before its game.

// Ramp is a round's nights by how many colors each has.
var Ramp = []int{1, 1, 2, 2, 3}

// filler are words too common in causes to tell two apart.
var filler = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an and the of for to in at on inc co day night foundation association
		society center centre fund program programs new england boston massachusetts ma national international`) {
		filler[w] = true
	}
}

var notWord = regexp.MustCompile(`[^a-z0-9]+`)

// words is a cause as its telling words: lowercase, no accents or
// punctuation, no filler.
func words(cause string) map[string]bool {
	s := norm.NFKD.String(strings.ToLower(cause))
	s = strings.Map(func(r rune) rune {
		if r >= 0x300 && r <= 0x36f { // combining accents
			return -1
		}
		if r == '\'' || r == '’' {
			return -1
		}
		return r
	}, s)
	out := map[string]bool{}
	for _, w := range strings.Fields(notWord.ReplaceAllString(s, " ")) {
		if !filler[w] {
			out[w] = true
		}
	}
	return out
}

// SameCause is whether two causes look like the same one: one's telling words
// hold the other's, or most of them are shared. Typos and "/ Save the Harbor"
// don't hide a December cause.
func SameCause(a, b string) bool {
	x, y := words(a), words(b)
	if len(x) == 0 || len(y) == 0 {
		return false
	}
	both, all := 0, len(y)
	for w := range x {
		if y[w] {
			both++
		} else {
			all++
		}
	}
	return both == min(len(x), len(y)) || float64(both)/float64(all) >= 0.6
}

// Size is how many colors a night has.
func Size(l schedule.Lighting) int {
	return len(slices.Compact(slices.Sorted(slices.Values(l.Colors))))
}

// Coming is whether a cause is one December lists.
func Coming(cause string, december []schedule.Lighting) bool {
	return slices.ContainsFunc(december, func(d schedule.Lighting) bool {
		return d.Cause != "" && SameCause(d.Cause, cause)
	})
}

// Pool is the past nights (merged, one per date) worth playing: a cause, one
// to MaxPicks colors, not in December, and no cause December lists.
func Pool(past, december []schedule.Lighting) []schedule.Lighting {
	var out []schedule.Lighting
	for _, l := range past {
		n := Size(l)
		if !l.Scheduled || l.Cause == "" || n < 1 || n > MaxPicks || l.Date.Time().Month() == 12 {
			continue
		}
		if !Coming(l.Cause, december) {
			out = append(out, l)
		}
	}
	return out
}

// ErrNoNights is a pool without a night of some size.
var ErrNoNights = errors.New("not enough past nights to deal a round")

// PickNight is a night of size n from the pool for a round: one no round has used
// if any is left, else any, never one already in this round (skip).
func PickNight(pool []schedule.Lighting, n int, used, skip map[schedule.Date]bool, r *rand.Rand) (schedule.Lighting, error) {
	var fresh, any []schedule.Lighting
	for _, l := range pool {
		if Size(l) != n || skip[l.Date] {
			continue
		}
		any = append(any, l)
		if !used[l.Date] {
			fresh = append(fresh, l)
		}
	}
	if len(fresh) > 0 {
		return fresh[r.IntN(len(fresh))], nil
	}
	if len(any) > 0 {
		return any[r.IntN(len(any))], nil
	}
	return schedule.Lighting{}, ErrNoNights
}

// Deal is a new round: a night for each step of the Ramp.
func Deal(pool []schedule.Lighting, used map[schedule.Date]bool, r *rand.Rand) ([]schedule.Lighting, error) {
	skip := map[schedule.Date]bool{}
	out := make([]schedule.Lighting, 0, len(Ramp))
	for _, n := range Ramp {
		l, err := PickNight(pool, n, used, skip, r)
		if err != nil {
			return nil, err
		}
		skip[l.Date] = true
		out = append(out, l)
	}
	return out, nil
}
