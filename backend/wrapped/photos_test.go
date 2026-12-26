package wrapped

import (
	"fmt"
	"slices"
	"testing"
)

// album is people's photos in date order: each one's on the first n nights.
func album(counts ...int) []Photo {
	var out []Photo
	for d := 1; d <= 31; d++ {
		for i, n := range counts {
			if d <= n {
				out = append(out, Photo{UserID: int64(i + 1), Date: day(d), SHA256: fmt.Sprintf("%d-%d", i+1, d)})
			}
		}
	}
	return out
}

func tally(ps []Photo) map[int64]int {
	out := map[int64]int{}
	for _, p := range ps {
		out[p.UserID]++
	}
	return out
}

func inOrder(ps []Photo) bool {
	return slices.IsSortedFunc(ps, func(a, b Photo) int { return slices.Compare([]byte(a.Date), []byte(b.Date)) })
}

func TestPickMine(t *testing.T) {
	for _, c := range []struct{ have, count, shown int }{{0, 0, 0}, {2, 0, 0}, {3, 3, 3}, {12, 12, 12}, {13, 13, 12}, {31, 31, 12}} {
		n, picks := PickMine(album(c.have, 31), 1)
		if n != c.count || len(picks) != c.shown {
			t.Errorf("%d photos: %d, %d shown", c.have, n, len(picks))
		}
		if c.shown == 0 {
			continue
		}
		if len(tally(picks)) != 1 || !inOrder(picks) || picks[0].Date != day(1) || picks[len(picks)-1].Date != day(c.have) {
			t.Errorf("%d photos: picked %v", c.have, picks)
		}
		if len(distinct(picks)) != len(picks) {
			t.Errorf("%d photos: one twice", c.have)
		}
	}
	// evenly: 23 nights, every other one
	_, picks := PickMine(album(23), 1)
	for i, p := range picks {
		if p.Date != day(1+2*i) {
			t.Errorf("pick %d is %s", i, p.Date)
		}
	}
}

func TestPickEveryone(t *testing.T) {
	for _, c := range []struct {
		have  []int
		count int
		shown map[int64]int
	}{
		{[]int{3, 2}, 0, nil}, // too few
		{[]int{20}, 0, nil},   // one person's
		{[]int{3, 3}, 6, map[int64]int{1: 3, 2: 3}},
		{[]int{12, 12}, 24, map[int64]int{1: 12, 2: 12}},
		{[]int{17, 13, 2}, 32, map[int64]int{1: 11, 2: 11, 3: 2}},
		{[]int{31, 1}, 32, map[int64]int{1: 23, 2: 1}}, // a busy one fills what's left
		{[]int{31, 31, 31, 31, 31}, 155, map[int64]int{1: 5, 2: 5, 3: 5, 4: 5, 5: 4}},
	} {
		n, picks := PickEveryone(album(c.have...))
		if n != c.count || fmt.Sprint(tally(picks)) != fmt.Sprint(c.shown) || !inOrder(picks) {
			t.Errorf("%v: %d, shown %v", c.have, n, tally(picks))
		}
		if _, again := PickEveryone(album(c.have...)); !slices.Equal(picks, again) {
			t.Errorf("%v: picked differently the second time", c.have)
		}
	}
}

func TestPickDuplicates(t *testing.T) {
	ps := album(4, 3)
	ps[2].SHA256 = ps[0].SHA256 // one of the first person's, posted twice
	if n, picks := PickEveryone(ps); n != 6 || len(picks) != 6 {
		t.Errorf("everyone's = %d, %d shown", n, len(picks))
	}
	if n, picks := PickMine(ps, 1); n != 3 || len(picks) != 3 {
		t.Errorf("mine = %d, %d shown", n, len(picks))
	}
	ps[4].SHA256 = ps[0].SHA256 // now too few
	if n, _ := PickEveryone(ps); n != 0 {
		t.Errorf("five pictures = %d", n)
	}
}
