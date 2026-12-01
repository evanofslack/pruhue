package store

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestVisibility pins the rule (plans/groups.md) for every viewer and
// person, and checks the sql (Sees) agrees with the Go (CanSee).
func TestVisibility(t *testing.T) {
	ctx := context.Background()
	s := newTest(t)
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	mk := func(name string, group int64) User {
		u, err := s.CreateUserIn(ctx, name, group, now)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	mom, dad, aunt := mk("Mom", GroupFamily), mk("Dad", GroupFamily), mk("Aunt", GroupFamily)
	ann, bob, cat := mk("Ann", GroupPublic), mk("Bob", GroupPublic), mk("Cat", GroupPublic)
	boss := mk("Boss", GroupFamily)
	if err := s.SetOpen(ctx, aunt.ID, true); err != nil { // aunt joined the public
		t.Fatal(err)
	}
	if err := s.SetPrivate(ctx, cat.ID, true); err != nil { // cat is private
		t.Fatal(err)
	}
	s.DB.ExecContext(ctx, `update users set is_admin = 1 where id = ?`, boss.ID)

	people := map[string]User{}
	for _, u := range []User{mom, dad, aunt, ann, bob, cat, boss} {
		got, err := s.UserByID(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		people[u.Name] = got
	}
	viewers := map[string]Viewer{"anyone": Anyone}
	for name, u := range people {
		viewers[name] = ViewerOf(u)
	}
	// who each viewer sees, besides themselves
	want := map[string]string{
		"Mom":    "Dad Aunt Boss",
		"Dad":    "Mom Aunt Boss",
		"Aunt":   "Mom Dad Boss Ann Bob",
		"Ann":    "Aunt Bob",
		"Bob":    "Aunt Ann",
		"Cat":    "Aunt Ann Bob",
		"Boss":   "Mom Dad Aunt Ann Bob Cat",
		"anyone": "Aunt Ann Bob",
	}
	for vname, v := range viewers {
		sees := map[string]bool{vname: vname != "anyone"}
		for _, n := range strings.Fields(want[vname]) {
			sees[n] = true
		}
		for name, u := range people {
			if got := v.CanSee(u); got != sees[name] {
				t.Errorf("%s CanSee %s = %v, want %v", vname, name, got, sees[name])
			}
			var n int
			if err := s.DB.QueryRowContext(ctx, `select count(*) from users u where u.id = ? and `+v.Sees("u"), u.ID).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if (n == 1) != sees[name] {
				t.Errorf("%s Sees %s = %v, want %v", vname, name, n == 1, sees[name])
			}
		}
	}
	if !Everyone.CanSee(people["Cat"]) {
		t.Error("Everyone doesn't see a private person")
	}
}

// TestPhotoVisibility pins "Include my photos": off, family's photos stay in
// the family and public's are the owner's alone; on, they go wherever the
// person is seen. The sql (SeesPhotos) agrees with the Go (CanSeePhotos).
func TestPhotoVisibility(t *testing.T) {
	ctx := context.Background()
	s := newTest(t)
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	mk := func(name string, group int64) User {
		u, err := s.CreateUserIn(ctx, name, group, now)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	mom, dad, aunt, uncle := mk("Mom", GroupFamily), mk("Dad", GroupFamily), mk("Aunt", GroupFamily), mk("Uncle", GroupFamily)
	ann, bob, cat := mk("Ann", GroupPublic), mk("Bob", GroupPublic), mk("Cat", GroupPublic)
	boss := mk("Boss", GroupFamily)
	for _, err := range []error{
		s.SetOpen(ctx, aunt.ID, true),                                    // joined the public, photos family only (the default)
		s.SetOpen(ctx, uncle.ID, true), s.SetPhotos(ctx, uncle.ID, true), // joined with photos
		s.SetPhotos(ctx, bob.ID, false), // public, photos his own
		s.SetPhotos(ctx, mom.ID, true),  // not in the public, so it changes nothing
		s.SetPrivate(ctx, cat.ID, true), // private: shares photos, but nobody sees her
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	s.DB.ExecContext(ctx, `update users set is_admin = 1 where id = ?`, boss.ID)

	people := map[string]User{}
	for _, u := range []User{mom, dad, aunt, uncle, ann, bob, cat, boss} {
		got, err := s.UserByID(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		people[u.Name] = got
	}
	if people["Dad"].Photos || !people["Ann"].Photos || people["Aunt"].Photos {
		t.Errorf("defaults: Dad %v, Ann %v, Aunt %v", people["Dad"].Photos, people["Ann"].Photos, people["Aunt"].Photos)
	}
	viewers := map[string]Viewer{"anyone": Anyone}
	for name, u := range people {
		viewers[name] = ViewerOf(u)
	}
	// whose photos each viewer sees, besides their own
	want := map[string]string{
		"Mom":    "Dad Aunt Uncle Boss",
		"Dad":    "Mom Aunt Uncle Boss",
		"Aunt":   "Mom Dad Uncle Boss Ann",
		"Uncle":  "Mom Dad Aunt Boss Ann",
		"Ann":    "Uncle",
		"Bob":    "Uncle Ann",
		"Cat":    "Uncle Ann",
		"Boss":   "Mom Dad Aunt Uncle Ann Bob Cat",
		"anyone": "Uncle Ann",
	}
	for vname, v := range viewers {
		sees := map[string]bool{vname: vname != "anyone"}
		for _, n := range strings.Fields(want[vname]) {
			sees[n] = true
		}
		for name, u := range people {
			if got := v.CanSeePhotos(u); got != sees[name] {
				t.Errorf("%s CanSeePhotos %s = %v, want %v", vname, name, got, sees[name])
			}
			var n int
			if err := s.DB.QueryRowContext(ctx, `select count(*) from users u where u.id = ? and `+v.SeesPhotos("u"), u.ID).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if (n == 1) != sees[name] {
				t.Errorf("%s SeesPhotos %s = %v, want %v", vname, name, n == 1, sees[name])
			}
		}
	}
	// a new group forgets the choice
	if err := s.SetUserGroup(ctx, bob.ID, GroupFamily); err != nil {
		t.Fatal(err)
	}
	if u, _ := s.UserByID(ctx, bob.ID); u.Photos {
		t.Error("Bob moved to family still shares photos")
	}
}
