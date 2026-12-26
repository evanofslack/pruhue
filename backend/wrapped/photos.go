package wrapped

import (
	"slices"

	"github.com/evanofslack/pruhue/schedule"
)

const (
	// fewest and most pictures on a slide: yours, and everyone's, which also
	// needs more than one person's
	minMine, maxMine         = 3, 12
	minEveryone, maxEveryone = 6, 24
	minPosters               = 2
)

// Photo is someone's picture of a night. Photos are never part of a Wrapped
// that's kept: they're read as they are now, as whoever's looking may see them.
type Photo struct {
	UserID int64
	Date   schedule.Date
	SHA256 string
	Width  int
	Height int
}

// PickMine is how many of the photos (in date order) are a person's own and
// the ones to show, spread over their nights. There are none when they've too few.
func PickMine(photos []Photo, userID int64) (int, []Photo) {
	var own []Photo
	for _, p := range photos {
		if p.UserID == userID {
			own = append(own, p)
		}
	}
	own = distinct(own)
	if len(own) < minMine {
		return 0, nil
	}
	return len(own), spread(own, maxMine)
}

// PickEveryone is how many photos (in date order) there are and the ones to
// show: dealt a person at a time, so nobody crowds out the rest, each person's
// spread over their nights. There are none when they're too few or one person's.
func PickEveryone(photos []Photo) (int, []Photo) {
	photos = distinct(photos)
	by := map[int64][]Photo{}
	var people []int64
	for _, p := range photos {
		if by[p.UserID] == nil {
			people = append(people, p.UserID)
		}
		by[p.UserID] = append(by[p.UserID], p)
	}
	if len(photos) < minEveryone || len(people) < minPosters {
		return 0, nil
	}
	slices.Sort(people)
	share := map[int64]int{}
	for left := min(len(photos), maxEveryone); left > 0; {
		for _, id := range people {
			if left > 0 && share[id] < len(by[id]) {
				share[id]++
				left--
			}
		}
	}
	picked := map[string]bool{}
	for id, n := range share {
		for _, p := range spread(by[id], n) {
			picked[p.SHA256] = true
		}
	}
	count := len(photos)
	return count, slices.DeleteFunc(photos, func(p Photo) bool { return !picked[p.SHA256] })
}

// distinct keeps the first of each picture.
func distinct(photos []Photo) []Photo {
	seen := map[string]bool{}
	var out []Photo
	for _, p := range photos {
		if !seen[p.SHA256] {
			seen[p.SHA256] = true
			out = append(out, p)
		}
	}
	return out
}

// spread is n of the photos evenly apart, the first and last among them; all of
// them when there are no more than n.
func spread(photos []Photo, n int) []Photo {
	if len(photos) <= n {
		return photos
	}
	out := make([]Photo, 0, n)
	for i := range n {
		at := 0
		if n > 1 {
			at = i * (len(photos) - 1) / (n - 1)
		}
		out = append(out, photos[at])
	}
	return out
}
