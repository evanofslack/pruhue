package server

import (
	"context"
	"fmt"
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

// lastEvents are the newest n events, newest first.
func lastEvents(t *testing.T, s *Server, n int) []store.Event {
	t.Helper()
	rows, err := s.store.DB.Query(`select kind, coalesce(actor_id, 0), actor_name, coalesce(subject_id, 0), subject_name, detail, ip
		from audit_events order by id desc limit ?`, n)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []store.Event
	for rows.Next() {
		var e store.Event
		if err := rows.Scan(&e.Kind, &e.ActorID, &e.ActorName, &e.SubjectID, &e.SubjectName, &e.Detail, &e.IP); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

// TestAdminEvents makes every change an admin can, and checks each is logged.
// A new admin route fails it until it's logged and added here.
func TestAdminEvents(t *testing.T) {
	s := newTestServer(t)
	s.now = func() time.Time { return time.Date(2027, 1, 20, 20, 0, 0, 0, time.UTC) }
	s.SetScraper(func(context.Context) error { return nil })
	boss, admin := person(t, s, "Boss", true)
	mom, momToken := person(t, s, "Mom", false)
	frame := register(t, s)
	const night = "2027-01-19"
	must := func(method, path, body, token string) []byte {
		t.Helper()
		rec := call(t, s, method, path, body, token)
		if rec.Code >= 300 {
			t.Fatalf("%s %s = %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	upload(t, s, night, "image/jpeg", testJPEG(t, 40, 40), momToken)
	var sha string
	if err := s.store.DB.QueryRow(`select sha256 from photos`).Scan(&sha); err != nil {
		t.Fatal(err)
	}
	must("POST", fmt.Sprintf("/api/v1/sightings/%s/%d/comments", night, mom.ID), `{"body":"a secret reply"}`, momToken)
	must("POST", "/api/v1/me/feedback", `{"text":"a secret idea"}`, momToken)
	report := func() { must("PUT", "/api/v1/me/reports/"+night, `{"colors":["red"]}`, momToken) }
	report()

	user, dev := fmt.Sprintf("/users/%d", mom.ID), fmt.Sprintf("/devices/%d", frame.DeviceID)
	routes := map[string]bool{}
	for _, x := range []struct {
		method, path, body string
		kind               AuditKind
		subject, detail    string
	}{
		{"POST", "/invites", `{"is_admin":true,"group":"public"}`, AuditInviteMade, "", `{"group":"public","admin":true}`},
		{"POST", "/invites", fmt.Sprintf(`{"for_user_id":%d}`, mom.ID), AuditInviteMade, "Mom", `{}`},
		{"PUT", user + "/visibility", `{"open":true}`, AuditVisibilitySet, "Mom", `{"open":true}`},
		{"PUT", user + "/group", `{"group":"public"}`, AuditPersonMoved, "Mom", `{"group":"public","from":"family"}`},
		{"PUT", "/overrides/" + night, `{"colors":["blue"]}`, AuditOverrideSaved, "", `{"date":"2027-01-19","colors":["blue"]}`},
		{"DELETE", "/overrides/" + night, "", AuditOverrideDeleted, "", `{"date":"2027-01-19"}`},
		{"POST", "/reports/" + night + "/dismiss", "", AuditReportsDismissed, "", `{"date":"2027-01-19"}`},
		{"POST", "/reports/" + night + "/accept", "", AuditReportsAccepted, "", `{"date":"2027-01-19","colors":["red"]}`},
		{"DELETE", "/photos/" + sha, "", AuditPhotoRemoved, "Mom", `{"date":"2027-01-19"}`},
		{"DELETE", "/comments/1", "", AuditReplyRemoved, "Mom", `{"date":"2027-01-19"}`},
		{"PUT", "/prudle/difficulty/2026-12-10", `{"tier":"hard"}`, AuditPrudleTier, "", `{"date":"2026-12-10","tier":"hard"}`},
		{"POST", "/scrape", "", AuditScrapeRequested, "", `{}`},
		{"POST", "/wrapped/2026/rebuild", "", AuditWrappedRebuilt, "", `{"year":2026}`},
		{"PUT", "/feedback/1", `{"done":true}`, AuditFeedbackDone, "Mom", `{"done":true}`},
		{"DELETE", "/feedback/1", "", AuditFeedbackDeleted, "Mom", `{}`},
		{"POST", "/devices", fmt.Sprintf(`{"for_user_id":%d}`, mom.ID), AuditFramePrepared, "Mom", `{"device":2}`},
		{"PUT", dev + "/owner", fmt.Sprintf(`{"user_id":%d}`, mom.ID), AuditFrameGiven, "Mom", `{"device":1,"frame":"Frame"}`},
		{"PUT", dev + "/hidden", `{"hidden":true}`, AuditFrameHidden, "Mom", `{"device":1,"frame":"Frame","hidden":true}`},
		{"DELETE", dev + "/owner", "", AuditFrameReleased, "Mom", `{"device":1,"frame":"Frame"}`},
		{"DELETE", dev, "", AuditFrameDeleted, "", `{"device":1}`},
		{"DELETE", user, "", AuditPersonRemoved, "Mom", `{"group":"public"}`},
	} {
		if x.kind == AuditReportsAccepted {
			report()
		}
		must(x.method, "/api/v1/admin"+x.path, x.body, admin)
		e := lastEvents(t, s, 1)[0]
		if e.Kind != string(x.kind) || e.ActorID != boss.ID || e.ActorName != "Boss" || e.SubjectName != x.subject || string(e.Detail) != x.detail || e.IP == "" {
			t.Errorf("%s %s logged %+v %s, want %s about %q %s", x.method, x.path, e, e.Detail, x.kind, x.subject, x.detail)
		}
	}
	for _, r := range logged(t, s) {
		routes[r.Method+" "+r.Route] = true
	}
	chi.Walk(s.router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if route = strings.ReplaceAll(route, "/*/", "/"); strings.HasPrefix(route, "/api/v1/admin/") && method != "GET" && !routes[method+" "+route] {
			t.Errorf("%s %s isn't checked: log an event for it", method, route)
		}
		return nil
	})
	// with mom gone her name stays, on no one's id
	for _, e := range lastEvents(t, s, 100) {
		if e.SubjectID == mom.ID || e.ActorID == mom.ID {
			t.Errorf("a removed person's id is still on %+v", e)
		}
		if strings.Contains(string(e.Detail), "secret") {
			t.Errorf("kept what someone wrote: %s", e.Detail)
		}
	}
}

func TestAccountEvents(t *testing.T) {
	s := movedServer(t)
	mom, token := person(t, s, "Mom", false)
	frame := register(t, s)
	check := func(kind AuditKind, actor int64, detail string) {
		t.Helper()
		es := lastEvents(t, s, 1)
		if len(es) == 0 || es[0].Kind != string(kind) || es[0].ActorID != actor || string(es[0].Detail) != detail {
			t.Errorf("logged %+v, want %s by %d %s", es, kind, actor, detail)
		}
	}
	call(t, s, "POST", "/api/v1/devices/claim", `{"code":"`+frame.ClaimCode+`","name":"Kitchen"}`, token)
	check(AuditFrameClaimed, mom.ID, `{"device":1,"frame":"Kitchen"}`)
	call(t, s, "DELETE", "/api/v1/me/devices/1", "", token)
	check(AuditFrameUnclaimed, mom.ID, `{"device":1,"frame":"Kitchen"}`)
	call(t, s, "PUT", "/api/v1/me/visibility", `{"open":true,"photos":false}`, token)
	check(AuditVisibility, mom.ID, `{"open":true,"photos":false}`)
	callAt(t, s, oldOrigin, "POST", "/api/v1/auth/move", "", token)
	check(AuditMovedDomain, mom.ID, `{}`)
	call(t, s, "PUT", "/api/v1/me/name", `{"name":"Mum"}`, token)
	check(AuditRenamed, mom.ID, `{"name":"Mum"}`)
	call(t, s, "POST", "/api/v1/auth/logout", "", token)
	check(AuditSignedOut, mom.ID, `{}`)

	cer := decodeAs[Ceremony](t, call(t, s, "POST", "/api/v1/auth/login/begin", "", "").Body.Bytes())
	if rec := call(t, s, "POST", "/api/v1/auth/login/finish?ceremony="+cer.Ceremony, `{}`, ""); rec.Code != 401 {
		t.Fatalf("a bad passkey = %d", rec.Code)
	}
	check(AuditSignInFailed, 0, `{}`)
}
