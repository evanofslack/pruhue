package server

import (
	"slices"
	"testing"
	"time"

	"github.com/evanofslack/prulights/clue"
	"github.com/evanofslack/prulights/prudle"
	"github.com/evanofslack/prulights/schedule"
	"github.com/evanofslack/prulights/store"
)

// ranking is the palette with these colors last, in this order.
func rankingWith(last ...schedule.ColorKey) []schedule.ColorKey {
	var out []schedule.ColorKey
	for _, k := range clue.Keys() {
		if !slices.Contains(last, k) {
			out = append(out, k)
		}
	}
	return append(out, last...)
}

func adminRow(t *testing.T, s *Server, admin, date string) AdminPrudleNight {
	t.Helper()
	list := decodeAs[AdminPrudle](t, call(t, s, "GET", "/api/v1/admin/prudle?year=2026", "", admin).Body.Bytes())
	for _, n := range list.Nights {
		if string(n.Date) == date {
			return n
		}
	}
	t.Fatalf("no admin row for %s", date)
	return AdminPrudleNight{}
}

func TestPrudleClueTier(t *testing.T) {
	s := seeded(t)
	ctx := t.Context()
	_, mom := person(t, s, "Mom", false)
	_, admin := person(t, s, "Admin", true)
	const cause = "The Gillian Remy Stepping Strong Center for Trauma Innovation"
	now := s.now()
	answer := []schedule.ColorKey{schedule.Blue, schedule.Pink, schedule.Gold}

	// no ranking: lights par
	if row := adminRow(t, s, admin, "2026-12-12"); row.Source != "lights" || row.CluePar != nil {
		t.Errorf("unranked = %+v", row)
	}

	// ranked before anyone played, the answer last: clue par 11 beats lights par
	if err := s.store.SaveClueRanking(ctx, store.ClueRanking{Date: "2026-12-12", Cause: cause,
		Ranking: rankingWith(answer...), Model: "test/model", CreatedAt: now.Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	want := prudle.ClueCutoffs.Tier(11)
	row := adminRow(t, s, admin, "2026-12-12")
	if row.Source != "clue" || row.CluePar == nil || *row.CluePar != 11 || row.Tier != string(want) || row.Auto != string(want) ||
		row.Model != "test/model" || len(row.Ranking) != 14 || row.Late {
		t.Errorf("ranked = %+v", row)
	}
	guessAs(t, s, mom, "2026-12-12", `["blue","pink","gold"]`)
	if sc := prudleState(t, s, mom, "2026-12-12").Score; sc == nil || sc.Tier != string(want) || sc.Worth != want.Worth() {
		t.Errorf("mom's score = %+v, want tier %s", sc, want)
	}

	// a ranking made after mom finished (a changed cause) never moves the tier she saw
	if err := s.store.SaveClueRanking(ctx, store.ClueRanking{Date: "2026-12-12", Cause: cause + " (new)",
		Ranking: rankingWith(), Model: "test/model", CreatedAt: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if sc := prudleState(t, s, mom, "2026-12-12").Score; sc.Tier != string(want) {
		t.Errorf("after a late ranking = %+v", sc)
	}
	if row := adminRow(t, s, admin, "2026-12-12"); *row.CluePar != 11 || row.Late {
		t.Errorf("late ranking shown = %+v", row)
	}

	// the admin's call still beats clue par
	call(t, s, "PUT", "/api/v1/admin/prudle/difficulty/2026-12-12", `{"tier":"easy"}`, admin)
	if row := adminRow(t, s, admin, "2026-12-12"); row.Source != "override" || row.Auto != string(want) {
		t.Errorf("override over clue = %+v", row)
	}

	// a night the ranker gave up on plays at lights par
	if err := s.store.SaveClueRanking(ctx, store.ClueRanking{Date: "2026-12-13", Cause: "Read to a Child Inc",
		Model: "test/model", CreatedAt: now.Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if row := adminRow(t, s, admin, "2026-12-13"); row.Source != "lights" || !row.Failed || row.CluePar != nil {
		t.Errorf("failed = %+v", row)
	}
}
