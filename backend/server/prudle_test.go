package server

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/evanofslack/pruhue/schedule"
)

// seeded's tonight is Dec 12, 2026: blue, pink and gold for Stepping Strong.

func guessAs(t *testing.T, s *Server, token, date, colors string) (PrudleState, int) {
	t.Helper()
	rec := call(t, s, "POST", "/api/v1/me/prudle/"+date+"/guesses", `{"colors":`+colors+`}`, token)
	if rec.Code != http.StatusOK {
		return PrudleState{}, rec.Code
	}
	return decodeAs[PrudleState](t, rec.Body.Bytes()), rec.Code
}

func TestPrudleGame(t *testing.T) {
	s := seeded(t)
	_, mom := person(t, s, "Mom", false)

	rec := call(t, s, "GET", "/api/v1/me/prudle/2026-12-12", "", mom)
	st := decodeAs[PrudleState](t, rec.Body.Bytes())
	if rec.Code != 200 || !st.CanPlay || st.Answer != nil || !strings.HasPrefix(st.Cause, "The Gillian") || st.Tries != 6 {
		t.Fatalf("fresh game = %d %+v", rec.Code, st)
	}
	if strings.Contains(rec.Body.String(), "pink") {
		t.Errorf("the answer leaked: %s", rec.Body.String())
	}

	st, _ = guessAs(t, s, mom, "2026-12-12", `["blue","red","green"]`)
	if st.Turns[0].Count != "exact" || !slices.Equal(st.Found, []schedule.ColorKey{"blue"}) ||
		len(st.Out) != 2 || st.Answer != nil || st.Status != "playing" {
		t.Errorf("first guess = %+v", st)
	}
	for _, c := range []struct {
		body string
		want int
	}{
		{`["blue"]`, 400}, // found
		{`["red"]`, 400},  // out
		{`["mauve"]`, 400},
		{`["a","b","c"]`, 400},
		{`["pink","gold","teal"]`, 400}, // blue rides along: 4
		{`["pink"]`, 200},               // blue and pink: not yet
		{`["gold"]`, 200},               // blue, pink and gold
		{`["teal"]`, 422},               // over
	} {
		if _, code := guessAs(t, s, mom, "2026-12-12", c.body); code != c.want {
			t.Errorf("guess %s = %d, want %d", c.body, code, c.want)
		}
	}
	st = decodeAs[PrudleState](t, call(t, s, "GET", "/api/v1/me/prudle/2026-12-12", "", mom).Body.Bytes())
	if st.Status != "won" || st.CanPlay || len(st.Answer) != 3 || len(st.Turns) != 3 || !st.Turns[2].Picks[0].Carried {
		t.Errorf("won = %+v", st)
	}

	for date, want := range map[string]int{
		"2026-12-13": 422, // not open yet
		"2026-12-11": 404, // not listed: no Prudle
		"2026-11-30": 404, // not December
		"2026-12-10": 422, // past: look, don't play
	} {
		if _, code := guessAs(t, s, mom, date, `["red"]`); code != want {
			t.Errorf("guess %s = %d, want %d", date, code, want)
		}
	}
	// a past night shows its answer
	past := decodeAs[PrudleState](t, call(t, s, "GET", "/api/v1/me/prudle/2026-12-10", "", mom).Body.Bytes())
	if past.CanPlay || !slices.Equal(past.Answer, []schedule.ColorKey{"red"}) {
		t.Errorf("past = %+v", past)
	}
	if rec := call(t, s, "GET", "/api/v1/me/prudle/2026-12-12", "", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("signed out = %d", rec.Code)
	}
}

func TestPrudleLoseAndPass(t *testing.T) {
	s := seeded(t)
	_, evan := person(t, s, "Evan", false)
	// tonight is blue, pink, gold: five wrong guesses still play, the sixth loses
	for i, c := range []string{"green", "teal", "black", "white", "silver"} {
		st, _ := guessAs(t, s, evan, "2026-12-12", `["`+c+`"]`)
		if st.Status != "playing" || len(st.Turns) != i+1 {
			t.Fatalf("miss %d = %+v", i+1, st)
		}
	}
	st, _ := guessAs(t, s, evan, "2026-12-12", `["rainbow"]`)
	if st.Status != "lost" || len(st.Answer) != 3 {
		t.Errorf("lost = %+v", st)
	}

	_, nana := person(t, s, "Nana", false)
	rec := call(t, s, "POST", "/api/v1/me/prudle/2026-12-12/pass", `{}`, nana)
	st = decodeAs[PrudleState](t, rec.Body.Bytes())
	if rec.Code != 200 || st.Status != "passed" || len(st.Answer) != 3 {
		t.Errorf("pass = %d %+v", rec.Code, st)
	}
	if _, code := guessAs(t, s, nana, "2026-12-12", `["blue"]`); code != 422 {
		t.Errorf("guess after pass = %d", code)
	}
}

func TestPrudleSummary(t *testing.T) {
	s := seeded(t)
	_, mom := person(t, s, "Mom", false)
	sum := decodeAs[PrudleSummary](t, call(t, s, "GET", "/api/v1/me/prudle", "", mom).Body.Bytes())
	if !sum.Season || !sum.Playable || sum.Off || sum.Done || len(sum.Games) != 0 {
		t.Errorf("before = %+v", sum)
	}
	// won last night and tonight: a streak of two
	s.now = func() time.Time { return time.Date(2026, 12, 10, 20, 0, 0, 0, schedule.Boston) }
	guessAs(t, s, mom, "2026-12-10", `["red"]`)
	s.now = func() time.Time { return time.Date(2026, 12, 12, 19, 0, 0, 0, schedule.Boston) }
	sum = decodeAs[PrudleSummary](t, call(t, s, "GET", "/api/v1/me/prudle", "", mom).Body.Bytes())
	if sum.Won != 1 || sum.Streak != 0 || sum.Done {
		t.Errorf("after the 10th = %+v (the 11th broke it)", sum)
	}
	guessAs(t, s, mom, "2026-12-12", `["blue","pink","gold"]`)
	sum = decodeAs[PrudleSummary](t, call(t, s, "GET", "/api/v1/me/prudle", "", mom).Body.Bytes())
	if sum.Won != 2 || sum.Streak != 1 || !sum.Done || len(sum.Games) != 2 {
		t.Errorf("after tonight = %+v", sum)
	}

	if rec := call(t, s, "PUT", "/api/v1/me/prudle/settings", `{"off":true}`, mom); rec.Code != 200 {
		t.Fatalf("settings = %d", rec.Code)
	}
	sum = decodeAs[PrudleSummary](t, call(t, s, "GET", "/api/v1/me/prudle", "", mom).Body.Bytes())
	if !sum.Off {
		t.Error("not off")
	}

	s.now = func() time.Time { return time.Date(2026, 11, 26, 19, 0, 0, 0, schedule.Boston) }
	sum = decodeAs[PrudleSummary](t, call(t, s, "GET", "/api/v1/me/prudle", "", mom).Body.Bytes())
	if sum.Season || sum.Playable {
		t.Errorf("November = %+v", sum)
	}
}

func TestPrudleNight(t *testing.T) {
	s := seeded(t)
	_, mom := person(t, s, "Mom", false)
	_, evan := person(t, s, "Evan", false)
	guessAs(t, s, mom, "2026-12-12", `["blue","red"]`)
	guessAs(t, s, mom, "2026-12-12", `["pink","gold"]`)

	night := func(token string) PrudleNight {
		return decodeAs[PrudleNight](t, call(t, s, "GET", "/api/v1/prudle/2026-12-12", "", token).Body.Bytes())
	}
	if n := night(evan); !n.Locked || len(n.Players) != 0 {
		t.Errorf("before Evan plays = %+v", n)
	}
	guessAs(t, s, evan, "2026-12-12", `["green"]`)
	// mid-game, nobody's guesses (so none of their colors) go out
	if rec := call(t, s, "GET", "/api/v1/prudle/2026-12-12", "", evan); strings.Contains(rec.Body.String(), `"key"`) ||
		strings.Contains(rec.Body.String(), `"rows"`) {
		t.Errorf("still playing sends guesses: %s", rec.Body)
	}
	if n := night(evan); !n.Locked || len(n.Players) != 0 {
		t.Errorf("still playing = %+v", n)
	}
	call(t, s, "POST", "/api/v1/me/prudle/2026-12-12/pass", `{}`, evan)
	rec := call(t, s, "GET", "/api/v1/prudle/2026-12-12", "", evan)
	n := decodeAs[PrudleNight](t, rec.Body.Bytes())
	if n.Locked || len(n.Players) != 2 || n.Players[0].Name != "Mom" || n.Players[0].Mine || !n.Players[1].Mine {
		t.Fatalf("after = %+v", n)
	}
	if !slices.Equal(n.Players[0].Rows[0].Marks, []string{"hit", "close"}) || len(n.Players[0].Rows) != 2 ||
		!slices.Equal(n.Players[0].Rows[1].Marks, []string{"hit", "hit", "hit"}) {
		t.Errorf("rows = %+v", n.Players[0].Rows)
	}
	// open to Evan (he's seen the answer), so each guess comes with its colors
	if got := n.Players[0].Rows[0].Picks; len(got) != 2 || got[0].Key != "blue" || got[0].Mark != "hit" ||
		got[1].Key != "red" || got[1].Mark != "close" {
		t.Errorf("picks = %+v", got)
	}
	if n := night(mom); n.Locked {
		t.Error("Mom is done")
	}
	if rec := call(t, s, "GET", "/api/v1/prudle/2026-12-12", "", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("signed out = %d", rec.Code)
	}
}

func prudleState(t *testing.T, s *Server, token, date string) PrudleState {
	t.Helper()
	return decodeAs[PrudleState](t, call(t, s, "GET", "/api/v1/me/prudle/"+date, "", token).Body.Bytes())
}

func TestPrudleScore(t *testing.T) {
	s := seeded(t)
	_, mom := person(t, s, "Mom", false)
	_, dad := person(t, s, "Dad", false)
	_, kid := person(t, s, "Kid", false)
	_, admin := person(t, s, "Admin", true)

	// nothing listed before Dec 1: palette order, par 5 for tonight, medium
	st, _ := guessAs(t, s, mom, "2026-12-12", `["blue","red"]`)
	if st.Score != nil {
		t.Fatalf("a score while playing: %+v", st.Score)
	}
	rec := call(t, s, "GET", "/api/v1/me/prudle/2026-12-12", "", mom)
	if strings.Contains(rec.Body.String(), "tier") || strings.Contains(rec.Body.String(), "worth") {
		t.Errorf("the tier leaked while playing: %s", rec.Body.String())
	}
	if locked := decodeAs[PrudleNight](t, call(t, s, "GET", "/api/v1/prudle/2026-12-12", "", mom).Body.Bytes()); locked.Tier != "" {
		t.Errorf("family night's tier before mom's done: %+v", locked)
	}
	guessAs(t, s, mom, "2026-12-12", `["pink","gold"]`)
	st = prudleState(t, s, mom, "2026-12-12")
	if want := (PrudleScore{Tier: "medium", Worth: 20, Wrong: 1, Points: 18}); st.Score == nil || *st.Score != want {
		t.Errorf("mom's score = %+v, want %+v", st.Score, want)
	}

	// right first time: Called it
	guessAs(t, s, dad, "2026-12-12", `["gold","blue","pink"]`)
	if sc := prudleState(t, s, dad, "2026-12-12").Score; sc == nil || !sc.CalledIt || sc.Bonus != 4 || sc.Points != 24 {
		t.Errorf("dad's score = %+v", sc)
	}

	// just show me: 0, with the night's worth
	call(t, s, "POST", "/api/v1/me/prudle/2026-12-12/pass", "{}", kid)
	if sc := prudleState(t, s, kid, "2026-12-12").Score; sc == nil || sc.Points != 0 || sc.Worth != 20 {
		t.Errorf("kid's score = %+v", sc)
	}

	night := decodeAs[PrudleNight](t, call(t, s, "GET", "/api/v1/prudle/2026-12-12", "", mom).Body.Bytes())
	points := map[string]int{}
	for _, p := range night.Players {
		points[p.Name] = p.Points
	}
	if night.Tier != "medium" || night.Worth != 20 || points["Mom"] != 18 || points["Dad"] != 24 || points["Kid"] != 0 {
		t.Errorf("family night = %+v", night)
	}

	// the admin's call beats the par, and null goes back to it
	if rec := call(t, s, "PUT", "/api/v1/admin/prudle/difficulty/2026-12-12", `{"tier":"hard"}`, mom); rec.Code != http.StatusForbidden {
		t.Errorf("not an admin = %d", rec.Code)
	}
	if rec := call(t, s, "PUT", "/api/v1/admin/prudle/difficulty/2026-12-12", `{"tier":"brutal"}`, admin); rec.Code != http.StatusBadRequest {
		t.Errorf("bad tier = %d", rec.Code)
	}
	if rec := call(t, s, "PUT", "/api/v1/admin/prudle/difficulty/2026-12-12", `{"tier":"hard"}`, admin); rec.Code != 200 {
		t.Fatalf("override = %d %s", rec.Code, rec.Body.String())
	}
	if sc := prudleState(t, s, mom, "2026-12-12").Score; sc.Tier != "hard" || sc.Points != 28 {
		t.Errorf("overridden = %+v", sc)
	}
	list := decodeAs[AdminPrudle](t, call(t, s, "GET", "/api/v1/admin/prudle?year=2026", "", admin).Body.Bytes())
	var row AdminPrudleNight
	for _, n := range list.Nights {
		if n.Date == "2026-12-12" {
			row = n
		}
	}
	if len(list.Nights) != 4 || row.LightsPar != 5 || row.Tier != "hard" || row.Source != "override" || row.Override != "hard" || row.Auto != "medium" {
		t.Errorf("admin list = %+v", list)
	}
	call(t, s, "PUT", "/api/v1/admin/prudle/difficulty/2026-12-12", `{"tier":null}`, admin)
	if sc := prudleState(t, s, mom, "2026-12-12").Score; sc.Tier != "medium" {
		t.Errorf("cleared = %+v", sc)
	}

	// a November night lit the same colors: they lead the order, par 0, easy
	if _, err := s.store.ApplyPage(t.Context(), "https://example.com/2026", 2026, []schedule.Lighting{{
		Date: "2026-11-02", Cause: "Something", Colors: []schedule.ColorKey{"pink", "gold", "blue"},
		Kind: schedule.KindCivic, Program: schedule.ProgramRegular, Scheduled: true, SourceURL: "https://example.com/2026",
	}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if sc := prudleState(t, s, mom, "2026-12-12").Score; sc.Tier != "easy" || sc.Points != 8 {
		t.Errorf("after november = %+v", sc)
	}
}

func putGame(t *testing.T, s *Server, token, date, body string) (PrudleState, int) {
	t.Helper()
	rec := call(t, s, "PUT", "/api/v1/me/prudle/"+date, body, token)
	if rec.Code != http.StatusOK {
		return PrudleState{}, rec.Code
	}
	return decodeAs[PrudleState](t, rec.Body.Bytes()), rec.Code
}

// A game played signed out comes over on sign-in: replayed, scored, kept once.
func TestPrudleSendGame(t *testing.T) {
	s := seeded(t)
	_, mom := person(t, s, "Mom", false)
	st, code := putGame(t, s, mom, "2026-12-12", `{"guesses":[["blue","red"],["pink","gold"]],"shown":false}`)
	if code != 200 || st.Status != "won" || st.CanPlay || len(st.Turns) != 2 || st.Score == nil || st.Score.Points == 0 {
		t.Fatalf("sent win = %d %+v", code, st)
	}
	// the first one kept stands
	st, _ = putGame(t, s, mom, "2026-12-12", `{"guesses":[],"shown":true}`)
	if st.Status != "won" || len(st.Turns) != 2 {
		t.Errorf("sent again = %+v", st)
	}

	_, dad := person(t, s, "Dad", false)
	if st, _ = putGame(t, s, dad, "2026-12-12", `{"guesses":[],"shown":true}`); st.Status != "passed" || len(st.Answer) != 3 {
		t.Errorf("shown = %+v", st)
	}

	// unfinished carries on here
	_, nana := person(t, s, "Nana", false)
	if st, _ = putGame(t, s, nana, "2026-12-12", `{"guesses":[["green"]],"shown":false}`); st.Status != "playing" || st.Answer != nil {
		t.Errorf("unfinished = %+v", st)
	}
	if st, _ = guessAs(t, s, nana, "2026-12-12", `["blue","pink","gold"]`); st.Status != "won" || len(st.Turns) != 2 {
		t.Errorf("carried on = %+v", st)
	}

	// nothing played keeps nothing
	_, kid := person(t, s, "Kid", false)
	putGame(t, s, kid, "2026-12-12", `{"guesses":[],"shown":false}`)
	if st, _ = guessAs(t, s, kid, "2026-12-12", `["blue"]`); len(st.Turns) != 1 {
		t.Errorf("after an empty send = %+v", st)
	}

	_, aunt := person(t, s, "Aunt", false)
	for _, c := range []struct {
		date, body string
		want       int
	}{
		{"2026-12-12", `{"guesses":[["mauve"]]}`, 400},
		{"2026-12-12", `{"guesses":[["blue","pink","gold"],["red"]]}`, 400}, // past the win
		{"2026-12-10", `{"guesses":[["red"]]}`, 422},
		{"2026-12-13", `{"guesses":[["red"]]}`, 422},
	} {
		if _, code := putGame(t, s, aunt, c.date, c.body); code != c.want {
			t.Errorf("send %s %s = %d, want %d", c.date, c.body, code, c.want)
		}
	}
	if _, code := putGame(t, s, "", "2026-12-12", `{"guesses":[]}`); code != http.StatusUnauthorized && code != http.StatusForbidden {
		t.Errorf("signed out = %d", code)
	}
}
