package server

import (
	"context"
	"slices"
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
