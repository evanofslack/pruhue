package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/evanofslack/pruhue/config"
	"github.com/evanofslack/pruhue/store"
	"github.com/go-chi/chi/v5"
)

// logged writes what's waiting and returns the whole request log, oldest first.
func logged(t *testing.T, s *Server) []store.Request {
	t.Helper()
	s.audit.flush()
	rows, err := s.store.DB.QueryContext(context.Background(), `select coalesce(user_id, 0), coalesce(device_id, 0), method, route, path,
		status, bytes, ip, country, region, city, user_agent from requests order by id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []store.Request
	for rows.Next() {
		var r store.Request
		if err := rows.Scan(&r.UserID, &r.DeviceID, &r.Method, &r.Route, &r.Path, &r.Status, &r.Bytes,
			&r.IP, &r.Country, &r.Region, &r.City, &r.UserAgent); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func TestRecordWho(t *testing.T) {
	s := newTestServer(t)
	mom, token := person(t, s, "Mom", false)
	frame := register(t, s)
	call(t, s, "GET", "/api/v1/me", "", token)
	get(t, s.Handler(), "/api/v1/me")
	dev(t, s, "GET", "/api/device/v1/state", "", frame.Token)
	dev(t, s, "GET", "/api/device/v1/state", "", "nope")
	call(t, s, "GET", "/api/v1/admin/users", "", token)
	get(t, s.Handler(), "/night")
	get(t, s.Handler(), "/healthz")

	want := []store.Request{
		{DeviceID: frame.DeviceID, Method: "POST", Route: "/api/device/v1/register", Status: 201},
		{UserID: mom.ID, Method: "GET", Route: "/api/v1/me", Status: 200},
		{Method: "GET", Route: "/api/v1/me", Status: 204},
		{DeviceID: frame.DeviceID, Method: "GET", Route: "/api/device/v1/state", Status: 200},
		{Method: "GET", Route: "/api/device/v1/state", Status: 401},
		{UserID: mom.ID, Method: "GET", Route: "/api/v1/admin/*", Status: 403},
	}
	got := logged(t, s)
	if len(got) != len(want) {
		t.Fatalf("logged %d requests, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if g.UserID != w.UserID || g.DeviceID != w.DeviceID || g.Method != w.Method || g.Route != w.Route || g.Path != w.Route || g.Status != w.Status {
			t.Errorf("%d: got %+v, want %+v", i, g, w)
		}
	}
	if got[1].Bytes == 0 || got[1].IP != "192.0.2.1" {
		t.Errorf("bytes and ip: %+v", got[1])
	}
}

// TestRecordNoSecrets: tokens, claim codes and query strings never reach the
// database, wherever they were in the address.
func TestRecordNoSecrets(t *testing.T) {
	s := newTestServer(t)
	const secret = "s3cretToken"
	for _, x := range [][2]string{
		{"GET", "/api/v1/auth/invites/" + secret},
		{"POST", "/api/v1/auth/invites/" + secret},        // no such method
		{"GET", "/api/v1/auth/invites/" + secret + "/x"},  // no such route
		{"GET", "/api/v1/auth/invite/" + secret},          // mistyped
		{"GET", "/api/v1/" + secret},                      // nothing there
		{"GET", "/api/" + secret},                         //
		{"GET", "/api/device/" + secret},                  //
		{"GET", "/api/v1/admin/" + secret},                // turned away first
		{"GET", "/api%2Fv1%2Fauth%2Finvites%2F" + secret}, // not the api at all
		{"GET", "/api/v1/devices/claim/" + secret},
		{"GET", "/api/device/compat/current.png?token=" + secret},
		{"GET", "/api/v1/lightings?from=" + secret},
		{"POST", "/api/v1/auth/register/finish?ceremony=" + secret},
	} {
		req := httptest.NewRequest(x[0], x[1], nil)
		req.Header.Set("Origin", s.cfg.BaseURL)
		req.Header.Set("Authorization", "Bearer "+secret)
		req.Header.Set("Cookie", sessionCookie+"="+secret)
		s.Handler().ServeHTTP(httptest.NewRecorder(), req)
	}
	rs := logged(t, s)
	if len(rs) != 13 {
		t.Fatalf("logged %d requests, want 13", len(rs))
	}
	for _, r := range rs {
		if strings.Contains(r.Route+r.Path+r.UserAgent, secret) {
			t.Errorf("kept a secret: %+v", r)
		}
	}
	if r := rs[0]; r.Path != "/api/v1/auth/invites/{token}" {
		t.Errorf("invite path = %q", r.Path)
	}
	for _, r := range rs[1:7] {
		if r.Route != unmatchedRoute || r.Path != "" {
			t.Errorf("no route took it, but: %+v", r)
		}
	}
}

// TestAuditParams: every path parameter is either kept on purpose or a known
// secret, so a new route's author has to say which.
func TestAuditParams(t *testing.T) {
	known := append([]string{"token", "code"}, auditParams...)
	s := newTestServer(t)
	chi.Walk(s.router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.HasPrefix(route, "/api/") {
			return nil
		}
		for _, m := range paramPattern.FindAllStringSubmatch(route, -1) {
			ok := false
			for _, k := range known {
				ok = ok || k == m[1]
			}
			if !ok {
				t.Errorf("%s %s: add {%s} to auditParams if the audit log may keep it", method, route, m[1])
			}
		}
		return nil
	})
}

func TestRecordPath(t *testing.T) {
	s := newTestServer(t)
	get(t, s.Handler(), "/api/v1/lightings/2026-12-10/stats?x=1")
	if r := logged(t, s)[0]; r.Route != "/api/v1/lightings/{date}/stats" || r.Path != "/api/v1/lightings/2026-12-10/stats" {
		t.Errorf("got %q, %q", r.Route, r.Path)
	}
}

func TestRecordPanic(t *testing.T) {
	s := newTestServer(t)
	s.router.Get("/api/boom", func(http.ResponseWriter, *http.Request) { panic("boom") })
	if rec := get(t, s.Handler(), "/api/boom"); rec.Code != 500 {
		t.Fatalf("panic = %d", rec.Code)
	}
	rs := logged(t, s)
	if len(rs) != 1 || rs[0].Status != 500 || rs[0].Route != "/api/boom" {
		t.Errorf("logged %+v", rs)
	}
}

// TestRecordGone: a browser that left makes the handler's query fail, which
// isn't the server's fault. A panic still is, whoever left.
func TestRecordGone(t *testing.T) {
	s := newTestServer(t)
	s.router.Get("/api/boom", func(http.ResponseWriter, *http.Request) { panic("boom") })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, path := range []string{"/api/v1/lightings/2026-12-10/stats", "/api/boom"} {
		s.Handler().ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", path, nil).WithContext(ctx))
	}
	rs := logged(t, s)
	if len(rs) != 2 || rs[0].Status != statusGone || rs[1].Status != 500 {
		t.Errorf("logged %+v", rs)
	}
}

func TestRecordOrigin(t *testing.T) {
	for _, trust := range []bool{true, false} {
		s := newTestServerWith(t, func(c *config.Config) { c.TrustProxy = trust })
		req := httptest.NewRequest("GET", "/api/v1/me", nil)
		req.Header.Set("CF-Connecting-IP", "203.0.113.9")
		req.Header.Set("CF-IPCountry", "US")
		req.Header.Set("CF-Region", "Massachusetts")
		req.Header.Set("CF-IPCity", "Boston")
		req.Header.Set("User-Agent", strings.Repeat("é", 400))
		s.Handler().ServeHTTP(httptest.NewRecorder(), req)
		want := store.Origin{IP: "192.0.2.1", UserAgent: strings.Repeat("é", maxUserAgentLen)}
		if trust {
			want.IP, want.Country, want.Region, want.City = "203.0.113.9", "US", "Massachusetts", "Boston"
		}
		if got := logged(t, s)[0].Origin; got != want {
			t.Errorf("trust %v: %+v", trust, got)
		}
	}
}

func TestRecorderOverflow(t *testing.T) {
	s := newTestServer(t)
	for range auditBuffer + 5 {
		s.audit.add(store.Request{At: time.Now(), Method: "GET", Route: "/a", Status: 200})
	}
	if n := len(logged(t, s)); n != auditBuffer {
		t.Errorf("%d kept, want %d", n, auditBuffer)
	}
}

// TestRecorderLoop: a full batch is written without waiting for the timer, and
// the rest at shutdown.
func TestRecorderLoop(t *testing.T) {
	s := newTestServer(t)
	count := func() (n int) {
		s.store.DB.QueryRow(`select count(*) from requests`).Scan(&n)
		return n
	}
	s.audit.start()
	for range auditBatch {
		s.audit.add(store.Request{At: time.Now(), Method: "GET", Route: "/a", Status: 200})
	}
	for end := time.Now().Add(auditEvery / 2); count() < auditBatch; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%d written before the timer, want %d", count(), auditBatch)
		}
	}
	get(t, s.Handler(), "/api/v1/me")
	if err := s.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != auditBatch+1 {
		t.Errorf("%d written by shutdown, want %d", n, auditBatch+1)
	}
}
