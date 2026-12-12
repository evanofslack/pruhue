package server

import (
	"slices"
	"testing"
	"time"

	"github.com/evanofslack/pruhue/clue"
	"github.com/evanofslack/pruhue/prudle"
	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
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
	if err := s.store.SaveClueRanking(ctx, store.ClueRanking{Date: "2026-12-12", Cause: cause, Prompt: 1,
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
	if err := s.store.SaveClueRanking(ctx, store.ClueRanking{Date: "2026-12-12", Cause: cause + " (new)", Prompt: 1,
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
		Prompt: clue.Prompt, Model: "test/model", CreatedAt: now.Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if row := adminRow(t, s, admin, "2026-12-13"); row.Source != "lights" || !row.Failed || row.CluePar != nil {
		t.Errorf("failed = %+v", row)
	}
}

// TestPrudleCombinedTier: from prudle.TierRuleFrom a night plays at its prompt
// 2 clue tier combined with its lights tier; before it, prompt 1's clue tier
// stands, whatever prompt 2 ranks.
func TestPrudleCombinedTier(t *testing.T) {
	s := seeded(t)
	ctx := t.Context()
	_, admin := person(t, s, "Admin", true)
	now := s.now()
	save := func(d schedule.Date, cause string, prompt int, ranking []schedule.ColorKey) {
		t.Helper()
		if err := s.store.SaveClueRanking(ctx, store.ClueRanking{Date: d, Cause: cause, Prompt: prompt,
			Ranking: ranking, Model: "test/model", CreatedAt: now.Add(-time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	if prudle.TierRuleFrom != "2026-12-13" {
		t.Fatalf("the fixtures put Dec 12 before the rule and Dec 13 on it; TierRuleFrom = %s", prudle.TierRuleFrom)
	}

	// before the rule: prompt 1's clue par (answer first, 0) stands over prompt 2's
	twelfth := []schedule.ColorKey{schedule.Blue, schedule.Pink, schedule.Gold}
	const stepping = "The Gillian Remy Stepping Strong Center for Trauma Innovation"
	save("2026-12-12", stepping, 1, append(slices.Clone(twelfth), rankingWith(twelfth...)[:11]...))
	save("2026-12-12", stepping, clue.Prompt, rankingWith(twelfth...))
	if row := adminRow(t, s, admin, "2026-12-12"); row.Source != "clue" || *row.CluePar != 0 ||
		row.Tier != string(prudle.ClueCutoffs.Tier(0)) {
		t.Errorf("before the rule = %+v", row)
	}

	// on the rule: a prompt 1 ranking alone doesn't count, so lights par
	thirteenth := []schedule.ColorKey{schedule.Blue, schedule.Orange, schedule.Green}
	save("2026-12-13", "Read to a Child Inc", 1, append(slices.Clone(thirteenth), rankingWith(thirteenth...)[:11]...))
	row := adminRow(t, s, admin, "2026-12-13")
	if row.Source != "lights" || row.CluePar != nil || row.Tier != row.LightsTier {
		t.Errorf("prompt 1 only = %+v", row)
	}
	if row.CauseURL != "https://readtoachild.org/" || !slices.Equal(row.Colors, thirteenth) {
		t.Errorf("admin row's cause and colors = %q %v", row.CauseURL, row.Colors)
	}

	// prompt 2, the answer last: clue par 11, combined with lights
	save("2026-12-13", "Read to a Child Inc", clue.Prompt, rankingWith(thirteenth...))
	row = adminRow(t, s, admin, "2026-12-13")
	want := prudle.Combine(prudle.ClueCutoffsV2.Tier(11), prudle.Tier(row.LightsTier))
	if row.Source != "combined" || *row.CluePar != 11 || row.ClueTier != string(prudle.Hard) ||
		row.Tier != string(want) || row.Auto != string(want) {
		t.Errorf("combined = %+v, want %s", row, want)
	}

	// the admin's call still beats it
	call(t, s, "PUT", "/api/v1/admin/prudle/difficulty/2026-12-13", `{"tier":"easy"}`, admin)
	if row := adminRow(t, s, admin, "2026-12-13"); row.Source != "override" || row.Tier != "easy" || row.Auto != string(want) {
		t.Errorf("override over combined = %+v", row)
	}
}
