package wrapped

import (
	"reflect"
	"testing"

	"github.com/evanofslack/pruhue/schedule"
)

func TestPickSeen(t *testing.T) {
	saw := func(d int, n int) (out []Sighting) {
		for id := range n {
			out = append(out, Sighting{UserID: int64(id + 1), Date: day(d)})
		}
		return out
	}
	join := func(xs ...[]Sighting) (out []Sighting) {
		for _, x := range xs {
			out = append(out, x...)
		}
		return out
	}
	type kinds = map[schedule.Date][]KindCount
	type counts = map[schedule.Date]int
	for _, c := range []struct {
		name      string
		sightings []Sighting
		reactions kinds
		replies   counts
		want      int // the day, 0 for none
	}{
		{"nothing", nil, nil, nil, 0},
		{"one person each night", join(saw(1, 1), saw(2, 1)), nil, counts{day(1): 9}, 0},
		{"the most people", join(saw(1, 2), saw(2, 3), saw(3, 2)), kinds{day(1): {{"fire", 50}}}, nil, 2},
		{"level, the most reactions and replies", join(saw(1, 2), saw(2, 2), saw(3, 2)),
			kinds{day(1): {{"fire", 2}, {"moon", 1}}, day(2): {{"fire", 3}}}, counts{day(1): 2, day(2): 1}, 1},
		{"all level, the later", join(saw(3, 2), saw(1, 2), saw(2, 2)), kinds{day(1): {{"fire", 1}}, day(2): {{"fire", 1}}},
			counts{day(3): 1}, 3},
	} {
		for range 5 { // the same every time, whatever order a map comes in
			got := PickSeen(c.sightings, c.reactions, c.replies, nil)
			if (got == nil) != (c.want == 0) || (got != nil && got.Date != day(c.want)) {
				t.Errorf("%s = %+v, want day %d", c.name, got, c.want)
				break
			}
		}
	}
}

func TestPickSeenFacts(t *testing.T) {
	sightings := []Sighting{
		{UserID: 1, Date: day(4), HalfStars: 9, Note: true}, {UserID: 2, Date: day(4), HalfStars: 8},
		{UserID: 3, Date: day(4), Note: true}, {UserID: 1, Date: day(5), HalfStars: 2, Note: true},
	}
	reactions := map[schedule.Date][]KindCount{day(4): {
		{"a", 1}, {"b", 3}, {"c", 1}, {"d", 5}, {"e", 1}, {"f", 1}, {"g", 1}, {"h", 1},
	}}
	photos := []Photo{{UserID: 1, Date: day(3), SHA256: "x"}}
	for i := range 8 {
		photos = append(photos, Photo{UserID: int64(i), Date: day(4), SHA256: string(rune('a' + i))})
	}
	photos = append(photos, Photo{UserID: 9, Date: day(4), SHA256: "a"})
	got := PickSeen(sightings, reactions, map[schedule.Date]int{day(4): 7, day(5): 1}, photos)
	if got == nil || got.People != 3 || got.Average != 4.25 || got.Notes != 2 || got.Replies != 7 {
		t.Fatalf("got %+v", got)
	}
	if want := []KindCount{{"d", 5}, {"b", 3}, {"a", 1}, {"c", 1}, {"e", 1}, {"f", 1}}; !reflect.DeepEqual(got.Reactions, want) {
		t.Errorf("reactions = %v", got.Reactions)
	}
	if len(got.Photos) != 6 || got.Photos[0].SHA256 != "a" || got.Photos[5].SHA256 != "h" {
		t.Errorf("photos = %+v", got.Photos)
	}
}
