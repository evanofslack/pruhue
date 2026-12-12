package prudle

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/evanofslack/pruhue/schedule"
)

var glyph = map[Mark]string{Hit: "✓", Close: "~", Miss: "✗"}

// rowOf is a turn the way web/lib/prudle.ts's glyphs and the share text draw
// it: the whole guess good news first, then the count.
func rowOf(t Turn) string {
	var b strings.Builder
	for _, m := range []Mark{Hit, Close, Miss} {
		for _, p := range t.Picks {
			if p.Mark == m {
				b.WriteString(glyph[m])
			}
		}
	}
	return fmt.Sprintf("%s %s %d", b.String(), t.Count, t.Size)
}

// cases are testdata/games.json: games played and scored, and pars.
type cases struct {
	Games []struct {
		Name    string
		Answer  []schedule.ColorKey
		Guesses [][]schedule.ColorKey
		Turns   []string
		Wrong   int // wrong guesses
		Solved  bool
		Lost    bool
		Tier    Tier
		Score   struct {
			Total    int
			Wrong    int  // wrong colors
			CalledIt bool `json:"called_it"`
		}
	}
	Par []struct {
		Name   string
		Order  []schedule.ColorKey
		Answer []schedule.ColorKey
		Par    int
	}
}

func readCases(t *testing.T) cases {
	t.Helper()
	raw, err := os.ReadFile("testdata/games.json")
	if err != nil {
		t.Fatal(err)
	}
	var c cases
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// TestGames plays and scores the games in testdata/games.json.
func TestGames(t *testing.T) {
	for _, c := range readCases(t).Games {
		t.Run(c.Name, func(t *testing.T) {
			g, err := Replay(c.Answer, c.Guesses)
			if err != nil {
				t.Fatal(err)
			}
			var rows []string
			for _, turn := range g.Turns {
				rows = append(rows, rowOf(turn))
			}
			if !slices.Equal(rows, c.Turns) {
				t.Errorf("turns = %q, want %q", rows, c.Turns)
			}
			if g.Wrong() != c.Wrong || g.Solved() != c.Solved || g.Lost() != c.Lost {
				t.Errorf("wrong %v solved %v lost %v", g.Wrong(), g.Solved(), g.Lost())
			}
			p := Score(g, c.Tier)
			if p.Total != c.Score.Total || p.Wrong != c.Score.Wrong || p.CalledIt != c.Score.CalledIt {
				t.Errorf("score = %+v, want %+v", p, c.Score)
			}
		})
	}
}

// TestPar works out the pars in testdata/games.json.
func TestPar(t *testing.T) {
	for _, c := range readCases(t).Par {
		if got := Par(c.Order, c.Answer); got != c.Par {
			t.Errorf("%s: par %d, want %d", c.Name, got, c.Par)
		}
	}
}

func TestLightsOrder(t *testing.T) {
	order := LightsOrder([][]schedule.ColorKey{{"blue", "gold"}, {"blue"}, {"teal", "teal"}, {"gold"}})
	// blue and gold twice (blue first in the palette), teal once (twice on one
	// night counts once), then the rest in palette order
	want := []schedule.ColorKey{"blue", "gold", "teal", "white", "red", "green", "yellow", "orange", "pink",
		"purple", "maroon", "black", "silver", "rainbow"}
	if !slices.Equal(order, want) {
		t.Errorf("order = %v", order)
	}
	if len(LightsOrder(nil)) != len(schedule.Palette()) {
		t.Error("an empty history still orders every color")
	}
}

func TestTiers(t *testing.T) {
	for par, want := range map[int]Tier{0: Easy, 2: Easy, 3: Medium, 5: Medium, 6: Hard, 13: Hard} {
		if got := LightsCutoffs.Tier(par); got != want {
			t.Errorf("par %d: %s, want %s", par, got, want)
		}
	}
	for par, want := range map[int]Tier{0: Easy, 1: Medium, 4: Medium, 5: Hard, 13: Hard} {
		if got := ClueCutoffs.Tier(par); got != want {
			t.Errorf("clue par %d: %s, want %s", par, got, want)
		}
	}
	if Easy.Worth() != 10 || Medium.Worth() != 20 || Hard.Worth() != 30 || Tier("x").Valid() {
		t.Error("worth")
	}
}

func TestCheck(t *testing.T) {
	g, _ := Replay([]schedule.ColorKey{"red", "blue", "gold"}, [][]schedule.ColorKey{{"red", "pink"}})
	for _, c := range []struct {
		picks []schedule.ColorKey
		want  error
	}{
		{[]schedule.ColorKey{"red"}, ErrRepeat},  // found
		{[]schedule.ColorKey{"pink"}, ErrRepeat}, // out
		{[]schedule.ColorKey{"blue", "blue"}, ErrRepeat},
		{[]schedule.ColorKey{"mauve"}, ErrUnknown},
		{[]schedule.ColorKey{"blue", "gold", "green"}, ErrTooMany}, // red carries: 4
		{nil, nil}, // red alone is a new guess
		{[]schedule.ColorKey{"blue", "green"}, nil},
	} {
		if err := g.Check(c.picks); !errors.Is(err, c.want) {
			t.Errorf("%v: %v, want %v", c.picks, err, c.want)
		}
	}
	if err := New([]schedule.ColorKey{"red"}).Check(nil); !errors.Is(err, ErrEmpty) {
		t.Errorf("empty first guess: %v", err)
	}
	alone, _ := g.Guess(nil)
	if alone.Won || alone.Turns[1].Count != More {
		t.Fatalf("red alone: %+v", alone)
	}
	if err := alone.Check(nil); !errors.Is(err, ErrRepeat) {
		t.Errorf("red alone again: %v", err)
	}
	won, _ := alone.Guess([]schedule.ColorKey{"blue", "gold"})
	if !won.Solved() || won.Known() != 3 || won.Wrong() != 2 {
		t.Fatalf("not solved: %+v", won)
	}
	if _, err := won.Guess([]schedule.ColorKey{"green"}); !errors.Is(err, ErrOver) {
		t.Errorf("after solved: %v", err)
	}
	if p := won.Turns[2].Picks[0]; !p.Carried || p.Key != "red" {
		t.Errorf("carried: %+v", won.Turns[2].Picks)
	}
}

func TestInSeason(t *testing.T) {
	for d, want := range map[schedule.Date]bool{"2026-12-01": true, "2026-12-31": true, "2026-11-30": false, "2027-01-01": false, "x": false} {
		if InSeason(d) != want {
			t.Errorf("%s: %v", d, !want)
		}
	}
}

func TestCombine(t *testing.T) {
	for _, c := range []struct{ a, b, want Tier }{
		{Easy, Easy, Easy}, {Easy, Medium, Medium}, {Easy, Hard, Medium},
		{Medium, Easy, Medium}, {Medium, Medium, Medium}, {Medium, Hard, Hard},
		{Hard, Easy, Medium}, {Hard, Medium, Hard}, {Hard, Hard, Hard},
	} {
		if got := Combine(c.a, c.b); got != c.want {
			t.Errorf("Combine(%s, %s) = %s, want %s", c.a, c.b, got, c.want)
		}
	}
}
