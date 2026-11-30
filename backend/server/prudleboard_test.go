package server

import (
	"slices"
	"testing"
	"time"

	"github.com/evanofslack/pruhue/schedule"
)

func leaderboard(t *testing.T, s *Server, token string) PrudleLeaderboard {
	t.Helper()
	rec := call(t, s, "GET", "/api/v1/prudle/leaderboard", "", token)
	if rec.Code != 200 {
		t.Fatalf("leaderboard = %d %s", rec.Code, rec.Body.String())
	}
	return decodeAs[PrudleLeaderboard](t, rec.Body.Bytes())
}

func TestPrudleLeaderboard(t *testing.T) {
	s := seeded(t)
	_, mom := person(t, s, "Mom", false)
	_, dad := person(t, s, "Dad", false)
	_, kid := person(t, s, "Kid", false)
	_, evan := person(t, s, "Evan", false)

	// Dec 10 (red): Mom calls it, Dad gets it with one wrong, Kid peeks
	s.now = func() time.Time { return time.Date(2026, 12, 10, 20, 0, 0, 0, schedule.Boston) }
	guessAs(t, s, mom, "2026-12-10", `["red"]`)
	guessAs(t, s, dad, "2026-12-10", `["blue"]`)
	guessAs(t, s, dad, "2026-12-10", `["red"]`)
	call(t, s, "POST", "/api/v1/me/prudle/2026-12-10/pass", "{}", kid)

	// tonight, Dec 12: Mom plays; Evan hasn't, so tonight counts for nobody he sees
	s.now = func() time.Time { return time.Date(2026, 12, 12, 19, 0, 0, 0, schedule.Boston) }
	guessAs(t, s, mom, "2026-12-12", `["blue","pink","gold"]`)
	b := leaderboard(t, s, evan)
	if len(b.Nights) != 1 || b.Nights[0].Date != "2026-12-10" || b.Possible != b.Nights[0].Worth {
		t.Fatalf("Evan's nights = %+v", b)
	}
	worth := b.Nights[0].Worth
	names := func(b PrudleLeaderboard) []string {
		var out []string
		for _, p := range b.People {
			out = append(out, p.Name)
		}
		return out
	}
	if !slices.Equal(names(b), []string{"Mom", "Dad", "Kid"}) {
		t.Errorf("order = %v", names(b))
	}
	m := b.People[0]
	if m.Total != worth+worth/5 || m.CalledIts != 1 || m.Played != 1 || m.Wins != 1 || m.Rank != 1 || m.Possible != worth || len(m.Nights) != 1 {
		t.Errorf("Mom before Evan plays = %+v", m)
	}
	if d := b.People[1]; d.Total != worth-2 || d.Wrong != 1 || d.Rank != 2 {
		t.Errorf("Dad = %+v", d)
	}
	if k := b.People[2]; k.Total != 0 || k.Wins != 0 || k.Played != 1 || k.Nights[0].Status != "passed" {
		t.Errorf("Kid = %+v", k)
	}

	// Mom has finished tonight, so she sees it
	if b := leaderboard(t, s, mom); len(b.Nights) != 2 || len(b.People[0].Nights) != 2 || !b.People[0].Mine || b.People[0].Streak != 1 {
		t.Errorf("Mom's view = %+v", b)
	}
	// Evan finishes tonight: it opens for him, and a missed night is 0 for the rest
	call(t, s, "POST", "/api/v1/me/prudle/2026-12-12/pass", "{}", evan)
	b = leaderboard(t, s, evan)
	if len(b.Nights) != 2 || b.Possible != b.Nights[0].Worth+b.Nights[1].Worth || len(b.People) != 4 {
		t.Fatalf("after Evan plays = %+v", b)
	}
	if d := b.People[1]; d.Name != "Dad" || d.Possible != b.Possible || d.Played != 1 {
		t.Errorf("Dad missed tonight = %+v", d)
	}
	// Evan and Kid both have 0 and no wrong colors: level, sharing a rank
	if b.People[2].Rank != 3 || b.People[3].Rank != 3 {
		t.Errorf("level ranks = %+v", b.People[2:])
	}

	// the person page has the same place
	p := decodeAs[Person](t, call(t, s, "GET", "/api/v1/users/"+itoa(b.People[1].UserID), "", evan).Body.Bytes())
	if p.PrudleRank != 2 || p.PrudlePoints != worth-2 || p.PrudlePossible != b.Possible {
		t.Errorf("Dad's page = %+v", p)
	}

	if rec := call(t, s, "GET", "/api/v1/prudle/leaderboard", "", ""); rec.Code != 401 {
		t.Errorf("signed out = %d", rec.Code)
	}
	if rec := call(t, s, "GET", "/api/v1/prudle/leaderboard?year=soon", "", mom); rec.Code != 400 {
		t.Errorf("bad year = %d", rec.Code)
	}
	if b := decodeAs[PrudleLeaderboard](t, call(t, s, "GET", "/api/v1/prudle/leaderboard?year=2027", "", mom).Body.Bytes()); len(b.People) != 0 || len(b.Nights) != 0 {
		t.Errorf("next year = %+v", b)
	}
}

func TestRankStandings(t *testing.T) {
	ps := []PrudleStanding{
		{UserID: 1, Total: 20, Wrong: 3},
		{UserID: 2, Total: 30, Wrong: 9},
		{UserID: 3, Total: 20, Wrong: 1},
		{UserID: 4, Total: 20, Wrong: 3, CalledIts: 1},
		{UserID: 5, Total: 20, Wrong: 3},
	}
	rankStandings(ps)
	var ids, ranks []int
	for _, p := range ps {
		ids, ranks = append(ids, int(p.UserID)), append(ranks, p.Rank)
	}
	if !slices.Equal(ids, []int{2, 3, 4, 1, 5}) || !slices.Equal(ranks, []int{1, 2, 3, 4, 4}) {
		t.Errorf("ids %v ranks %v", ids, ranks)
	}
}
