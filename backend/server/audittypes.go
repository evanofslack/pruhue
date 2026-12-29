package server

import (
	"time"

	"github.com/evanofslack/pruhue/schedule"
)

// AuditKind is what an audit event says happened.
type AuditKind string

const (
	// Accounts: the actor is the person themselves. A failed sign-in has no
	// actor, and the person whose passkey was tried, if any, as its subject.
	AuditSignedUp     AuditKind = "signed_up"
	AuditSignedIn     AuditKind = "signed_in"
	AuditSignInFailed AuditKind = "sign_in_failed"
	AuditSignedOut    AuditKind = "signed_out"
	AuditPasskeyAdded AuditKind = "passkey_added"
	AuditMovedDomain  AuditKind = "moved_domain"
	AuditRenamed      AuditKind = "renamed"
	AuditVisibility   AuditKind = "visibility"

	// Frames, by their owner.
	AuditFrameClaimed   AuditKind = "frame_claimed"
	AuditFrameUnclaimed AuditKind = "frame_unclaimed"

	// Admins: the subject is the person it was done to or whose thing it was.
	AuditInviteMade       AuditKind = "invite_made"
	AuditPersonMoved      AuditKind = "person_moved"
	AuditVisibilitySet    AuditKind = "visibility_set"
	AuditPersonRemoved    AuditKind = "person_removed"
	AuditOverrideSaved    AuditKind = "override_saved"
	AuditOverrideDeleted  AuditKind = "override_deleted"
	AuditReportsAccepted  AuditKind = "reports_accepted"
	AuditReportsDismissed AuditKind = "reports_dismissed"
	AuditPhotoRemoved     AuditKind = "photo_removed"
	AuditReplyRemoved     AuditKind = "reply_removed"
	AuditPrudleTier       AuditKind = "prudle_tier"
	AuditScrapeRequested  AuditKind = "scrape_requested"
	AuditWrappedRebuilt   AuditKind = "wrapped_rebuilt"
	AuditFeedbackDone     AuditKind = "feedback_done"
	AuditFeedbackDeleted  AuditKind = "feedback_deleted"
	AuditFramePrepared    AuditKind = "frame_prepared"
	AuditFrameGiven       AuditKind = "frame_given"
	AuditFrameReleased    AuditKind = "frame_released"
	AuditFrameHidden      AuditKind = "frame_hidden"
	AuditFrameDeleted     AuditKind = "frame_deleted"
)

// AuditDetail is the rest of an event, whatever its kind has: never a token
// or code, nor a note, reply or idea.
type AuditDetail struct {
	Date   schedule.Date       `json:"date,omitempty"` // the night it's about
	Year   int                 `json:"year,omitempty"`
	Colors []schedule.ColorKey `json:"colors,omitempty"`
	Tier   string              `json:"tier,omitempty"` // empty: back to the worked out one
	Via    string              `json:"via,omitempty"`  // signed_up: code, public or invite
	Group  string              `json:"group,omitempty"`
	From   string              `json:"from,omitempty"`  // the old group
	Name   string              `json:"name,omitempty"`  // the new name
	Admin  bool                `json:"admin,omitempty"` // an invite that makes an admin
	// Device is a frame's id, Frame its name.
	Device int64  `json:"device,omitempty"`
	Frame  string `json:"frame,omitempty"`
	// The switches as they were set; left out when not touched.
	Open    *bool `json:"open,omitempty"`
	Private *bool `json:"private,omitempty"`
	Photos  *bool `json:"photos,omitempty"`
	Hidden  *bool `json:"hidden,omitempty"`
	Done    *bool `json:"done,omitempty"`
}

// AuditPlace is roughly where a request came from, Cloudflare's guess from the
// address. All empty when it isn't known.
type AuditPlace struct {
	City    string `json:"city,omitempty"`
	Region  string `json:"region,omitempty"`
	Country string `json:"country,omitempty"` // two letters
}

// AuditName is a person, by name.
type AuditName struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// AuditPerson is a row of GET /api/v1/admin/audit/people: everyone, whoever
// was here last first. It all comes from the last 30 days' requests.
type AuditPerson struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group"`
	// LastSeen is their last request, left out with none kept.
	LastSeen *time.Time `json:"last_seen,omitempty"`
	// Place is where they usually are: the place with the most days.
	Place AuditPlace `json:"place"`
	// Device is what they last used, like "Safari, iPhone".
	Device string `json:"device"`
	// Requests is how many in the last 7 days.
	Requests int `json:"requests"`
}

// AuditPersonDetail is GET /api/v1/admin/audit/people/{id}: where one person
// connects from. Their frames are kept apart, since a frame usually stays home.
type AuditPersonDetail struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group"`
	// Requests is how many are kept (30 days).
	Requests int              `json:"requests"`
	Places   []AuditPlaceUse  `json:"places"`  // the most days first
	IPs      []AuditIP        `json:"ips"`     // the latest first
	Devices  []AuditDeviceUse `json:"devices"` // the latest first
	Visits   []AuditVisit     `json:"visits"`  // the latest 50, newest first
	Frames   []AuditFrame     `json:"frames"`
}

// AuditPlaceUse is a place someone was, and on how many days.
type AuditPlaceUse struct {
	AuditPlace `tstype:",extends"`
	Days       int       `json:"days"`
	Requests   int       `json:"requests"`
	LastSeen   time.Time `json:"last_seen"`
}

// AuditIP is an address someone (or their frame) used.
type AuditIP struct {
	IP        string     `json:"ip"`
	Place     AuditPlace `json:"place"`
	Days      int        `json:"days"`
	Requests  int        `json:"requests"`
	FirstSeen time.Time  `json:"first_seen"`
	LastSeen  time.Time  `json:"last_seen"`
	// Others are the other people who used it.
	Others []AuditName `json:"others"`
}

// AuditDeviceUse is a browser someone used.
type AuditDeviceUse struct {
	Device   string    `json:"device"`
	Requests int       `json:"requests"`
	LastSeen time.Time `json:"last_seen"`
}

// AuditVisit is a run of requests with no gap of 30 minutes.
type AuditVisit struct {
	Start    time.Time    `json:"start"`
	End      time.Time    `json:"end"`
	Requests int          `json:"requests"`
	Places   []AuditPlace `json:"places"`
	Devices  []string     `json:"devices"`
}

// AuditFrame is one of someone's frames, since they claimed it.
type AuditFrame struct {
	ID       int64      `json:"id"`
	Name     string     `json:"name"`
	Requests int        `json:"requests"`
	LastSeen *time.Time `json:"last_seen,omitempty"`
	IPs      []AuditIP  `json:"ips"`
}

// AuditEvents is GET /api/v1/admin/audit/events?user=&kind=&before=, newest
// first. user finds events by them or about them; before is the last page's
// last id.
type AuditEvents struct {
	Events []AuditEvent `json:"events"`
	More   bool         `json:"more"`
}

// AuditEvent is one thing that happened. An id is left out when there was
// nobody, or they've since been removed (the name stays).
type AuditEvent struct {
	ID        int64       `json:"id"`
	At        time.Time   `json:"at"`
	Kind      AuditKind   `json:"kind"`
	ActorID   int64       `json:"actor_id,omitempty"`
	Actor     string      `json:"actor"`
	SubjectID int64       `json:"subject_id,omitempty"`
	Subject   string      `json:"subject"`
	Detail    AuditDetail `json:"detail"`
	IP        string      `json:"ip"` // empty after 30 days
	Place     AuditPlace  `json:"place"`
	Device    string      `json:"device"`
	UserAgent string      `json:"user_agent"`
}

// AuditRequests is GET /api/v1/admin/audit/requests?user=&ip=&route=&status=&before=,
// newest first. status is a code, or "error" for 400 and up but 499 (the browser left).
type AuditRequests struct {
	Requests []AuditRequest `json:"requests"`
	More     bool           `json:"more"`
}

// AuditRequest is one api request.
type AuditRequest struct {
	ID int64     `json:"id"`
	At time.Time `json:"at"`
	// User is who was signed in, Frame the frame that asked; at most one.
	UserID    int64      `json:"user_id,omitempty"`
	User      string     `json:"user"`
	DeviceID  int64      `json:"device_id,omitempty"`
	Frame     string     `json:"frame"`
	Method    string     `json:"method"`
	Route     string     `json:"route"`
	Path      string     `json:"path"`
	Status    int        `json:"status"`
	DurMS     int64      `json:"dur_ms"`
	Bytes     int        `json:"bytes"`
	IP        string     `json:"ip"`
	Place     AuditPlace `json:"place"`
	Device    string     `json:"device"`
	UserAgent string     `json:"user_agent"`
}
