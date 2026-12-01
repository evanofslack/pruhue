package server

import (
	"net/http"
	"testing"

	"github.com/evanofslack/pruhue/config"
	"github.com/evanofslack/pruhue/store"
)

func TestPublicSignup(t *testing.T) {
	info := func(s *Server) SignupInfo {
		return decodeAs[SignupInfo](t, call(t, s, "GET", "/api/v1/auth/signup", "", "").Body.Bytes())
	}
	begin := func(s *Server, body string) (int, ceremony) {
		rec := call(t, s, "POST", "/api/v1/auth/register/begin", body, "")
		c := decodeAs[Ceremony](t, rec.Body.Bytes())
		s.ceremonies.mu.Lock()
		defer s.ceremonies.mu.Unlock()
		return rec.Code, s.ceremonies.m[c.Ceremony]
	}

	// off: no code, no invite, no way in
	s := newTestServer(t)
	if got := info(s); got.Open || got.Public || got.Code {
		t.Errorf("closed = %+v", got)
	}
	if code, _ := begin(s, `{"name":"Stranger"}`); code != http.StatusGone {
		t.Errorf("public sign-up while off = %d", code)
	}

	// on: no code joins public, the family code joins family
	s = newTestServerWith(t, func(c *config.Config) { c.PublicSignup, c.SignupCode = true, "back bay" })
	if got := info(s); !got.Open || !got.Public || !got.Code {
		t.Errorf("open = %+v", got)
	}
	if code, cer := begin(s, `{"name":"Stranger"}`); code != 200 || !cer.signup || cer.group != store.GroupPublic {
		t.Errorf("public sign-up = %d %+v", code, cer)
	}
	if code, cer := begin(s, `{"name":"Cousin","code":"Back Bay"}`); code != 200 || cer.group != store.GroupFamily {
		t.Errorf("family sign-up = %d %+v", code, cer)
	}
	if code, _ := begin(s, `{"name":"Cousin","code":"wrong"}`); code != http.StatusForbidden {
		t.Errorf("a wrong code doesn't fall back to public: %d", code)
	}
}

func TestWriteLimit(t *testing.T) {
	s := seededWith(t, func(c *config.Config) { c.WriteRateLimit = 3 })
	_, mom := person(t, s, "Mom", false)
	_, dad := person(t, s, "Dad", false)
	for i := range 3 {
		if rec := call(t, s, "PUT", "/api/v1/me/sightings/2026-12-12", `{}`, mom); rec.Code != 200 {
			t.Fatalf("write %d = %d", i, rec.Code)
		}
	}
	if rec := call(t, s, "PUT", "/api/v1/me/sightings/2026-12-12", `{}`, mom); rec.Code != http.StatusTooManyRequests {
		t.Errorf("past the limit = %d", rec.Code)
	}
	if rec := call(t, s, "GET", "/api/v1/sightings/2026-12-12", "", mom); rec.Code != 200 {
		t.Errorf("reads aren't limited: %d", rec.Code)
	}
	if rec := call(t, s, "PUT", "/api/v1/me/sightings/2026-12-12", `{}`, dad); rec.Code != 200 {
		t.Errorf("the limit is per person: %d", rec.Code)
	}
}

func TestDeleteUser(t *testing.T) {
	s := seeded(t)
	bossU, boss := person(t, s, "Boss", true)
	spamU, spam := personIn(t, s, "Spam", false, store.GroupPublic)
	call(t, s, "PUT", "/api/v1/me/sightings/2026-12-12", `{"note":"buy now"}`, spam)
	path := "/api/v1/admin/users/" + itoa(spamU.ID)
	if rec := call(t, s, "DELETE", path, "", spam); rec.Code != http.StatusForbidden {
		t.Errorf("not an admin = %d", rec.Code)
	}
	if rec := call(t, s, "DELETE", "/api/v1/admin/users/"+itoa(bossU.ID), "", boss); rec.Code != http.StatusBadRequest {
		t.Errorf("yourself = %d", rec.Code)
	}
	if rec := call(t, s, "DELETE", path, "", boss); rec.Code != http.StatusNoContent {
		t.Errorf("delete = %d", rec.Code)
	}
	if rec := call(t, s, "DELETE", path, "", boss); rec.Code != http.StatusNotFound {
		t.Errorf("again = %d", rec.Code)
	}
	night := decodeAs[NightSightings](t, call(t, s, "GET", "/api/v1/sightings/2026-12-12", "", boss).Body.Bytes())
	if len(night.Sightings) != 0 {
		t.Errorf("their sighting stayed: %+v", night)
	}
	if rec := call(t, s, "GET", "/api/v1/me", "", spam); rec.Code != http.StatusNoContent {
		t.Errorf("their session stayed: %d", rec.Code)
	}
}
