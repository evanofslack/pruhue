package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestInvitesAndSessions(t *testing.T) {
	ctx := context.Background()
	s := newTest(t)
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	week := now.Add(7 * 24 * time.Hour)

	token, err := s.CreateInvite(ctx, Invite{IsAdmin: true, CreatedAt: now, ExpiresAt: week})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.InviteByToken(ctx, token, now); err != nil {
		t.Fatalf("fresh invite: %v", err)
	}
	if _, err := s.InviteByToken(ctx, "nope", now); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown invite: %v", err)
	}
	if _, err := s.InviteByToken(ctx, token, week); !errors.Is(err, ErrNotFound) {
		t.Errorf("expired invite: %v", err)
	}

	evan, err := s.Redeem(ctx, token, NewHandle(), "Evan", []byte("cred-1"), []byte(`{"id":1}`), now)
	if err != nil || !evan.IsAdmin || evan.Name != "Evan" || len(evan.Handle) != 32 {
		t.Fatalf("redeem = %+v, %v", evan, err)
	}
	if _, err := s.Redeem(ctx, token, NewHandle(), "Again", []byte("cred-2"), nil, now); !errors.Is(err, ErrNotFound) {
		t.Errorf("an invite works once: %v", err)
	}
	if got, err := s.UserByHandle(ctx, evan.Handle); err != nil || got.ID != evan.ID {
		t.Errorf("by handle = %+v %v", got, err)
	}

	// a second person can't take the same name, in any case
	t2, _ := s.CreateInvite(ctx, Invite{CreatedBy: &evan.ID, CreatedAt: now, ExpiresAt: week})
	if _, err := s.Redeem(ctx, t2, NewHandle(), "evan", []byte("cred-3"), []byte(`{}`), now); !errors.Is(err, ErrNameTaken) {
		t.Errorf("duplicate name: %v", err)
	}
	mom, err := s.Redeem(ctx, t2, NewHandle(), "Mom", []byte("cred-3"), []byte(`{}`), now)
	if err != nil || mom.IsAdmin {
		t.Fatalf("mom = %+v %v", mom, err)
	}

	// a re-invite adds a passkey to mom, ignoring the name
	t3, _ := s.CreateInvite(ctx, Invite{CreatedBy: &evan.ID, ForUser: &mom.ID, CreatedAt: now, ExpiresAt: week})
	again, err := s.Redeem(ctx, t3, nil, "whatever", []byte("cred-4"), []byte(`{}`), now)
	if err != nil || again.ID != mom.ID {
		t.Fatalf("re-invite = %+v %v", again, err)
	}
	if creds, _ := s.Credentials(ctx, mom.ID); len(creds) != 2 {
		t.Errorf("mom has %d passkeys", len(creds))
	}
	if users, _ := s.Users(ctx); len(users) != 2 {
		t.Errorf("%d users", len(users))
	}

	// sessions
	sess, err := s.CreateSession(ctx, mom.ID, now, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.SessionByToken(ctx, sess, now.Add(30*time.Minute))
	if err != nil || got.User.ID != mom.ID {
		t.Errorf("session = %+v %v", got, err)
	}
	if _, err := s.SessionByToken(ctx, sess, now.Add(time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Errorf("expired session: %v", err)
	}
	s.ExtendSession(ctx, sess, now.Add(30*time.Minute), time.Hour)
	if _, err := s.SessionByToken(ctx, sess, now.Add(time.Hour)); err != nil {
		t.Errorf("extended session: %v", err)
	}
	s.DeleteSession(ctx, sess)
	if _, err := s.SessionByToken(ctx, sess, now); !errors.Is(err, ErrNotFound) {
		t.Errorf("signed out: %v", err)
	}
	if err := s.DeleteExpired(ctx, now.Add(30*24*time.Hour)); err != nil {
		t.Error(err)
	}
}

func TestSignUp(t *testing.T) {
	ctx := context.Background()
	s := newTest(t)
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)

	mom, err := s.SignUp(ctx, NewHandle(), "Mom", GroupFamily, []byte("cred-mom"), []byte(`{}`), now)
	if err != nil {
		t.Fatal(err)
	}
	if mom.IsAdmin || mom.Name != "Mom" || mom.Group != "family" || mom.Open || mom.Private {
		t.Errorf("signed up as %+v", mom)
	}
	if got, err := s.UserByName(ctx, "mom"); err != nil || got.ID != mom.ID {
		t.Errorf("UserByName = %+v, %v", got, err)
	}
	// a taken name leaves nothing behind, not even the passkey
	if _, err := s.SignUp(ctx, NewHandle(), "MOM", GroupPublic, []byte("cred-2"), []byte(`{}`), now); !errors.Is(err, ErrNameTaken) {
		t.Errorf("taken name: %v", err)
	}
	var creds int
	s.DB.QueryRowContext(ctx, `SELECT count(*) FROM credentials`).Scan(&creds)
	if creds != 1 {
		t.Errorf("%d credentials, want 1", creds)
	}
}

func TestGroups(t *testing.T) {
	ctx := context.Background()
	s := newTest(t)
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)

	kid, err := s.CreateUserIn(ctx, "Kid", GroupPublic, now)
	if err != nil {
		t.Fatal(err)
	}
	if kid.Group != "public" || !kid.Open || kid.OpenSet {
		t.Errorf("public user = %+v", kid)
	}
	if _, err := s.CreateUserIn(ctx, "Nobody", 99, now); err == nil {
		t.Error("made a user in a group that doesn't exist")
	}
	if err := s.SetUserGroup(ctx, kid.ID, GroupFamily); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.UserByID(ctx, kid.ID); got.Group != "family" || got.Open {
		t.Errorf("moved to family = %+v", got)
	}
	if err := s.SetUserGroup(ctx, kid.ID, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("moved to no group: %v", err)
	}
	if err := s.SetUserGroup(ctx, 1234, GroupFamily); !errors.Is(err, ErrNotFound) {
		t.Errorf("moved nobody: %v", err)
	}

	// an invite's group is the new person's
	pub := GroupPublic
	tok, err := s.CreateInvite(ctx, Invite{GroupID: &pub, CreatedAt: now, ExpiresAt: now.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.Redeem(ctx, tok, NewHandle(), "Stranger", []byte("c"), []byte(`{}`), now)
	if err != nil || u.Group != "public" {
		t.Errorf("redeemed = %+v, %v", u, err)
	}
	tok, _ = s.CreateInvite(ctx, Invite{CreatedAt: now, ExpiresAt: now.Add(time.Hour)})
	if u, err := s.Redeem(ctx, tok, NewHandle(), "Cousin", []byte("d"), []byte(`{}`), now); err != nil || u.Group != "family" {
		t.Errorf("redeemed = %+v, %v", u, err)
	}
}
