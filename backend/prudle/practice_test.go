package prudle

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/evanofslack/pruhue/schedule"
)

func TestSameCause(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"Boston Harbor Now / Save the Harbor", "Save the Harbor", true},
		{"Dana-Farber Cancer Institute", "Dana Farber Cancer Insitute", true}, // the site's typo
		{"Ovarian Cancer Awareness Month", "ovarian cancer awareness", true},
		{"Pine Street Inn", "Pine Street Inn Inc.", true},
		{"Café Society Night", "Cafe Society", true},
		{"Boston Children's Hospital", "Boston Medical Center", false},
		{"National Injury Prevention", "National Scoliosis Foundation", false},
		{"The Foundation", "Boston", false}, // nothing telling
	} {
		if got := SameCause(c.a, c.b); got != c.want {
			t.Errorf("SameCause(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func night(d schedule.Date, cause string, colors ...schedule.ColorKey) schedule.Lighting {
	return schedule.Lighting{Date: d, Cause: cause, Colors: colors, Scheduled: true}
}

func TestPoolAndDeal(t *testing.T) {
	past := []schedule.Lighting{
		night("2026-01-01", "A one", "red"),
		night("2026-01-02", "B one", "blue"),
		night("2026-01-03", "C one", "green"),
		night("2026-01-04", "D two", "red", "white"),
		night("2026-01-05", "E two", "blue", "gold"),
		night("2026-01-06", "F three", "red", "white", "blue"),
		night("2026-01-07", "Pine Street Inn", "orange"), // listed this December
		night("2026-01-08", "", "teal"),                  // no cause
		night("2026-01-09", "G four", "red", "white", "blue", "green"),
		night("2025-12-24", "H December", "red"),
		{Date: "2026-01-10", Cause: "I off", Colors: []schedule.ColorKey{"pink"}}, // not scheduled
	}
	dec := []schedule.Lighting{night("2026-12-03", "Pine Street Inn, Inc", "orange")}
	pool := Pool(past, dec)
	var dates []schedule.Date
	for _, l := range pool {
		dates = append(dates, l.Date)
	}
	if !slices.Equal(dates, []schedule.Date{"2026-01-01", "2026-01-02", "2026-01-03", "2026-01-04", "2026-01-05", "2026-01-06"}) {
		t.Fatalf("pool = %v", dates)
	}

	r := rand.New(rand.NewPCG(1, 2))
	round, err := Deal(pool, nil, r)
	if err != nil {
		t.Fatal(err)
	}
	var sizes []int
	used := map[schedule.Date]bool{}
	for _, l := range round {
		sizes = append(sizes, Size(l))
		if used[l.Date] {
			t.Errorf("%s twice in a round", l.Date)
		}
		used[l.Date] = true
	}
	if !slices.Equal(sizes, Ramp) {
		t.Errorf("sizes = %v", sizes)
	}
	// the next round prefers the one-color night left, and only then reuses
	next, err := Deal(pool, used, r)
	if err != nil {
		t.Fatal(err)
	}
	if next[0].Date == next[1].Date || (used[next[0].Date] && used[next[1].Date]) {
		t.Errorf("second round = %v, %v", next[0].Date, next[1].Date)
	}
	if !used[next[0].Date] == !used[next[1].Date] {
		t.Errorf("the unused one-color night should be in it once: %v %v", next[0].Date, next[1].Date)
	}

	if _, err := Deal(pool[:3], nil, r); err != ErrNoNights {
		t.Errorf("no two-color nights = %v", err)
	}
}
