package server

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/evanofslack/pruhue/store"
)

func TestDeviceName(t *testing.T) {
	for ua, want := range map[string]string{
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Mobile/15E148 Safari/604.1":        "Safari, iPhone",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/126.0.6478.54 Mobile/15E148 Safari/604.1": "Chrome, iPhone",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148":                                  "iPhone",
		"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Mobile Safari/537.36":                                "Chrome, Android",
		"Mozilla/5.0 (Linux; Android 14; SM-S921B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/25.0 Chrome/121.0.0.0 Mobile Safari/537.36":     "Samsung Internet, Android",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36 Edg/126.0.0.0":                  "Edge, Windows",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:127.0) Gecko/20100101 Firefox/127.0":                                                           "Firefox, Mac",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Safari/605.1.15":                          "Safari, Mac",
		"Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko; compatible; Googlebot/2.1; +http://www.google.com/bot.html) Chrome/126.0.0.0 Safari/537.36":  "Googlebot",
		"curl/8.7.1":        "curl",
		"ESP32 HTTP Client": "ESP32",
		"":                  "",
	} {
		if got := deviceName(ua); got != want {
			t.Errorf("%q = %q, want %q", ua, got, want)
		}
	}
}

const (
	iphone  = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) Version/18.5 Mobile/15E148 Safari/604.1"
	firefox = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:127.0) Gecko/20100101 Firefox/127.0"
)

func TestAuditPeople(t *testing.T) {
	ctx := context.Background()
	s := newTestServer(t)
	now := time.Date(2026, 11, 20, 20, 0, 0, 0, time.UTC)
	created := now.Add(-40 * 24 * time.Hour)
	s.now = func() time.Time { return created }
	_, admin := person(t, s, "Boss", true)
	mom, _ := person(t, s, "Mom", false)
	dad, _ := person(t, s, "Dad", false)
	frame, _, err := s.store.CreateDevice(ctx, "1", "", "", created)
	if err != nil {
		t.Fatal(err)
	}
	claimed := now.Add(-5 * 24 * time.Hour)
	if _, err := s.store.AssignDevice(ctx, frame.ID, mom.ID, claimed); err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return now }

	home := store.Origin{IP: "203.0.113.1", Country: "US", Region: "Massachusetts", City: "Boston", UserAgent: iphone}
	away := store.Origin{IP: "198.51.100.7", Country: "US", Region: "Maine", City: "Portland", UserAgent: firefox}
	old := store.Origin{IP: "192.0.2.50", Country: "US", Region: "Vermont", City: "Barre", UserAgent: "frame/1"}
	hit := func(user, device int64, ago time.Duration, o store.Origin) store.Request {
		return store.Request{At: now.Add(-ago), UserID: user, DeviceID: device, Method: "GET", Route: "/x", Status: 200, Origin: o}
	}
	const day = 24 * time.Hour
	rs := []store.Request{
		hit(0, frame.ID, 6*day, old), // before mom had it
		hit(mom.ID, 0, 9*day, home),
		hit(mom.ID, 0, 3*day, home),
	}
	// more requests from Portland, but on one day
	for i := range 10 {
		rs = append(rs, hit(mom.ID, 0, 2*day-time.Duration(i)*time.Minute, away))
	}
	rs = append(rs,
		hit(mom.ID, 0, 2*day-39*time.Minute, home), // 30 minutes after the last: a new visit
		hit(0, frame.ID, day, home),
		hit(dad.ID, 0, time.Hour, home),
	)
	if err := s.store.AddRequests(ctx, rs); err != nil {
		t.Fatal(err)
	}

	people := decodeAs[[]AuditPerson](t, call(t, s, "GET", "/api/v1/admin/audit/people", "", admin).Body.Bytes())
	if len(people) != 3 || people[0].Name != "Dad" || people[1].Name != "Mom" || people[2].Name != "Boss" {
		t.Fatalf("people = %+v", people)
	}
	m := people[1]
	if m.Place.City != "Boston" || m.Device != "Safari, iPhone" || m.Requests != 12 || m.LastSeen == nil {
		t.Errorf("mom = %+v", m)
	}
	if people[2].LastSeen != nil {
		t.Errorf("boss was never here: %+v", people[2])
	}

	d := decodeAs[AuditPersonDetail](t, call(t, s, "GET", fmt.Sprintf("/api/v1/admin/audit/people/%d", mom.ID), "", admin).Body.Bytes())
	if d.Name != "Mom" || d.Requests != 13 {
		t.Errorf("detail = %+v", d)
	}
	if len(d.Places) != 2 || d.Places[0].City != "Boston" || d.Places[0].Days != 3 || d.Places[1].Days != 1 || d.Places[1].Requests != 10 {
		t.Errorf("places = %+v", d.Places)
	}
	if len(d.IPs) != 2 || d.IPs[0].IP != home.IP || !slices.Equal(d.IPs[0].Others, []AuditName{{dad.ID, "Dad"}}) || len(d.IPs[1].Others) != 0 {
		t.Errorf("ips = %+v", d.IPs)
	}
	if len(d.Devices) != 2 || d.Devices[0].Device != "Safari, iPhone" || d.Devices[1].Device != "Firefox, Mac" {
		t.Errorf("devices = %+v", d.Devices)
	}
	if len(d.Visits) != 4 || d.Visits[1].Requests != 10 || d.Visits[1].End.Sub(d.Visits[1].Start) != 9*time.Minute || d.Visits[1].Places[0].City != "Portland" {
		t.Errorf("visits = %+v", d.Visits)
	}
	if len(d.Frames) != 1 || d.Frames[0].Requests != 1 || len(d.Frames[0].IPs) != 1 || d.Frames[0].IPs[0].Place.City != "Boston" {
		t.Errorf("frames = %+v", d.Frames)
	}
	if rec := call(t, s, "GET", "/api/v1/admin/audit/people/999", "", admin); rec.Code != 404 {
		t.Errorf("nobody = %d", rec.Code)
	}
}

func TestAuditLists(t *testing.T) {
	s := newTestServer(t)
	boss, admin := person(t, s, "Boss", true)
	mom, momToken := person(t, s, "Mom", false)
	for i := range auditPage + 5 {
		call(t, s, "PUT", "/api/v1/me/name", fmt.Sprintf(`{"name":"Mom %d"}`, i), momToken)
	}
	call(t, s, "PUT", fmt.Sprintf("/api/v1/admin/users/%d/visibility", mom.ID), `{"open":true}`, admin)
	call(t, s, "GET", "/api/v1/nope", "", momToken)
	s.audit.flush()

	events := func(q string) AuditEvents {
		t.Helper()
		return decodeAs[AuditEvents](t, call(t, s, "GET", "/api/v1/admin/audit/events"+q, "", admin).Body.Bytes())
	}
	first := events("")
	if len(first.Events) != auditPage || !first.More || first.Events[0].Kind != AuditVisibilitySet || first.Events[0].Actor != "Boss" || !*first.Events[0].Detail.Open {
		t.Errorf("first page: %d, more %v, %+v", len(first.Events), first.More, first.Events[0])
	}
	second := events(fmt.Sprintf("?before=%d", first.Events[auditPage-1].ID))
	if len(second.Events) != 6 || second.More || second.Events[0].ID >= first.Events[auditPage-1].ID {
		t.Errorf("second page: %d, more %v", len(second.Events), second.More)
	}
	if got := events(fmt.Sprintf("?user=%d", boss.ID)); len(got.Events) != 1 {
		t.Errorf("boss's events: %d", len(got.Events))
	}
	if got := events(fmt.Sprintf("?user=%d&kind=visibility_set", mom.ID)); len(got.Events) != 1 {
		t.Errorf("what was done to mom: %d", len(got.Events))
	}

	requests := func(q string) AuditRequests {
		t.Helper()
		return decodeAs[AuditRequests](t, call(t, s, "GET", "/api/v1/admin/audit/requests"+q, "", admin).Body.Bytes())
	}
	all := requests("")
	if len(all.Requests) != auditPage || !all.More || all.Requests[0].Route != unmatchedRoute {
		t.Errorf("requests: %d, more %v, %+v", len(all.Requests), all.More, all.Requests[0])
	}
	// a browser that left isn't an error
	s.audit.add(store.Request{At: s.now(), Method: "GET", Route: "/gone", Status: statusGone})
	s.audit.flush()
	for q, want := range map[string]int{
		"?status=499": 1, "?status=error": 1, "?status=404": 1, "?ip=192.0.2.1&status=error": 1, "?ip=1.1.1.1": 0,
		"?route=/api/v1/admin/users/{id}/visibility": 1, fmt.Sprintf("?user=%d", boss.ID): 1,
	} {
		if got := requests(q); len(got.Requests) != want {
			t.Errorf("%s: %d, want %d", q, len(got.Requests), want)
		}
	}
	// reading the log isn't in it
	s.audit.flush()
	if got := requests(fmt.Sprintf("?user=%d", boss.ID)); len(got.Requests) != 1 {
		t.Errorf("the admin's own reading was recorded: %+v", got.Requests)
	}
	for _, q := range []string{"events?user=x", "events?before=-1", "requests?status=bad", "requests?user=x", "people/x"} {
		if rec := call(t, s, "GET", "/api/v1/admin/audit/"+q, "", admin); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d", q, rec.Code)
		}
	}
}

func TestAuditAdminsOnly(t *testing.T) {
	s := newTestServer(t)
	_, mom := person(t, s, "Mom", false)
	for _, p := range []string{"people", "people/1", "events", "requests"} {
		if rec := call(t, s, "GET", "/api/v1/admin/audit/"+p, "", mom); rec.Code != http.StatusForbidden {
			t.Errorf("%s for a member = %d", p, rec.Code)
		}
		if rec := call(t, s, "GET", "/api/v1/admin/audit/"+p, "", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s signed out = %d", p, rec.Code)
		}
	}
}
