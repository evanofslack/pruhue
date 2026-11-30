package prudle

import (
	"slices"

	"github.com/evanofslack/prulights/schedule"
)

// Scoring. Each night is Easy, Medium or Hard by its par, worth 10, 20 or 30.
// A win scores its worth less 2 for every wrong color (close ones too), never
// under 1; won on the first guess is Called it, +20% of the worth. A loss or
// "just show me" is 0. Spraying colors still wins, it just scores little.
// web/lib/prudle.ts's score is the same, for practice.

// Tier is a night's difficulty.
type Tier string

const (
	Easy   Tier = "easy"
	Medium Tier = "medium"
	Hard   Tier = "hard"
)

// Tiers are the tiers, easiest first.
var Tiers = []Tier{Easy, Medium, Hard}

// Valid is whether t is a tier.
func (t Tier) Valid() bool { return slices.Contains(Tiers, t) }

// Worth is what a night of a tier is worth.
func (t Tier) Worth() int {
	switch t {
	case Medium:
		return 20
	case Hard:
		return 30
	}
	return 10
}

// Par is how many wrong colors a player makes who guesses in a fixed order of
// colors until every answer color is found.
func Par(order, answer []schedule.ColorKey) int {
	found, wrong := 0, 0
	for _, k := range order {
		if found == len(answer) {
			break
		}
		if slices.Contains(answer, k) {
			found++
		} else {
			wrong++
		}
	}
	return wrong
}

// LightsOrder is every color, most often lit first among nights (each a
// night's colors), ties in palette order. It's lights par's order: the nights
// are every one listed before Dec 1 of the season, so it never moves within one.
func LightsOrder(nights [][]schedule.ColorKey) []schedule.ColorKey {
	count := map[schedule.ColorKey]int{}
	for _, n := range nights {
		for i, k := range n {
			if !slices.Contains(n[:i], k) {
				count[k]++
			}
		}
	}
	var out []schedule.ColorKey
	for _, c := range schedule.Palette() {
		out = append(out, c.Key)
	}
	slices.SortStableFunc(out, func(a, b schedule.ColorKey) int { return count[b] - count[a] })
	return out
}

// Cutoffs split par into tiers: up to Easy is easy, up to Medium medium, the
// rest hard. Set once so history splits into near thirds.
type Cutoffs struct{ Easy, Medium int }

// LightsCutoffs are lights par's: 0–2, 3–5, 6+ (28, 31 and 34 of 2024–26's 93
// December nights).
var LightsCutoffs = Cutoffs{Easy: 2, Medium: 5}

// ClueCutoffs are clue par's (backend/clue): 0, 1–4, 5+ (30, 31 and 32 of
// 2024–26's 93 December nights, ranked by google/gemini-3.5-flash-lite with
// just clue-cutoffs). Another model would need them set again.
var ClueCutoffs = Cutoffs{Easy: 0, Medium: 4}

// Tier is a par's tier.
func (c Cutoffs) Tier(par int) Tier {
	switch {
	case par <= c.Easy:
		return Easy
	case par <= c.Medium:
		return Medium
	}
	return Hard
}

// WrongColors is every color guessed that wasn't on, close ones included.
func (g Game) WrongColors() int {
	n := 0
	for _, t := range g.Turns {
		for _, p := range t.Picks {
			if p.Mark != Hit {
				n++
			}
		}
	}
	return n
}

// Points is a game's score with its working.
type Points struct {
	Tier     Tier
	Worth    int
	Wrong    int  // wrong colors
	CalledIt bool // won on the first guess
	Bonus    int  // Called it's
	Total    int
}

// Score is a game's points on a night of tier t. Only a win scores.
func Score(g Game, t Tier) Points {
	p := Points{Tier: t, Worth: t.Worth(), Wrong: g.WrongColors()}
	if !g.Won {
		return p
	}
	p.Total = max(1, p.Worth-2*p.Wrong)
	if len(g.Turns) == 1 {
		p.CalledIt, p.Bonus = true, p.Worth/5
		p.Total += p.Bonus
	}
	return p
}
