package server

import (
	"encoding/json"
	"fmt"
	"github.com/evanofslack/pruhue/clue"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/evanofslack/pruhue/config"
	"github.com/evanofslack/pruhue/prudle"
	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
)

const pastURL = "https://www.prudentialcenter.com/experiences/events/2026-lighting/"

// practiced is seeded with ten past March nights (two rounds once built),
// Read to a Child among them, which December lists. Rounds are built.
func practiced(t *testing.T) *Server {
	t.Helper()
	s := seeded(t)
	addPast(t, s)
	if err := s.BuildPractice(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s
}

func addPast(t *testing.T, s *Server) {
	t.Helper()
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
		n("2026-03-06", "Foxtrot Food Pantry", schedule.Red, schedule.White, schedule.Blue),
		n("2026-03-07", "Read to a Child", schedule.Orange),
		n("2026-03-08", "Golf Sailing Center", schedule.Green, schedule.Gold),
		n("2026-03-09", "Hotel Hope Shelter", schedule.Purple),
		n("2026-03-10", "India Ink Press", schedule.Teal),
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func cards(t *testing.T, s *Server, token string) []PracticeRoundCard {
	t.Helper()
	return decodeAs[PracticeRounds](t, call(t, s, "GET", "/api/v1/prudle/practice/rounds", "", token).Body.Bytes()).Rounds
}

func TestPracticeBuild(t *testing.T) {
	s := practiced(t)
	if err := s.BuildPractice(t.Context()); err != nil {
		t.Fatal(err)
	}
	cs := cards(t, s, "")
	if len(cs) != 2 {
		t.Fatalf("cards = %+v", cs)
	}
	one, _ := practiceRound(t, s, 1)
	two, _ := practiceRound(t, s, 2)
	if len(one.Nights) != 5 || one.Nights[0].Date != "2026-03-01" || one.Nights[4].Date != "2026-03-05" {
		t.Errorf("round 1 = %+v", one)
	}
	// Read to a Child rests until January: round 2 plays as four
	if len(two.Nights) != 4 || slices.ContainsFunc(two.Nights, func(n PracticeNight) bool { return n.Date == "2026-03-07" }) {
		t.Errorf("round 2 = %+v", two)
	}
	_, mom := person(t, s, "Mom", false)
	if _, code := playPractice(t, s, mom, 2, PracticeNight{Slot: 1, Date: "2026-03-07"}, nil, true); code != 404 {
		t.Errorf("a resting night = %d", code)
	}
	// a second listed cause: the whole round rests
	if _, err := s.store.ApplyPage(t.Context(), "https://example.com/more", 2026, []schedule.Lighting{{
		Date: "2026-12-20", Cause: "Golf Sailing Center", Colors: []schedule.ColorKey{"purple"}, Kind: schedule.KindCivic,
		Program: schedule.ProgramNights, Scheduled: true, SourceURL: "https://example.com/more",
	}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, code := practiceRound(t, s, 2); code != 404 || len(cards(t, s, "")) != 1 {
		t.Errorf("round 2 should rest, %d", code)
	}
	// January: nothing rests, and last December's nights make a round
	s.now = func() time.Time { return time.Date(2027, 1, 2, 19, 0, 0, 0, schedule.Boston) }
	if two, _ := practiceRound(t, s, 2); len(two.Nights) != 5 {
		t.Errorf("round 2 in January = %+v", two)
	}
	if err := s.BuildPractice(t.Context()); err != nil {
		t.Fatal(err)
	}
	if three, _ := practiceRound(t, s, 3); len(three.Nights) != 5 || three.Nights[0].Date != "2026-12-10" {
		t.Errorf("round 3 = %+v", three)
	}
}

func TestPracticeBuildWaitsForClues(t *testing.T) {
	s := seededWith(t, func(c *config.Config) { c.LLMAPIKey, c.LLMModel = "k", "m" })
	addPast(t, s)
	if err := s.BuildPractice(t.Context()); err != nil {
		t.Fatal(err)
	}
	if cs := cards(t, s, ""); len(cs) != 0 {
		t.Fatalf("built before any ranking: %+v", cs)
	}
	rank := func(prompt int) {
		for _, d := range []schedule.Date{"2026-03-01", "2026-03-02", "2026-03-03", "2026-03-04", "2026-03-05", "2026-03-08"} {
			if err := s.store.SaveClueRanking(t.Context(), store.ClueRanking{Date: d, Cause: "x", Prompt: prompt,
				Model: "m", CreatedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
		}
	}
	// an old prompt's rankings don't count: the round waits for the current one's
	rank(1)
	if err := s.BuildPractice(t.Context()); err != nil {
		t.Fatal(err)
	}
	if cs := cards(t, s, ""); len(cs) != 0 {
		t.Fatalf("built on prompt 1 rankings: %+v", cs)
	}
	rank(clue.Prompt)
	if err := s.BuildPractice(t.Context()); err != nil {
		t.Fatal(err)
	}
	if cs := cards(t, s, ""); len(cs) != 1 || cs[0].From != "2026-03-01" {
		t.Errorf("cards = %+v", cs)
	}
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
	if _, code := practiceRound(t, s, 9); code != http.StatusNotFound {
		t.Errorf("round 9 = %d", code)
	}
	if _, code := practiceRound(t, s, 0); code != http.StatusBadRequest {
		t.Errorf("round 0 = %d", code)
	}
	one, code := practiceRound(t, s, 1)
	if code != 200 || len(one.Nights) != 5 {
		t.Fatalf("round 1 = %d %+v", code, one)
	}
	for i, n := range one.Nights {
		if n.Slot != i || n.Cause == "" || n.Worth != prudle.Tier(n.Tier).Worth() {
			t.Errorf("night = %+v", n)
		}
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

	// any round can be played first
	two, _ := practiceRound(t, s, 2)
	sum, _ := playPractice(t, s, mom, 2, two.Nights[0], nil, true)
	if sum.Next != 2 || sum.Left != 2 {
		t.Errorf("started round 2 = %+v", sum)
	}
	sum, _ = playPractice(t, s, mom, 1, first, [][]schedule.ColorKey{first.Colors}, false)
	if len(sum.Rounds) != 2 || sum.Rounds[1].Round != 1 || !sum.Rounds[1].Nights[0].CalledIt {
		t.Fatalf("after one night = %+v", sum)
	}
	worth := first.Worth
	if sum.Rounds[1].Points != worth+worth/5 || sum.Total != worth+worth/5 || len(sum.Rounds[1].Nights[0].Rows) != 1 {
		t.Errorf("round so far = %+v", sum)
	}
	// the first result stands
	if sum, _ = playPractice(t, s, mom, 1, first, nil, true); sum.Rounds[1].Points != worth+worth/5 {
		t.Errorf("replaced = %+v", sum.Rounds[1])
	}

	// Mom and Dad finish round 1 (Mom peeks at the rest), Kid doesn't
	for _, n := range one.Nights[1:] {
		playPractice(t, s, mom, 1, n, nil, true)
	}
	for _, n := range one.Nights {
		playPractice(t, s, dad, 1, n, [][]schedule.ColorKey{n.Colors}, false)
	}
	playPractice(t, s, kid, 1, first, nil, true)
	sum = decodeAs[PracticeSummary](t, call(t, s, "GET", "/api/v1/me/prudle/practice", "", mom).Body.Bytes())
	if sum.Next != 2 || sum.Left != 1 || sum.Rounds[1].Rank != 2 || sum.Rounds[1].Players != 2 || !sum.Rounds[1].Done {
		t.Errorf("Mom's rounds = %+v", sum)
	}
	// the list: round 2 (started) first for Mom, finished round 1 last
	if cs := cards(t, s, mom); cs[0].Round != 2 || cs[1].Round != 1 || cs[1].Finished != 2 || cs[1].Best < cs[1].Average {
		t.Errorf("Mom's cards = %+v", cs)
	}
	res := decodeAs[PracticeResults](t, call(t, s, "GET", "/api/v1/prudle/practice/rounds/1/results", "", mom).Body.Bytes())
	if res.Locked || len(res.Players) != 2 || res.Players[0].Name != "Dad" || len(res.Players[0].Nights[0].Rows) == 0 {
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
