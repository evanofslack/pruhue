package server

import (
	"fmt"
	"testing"
	"time"
)

func TestActivity(t *testing.T) {
	s := seeded(t)
	clock := s.now()
	tick := func() { clock = clock.Add(time.Minute); s.now = func() time.Time { return clock } }
	momU, mom := person(t, s, "Mom", false)
	evanU, evan := person(t, s, "Evan", false)
	_, ada := person(t, s, "Ada", false)
	call(t, s, "PUT", "/api/v1/me/sightings/2026-12-10", `{}`, mom)
	call(t, s, "PUT", "/api/v1/me/sightings/2026-12-11", `{}`, evan)
	momNight := fmt.Sprintf("/api/v1/sightings/2026-12-10/%d", momU.ID)
	evanNight := fmt.Sprintf("/api/v1/sightings/2026-12-11/%d", evanU.ID)

	tick()
	call(t, s, "PUT", momNight+"/reactions/sparkles", "", evan)
	call(t, s, "PUT", momNight+"/reactions/eyes", "", mom) // her own: not activity
	tick()
	call(t, s, "POST", momNight+"/comments", `{"body":"lovely"}`, ada)
	tick()
	call(t, s, "POST", momNight+"/comments", `{"body":"thanks"}`, mom) // her own
	tick()
	call(t, s, "POST", evanNight+"/comments", `{"body":"before mom joined in"}`, ada)
	tick()
	call(t, s, "POST", evanNight+"/comments", `{"body":"me too"}`, mom)
	tick()
	call(t, s, "POST", evanNight+"/comments", `{"body":"after mom"}`, ada)

	got := decodeAs[ActivityResponse](t, call(t, s, "GET", "/api/v1/me/activity", "", mom).Body.Bytes())
	want := []string{"thread_reply Ada after mom", "reply Ada lovely", "reaction Evan sparkles"}
	if len(got.Items) != len(want) || got.Unread != 3 {
		t.Fatalf("activity = %+v", got)
	}
	for i, x := range got.Items {
		if line := x.Kind + " " + x.ByName + " " + x.Body + x.Emoji; line != want[i] || !x.Unread {
			t.Errorf("item %d = %q, want %q", i, line, want[i])
		}
	}
	if got.Items[0].OwnerName != "Evan" || got.Items[1].OwnerID != momU.ID {
		t.Errorf("owners = %+v", got.Items)
	}

	tick()
	if rec := call(t, s, "POST", "/api/v1/me/activity/seen", "", mom); rec.Code != 204 {
		t.Fatalf("seen = %d", rec.Code)
	}
	tick()
	call(t, s, "PUT", momNight+"/reactions/clap", "", ada)
	got = decodeAs[ActivityResponse](t, call(t, s, "GET", "/api/v1/me/activity", "", mom).Body.Bytes())
	if got.Unread != 1 || !got.Items[0].Unread || got.Items[1].Unread || len(got.Items) != 4 {
		t.Errorf("after seen = %+v", got)
	}

	// a taken-back reaction drops out
	call(t, s, "DELETE", momNight+"/reactions/clap", "", ada)
	got = decodeAs[ActivityResponse](t, call(t, s, "GET", "/api/v1/me/activity", "", mom).Body.Bytes())
	if got.Unread != 0 || len(got.Items) != 3 {
		t.Errorf("after take back = %+v", got)
	}
}
