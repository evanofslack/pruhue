package prudle

import (
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/evanofslack/pruhue/schedule"
)

// Practice: Prudle on past nights, in rounds of five nights in a row. The
// server builds rounds ahead from every past night worth playing and only ever
// adds to them, so Round 7 is the same five nights for everyone, forever. A
// night whose cause the coming December lists rests until that month is over:
// its colors would give that night's game away.

// RoundNights is how many nights a round is built with.
const RoundNights = 5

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

// Pool is the past nights (merged, one per date, in date order) worth
// playing: a cause and one to MaxPicks colors. Past Decembers are in; the
// December tonight is in joins once it's over.
func Pool(past []schedule.Lighting, tonight schedule.Date) []schedule.Lighting {
	var out []schedule.Lighting
	for _, l := range past {
		n := Size(l)
		if !l.Scheduled || l.Cause == "" || n < 1 || n > MaxPicks || l.Date >= tonight {
			continue
		}
		if tonight.Time().Month() == 12 && l.Date.Time().Month() == 12 && l.Date.Time().Year() == tonight.Time().Year() {
			continue
		}
		out = append(out, l)
	}
	return out
}

// Build cuts the pool nights no round has (used) into new rounds of
// RoundNights in date order. Fewer left over wait for more nights.
func Build(pool []schedule.Lighting, used map[schedule.Date]bool) [][]schedule.Lighting {
	var fresh []schedule.Lighting
	for _, l := range pool {
		if !used[l.Date] {
			fresh = append(fresh, l)
		}
	}
	slices.SortFunc(fresh, func(a, b schedule.Lighting) int { return strings.Compare(string(a.Date), string(b.Date)) })
	var out [][]schedule.Lighting
	for len(fresh) >= RoundNights {
		out = append(out, fresh[:RoundNights:RoundNights])
		fresh = fresh[RoundNights:]
	}
	return out
}

// Resting is which of a round's causes (by slot) the coming December lists,
// and whether the whole round rests: one resting night leaves a round of
// four, more and the round waits for January.
func Resting(causes []string, december []schedule.Lighting) (rest map[int]bool, whole bool) {
	rest = map[int]bool{}
	for i, c := range causes {
		if Coming(c, december) {
			rest[i] = true
		}
	}
	return rest, len(rest) > 1
}
