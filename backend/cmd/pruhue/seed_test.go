package main

import (
	"context"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/evanofslack/pruhue/history"
	"github.com/evanofslack/pruhue/prudle"
	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/server"
	"github.com/evanofslack/pruhue/store"
)

func TestParseSeedNames(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []string
		bad  bool
	}{
		{in: "Logan,Shiv", want: []string{"Logan", "Shiv"}},
		{in: " roman , GREG,, ", want: []string{"Roman", "Greg"}},
		{in: "Logan,Bob", bad: true},
		{in: "Shiv,shiv", bad: true},
		{in: " , ", bad: true},
		{in: "Logan,Kendall,Roman,Shiv,Connor,Tom", bad: true},
	} {
		got, err := parseSeedNames(tc.in)
		if tc.bad != (err != nil) || !slices.Equal(got, tc.want) {
			t.Errorf("parseSeedNames(%q) = %v, %v", tc.in, got, err)
		}
	}
}

func TestSeed(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 11, 26, 22, 0, 0, 0, schedule.Boston)
	tonight := schedule.Tonight(now)
	// Dec 2024 and 2025, for Prudle games
	if _, _, err := history.Apply(ctx, st, now); err != nil {
		t.Fatal(err)
	}

	// someone real, whose own sightings stay out of their Lately
	me, err := st.CreateUser(ctx, "Evan", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveSighting(ctx, me.ID, tonight, 5, "", now); err != nil {
		t.Fatal(err)
	}

	names := []string{"Logan", "Shiv", "Roman", "Greg"}
	run := func(reset bool) []seedSummary {
		out, err := seed(ctx, st, family(names...), reset, rand.New(rand.NewPCG(1, 1)), now)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	first := run(false)
	for i, s := range first {
		if s.Nights == 0 {
			t.Errorf("%s logged nothing", s.Name)
		}
		if i > 0 && s.Nights > first[0].Nights {
			t.Errorf("%s (%d) logged more than %s (%d)", s.Name, s.Nights, first[0].Name, first[0].Nights)
		}
		if s.Games == 0 {
			t.Errorf("%s played no Prudle", s.Name)
		}
		if i > 0 && s.Games > first[0].Games {
			t.Errorf("%s (%d) played more Prudle than %s (%d)", s.Name, s.Games, first[0].Name, first[0].Games)
		}
	}
	if first[0].Wins == 0 || first[0].Wins == first[0].Games {
		t.Errorf("%s won %d of %d: want some of each", first[0].Name, first[0].Wins, first[0].Games)
	}
	// every game is finished, in a past December, and replays to its status
	games, err := st.PrudleSeason(ctx, store.Everyone, "2024-12-01", "2025-12-31")
	if err != nil {
		t.Fatal(err)
	}
	statuses := map[store.PrudleStatus]int{}
	for _, g := range games {
		statuses[g.Status]++
		game, err := prudle.Replay(g.Answer, g.Guesses)
		if err != nil {
			t.Fatalf("%s %s: %v", g.Name, g.Date, err)
		}
		if !prudle.InSeason(g.Date) || game.Won != (g.Status == store.PrudleWon) ||
			game.Lost() != (g.Status == store.PrudleLost) || g.FinishedAt.After(now) {
			t.Errorf("%s %s: %s after %d guesses (won %v), finished %v", g.Name, g.Date, g.Status, len(g.Guesses), game.Won, g.FinishedAt)
		}
	}
	if statuses[store.PrudleWon] == 0 || statuses[store.PrudleLost] == 0 {
		t.Errorf("statuses = %v, want wins and losses", statuses)
	}
	t.Logf("Prudle: %v", statuses)
	open, err := st.RecentSightings(ctx, store.ViewerOf(me), tonight.AddDays(-server.LogWindow), tonight, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(open) == 0 {
		t.Error("no open sightings to show in Lately")
	}

	count := func() (n int) {
		st.DB.QueryRowContext(ctx, `select count(*) from sightings`).Scan(&n)
		return n
	}
	before := count()
	if again := run(true); !slices.Equal(again, first) {
		t.Errorf("reset run = %v, want %v", again, first)
	}
	if after := count(); after != before {
		t.Errorf("sightings after reset = %d, want %d", after, before)
	}
	if _, err := st.UserByName(ctx, "Evan"); err != nil {
		t.Errorf("reset touched a real person: %v", err)
	}
}

func TestParseSeedPeople(t *testing.T) {
	people, err := parseSeedPeople("Logan,Greg", "Tom,Gerri", "greg", "Gerri")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range people {
		got = append(got, p.Name+" "+p.label()+" "+strconv.Itoa(p.Rank))
	}
	want := []string{"Logan family 0", "Greg family, in public 1", "Tom public 0", "Gerri public, private 1"}
	if !slices.Equal(got, want) {
		t.Errorf("people = %q", got)
	}
	for _, args := range [][4]string{
		{"Logan", "Logan", "", ""},    // in both
		{"Logan", "Tom", "Tom", ""},   // public can't "join the public"
		{"Logan", "Tom", "", "Logan"}, // family can't be private
	} {
		if _, err := parseSeedPeople(args[0], args[1], args[2], args[3]); err == nil {
			t.Errorf("%q: no error", args)
		}
	}
	if people, err := parseSeedPeople("Logan", "", "", ""); err != nil || len(people) != 1 {
		t.Errorf("no public = %v, %v", people, err)
	}
}
