package server

import "time"

// Request and response bodies for sign-in and the signed-in api. These routes
// aren't in the public spec.

// MeResponse is GET /api/v1/me: who's signed in (204 when nobody is).
type MeResponse struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	IsAdmin bool   `json:"is_admin"`
	// Group is the slug of the group they're in ("family", "public").
	Group string `json:"group"`
	// Open: they see, and are seen by, open people in other groups (family's
	// "Join the public"; public is open unless they change it).
	Open bool `json:"open"`
	// Private: nobody else sees them, but they still see others.
	Private bool `json:"private"`
	// GroupOpen is the group's default for Open. A closed group's people may
	// open up (Open); an open group's may go private (Private).
	GroupOpen bool `json:"group_open"`
	// Photos: people outside a closed group see their photos ("Include my
	// photos"); off, family's stay in the family and public's are theirs alone.
	Photos bool `json:"photos"`
}

// VisibilityRequest is PUT /api/v1/me/visibility: who sees you. Open is
// for people in a closed group (family's "Join the public"), Private for an
// open group's (public's "Private"), Photos for anyone. The answer is the
// MeResponse. PUT /api/v1/admin/users/{id}/visibility takes the same body to
// set someone else's (204).
type VisibilityRequest struct {
	Open    *bool `json:"open,omitempty"`
	Private *bool `json:"private,omitempty"`
	Photos  *bool `json:"photos,omitempty"`
}

// InviteInfo is GET /api/v1/auth/invites/{token}: what an invite link is for.
type InviteInfo struct {
	// ForUser names who a re-invite adds a passkey for; empty for a new person.
	ForUser string `json:"for_user,omitempty"`
	IsAdmin bool   `json:"is_admin"`
	// ExpiresAt is when the link stops working.
	ExpiresAt time.Time `json:"expires_at"`
}

// RegisterBegin is POST /api/v1/auth/register/begin.
type RegisterBegin struct {
	Invite string `json:"invite,omitempty"`
	// Code is the family code (SIGNUP_CODE): anyone with it joins family.
	// With neither Code nor Invite it's a public sign-up (PUBLIC_SIGNUP).
	Code string `json:"code,omitempty"`
	// Name is the new person's display name; ignored for a re-invite.
	Name string `json:"name"`
}

// SignupInfo is GET /api/v1/auth/signup: whether /join is open, and how.
type SignupInfo struct {
	// Open: someone can sign up at /join (Code or Public).
	Open bool `json:"open"`
	// Code: a family code works (SIGNUP_CODE).
	Code bool `json:"code"`
	// Public: anyone can sign up without a code, into the public group.
	Public bool `json:"public"`
}

// Ceremony is the reply to a register or login begin: the options to pass to
// the browser's passkey prompt, and an id to send back with the result
// (POST .../finish?ceremony=id).
type Ceremony struct {
	Ceremony string `json:"ceremony"`
	Options  any    `json:"options"`
}

// CreateInvite is POST /api/v1/admin/invites.
type CreateInvite struct {
	IsAdmin bool `json:"is_admin"`
	// ForUserID makes a re-invite: a link that adds a passkey to that person.
	ForUserID *int64 `json:"for_user_id,omitempty"`
	// Group is the slug of the group a new person joins; empty is family.
	Group string `json:"group,omitempty"`
}

// GroupInfo is a group, as GET /api/v1/admin/groups lists them. Open is its
// members' default: open people see, and are seen by, other groups' open people.
type GroupInfo struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	Open bool   `json:"open"`
}

// GroupRequest is PUT /api/v1/admin/users/{id}/group: move someone to
// another group (their visibility goes back to the group's default).
type GroupRequest struct {
	Group string `json:"group"`
}

// InviteLink is a new invite.
type InviteLink struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// RenameRequest is PUT /api/v1/me/name: a new display name. The answer is
// the MeResponse with it.
type RenameRequest struct {
	Name string `json:"name"`
}

// FeedbackRequest is POST /api/v1/me/feedback: an idea for the site.
type FeedbackRequest struct {
	Text string `json:"text"`
}

// FeedbackInfo is one idea, as GET /api/v1/admin/feedback lists them (the
// ones not done first, newest first).
type FeedbackInfo struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
	Done      bool      `json:"done"`
}

// FeedbackDone is PUT /api/v1/admin/feedback/{id}: mark an idea done or not.
type FeedbackDone struct {
	Done bool `json:"done"`
}
