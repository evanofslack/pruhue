package wrapped

import (
	"cmp"
	"slices"

	"github.com/evanofslack/pruhue/schedule"
)

const (
	// minSeers is how many people make a night the most seen, and the rest the
	// most of its reactions and pictures there's room for
	minSeers      = 2
	maxKinds      = 6
	maxSeenPhotos = 6
)

// KindCount is how many of one reaction a night got.
type KindCount struct {
	Key   string
	Count int
}

// SeenNight is the night the most people saw and what happened on it, counts
// only. Like the photos it's never kept: it's read as things are now, of the
// people whoever's looking may see.
type SeenNight struct {
	Date    schedule.Date
	People  int
	Average float64 // stars, 0 when nobody gave any
	Notes   int
	Replies int
	// Reactions is the kinds used most, most first.
	Reactions []KindCount
	Photos    []Photo
}

// PickSeen is the night the most people saw; then the most talked about, then
// the later. Nil when no two people saw the same one. All it's given is what
// the person looking can see.
func PickSeen(sightings []Sighting, reactions map[schedule.Date][]KindCount, replies map[schedule.Date]int, photos []Photo) *SeenNight {
	by := map[schedule.Date][]Sighting{}
	for _, x := range sightings {
		by[x.Date] = append(by[x.Date], x)
	}
	talk := func(d schedule.Date) int {
		n := replies[d]
		for _, r := range reactions[d] {
			n += r.Count
		}
		return n
	}
	var top schedule.Date
	for d, xs := range by {
		if top == "" || cmp.Or(len(xs)-len(by[top]), talk(d)-talk(top), cmp.Compare(d, top)) > 0 {
			top = d
		}
	}
	if len(by[top]) < minSeers {
		return nil
	}
	out := &SeenNight{Date: top, People: len(by[top]), Replies: replies[top], Reactions: slices.Clone(reactions[top])}
	rated, stars := 0, 0
	for _, x := range by[top] {
		if x.Note {
			out.Notes++
		}
		if x.HalfStars > 0 {
			rated++
			stars += x.HalfStars
		}
	}
	if rated > 0 {
		out.Average = float64(stars) / float64(rated) / 2
	}
	slices.SortFunc(out.Reactions, func(a, b KindCount) int { return cmp.Or(b.Count-a.Count, cmp.Compare(a.Key, b.Key)) })
	out.Reactions = out.Reactions[:min(maxKinds, len(out.Reactions))]
	for _, p := range photos {
		if p.Date == top {
			out.Photos = append(out.Photos, p)
		}
	}
	out.Photos = spread(distinct(out.Photos), maxSeenPhotos)
	return out
}
