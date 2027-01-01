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
	// Photos is your own pictures of the month, and Everyone all of those you
	// can see. They're as they are now too, and missing when there are too few.
	Photos   *WrappedPhotos `json:"photos,omitempty"`
	Everyone *WrappedPhotos `json:"everyone,omitempty"`
	// SeenNight is the night the most people you can see saw, as it is now;
	// missing when no two saw the same one.
	SeenNight *WrappedNight `json:"seen_night,omitempty"`
	// Final is false while late nights can still change it (and in a preview).
	Final bool `json:"final"`
}

// WrappedPhotos is a collage: how many pictures there are, and the ones to
// show, in date order.
type WrappedPhotos struct {
	Count int            `json:"count"`
	Picks []WrappedPhoto `json:"picks"`
}

// WrappedPhoto is a picture of a night. It never says whose it is.
type WrappedPhoto struct {
	Date          schedule.Date `json:"date"`
	SightingPhoto `tstype:",extends"`
}

// WrappedNight is a night and what happened on it: counts only, nobody named.
type WrappedNight struct {
	Date    schedule.Date       `json:"date"`
	Colors  []schedule.ColorKey `json:"colors"`
	Cause   string              `json:"cause"`
	People  int                 `json:"people"`
	Average float64             `json:"average"` // stars, 0 for none
	Notes   int                 `json:"notes"`
	Replies int                 `json:"replies"`
	// Reactions is the most used, most first, and Photos the ones to show.
	Reactions []WrappedReaction `json:"reactions"`
	Photos    []WrappedPhoto    `json:"photos"`
}

// WrappedReaction is how many of one reaction (GET /reactions has the kinds).
type WrappedReaction struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

// PersonWrapped is the badges someone earned one December.
type PersonWrapped struct {
	Year   int      `json:"year"`
	Badges []string `json:"badges"`
}
