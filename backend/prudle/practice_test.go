package prudle

import (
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

func dates(ls []schedule.Lighting) []schedule.Date {
	var out []schedule.Date
	for _, l := range ls {
		out = append(out, l.Date)
	}
	return out
}

func TestPool(t *testing.T) {
	past := []schedule.Lighting{
		night("2025-12-24", "Past December", "red"),
		night("2026-01-01", "A one", "red"),
		night("2026-01-04", "D two", "red", "white"),
		night("2026-01-06", "F three", "red", "white", "blue"),
		night("2026-01-08", "", "teal"), // no cause
		night("2026-01-09", "G four", "red", "white", "blue", "green"),
		{Date: "2026-01-10", Cause: "I off", Colors: []schedule.ColorKey{"pink"}}, // not scheduled
		night("2026-12-02", "This December", "gold"),
		night("2026-12-10", "Tonight", "gold"),
	}
	want := []schedule.Date{"2025-12-24", "2026-01-01", "2026-01-04", "2026-01-06"}
	if got := dates(Pool(past, "2026-12-10")); !slices.Equal(got, want) {
		t.Errorf("in December = %v", got)
	}
	// once the month is over, it joins
	want = append(want, "2026-12-02", "2026-12-10")
	if got := dates(Pool(past, "2027-01-01")); !slices.Equal(got, want) {
		t.Errorf("in January = %v", got)
	}
}

func TestBuild(t *testing.T) {
	var pool []schedule.Lighting
	for _, d := range []schedule.Date{"2026-01-09", "2026-01-01", "2026-01-02", "2026-01-03", "2026-01-04",
		"2026-01-05", "2026-01-06", "2026-01-07", "2026-01-08", "2026-01-10", "2026-01-11", "2026-01-12"} {
		pool = append(pool, night(d, "x "+string(d), "red"))
	}
	rounds := Build(pool, nil)
	if len(rounds) != 2 {
		t.Fatalf("rounds = %d", len(rounds))
	}
	if got := dates(rounds[0]); !slices.Equal(got, []schedule.Date{"2026-01-01", "2026-01-02", "2026-01-03", "2026-01-04", "2026-01-05"}) {
		t.Errorf("first round = %v", got)
	}
	if got := dates(rounds[1]); !slices.Equal(got, []schedule.Date{"2026-01-06", "2026-01-07", "2026-01-08", "2026-01-09", "2026-01-10"}) {
		t.Errorf("second round = %v", got)
	}
	// only ever added to: used nights stay out, and two left over wait
	used := map[schedule.Date]bool{}
	for _, r := range rounds {
		for _, l := range r {
			used[l.Date] = true
		}
	}
	if more := Build(pool, used); len(more) != 0 {
		t.Errorf("two left built %v", more)
	}
	pool = append(pool, night("2026-01-13", "a", "red"), night("2026-01-14", "b", "red"), night("2026-01-15", "c", "red"))
	if more := Build(pool, used); len(more) != 1 || more[0][0].Date != "2026-01-11" {
		t.Errorf("next round = %v", more)
	}
}

func TestResting(t *testing.T) {
	dec := []schedule.Lighting{night("2026-12-03", "Pine Street Inn, Inc", "orange"), night("2026-12-04", "Save the Harbor", "blue")}
	if rest, whole := Resting([]string{"A", "B", "C", "D", "E"}, dec); len(rest) != 0 || whole {
		t.Errorf("none = %v %v", rest, whole)
	}
	if rest, whole := Resting([]string{"A", "Pine Street Inn", "C", "D", "E"}, dec); !rest[1] || len(rest) != 1 || whole {
		t.Errorf("one = %v %v", rest, whole)
	}
	if rest, whole := Resting([]string{"A", "Pine Street Inn", "C", "Boston Harbor Now / Save the Harbor", "E"}, dec); len(rest) != 2 || !whole {
		t.Errorf("two = %v %v", rest, whole)
	}
}
