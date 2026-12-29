package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func countRows(t *testing.T, s *Store, query string, args ...any) int {
	t.Helper()
	var n int
	if err := s.DB.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestAddRequestsRemoved: someone (or a frame) removed before the batch is
// written doesn't fail it, and their id's next owner doesn't get their rows.
func TestAddRequestsRemoved(t *testing.T) {
	ctx := context.Background()
	s := newTest(t)
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	mom, _ := s.CreateUser(ctx, "Mom", now)
	dad, _ := s.CreateUser(ctx, "Dad", now)
	frame, _, err := s.CreateDevice(ctx, "1", "", "", now)
	if err != nil {
		t.Fatal(err)
	}
	batch := []Request{
		{At: now.Add(time.Second), UserID: mom.ID, Method: "GET", Route: "/a", Status: 200},
		{At: now.Add(time.Second), UserID: dad.ID, Method: "GET", Route: "/b", Status: 200},
		{At: now.Add(time.Second), DeviceID: frame.ID, Method: "GET", Route: "/c", Status: 200},
		{At: now.Add(time.Second), UserID: 999, DeviceID: 999, Method: "GET", Route: "/d", Status: 200},
	}
	if err := s.DeleteUser(ctx, dad.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteDevice(ctx, frame.ID); err != nil {
		t.Fatal(err)
	}
	kid, _ := s.CreateUser(ctx, "Kid", now.Add(time.Minute))
	if kid.ID != dad.ID {
		t.Fatalf("this test needs sqlite to reuse the id: %d, %d", kid.ID, dad.ID)
	}
	if err := s.AddRequests(ctx, batch); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, `select count(*) from requests`); n != 4 {
		t.Errorf("%d rows, want 4", n)
	}
	if n := countRows(t, s, `select count(*) from requests where user_id = ?`, mom.ID); n != 1 {
		t.Errorf("mom has %d", n)
	}
	if n := countRows(t, s, `select count(*) from requests where user_id = ?`, kid.ID); n != 0 {
		t.Errorf("kid got dad's request")
	}
	if n := countRows(t, s, `select count(*) from requests where device_id is not null`); n != 0 {
		t.Errorf("a removed frame has %d", n)
	}
	// and a person's requests go with them
	if err := s.DeleteUser(ctx, mom.ID); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, `select count(*) from requests where route = '/a'`); n != 0 {
		t.Error("mom's request outlived her account")
	}
}

func TestRequestRetention(t *testing.T) {
	ctx := context.Background()
	s := newTest(t)
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	var rs []Request
	for _, age := range []time.Duration{31 * day, 30 * day, 29 * day, 2 * day, day, 0} {
		rs = append(rs, Request{At: now.Add(-age), Method: "GET", Route: "/a", Status: 200})
	}
	if err := s.AddRequests(ctx, rs); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteExpired(ctx, now); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, `select count(*) from requests`); n != 4 {
		t.Errorf("%d kept after 30 days, want 4", n)
	}
	for _, max := range []int{10, 4, 2} {
		if err := s.TrimRequests(ctx, max); err != nil {
			t.Fatal(err)
		}
		if n := countRows(t, s, `select count(*) from requests`); n != min(max, 4) {
			t.Errorf("%d kept, want %d", n, min(max, 4))
		}
	}
	if n := countRows(t, s, `select count(*) from requests where at < ?`, fmtTime(now.Add(-day))); n != 0 {
		t.Error("trimmed the newest, not the oldest")
	}
}

// TestBackupWithoutRequests: the copy has no request log, not even in the
// file's free pages, and the live one keeps it.
func TestBackupWithoutRequests(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(ctx, filepath.Join(dir, "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rs := make([]Request, 500)
	for i := range rs {
		rs[i] = Request{At: time.Now(), Method: "GET", Route: "/a", Status: 200, Origin: Origin{IP: "203.0.113.77"}}
	}
	if err := s.AddRequests(ctx, rs); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "backup.db")
	if err := s.Backup(ctx, out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("203.0.113.77")) {
		t.Error("an address is in the backup")
	}
	for _, side := range []string{"-wal", "-journal"} {
		if _, err := os.Stat(out + side); err == nil {
			t.Errorf("left %s beside the backup", side)
		}
	}
	if n := countRows(t, s, `select count(*) from requests`); n != 500 {
		t.Errorf("the live file has %d requests", n)
	}
}

func TestEventRetention(t *testing.T) {
	ctx := context.Background()
	s := newTest(t)
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	for _, age := range []time.Duration{366 * day, 364 * day, 31 * day, 29 * day} {
		if err := s.AddEvent(ctx, Event{At: now.Add(-age), Kind: "signed_in", ActorName: "Mom", Detail: []byte(`{}`),
			Origin: Origin{IP: "203.0.113.77", City: "Boston"}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeleteExpired(ctx, now); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, `select count(*) from audit_events where city = 'Boston'`); n != 3 {
		t.Errorf("%d kept after a year, want 3", n)
	}
	if n := countRows(t, s, `select count(*) from audit_events where ip <> ''`); n != 1 {
		t.Errorf("%d still have an address after 30 days, want 1", n)
	}
}

// TestEventNames: a removed person's id leaves their events, so whoever gets it
// next doesn't inherit them; the names stay.
func TestEventNames(t *testing.T) {
	ctx := context.Background()
	s := newTest(t)
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	mom, _ := s.CreateUser(ctx, "Mom", now)
	if err := s.AddEvent(ctx, Event{At: now, Kind: "signed_in", ActorID: mom.ID, ActorName: "Mom", SubjectID: mom.ID, SubjectName: "Mom", Detail: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, `select count(*) from audit_events where actor_id = ?1 and subject_id = ?1`, mom.ID); n != 1 {
		t.Fatal("the event has no ids")
	}
	s.DeleteUser(ctx, mom.ID)
	s.CreateUser(ctx, "Kid", now)
	if n := countRows(t, s, `select count(*) from audit_events where actor_id is null and subject_id is null and actor_name = 'Mom' and subject_name = 'Mom'`); n != 1 {
		t.Error("the event kept a removed person's id, or lost their name")
	}
}
