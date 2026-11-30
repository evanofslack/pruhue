package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestComments(t *testing.T) {
	s := seeded(t)
	momU, mom := person(t, s, "Mom", false)
	_, evan := person(t, s, "Evan", false)
	_, ada := person(t, s, "Ada", true)
	call(t, s, "PUT", "/api/v1/me/sightings/2026-12-10", `{"note":"so red"}`, mom)
	post := fmt.Sprintf("/api/v1/sightings/2026-12-10/%d/comments", momU.ID)

	rec := call(t, s, "POST", post, `{"body":"  it really was  "}`, evan)
	first := decodeAs[Comment](t, rec.Body.Bytes())
	if rec.Code != http.StatusCreated || first.Body != "it really was" || !first.Mine || first.Name != "Evan" || first.Edited {
		t.Fatalf("post = %d %+v", rec.Code, first)
	}
	call(t, s, "POST", post, `{"body":"thank you!"}`, mom)

	night := decodeAs[NightSightings](t, call(t, s, "GET", "/api/v1/sightings/2026-12-10", "", mom).Body.Bytes())
	cs := night.Sightings[0].Comments
	if len(cs) != 2 || cs[0].Name != "Evan" || cs[0].Mine || cs[1].Body != "thank you!" || !cs[1].Mine {
		t.Errorf("comments = %+v", cs)
	}

	for body, want := range map[string]int{
		`{"body":"   "}`: 400,
		`{"body":"` + strings.Repeat("é", 281) + `"}`: 400,
	} {
		if rec := call(t, s, "POST", post, body, evan); rec.Code != want {
			t.Errorf("post %.20s = %d, want %d", body, rec.Code, want)
		}
	}
	if rec := call(t, s, "POST", "/api/v1/sightings/2026-12-11/1/comments", `{"body":"hi"}`, evan); rec.Code != 404 {
		t.Errorf("no sighting = %d", rec.Code)
	}

	edit := fmt.Sprintf("/api/v1/me/comments/%d", first.ID)
	if rec := call(t, s, "PUT", edit, `{"body":"mine now"}`, mom); rec.Code != 404 {
		t.Errorf("editing someone else's = %d", rec.Code)
	}
	rec = call(t, s, "PUT", edit, `{"body":"it really, really was"}`, evan)
	if c := decodeAs[Comment](t, rec.Body.Bytes()); rec.Code != 200 || !c.Edited || c.Body != "it really, really was" {
		t.Errorf("edit = %d %+v", rec.Code, c)
	}
	if rec := call(t, s, "DELETE", edit, "", mom); rec.Code != 404 {
		t.Errorf("deleting someone else's = %d", rec.Code)
	}
	if rec := call(t, s, "DELETE", edit, "", evan); rec.Code != http.StatusNoContent {
		t.Errorf("delete = %d", rec.Code)
	}

	// an admin takes one down; others can't use the admin route
	second := decodeAs[NightSightings](t, call(t, s, "GET", "/api/v1/sightings/2026-12-10", "", mom).Body.Bytes()).Sightings[0].Comments[0]
	admin := fmt.Sprintf("/api/v1/admin/comments/%d", second.ID)
	if rec := call(t, s, "DELETE", admin, "", evan); rec.Code != http.StatusForbidden {
		t.Errorf("non-admin take down = %d", rec.Code)
	}
	if rec := call(t, s, "DELETE", admin, "", ada); rec.Code != http.StatusNoContent {
		t.Errorf("admin take down = %d", rec.Code)
	}

	// replies go with the sighting
	call(t, s, "POST", post, `{"body":"again"}`, evan)
	call(t, s, "DELETE", "/api/v1/me/sightings/2026-12-10", "", mom)
	call(t, s, "PUT", "/api/v1/me/sightings/2026-12-10", `{}`, mom)
	night = decodeAs[NightSightings](t, call(t, s, "GET", "/api/v1/sightings/2026-12-10", "", evan).Body.Bytes())
	if len(night.Sightings[0].Comments) != 0 {
		t.Errorf("replies outlived the sighting: %+v", night.Sightings[0].Comments)
	}
}
