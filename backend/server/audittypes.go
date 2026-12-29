package server

import "github.com/evanofslack/pruhue/schedule"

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
