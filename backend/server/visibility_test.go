package server

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
)

// TestVisibilityRoutes checks that every route showing other people keeps to
// the groups rule: family and public don't see each other until family joins
// the public, and a private person vanishes for everyone else.
func TestVisibilityRoutes(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	momU, mom := person(t, s, "Mom", false)
	annU, ann := personIn(t, s, "Ann", false, store.GroupPublic)
	_, boss := person(t, s, "Boss", true)
	const night = "2026-12-12"
	call(t, s, "PUT", "/api/v1/me/sightings/"+night, `{"rating":5}`, mom)
	upload(t, s, night, "image/jpeg", testJPEG(t, 100, 100), ann)
	call(t, s, "PUT", "/api/v1/me/reports/"+night, `{"colors":["red"]}`, mom)
	call(t, s, "PUT", "/api/v1/me/reports/"+night, `{"colors":["red"]}`, ann)
	call(t, s, "POST", "/api/v1/me/prudle/"+night+"/pass", `{}`, mom)
	call(t, s, "POST", "/api/v1/me/prudle/"+night+"/pass", `{}`, ann)
	call(t, s, "POST", "/api/v1/me/prudle/"+night+"/pass", `{}`, boss)
	// Ann called an earlier night, so she has a badge as Mom does
	if err := s.store.SavePrudleGame(ctx, store.PrudleGame{UserID: annU.ID, Date: "2026-12-10", Answer: []schedule.ColorKey{schedule.Red},
		Guesses: [][]schedule.ColorKey{{schedule.Red}}, Status: store.PrudleWon, CreatedAt: s.now(), FinishedAt: s.now()}); err != nil {
		t.Fatal(err)
	}
	// and all three finish practice round 1
	addPast(t, s)
	if err := s.BuildPractice(ctx); err != nil {
		t.Fatal(err)
	}
	round, _ := practiceRound(t, s, 1)
	for _, token := range []string{mom, ann, boss} {
		for _, n := range round.Nights {
			playPractice(t, s, token, 1, n, nil, true)
		}
	}
	annPhoto := decodeAs[NightSightings](t, call(t, s, "GET", "/api/v1/sightings/"+night, "", ann).Body.Bytes())
	if len(annPhoto.Sightings) != 1 || annPhoto.Sightings[0].Photo == nil {
		t.Fatalf("ann's own night = %+v", annPhoto)
	}
	photo := "/api/v1/photos/" + annPhoto.Sightings[0].Photo.SHA256 + "/thumb.jpg"

	// who each token sees on every route, by name
	seen := func(token string) map[string][]string {
		out := map[string][]string{}
		for _, x := range decodeAs[NightSightings](t, call(t, s, "GET", "/api/v1/sightings/"+night, "", token).Body.Bytes()).Sightings {
			out["night"] = append(out["night"], x.Name)
		}
		for _, x := range decodeAs[RecentSightings](t, call(t, s, "GET", "/api/v1/sightings/recent", "", token).Body.Bytes()).Sightings {
			out["recent"] = append(out["recent"], x.Name)
		}
		for _, x := range decodeAs[NightReports](t, call(t, s, "GET", "/api/v1/reports/"+night, "", token).Body.Bytes()).Reports {
			out["reports"] = append(out["reports"], x.Name)
		}
		for _, x := range decodeAs[PrudleNight](t, call(t, s, "GET", "/api/v1/prudle/"+night, "", token).Body.Bytes()).Players {
			out["prudle"] = append(out["prudle"], x.Name)
		}
		for _, x := range decodeAs[PracticeResults](t, call(t, s, "GET", "/api/v1/prudle/practice/rounds/1/results", "", token).Body.Bytes()).Players {
			out["practice"] = append(out["practice"], x.Name)
		}
		for _, c := range cards(t, s, token) {
			if c.Round == 1 {
				out["finished"] = []string{strconv.Itoa(c.Finished)}
			}
		}
		for _, x := range leaderboard(t, s, token).People {
			out["board"] = append(out["board"], x.Name)
		}
		for name, id := range map[string]int64{"Mom": momU.ID, "Ann": annU.ID} {
			if rec := call(t, s, "GET", "/api/v1/users/"+strconv.FormatInt(id, 10), "", token); rec.Code == 200 {
				out["person"] = append(out["person"], name)
			}
			// their Wrapped's badges, once it's open, go with the page
			december := s.now
			s.now = func() time.Time { return december().AddDate(0, 0, 21) }
			rec := call(t, s, "GET", "/api/v1/users/"+strconv.FormatInt(id, 10), "", token)
			s.now = december
			if rec.Code == 200 && len(decodeAs[Person](t, rec.Body.Bytes()).Wrapped) == 1 {
				out["badges"] = append(out["badges"], name)
			}
		}
		for _, x := range decodeAs[People](t, call(t, s, "GET", "/api/v1/people", "", token).Body.Bytes()).People {
			out["people"] = append(out["people"], x.Name)
		}
		if call(t, s, "GET", photo, "", token).Code == 200 {
			out["photo"] = []string{"Ann"}
		}
		for _, v := range out {
			slices.Sort(v)
		}
		return out
	}
	expect := func(when, who string, token string, want map[string][]string) {
		t.Helper()
		got := seen(token)
		for _, route := range []string{"night", "recent", "reports", "prudle", "board", "person", "photo", "people"} {
			if fmt.Sprint(got[route]) != fmt.Sprint(want[route]) {
				t.Errorf("%s, %s on %s = %v, want %v", when, who, route, got[route], want[route])
			}
		}
		if fmt.Sprint(got["badges"]) != fmt.Sprint(want["person"]) {
			t.Errorf("%s, %s on badges = %v, want %v", when, who, got["badges"], want["person"])
		}
		// practice shows the same people as a December night's games
		if fmt.Sprint(got["practice"]) != fmt.Sprint(want["prudle"]) ||
			fmt.Sprint(got["finished"]) != fmt.Sprint([]string{strconv.Itoa(len(want["prudle"]))}) {
			t.Errorf("%s, %s on practice = %v (%v finished), want %v", when, who, got["practice"], got["finished"], want["prudle"])
		}
	}
	// Boss (a family admin) played Prudle, so shows on its boards
	both := []string{"Ann", "Mom"}
	momOnly, annOnly := []string{"Mom"}, []string{"Ann"}
	plusBoss := func(names []string) []string { return slices.Sorted(slices.Values(append([]string{"Boss"}, names...))) }
	alone := func(own []string, games []string) map[string][]string {
		return map[string][]string{"night": own, "reports": own, "prudle": games, "board": games, "person": own}
	}
	stats := func() NightStatsResponse {
		return decodeAs[NightStatsResponse](t, call(t, s, "GET", "/api/v1/lightings/"+night+"/stats", "", "").Body.Bytes())
	}

	// by default family and public keep apart; admins see everyone
	momSees := alone(momOnly, plusBoss(momOnly))
	momSees["people"] = []string{"Boss"}
	expect("apart", "Mom", mom, momSees)
	annSees := alone(annOnly, annOnly)
	annSees["photo"] = annOnly
	expect("apart", "Ann", ann, annSees)
	all := map[string][]string{"night": both, "recent": both, "reports": both, "prudle": plusBoss(both), "board": plusBoss(both),
		"person": both, "photo": annOnly, "people": both}
	expect("apart", "Boss", boss, all)
	if st := stats(); st.Seen != 1 || st.Rated != 0 {
		t.Errorf("public stats count family: %+v", st)
	}

	// Mom joins the public: they see each other
	if err := s.store.SetOpen(ctx, momU.ID, true); err != nil {
		t.Fatal(err)
	}
	momSees = map[string][]string{"night": both, "recent": annOnly, "reports": both, "prudle": plusBoss(both),
		"board": plusBoss(both), "person": both, "photo": annOnly, "people": []string{"Ann", "Boss"}}
	expect("open", "Mom", mom, momSees)
	annSees = map[string][]string{"night": both, "recent": momOnly, "reports": both, "prudle": both, "board": both, "person": both,
		"photo": annOnly, "people": momOnly}
	expect("open", "Ann", ann, annSees)
	if st := stats(); st.Seen != 2 || st.Rated != 1 {
		t.Errorf("public stats leave out family who joined: %+v", st)
	}

	// Ann reacts and replies on Mom's night; Mom hears of it
	on := fmt.Sprintf("/api/v1/sightings/%s/%d/", night, momU.ID)
	call(t, s, "PUT", on+"reactions/eyes", "", ann)
	call(t, s, "POST", on+"comments", `{"body":"lovely"}`, ann)
	social := func() (reactions, comments, bell int) {
		for _, x := range decodeAs[NightSightings](t, call(t, s, "GET", "/api/v1/sightings/"+night, "", mom).Body.Bytes()).Sightings {
			if x.UserID == momU.ID {
				reactions, comments = len(x.Reactions), len(x.Comments)
			}
		}
		return reactions, comments, len(decodeAs[ActivityResponse](t, call(t, s, "GET", "/api/v1/me/activity", "", mom).Body.Bytes()).Items)
	}
	if r, c, b := social(); r != 1 || c != 1 || b != 2 {
		t.Errorf("open: Mom sees %d reactions, %d replies, %d in the bell", r, c, b)
	}

	// Ann goes private: gone for everyone else, but still sees Mom
	if err := s.store.SetPrivate(ctx, annU.ID, true); err != nil {
		t.Fatal(err)
	}
	momSees = alone(momOnly, plusBoss(momOnly))
	momSees["people"] = []string{"Boss"}
	expect("private", "Mom", mom, momSees)
	annSees["photo"] = annOnly
	delete(annSees, "people") // private: nobody to mention, since she can't reply
	expect("private", "Ann", ann, annSees)
	expect("private", "Boss", boss, all)
	if st := stats(); st.Seen != 1 || st.Rated != 1 {
		t.Errorf("public stats count a private person: %+v", st)
	}
	if r, c, b := social(); r != 0 || c != 0 || b != 0 {
		t.Errorf("private: Mom sees %d reactions, %d replies, %d in the bell", r, c, b)
	}
	if rec := call(t, s, "GET", photo, "", mom); rec.Code != http.StatusNotFound {
		t.Errorf("private photo = %d", rec.Code)
	}
}

// TestVisibilityWrites: you react and reply only where you and the owner see
// each other, and can always take your own reaction back.
func TestVisibilityWrites(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	momU, mom := person(t, s, "Mom", false)
	annU, ann := personIn(t, s, "Ann", false, store.GroupPublic)
	const night = "2026-12-12"
	call(t, s, "PUT", "/api/v1/me/sightings/"+night, `{}`, mom)
	call(t, s, "PUT", "/api/v1/me/sightings/"+night, `{}`, ann)
	at := func(owner store.User) string { return fmt.Sprintf("/api/v1/sightings/%s/%d/", night, owner.ID) }
	writes := func(token string, owner store.User) (react, reply int) {
		return call(t, s, "PUT", at(owner)+"reactions/eyes", "", token).Code,
			call(t, s, "POST", at(owner)+"comments", `{"body":"hi"}`, token).Code
	}

	// apart: neither sees the other's sighting
	if r, c := writes(ann, momU); r != http.StatusNotFound || c != http.StatusNotFound {
		t.Errorf("apart, Ann on Mom's = %d %d", r, c)
	}
	if r, c := writes(mom, annU); r != http.StatusNotFound || c != http.StatusNotFound {
		t.Errorf("apart, Mom on Ann's = %d %d", r, c)
	}

	// Mom joins the public
	s.store.SetOpen(ctx, momU.ID, true)
	if r, c := writes(ann, momU); r != http.StatusOK || c != http.StatusCreated {
		t.Errorf("open, Ann on Mom's = %d %d", r, c)
	}

	// Ann goes private: she still sees Mom's night, but can't add to it
	s.store.SetPrivate(ctx, annU.ID, true)
	if r, c := writes(ann, momU); r != http.StatusForbidden || c != http.StatusForbidden {
		t.Errorf("private, Ann on Mom's = %d %d", r, c)
	}
	if r, c := writes(mom, annU); r != http.StatusNotFound || c != http.StatusNotFound {
		t.Errorf("private, Mom on Ann's = %d %d", r, c)
	}
	if rec := call(t, s, "DELETE", at(momU)+"reactions/eyes", "", ann); rec.Code != http.StatusOK {
		t.Errorf("taking back a reaction = %d", rec.Code)
	}
}

func TestVisibilitySettings(t *testing.T) {
	s := newTestServer(t)
	_, mom := person(t, s, "Mom", false)
	_, ann := personIn(t, s, "Ann", false, store.GroupPublic)
	set := func(token, body string) (int, MeResponse) {
		rec := call(t, s, "PUT", "/api/v1/me/visibility", body, token)
		return rec.Code, decodeAs[MeResponse](t, rec.Body.Bytes())
	}
	if code, me := set(mom, `{"open":true}`); code != 200 || !me.Open || me.GroupOpen || me.Private {
		t.Errorf("family joins the public = %d %+v", code, me)
	}
	if code, me := set(mom, `{"open":false}`); code != 200 || me.Open {
		t.Errorf("family leaves the public = %d %+v", code, me)
	}
	if code, _ := set(mom, `{"private":true}`); code != http.StatusBadRequest {
		t.Errorf("family goes private = %d", code)
	}
	if code, me := set(ann, `{"private":true}`); code != 200 || !me.Private || !me.Open || !me.GroupOpen {
		t.Errorf("public goes private = %d %+v", code, me)
	}
	if code, _ := set(ann, `{"open":false}`); code != http.StatusBadRequest {
		t.Errorf("public closes = %d", code)
	}
	if rec := call(t, s, "PUT", "/api/v1/me/visibility", `{"open":true}`, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("signed out = %d", rec.Code)
	}
}

// TestAdminVisibility: an admin sets someone else's switches, under the same
// rule as their own: Open in a closed group, Private in an open one.
func TestAdminVisibility(t *testing.T) {
	s := newTestServer(t)
	_, admin := person(t, s, "Evan", true)
	momU, mom := person(t, s, "Mom", false)
	annU, ann := personIn(t, s, "Ann", false, store.GroupPublic)
	path := func(id int64) string { return "/api/v1/admin/users/" + itoa(id) + "/visibility" }
	me := func(token string) MeResponse {
		return decodeAs[MeResponse](t, call(t, s, "GET", "/api/v1/me", "", token).Body.Bytes())
	}
	if rec := call(t, s, "PUT", path(annU.ID), `{"private":true}`, mom); rec.Code != http.StatusForbidden {
		t.Errorf("not an admin = %d", rec.Code)
	}
	for _, c := range []struct {
		id   int64
		body string
		want int
	}{
		{momU.ID, `{"open":true,"photos":true}`, http.StatusNoContent},
		{momU.ID, `{"private":true}`, http.StatusBadRequest},
		{annU.ID, `{"private":true}`, http.StatusNoContent},
		{annU.ID, `{"open":false}`, http.StatusBadRequest},
		{999, `{"photos":true}`, http.StatusNotFound},
	} {
		if rec := call(t, s, "PUT", path(c.id), c.body, admin); rec.Code != c.want {
			t.Errorf("%d %s = %d, want %d", c.id, c.body, rec.Code, c.want)
		}
	}
	if m := me(mom); !m.Open || !m.Photos || m.Private {
		t.Errorf("mom = %+v", m)
	}
	if m := me(ann); !m.Private {
		t.Errorf("ann = %+v", m)
	}
	users := decodeAs[[]UserInfo](t, call(t, s, "GET", "/api/v1/admin/users", "", admin).Body.Bytes())
	for _, u := range users {
		if u.ID == momU.ID && (!u.Open || !u.Photos) || u.ID == annU.ID && !u.Private {
			t.Errorf("admin list: %+v", u)
		}
	}
}

// TestPhotoSharing: "Include my photos" decides who outside a closed group
// gets a photo, on a night's list, a person's page and the picture itself.
// The sighting shows either way.
func TestPhotoSharing(t *testing.T) {
	s := seeded(t)
	momU, mom := person(t, s, "Mom", false)
	_, dad := person(t, s, "Dad", false)
	annU, ann := personIn(t, s, "Ann", false, store.GroupPublic)
	_, bob := personIn(t, s, "Bob", false, store.GroupPublic)
	const night = "2026-12-12"
	upload(t, s, night, "image/jpeg", testJPEG(t, 100, 100), mom)
	upload(t, s, night, "image/jpeg", testJPEG(t, 120, 100), ann)
	if rec := call(t, s, "PUT", "/api/v1/me/visibility", `{"open":true}`, mom); rec.Code != 200 {
		t.Fatalf("mom joins the public = %d", rec.Code)
	}
	shas := map[string]string{}
	for _, x := range decodeAs[NightSightings](t, call(t, s, "GET", "/api/v1/sightings/"+night, "", mom).Body.Bytes()).Sightings {
		if x.Photo != nil {
			shas[x.Name] = x.Photo.SHA256
		}
	}
	if len(shas) != 2 {
		t.Fatalf("mom sees photos %v", shas)
	}
	ids := map[string]int64{"Mom": momU.ID, "Ann": annU.ID}
	// whose photos a token gets, on every route that has them
	photos := func(token string) string {
		var out []string
		for _, name := range []string{"Ann", "Mom"} {
			var list, page bool
			for _, x := range decodeAs[NightSightings](t, call(t, s, "GET", "/api/v1/sightings/"+night, "", token).Body.Bytes()).Sightings {
				list = list || (x.Name == name && x.Photo != nil)
			}
			p := decodeAs[Person](t, call(t, s, "GET", "/api/v1/users/"+strconv.FormatInt(ids[name], 10), "", token).Body.Bytes())
			for _, n := range p.Nights {
				page = page || n.Photo != nil
			}
			got := call(t, s, "GET", "/api/v1/photos/"+shas[name]+"/thumb.jpg", "", token).Code == 200
			if list != page || list != got {
				t.Errorf("%s's photo: list %v, page %v, picture %v", name, list, page, got)
			}
			if got {
				out = append(out, name)
			}
		}
		return strings.Join(out, " ")
	}
	expect := func(when string, want map[string]string) {
		t.Helper()
		for who, token := range map[string]string{"Mom": mom, "Dad": dad, "Ann": ann, "Bob": bob} {
			if got := photos(token); got != want[who] {
				t.Errorf("%s: %s gets photos of %q, want %q", when, who, got, want[who])
			}
		}
	}
	// family's stay in the family; public's go to everyone who sees Ann
	expect("defaults", map[string]string{"Mom": "Ann Mom", "Dad": "Mom", "Ann": "Ann", "Bob": "Ann"})
	if rec := call(t, s, "PUT", "/api/v1/me/visibility", `{"photos":true}`, mom); rec.Code != 200 || !decodeAs[MeResponse](t, rec.Body.Bytes()).Photos {
		t.Fatalf("mom shares photos = %d %s", rec.Code, rec.Body)
	}
	expect("mom shares", map[string]string{"Mom": "Ann Mom", "Dad": "Mom", "Ann": "Ann Mom", "Bob": "Ann Mom"})
	if rec := call(t, s, "PUT", "/api/v1/me/visibility", `{"photos":false}`, ann); rec.Code != 200 {
		t.Fatalf("ann keeps photos = %d", rec.Code)
	}
	expect("ann keeps hers", map[string]string{"Mom": "Mom", "Dad": "Mom", "Ann": "Ann Mom", "Bob": "Mom"})
	// the sighting itself still shows
	if n := len(decodeAs[NightSightings](t, call(t, s, "GET", "/api/v1/sightings/"+night, "", bob).Body.Bytes()).Sightings); n != 2 {
		t.Errorf("bob sees %d sightings, want 2", n)
	}
}
