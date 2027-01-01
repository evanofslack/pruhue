package server

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
)

func TestWrapped(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	clock := func(month, day, hour int) {
		year := 2026
		if month == 1 {
			year++
		}
		s.now = func() time.Time { return time.Date(year, time.Month(month), day, hour, 0, 0, 0, schedule.Boston) }
	}
	momU, mom := person(t, s, "Mom", false)
	_, dad := person(t, s, "Dad", false)
	_, boss := person(t, s, "Boss", true)
	_, ann := personIn(t, s, "Ann", false, store.GroupPublic)
	const path = "/api/v1/me/wrapped/2026"
	read := func(token string) WrappedResponse {
		t.Helper()
		rec := call(t, s, "GET", path, "", token)
		if rec.Code != 200 {
			t.Fatalf("wrapped = %d %s", rec.Code, rec.Body.String())
		}
		return decodeAs[WrappedResponse](t, rec.Body.Bytes())
	}
	code := func(method, p, token string) int { return call(t, s, method, p, "", token).Code }
	mine := func(token string) MyWrapped {
		return decodeAs[MyWrapped](t, call(t, s, "GET", "/api/v1/me/wrapped", "", token).Body.Bytes())
	}

	// Dec 12: Mom calls it, Dad gets there, Ann beats him from another group
	guessAs(t, s, mom, "2026-12-12", `["blue","pink","gold"]`)
	guessAs(t, s, dad, "2026-12-12", `["red"]`)
	guessAs(t, s, dad, "2026-12-12", `["blue","pink","gold"]`)
	guessAs(t, s, ann, "2026-12-12", `["blue","pink","gold"]`)
	call(t, s, "PUT", "/api/v1/me/sightings/2026-12-12", `{"rating":4,"note":"so bright"}`, mom)

	// before it opens: only an admin's preview of their own
	if c := code("GET", path, mom); c != 404 {
		t.Errorf("in December = %d", c)
	}
	if c := code("GET", path+"?preview=1", mom); c != 403 {
		t.Errorf("Mom's preview = %d", c)
	}
	call(t, s, "PUT", "/api/v1/me/sightings/2026-12-12", `{}`, boss)
	if c := code("GET", path+"?preview=1", boss); c != 404 {
		t.Errorf("a preview with tonight's game unplayed = %d", c)
	}
	call(t, s, "POST", "/api/v1/me/prudle/2026-12-12/pass", "{}", boss)
	w := decodeAs[WrappedResponse](t, call(t, s, "GET", path+"?preview=1", "", boss).Body.Bytes())
	if w.Final || w.Wrapped.Month == nil || w.Wrapped.Month.Seen != 1 || w.Wrapped.Prudle == nil {
		t.Errorf("preview = %+v", w)
	}
	if m := mine(mom); len(m.Years) != 0 || m.Open || m.Year != 2026 || m.Opens != "2027-01-01" {
		t.Errorf("in December = %+v", m)
	}

	// Jan 1 before 4am is still Dec 31's night
	clock(1, 1, 3)
	if c := code("GET", path, mom); c != 404 {
		t.Errorf("before the roll = %d", c)
	}
	clock(1, 1, 5)
	if m := mine(mom); !slices.Equal(m.Years, []int{2026}) || !m.Open || m.Year != 2026 {
		t.Errorf("open = %+v", m)
	}
	w = read(mom)
	if w.Final || w.Name != "Mom" || w.Wrapped.Month.Seen != 1 || w.BestNight == nil || w.BestNight.Note != "so bright" {
		t.Errorf("open = %+v", w)
	}
	// Ann is level with Mom, but Mom can't see her: first alone on her board
	if p := w.Wrapped.Prudle.Place; p == nil || p.Rank != 1 || p.Tied {
		t.Errorf("Mom's place = %+v", p)
	}
	if p := read(dad).Wrapped.Prudle.Place; p == nil || p.Rank != 2 {
		t.Errorf("Dad's place = %+v", p) // ahead of Boss, who peeked
	}
	// someone with no December
	_, kid := person(t, s, "Kid", false)
	if c := code("GET", path, kid); c != 404 || len(mine(kid).Years) != 0 {
		t.Errorf("Kid's = %d", c)
	}
	if c := code("GET", path, ""); c != 401 {
		t.Errorf("signed out = %d", c)
	}

	// Dad likes Mom's night and says so, and she answers under it: hers there doesn't count
	night := "/api/v1/sightings/2026-12-12/" + strconv.FormatInt(momU.ID, 10)
	for _, c := range []struct{ method, path, body, token string }{
		{"PUT", night + "/reactions/" + reactionKinds[0].Key, "{}", dad},
		{"POST", night + "/comments", `{"body":"so it was"}`, dad},
		{"POST", night + "/comments", `{"body":"told you"}`, mom},
	} {
		if rec := call(t, s, c.method, c.path, c.body, c.token); rec.Code >= 300 {
			t.Fatalf("%s %s = %d %s", c.method, c.path, rec.Code, rec.Body.String())
		}
	}
	if x := read(mom).Wrapped.Interactions; x == nil || x.ReactionsGot != 1 || x.RepliesGot != 1 || x.ReactionsGiven+x.RepliesGiven != 0 {
		t.Errorf("Mom's interactions = %+v", x)
	}
	if x := read(dad).Wrapped.Interactions; x == nil || x.ReactionsGiven != 1 || x.RepliesGiven != 1 || x.ReactionsGot+x.RepliesGot != 0 {
		t.Errorf("Dad's interactions = %+v", x)
	}

	// a late log still counts through the 7th
	clock(1, 7, 20)
	call(t, s, "PUT", "/api/v1/me/sightings/2026-12-31", `{}`, mom)
	if w := read(mom); w.Final || w.Wrapped.Month.Seen != 2 {
		t.Errorf("Jan 7 = %+v", w)
	}
	if c := code("POST", "/api/v1/admin/wrapped/2026/rebuild", boss); c != 400 {
		t.Errorf("rebuilding before it's kept = %d", c)
	}

	// from the 8th it's kept: a take-back changes the note, not the numbers
	clock(1, 8, 20)
	if w := read(dad); !w.Final {
		t.Errorf("Jan 8 = %+v", w)
	}
	if err := s.store.DeleteSighting(ctx, momU.ID, "2026-12-12"); err != nil {
		t.Fatal(err)
	}
	if w := read(mom); w.Wrapped.Month.Seen != 2 || w.BestNight != nil || w.Wrapped.Best == nil {
		t.Errorf("after a take-back = %+v", w)
	}
	if c := code("POST", "/api/v1/admin/wrapped/2026/rebuild", mom); c != 403 {
		t.Errorf("Mom rebuilding = %d", c)
	}
	if c := code("POST", "/api/v1/admin/wrapped/2026/rebuild", boss); c != 204 {
		t.Errorf("rebuild = %d", c)
	}
	if w := read(mom); w.Wrapped.Month.Seen != 1 {
		t.Errorf("rebuilt = %+v", w.Wrapped.Month)
	}
	// it goes with the person
	if err := s.store.DeleteUser(ctx, momU.ID); err != nil {
		t.Fatal(err)
	}
	if ws, err := s.store.Wrapped(ctx, 2026); err != nil || len(ws) != 3 {
		t.Errorf("after removing Mom: %d kept, %v", len(ws), err)
	}
}

func TestWrappedPhotos(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	momU, mom := person(t, s, "Mom", false)
	dadU, dad := person(t, s, "Dad", false)
	bossU, boss := person(t, s, "Boss", true)
	annU, ann := personIn(t, s, "Ann", false, store.GroupPublic)
	add := func(u store.User, days ...string) {
		t.Helper()
		for _, d := range days {
			p := store.Photo{PhotoInfo: store.PhotoInfo{SHA256: u.Name + d, Width: 4, Height: 3}, Full: []byte("f"), Thumb: []byte("t")}
			if err := s.store.SavePhoto(ctx, u.ID, schedule.Date("2026-12-"+d), p, s.now()); err != nil {
				t.Fatal(err)
			}
		}
	}
	read := func(token, query string) WrappedResponse {
		t.Helper()
		rec := call(t, s, "GET", "/api/v1/me/wrapped/2026"+query, "", token)
		if rec.Code != 200 {
			t.Fatalf("wrapped = %d %s", rec.Code, rec.Body.String())
		}
		return decodeAs[WrappedResponse](t, rec.Body.Bytes())
	}
	// has is how many of each there are, checking the ones to show match
	has := func(name string, w WrappedResponse, photos, everyone int) {
		t.Helper()
		for _, c := range []struct {
			what string
			got  *WrappedPhotos
			want int
		}{{"photos", w.Photos, photos}, {"everyone", w.Everyone, everyone}} {
			n := 0
			if c.got != nil {
				if n = c.got.Count; n != len(c.got.Picks) || n == 0 {
					t.Errorf("%s: %s = %+v", name, c.what, c.got)
				}
			}
			if n != c.want {
				t.Errorf("%s: %d %s, want %d", name, n, c.what, c.want)
			}
		}
	}
	visibility := func(token, body string) {
		t.Helper()
		if rec := call(t, s, "PUT", "/api/v1/me/visibility", body, token); rec.Code != 200 {
			t.Fatalf("visibility %s = %d", body, rec.Code)
		}
	}

	add(momU, "02", "05", "12")
	add(dadU, "02", "06", "07", "12")
	add(bossU, "03")
	add(annU, "01", "04", "08", "09")

	// a preview stops the night before tonight until its game is over
	has("preview, tonight unplayed", read(boss, "?preview=1"), 0, 6)
	call(t, s, "POST", "/api/v1/me/prudle/2026-12-12/pass", "{}", boss)
	has("preview, tonight played", read(boss, "?preview=1"), 0, 8)

	s.now = func() time.Time { return time.Date(2027, 1, 5, 20, 0, 0, 0, schedule.Boston) }
	w := read(mom, "")
	has("Mom", w, 3, 8)
	if p := w.Photos.Picks[0]; p.Date != "2026-12-02" || p.SHA256 != "Mom02" || p.Width != 4 {
		t.Errorf("Mom's first = %+v", p)
	}
	has("Dad", read(dad, ""), 4, 8)
	has("an admin, without Ann's", read(boss, ""), 0, 8)
	has("Ann", read(ann, ""), 4, 0)

	// Mom shows herself to everyone, then her photos too
	visibility(mom, `{"open":true,"photos":false}`)
	has("Mom, open", read(mom, ""), 3, 12)
	has("Ann, Mom's photos unshared", read(ann, ""), 4, 0)
	visibility(mom, `{"open":true,"photos":true}`)
	has("Ann, Mom's photos shared", read(ann, ""), 4, 7)
	// Ann goes private: hers are only her own
	visibility(ann, `{"private":true}`)
	has("Mom, Ann private", read(mom, ""), 3, 8)
	has("Ann, private", read(ann, ""), 4, 7)

	// kept from the 8th, but the photos are still as they are now
	s.now = func() time.Time { return time.Date(2027, 1, 8, 20, 0, 0, 0, schedule.Boston) }
	if w := read(mom, ""); !w.Final {
		t.Error("not kept on the 8th")
	}
	if _, err := s.store.DeletePhotosBySHA(ctx, "Mom05"); err != nil {
		t.Fatal(err)
	}
	has("Mom, one taken down", read(mom, ""), 0, 7)
	if _, err := s.store.DeletePhotosBySHA(ctx, "Dad06"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.DeletePhotosBySHA(ctx, "Dad07"); err != nil {
		t.Fatal(err)
	}
	has("Mom, too few left", read(mom, ""), 0, 0)
}

func TestWrappedSeenNight(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	momU, mom := person(t, s, "Mom", false)
	dadU, dad := person(t, s, "Dad", false)
	bossU, boss := person(t, s, "Boss", true)
	annU, ann := personIn(t, s, "Ann", false, store.GroupPublic)
	beaU, bea := personIn(t, s, "Bea", false, store.GroupPublic)
	do := func(method, path, body, token string) {
		t.Helper()
		if rec := call(t, s, method, "/api/v1"+path, body, token); rec.Code >= 300 {
			t.Fatalf("%s %s = %d %s", method, path, rec.Code, rec.Body.String())
		}
	}
	saw := func(date, body string, tokens ...string) {
		t.Helper()
		for _, token := range tokens {
			do("PUT", "/me/sightings/2026-12-"+date, body, token)
		}
	}
	on := func(u store.User, date string) string {
		return "/sightings/2026-12-" + date + "/" + strconv.FormatInt(u.ID, 10)
	}
	photo := func(u store.User, date string) {
		t.Helper()
		p := store.Photo{PhotoInfo: store.PhotoInfo{SHA256: u.Name + date, Width: 4, Height: 3}, Full: []byte("f"), Thumb: []byte("t")}
		if err := s.store.SavePhoto(ctx, u.ID, schedule.Date("2026-12-"+date), p, s.now()); err != nil {
			t.Fatal(err)
		}
	}
	read := func(token, query string) *WrappedNight {
		t.Helper()
		rec := call(t, s, "GET", "/api/v1/me/wrapped/2026"+query, "", token)
		if rec.Code != 200 {
			t.Fatalf("wrapped = %d %s", rec.Code, rec.Body.String())
		}
		var raw struct {
			SeenNight json.RawMessage `json:"seen_night"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		for _, x := range []string{"user_id", `"name"`, "Mom\"", "Dad\"", "Boss\"", "so bright", "agreed"} {
			if strings.Contains(string(raw.SeenNight), x) {
				t.Errorf("the most seen night says %s: %s", x, raw.SeenNight)
			}
		}
		return decodeAs[WrappedResponse](t, rec.Body.Bytes()).SeenNight
	}
	// is checks the night's day, people, notes, replies, photos and reactions
	is := func(name string, n *WrappedNight, day string, people, notes, replies, photos, reactions int) {
		t.Helper()
		if n == nil {
			if day != "" {
				t.Errorf("%s: no night, want %s", name, day)
			}
			return
		}
		got := 0
		for _, r := range n.Reactions {
			got += r.Count
		}
		if n.Date != schedule.Date("2026-12-"+day) || n.People != people || n.Notes != notes || n.Replies != replies ||
			len(n.Photos) != photos || got != reactions {
			t.Errorf("%s: %+v", name, n)
		}
	}

	// the 10th: Mom, Dad and Ann. Tonight, the 12th: everyone
	saw("10", `{"rating":4,"note":"so bright"}`, mom, ann)
	saw("10", `{"rating":5}`, dad)
	saw("09", `{}`, mom, dad)
	saw("11", `{}`, boss)
	saw("12", `{}`, mom, dad, boss, ann, bea)
	photo(momU, "10")
	photo(dadU, "10")
	fire := "/reactions/fire"
	do("PUT", on(momU, "10")+fire, "{}", dad)
	do("PUT", on(dadU, "10")+fire, "{}", mom)
	do("PUT", on(dadU, "10")+"/reactions/moon", "{}", boss)
	do("POST", on(momU, "10")+"/comments", `{"body":"agreed"}`, dad)
	do("POST", on(annU, "10")+"/comments", `{"body":"agreed"}`, bea)

	// a preview never gives tonight away before its game is over
	is("preview, tonight unplayed", read(boss, "?preview=1"), "10", 2, 1, 1, 2, 3)
	do("POST", "/me/prudle/2026-12-12/pass", "{}", boss)
	is("preview, tonight played", read(boss, "?preview=1"), "12", 3, 0, 0, 0, 0)
	if err := s.store.DeleteSighting(ctx, bossU.ID, "2026-12-12"); err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return time.Date(2027, 1, 5, 20, 0, 0, 0, schedule.Boston) }

	// two saw the 9th, 10th and 12th: the 10th was talked about. The family
	// sees only the family, and so does an admin
	is("Mom", read(mom, ""), "10", 2, 1, 1, 2, 3)
	is("an admin", read(boss, ""), "10", 2, 1, 1, 2, 3)
	is("Ann", read(ann, ""), "12", 2, 0, 0, 0, 0)
	n := read(mom, "")
	if n.Average != 4.5 || n.Reactions[0] != (WrappedReaction{Key: "fire", Count: 2}) || n.Cause == "" || len(n.Colors) == 0 {
		t.Errorf("Mom's night = %+v", n)
	}

	// Mom shows herself but not her photos: Ann counts her, without the photo,
	// or what Dad did there
	do("PUT", "/me/visibility", `{"open":true,"photos":false}`, mom)
	is("Ann, Mom open", read(ann, ""), "12", 3, 0, 0, 0, 0)
	if err := s.store.SaveSighting(ctx, beaU.ID, "2026-12-10", 0, "", s.now()); err != nil {
		t.Fatal(err)
	}
	do("PUT", on(momU, "10")+fire, "{}", ann)
	do("PUT", on(annU, "10")+fire, "{}", bea)
	is("Ann, the 10th as busy", read(ann, ""), "10", 3, 2, 1, 0, 2)
	do("PUT", "/me/visibility", `{"open":true,"photos":true}`, mom)
	is("Ann, Mom's photos shared", read(ann, ""), "10", 3, 2, 1, 1, 2)
	is("Mom, open", read(mom, ""), "10", 4, 2, 2, 2, 5)

	// Bea goes private: her sighting, reaction and reply are nobody else's to count
	do("PUT", "/me/visibility", `{"private":true}`, bea)
	is("Ann, Bea private", read(ann, ""), "10", 2, 2, 0, 1, 1)
	is("Mom, Bea private", read(mom, ""), "10", 3, 2, 1, 2, 4)
	is("an admin, Bea private", read(boss, ""), "10", 2, 1, 1, 2, 3)

	// kept from the 8th, but this is still as it is now
	s.now = func() time.Time { return time.Date(2027, 1, 8, 20, 0, 0, 0, schedule.Boston) }
	is("Ann, kept", read(ann, ""), "10", 2, 2, 0, 1, 1)
	do("PUT", "/me/visibility", `{"open":false}`, mom)
	is("Ann, alone", read(ann, ""), "", 0, 0, 0, 0, 0)
	is("Mom, kept", read(mom, ""), "10", 2, 1, 1, 2, 3)
}
