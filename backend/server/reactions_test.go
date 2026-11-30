package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/evanofslack/prulights/schedule"
)

func TestReactions(t *testing.T) {
	s := seeded(t)
	momU, mom := person(t, s, "Mom", false)
	_, evan := person(t, s, "Evan", false)
	_, ada := person(t, s, "Ada", false)
	call(t, s, "PUT", "/api/v1/me/sightings/2026-12-10", `{"note":"so red"}`, mom)
	on := fmt.Sprintf("/api/v1/sightings/2026-12-10/%d/reactions/", momU.ID)

	for _, x := range []struct{ token, emoji string }{{evan, "sparkles"}, {ada, "c:red"}, {ada, "sparkles"}, {evan, "sparkles"}} {
		if rec := call(t, s, "PUT", on+x.emoji, "", x.token); rec.Code != 200 {
			t.Fatalf("react %s = %d %s", x.emoji, rec.Code, rec.Body.String())
		}
	}
	night := decodeAs[NightSightings](t, call(t, s, "GET", "/api/v1/sightings/2026-12-10", "", evan).Body.Bytes())
	rs := night.Sightings[0].Reactions
	if len(rs) != 2 || rs[0].Emoji != "sparkles" || rs[0].Count != 2 || !rs[0].Mine || rs[1].Emoji != "c:red" ||
		rs[1].Mine || len(rs[1].Names) != 1 || rs[1].Names[0] != "Ada" {
		t.Errorf("reactions = %+v", rs)
	}

	after := decodeAs[SightingReactions](t, call(t, s, "DELETE", on+"sparkles", "", evan).Body.Bytes())
	if len(after.Reactions) != 2 || after.Reactions[0].Count != 1 || after.Reactions[0].Mine {
		t.Errorf("after take back = %+v", after.Reactions)
	}

	if rec := call(t, s, "PUT", on+"c%3Apink", "", evan); rec.Code != 200 {
		t.Errorf("an escaped key = %d", rec.Code)
	}
	call(t, s, "DELETE", on+"c:pink", "", evan)
	for path, want := range map[string]int{
		on + "poop": 400,
		fmt.Sprintf("/api/v1/sightings/2026-12-11/%d/reactions/eyes", momU.ID): 404, // no sighting that night
		"/api/v1/sightings/2026-12-10/999/reactions/eyes":                      404,
		"/api/v1/sightings/2026-12-10/mom/reactions/eyes":                      400,
	} {
		if rec := call(t, s, "PUT", path, "", evan); rec.Code != want {
			t.Errorf("PUT %s = %d, want %d", path, rec.Code, want)
		}
	}
	if rec := call(t, s, "PUT", on+"eyes", "", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("signed out = %d", rec.Code)
	}
	req := httptest.NewRequest("PUT", on+"eyes", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: evan})
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("cross-origin = %d", rec.Code)
	}

	// taking back the sighting takes its reactions with it
	call(t, s, "DELETE", "/api/v1/me/sightings/2026-12-10", "", mom)
	call(t, s, "PUT", "/api/v1/me/sightings/2026-12-10", `{}`, mom)
	night = decodeAs[NightSightings](t, call(t, s, "GET", "/api/v1/sightings/2026-12-10", "", evan).Body.Bytes())
	if len(night.Sightings[0].Reactions) != 0 {
		t.Errorf("reactions outlived the sighting: %+v", night.Sightings[0].Reactions)
	}

	kinds := decodeAs[ReactionKinds](t, call(t, s, "GET", "/api/v1/reactions", "", evan).Body.Bytes())
	colors, emoji := 0, 0
	for _, k := range kinds.Kinds {
		if k.Color != "" {
			colors++
		} else {
			emoji++
		}
	}
	if colors != len(schedule.Palette()) || emoji != colors || kinds.Kinds[0].Key != "c:red" {
		t.Errorf("kinds: %d colors, %d emoji, first %+v", colors, emoji, kinds.Kinds[0])
	}
}
