// Package clue ranks the palette for a Prudle night from its cause: an LLM's
// order of the colors, most likely first, never shown the night's colors.
// Clue par (backend/prudle) is how many wrong colors guessing in that order
// makes, so it prices what the cause gives away. Each night is ranked once and
// kept in clue_rankings; a ranking counts only if it was made before anyone
// finished the night's game, so a tier never moves after it's been seen.
//
// The examples never include the night's own cause (Exclude): a cause back
// from last year would otherwise be ranked from last year's answer, which
// players don't remember. Rankings are kept by Prompt, so nights ranked by an
// older prompt keep their tiers.
package clue

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/evanofslack/pruhue/prudle"
	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
)

// Prompt is the version of the ranker's prompt. 1 showed the night's own cause
// among the examples, with its colors from a year before; 2 leaves it out.
const Prompt = 2

// Of are the rankings made with one prompt, in the order given.
func Of(rs []store.ClueRanking, prompt int) []store.ClueRanking {
	var out []store.ClueRanking
	for _, r := range rs {
		if r.Prompt == prompt {
			out = append(out, r)
		}
	}
	return out
}

// Night is what the ranker is told about a night: never its colors.
type Night struct {
	Date  schedule.Date
	Cause string
	Host  string // the cause's website, e.g. komen.org
}

// Example is a past night, how the tower has lit a cause.
type Example struct {
	Date   schedule.Date
	Cause  string
	Colors []schedule.ColorKey
}

// ErrBadOutput is an answer that isn't a ranking of the palette. It's worth
// one retry; any other error (the network, the api) waits for the next pass.
var ErrBadOutput = errors.New("not a ranking of the palette")

// Check is nil when ranking holds every palette key exactly once.
func Check(ranking []schedule.ColorKey) error {
	keys := Keys()
	if len(ranking) != len(keys) {
		return fmt.Errorf("%w: %d colors, want %d", ErrBadOutput, len(ranking), len(keys))
	}
	for i, k := range ranking {
		if !slices.Contains(keys, k) {
			return fmt.Errorf("%w: unknown color %q", ErrBadOutput, k)
		}
		if slices.Contains(ranking[:i], k) {
			return fmt.Errorf("%w: %q twice", ErrBadOutput, k)
		}
	}
	return nil
}

// Keys are the palette's keys in palette order.
func Keys() []schedule.ColorKey {
	var out []schedule.ColorKey
	for _, c := range schedule.Palette() {
		out = append(out, c.Key)
	}
	return out
}

// Host is a cause url's host without www, or "".
func Host(causeURL string) string {
	u, err := url.Parse(strings.TrimSpace(causeURL))
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// Pick is the ranking a night plays by, from its rankings (newest first) and
// when its first game ended (zero if none has): the newest made before then.
// ok is whether there is one with a ranking; late is whether rankings exist
// but all came after the first game ended. r is the ranking to show an admin.
func Pick(rs []store.ClueRanking, firstFinish time.Time) (r store.ClueRanking, ok, late bool) {
	for _, c := range rs {
		if firstFinish.IsZero() || c.CreatedAt.Before(firstFinish) {
			return c, c.Ranking != nil, false
		}
	}
	if len(rs) > 0 {
		return rs[0], false, true
	}
	return store.ClueRanking{}, false, false
}

// Exclude are the examples less any of cause (prudle.SameCause: loose, so a
// typo or a renamed host still matches).
func Exclude(examples []Example, cause string) []Example {
	var out []Example
	for _, e := range examples {
		if !prudle.SameCause(e.Cause, cause) {
			out = append(out, e)
		}
	}
	return out
}

// Examples are the lit nights with a cause in the 12 months before the first of
// d's month, oldest first: never d itself, and every night of a month gets the
// same ones, so the prompt's prefix is shared. December's end on Nov 30.
func Examples(nights []schedule.Lighting, d schedule.Date) []Example {
	t := d.Time()
	to := schedule.Date(time.Date(t.Year(), t.Month(), 1, 12, 0, 0, 0, time.UTC).Format(time.DateOnly))
	from := schedule.Date(time.Date(t.Year()-1, t.Month(), 1, 12, 0, 0, 0, time.UTC).Format(time.DateOnly))
	var out []Example
	for _, l := range nights {
		if l.Date >= from && l.Date < to && l.Cause != "" && len(l.Colors) > 0 {
			out = append(out, Example{Date: l.Date, Cause: l.Cause, Colors: l.Colors})
		}
	}
	slices.SortFunc(out, func(a, b Example) int { return strings.Compare(string(a.Date), string(b.Date)) })
	return out
}
