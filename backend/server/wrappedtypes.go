package server

import (
	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/wrapped"
)

// MyWrapped is GET /api/v1/me/wrapped: the Decembers you have a Wrapped for,
// and the next one to open.
type MyWrapped struct {
	Years []int `json:"years"` // newest first
	// Year is the season the teaser is about: this December's, still last
	// December's through January and on until the next one starts.
	Year int `json:"year"`
	// Opens is the night Year's opens, and Open whether it has.
	Opens schedule.Date `json:"opens"`
	Open  bool          `json:"open"`
}

// WrappedResponse is GET /api/v1/me/wrapped/{year}: your Wrapped, only ever
// yours.
type WrappedResponse struct {
	Name    string          `json:"name"`
	Wrapped wrapped.Wrapped `json:"wrapped"`
	// BestNight is your best night as it is now, for its note and photo; not
	// there once you've taken it back.
	BestNight *Sighting `json:"best_night,omitempty"`
	// Final is false while late nights can still change it (and in a preview).
	Final bool `json:"final"`
}

// PersonWrapped is the badges someone earned one December.
type PersonWrapped struct {
	Year   int      `json:"year"`
	Badges []string `json:"badges"`
}
