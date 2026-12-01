package render

import (
	"image"
	"time"

	"github.com/evanofslack/pruhue/schedule"
)

// windowNight describes the occupants still around at 9 p.m. The date seeds
// the same scene in paper and night ink, even when text covers lower floors.
type windowNight struct {
	seed   int
	off    bool
	friday bool
}

func windowsAtNine(day schedule.Date) windowNight {
	// Use the same date seed as the web tower.
	var hash uint32 = 2166136261
	for _, b := range []byte(day) {
		hash = (hash ^ uint32(b)) * 16777619
	}
	t := day.Time()
	_, month, d := t.Date()
	nth := (d + 6) / 7
	weekday := t.Weekday()
	off := weekday == time.Saturday || weekday == time.Sunday
	switch month {
	case time.January:
		off = off || d == 1
	case time.June:
		off = off || d == 19
	case time.July:
		off = off || d == 4
	case time.November:
		off = off || d == 11 || nth == 4 && weekday == time.Thursday ||
			weekday == time.Friday && (d+5)/7 == 4
	case time.December:
		off = off || d == 24 || d == 25 || d == 31
	}
	if weekday == time.Monday {
		off = off || nth == 3 && (month == time.January || month == time.February || month == time.April) ||
			month == time.May && t.AddDate(0, 0, 7).Month() != month ||
			month == time.September && nth == 1 || month == time.October && nth == 2
	}
	return windowNight{seed: int(hash % 100000), off: off, friday: weekday == time.Friday && !off}
}

func towerWindows(c *canvas, shaft image.Rectangle, night windowNight, light bool) {
	glass := Mix{A: Black, B: Blue, Amount: 0.24}
	if light {
		glass = Mix{A: Black, B: White, Amount: 0.23}
	}
	dim := Mix{A: Black, B: White, Amount: 0.55}
	warm := Mix{A: Yellow, B: White, Amount: 0.35}
	tenant, floorsLeft := 0, 0
	for floor, y := 0, shaft.Min.Y+5; y+5 <= shaft.Max.Y; floor, y = floor+1, y+floorPitch {
		if floor%14 == 13 {
			continue
		}
		if floorsLeft == 0 {
			tenant++
			floorsLeft = 1 + int(5*noise(tenant, 0, night.seed))
		}
		floorsLeft--
		late := noise(tenant, 3, night.seed)
		occupied := !night.off && late < 0.14 && noise(tenant, 0, night.seed) >= 0.12
		if night.friday {
			occupied = occupied && late < 0.08
		}
		// Rooms span several windows. Stagger the divisions between floors.
		offset := int(5 * noise(floor, 0, night.seed+1))
		for col, x := 0, shaft.Min.X+4; x+2 <= shaft.Max.X-3; col, x = col+1, x+4 {
			zone := (col + offset) / 6
			leftOn := !night.off && noise(zone, tenant, night.seed+3) < 0.19 &&
				noise(zone, floor, night.seed+4) < 0.8
			var ink Paint = glass
			switch {
			case floor < 2 && noise(col, floor, night.seed+20) < 0.8:
				ink = warm
			case occupied && noise(zone, floor, night.seed+5) < 0.85:
				ink = Solid(White)
			case leftOn || (floor == 23+night.seed%10 && zone == night.seed%5):
				ink = dim
			}
			c.fill(image.Rect(x, y, x+2, y+5), ink)
		}
	}
}

func neighborWindows(c *canvas, r image.Rectangle, chance float64, seed int, night windowNight, homes bool) {
	warm := Mix{A: Yellow, B: White, Amount: 0.4}
	roomWidth := 4
	if homes {
		roomWidth = 2
	} else if night.off {
		chance *= 0.25
	}
	for row, y := 0, r.Min.Y; y+3 <= r.Max.Y; row, y = row+1, y+7 {
		for col, x := 0, r.Min.X; x+2 <= r.Max.X; col, x = col+1, x+5 {
			if noise((col+row%roomWidth)/roomWidth, row, seed+night.seed) < chance {
				c.fill(image.Rect(x, y, x+2, y+3), warm)
			}
		}
	}
}
