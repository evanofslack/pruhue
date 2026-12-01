package server

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"testing"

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
		for _, x := range leaderboard(t, s, token).People {
			out["board"] = append(out["board"], x.Name)
		}
		for name, id := range map[string]int64{"Mom": momU.ID, "Ann": annU.ID} {
			if call(t, s, "GET", "/api/v1/users/"+strconv.FormatInt(id, 10), "", token).Code == 200 {
				out["person"] = append(out["person"], name)
			}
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
		for _, route := range []string{"night", "recent", "reports", "prudle", "board", "person", "photo"} {
			if fmt.Sprint(got[route]) != fmt.Sprint(want[route]) {
				t.Errorf("%s, %s on %s = %v, want %v", when, who, route, got[route], want[route])
			}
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
	expect("apart", "Mom", mom, alone(momOnly, plusBoss(momOnly)))
	annSees := alone(annOnly, annOnly)
	annSees["photo"] = annOnly
	expect("apart", "Ann", ann, annSees)
	all := map[string][]string{"night": both, "recent": both, "reports": both, "prudle": plusBoss(both), "board": plusBoss(both),
		"person": both, "photo": annOnly}
	expect("apart", "Boss", boss, all)
	if st := stats(); st.Seen != 1 || st.Rated != 0 {
		t.Errorf("public stats count family: %+v", st)
	}

	// Mom joins the public: they see each other
	if err := s.store.SetOpen(ctx, momU.ID, true); err != nil {
		t.Fatal(err)
	}
	momSees := map[string][]string{"night": both, "recent": annOnly, "reports": both, "prudle": plusBoss(both),
		"board": plusBoss(both), "person": both, "photo": annOnly}
	expect("open", "Mom", mom, momSees)
	annSees = map[string][]string{"night": both, "recent": momOnly, "reports": both, "prudle": both, "board": both, "person": both, "photo": annOnly}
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
	expect("private", "Mom", mom, alone(momOnly, plusBoss(momOnly)))
	annSees["photo"] = annOnly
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
