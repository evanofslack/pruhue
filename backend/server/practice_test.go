package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/evanofslack/pruhue/prudle"
	"github.com/evanofslack/pruhue/schedule"
)

const pastURL = "https://www.prudentialcenter.com/experiences/events/2026-lighting/"

// practiced is seeded with past nights to deal: three of one color, three of
// two, one of three, and Read to a Child, which December lists.
func practiced(t *testing.T) *Server {
	t.Helper()
	s := seeded(t)
	n := func(d schedule.Date, cause string, colors ...schedule.ColorKey) schedule.Lighting {
		return schedule.Lighting{Date: d, Cause: cause, Colors: colors, Kind: schedule.Classify(cause),
			Program: schedule.ProgramRegular, Scheduled: true, SourceURL: pastURL}
	}
	if _, err := s.store.ApplyPage(t.Context(), pastURL, 2026, []schedule.Lighting{
		n("2026-03-01", "Alpha Rowing Club", schedule.Red),
		n("2026-03-02", "Bravo Book Drive", schedule.Blue),
		n("2026-03-03", "Charlie Garden Trust", schedule.Green),
		n("2026-03-04", "Delta Dance Theater", schedule.Red, schedule.White),
		n("2026-03-05", "Echo Music School", schedule.Blue, schedule.Gold),
		n("2026-03-08", "Golf Sailing Center", schedule.Green, schedule.Gold),
		n("2026-03-06", "Foxtrot Food Pantry", schedule.Red, schedule.White, schedule.Blue),
		n("2026-03-07", "Read to a Child", schedule.Orange),
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	return s
}

func practiceRound(t *testing.T, s *Server, round int) (PracticeRound, int) {
	t.Helper()
	rec := call(t, s, "GET", fmt.Sprintf("/api/v1/prudle/practice/rounds/%d", round), "", "")
	if rec.Code != 200 {
		return PracticeRound{}, rec.Code
	}
	return decodeAs[PracticeRound](t, rec.Body.Bytes()), rec.Code
}

func playPractice(t *testing.T, s *Server, token string, round int, n PracticeNight, guesses [][]schedule.ColorKey, shown bool) (PracticeSummary, int) {
	t.Helper()
	body, _ := json.Marshal(PracticeGameBody{Date: n.Date, Guesses: guesses, Shown: shown})
	rec := call(t, s, "PUT", fmt.Sprintf("/api/v1/me/prudle/practice/%d/%d", round, n.Slot), string(body), token)
	if rec.Code != 200 {
		return PracticeSummary{}, rec.Code
	}
	return decodeAs[PracticeSummary](t, rec.Body.Bytes()), rec.Code
}

func TestPracticeRounds(t *testing.T) {
	s := practiced(t)
	if _, code := practiceRound(t, s, 2); code != http.StatusNotFound {
		t.Errorf("round 2 before 1 = %d", code)
	}
	if _, code := practiceRound(t, s, 0); code != http.StatusBadRequest {
		t.Errorf("round 0 = %d", code)
	}
	one, code := practiceRound(t, s, 1)
	if code != 200 || len(one.Nights) != 5 {
		t.Fatalf("round 1 = %d %+v", code, one)
	}
	var sizes []int
	for i, n := range one.Nights {
		sizes = append(sizes, len(n.Colors))
		if n.Slot != i || n.Cause == "" || n.Worth != prudle.Tier(n.Tier).Worth() {
			t.Errorf("night = %+v", n)
		}
		if n.Cause == "Read to a Child" {
			t.Error("dealt a cause December lists")
		}
	}
	if !slices.Equal(sizes, prudle.Ramp) {
		t.Errorf("sizes = %v", sizes)
	}
	if again, _ := practiceRound(t, s, 1); !slices.EqualFunc(again.Nights, one.Nights, func(a, b PracticeNight) bool { return a.Date == b.Date }) {
		t.Errorf("round 1 moved: %+v", again)
	}
	// round 2 deals the one-color night round 1 left
	two, _ := practiceRound(t, s, 2)
	used := map[schedule.Date]bool{one.Nights[0].Date: true, one.Nights[1].Date: true}
	if used[two.Nights[0].Date] == used[two.Nights[1].Date] {
		t.Errorf("round 2's one-color nights = %v %v", two.Nights[0].Date, two.Nights[1].Date)
	}

	_, mom := person(t, s, "Mom", false)
	_, dad := person(t, s, "Dad", false)
	_, kid := person(t, s, "Kid", false)
	first := one.Nights[0]
	for _, c := range []struct {
		name    string
		n       PracticeNight
		guesses [][]schedule.ColorKey
		shown   bool
		want    int
	}{
		{"not over", first, [][]schedule.ColorKey{{"teal"}}, false, 422},
		{"a bad guess", first, [][]schedule.ColorKey{{"mauve"}}, false, 400},
		{"guessing on after a win", first, [][]schedule.ColorKey{first.Colors, {"teal"}}, false, 400},
		{"another night", PracticeNight{Slot: 0, Date: "2026-03-07"}, nil, true, 409},
	} {
		if _, code := playPractice(t, s, mom, 1, c.n, c.guesses, c.shown); code != c.want {
			t.Errorf("%s = %d, want %d", c.name, code, c.want)
		}
	}
	if _, code := playPractice(t, s, "", 1, first, [][]schedule.ColorKey{first.Colors}, false); code != 401 {
		t.Errorf("signed out = %d", code)
	}

	sum, _ := playPractice(t, s, mom, 1, first, [][]schedule.ColorKey{first.Colors}, false)
	if len(sum.Rounds) != 1 || sum.Next != 1 || len(sum.Rounds[0].Nights) != 1 || !sum.Rounds[0].Nights[0].CalledIt {
		t.Fatalf("after one night = %+v", sum)
	}
	worth := first.Worth
	if sum.Rounds[0].Points != worth+worth/5 || sum.Rounds[0].Rank != 0 {
		t.Errorf("round so far = %+v", sum.Rounds[0])
	}
	// the first result stands
	sum, _ = playPractice(t, s, mom, 1, first, nil, true)
	if sum.Rounds[0].Points != worth+worth/5 {
		t.Errorf("replaced = %+v", sum.Rounds[0])
	}

	// December lists a dealt cause: the slot swaps to another night of its
	// size, and Mom's game of the old one stands
	swapped := one.Nights[2]
	if _, err := s.store.ApplyPage(t.Context(), "https://example.com/more", 2026, []schedule.Lighting{{
		Date: "2026-12-20", Cause: swapped.Cause, Colors: []schedule.ColorKey{"purple"}, Kind: schedule.KindCivic,
		Program: schedule.ProgramNights, Scheduled: true, SourceURL: "https://example.com/more",
	}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	one, _ = practiceRound(t, s, 1)
	if n := one.Nights[2]; n.Date == swapped.Date || len(n.Colors) != 2 || n.Cause == swapped.Cause {
		t.Errorf("not swapped: %+v", n)
	}
	if _, code := playPractice(t, s, mom, 1, swapped, nil, true); code != 409 {
		t.Errorf("the swapped-out night = %d", code)
	}

	// Mom and Dad finish round 1 (Mom peeks at the rest), Kid doesn't
	for _, n := range one.Nights[1:] {
		sum, _ = playPractice(t, s, mom, 1, n, nil, true)
	}
	for _, n := range one.Nights {
		playPractice(t, s, dad, 1, n, [][]schedule.ColorKey{n.Colors}, false)
	}
	playPractice(t, s, kid, 1, first, nil, true)
	sum = decodeAs[PracticeSummary](t, call(t, s, "GET", "/api/v1/me/prudle/practice", "", mom).Body.Bytes())
	if sum.Next != 2 || sum.Rounds[0].Rank != 2 || sum.Rounds[0].Players != 2 || len(sum.Rounds[0].Nights) != 5 {
		t.Errorf("Mom's rounds = %+v", sum)
	}
	if k := decodeAs[PracticeSummary](t, call(t, s, "GET", "/api/v1/me/prudle/practice", "", kid).Body.Bytes()); k.Next != 1 {
		t.Errorf("Kid's next = %+v", k)
	}
	res := decodeAs[PracticeResults](t, call(t, s, "GET", "/api/v1/prudle/practice/rounds/1/results", "", mom).Body.Bytes())
	if res.Locked || len(res.Players) != 2 || res.Players[0].Name != "Dad" || res.Players[1].Points != sum.Rounds[0].Points {
		t.Errorf("results = %+v", res)
	}
	if res := decodeAs[PracticeResults](t, call(t, s, "GET", "/api/v1/prudle/practice/rounds/1/results", "", kid).Body.Bytes()); !res.Locked || len(res.Players) != 0 {
		t.Errorf("Kid's results = %+v", res)
	}
	p := decodeAs[Person](t, call(t, s, "GET", "/api/v1/users/"+itoa(res.Players[0].UserID), "", kid).Body.Bytes())
	if p.PracticeRounds != 1 || p.PracticeBest != res.Players[0].Points {
		t.Errorf("Dad's page = %+v", p)
	}
}
