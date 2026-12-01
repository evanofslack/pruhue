package server

import (
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/evanofslack/pruhue/prudle"
	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
)

// The December leaderboard: everyone's points over the month, a missed night 0.
// A night counts once it's open to you, as the family board is (past, or your
// own game of it over), so tonight's points stay out of every total until
// you've finished tonight: a score would hint at the colors.

// board is a December's standings as one person sees them.
type board struct {
	Nights []PrudleBoardNight
	People []PrudleStanding
}

// prudleBoard works out a December's standings for viewer.
func (s *Server) prudleBoard(r *http.Request, year int, viewer int64) (board, error) {
	ctx := r.Context()
	from := schedule.Date(strconv.Itoa(year) + "-12-01")
	to := schedule.Date(strconv.Itoa(year) + "-12-31")
	tonight := schedule.Tonight(s.now())
	out := board{Nights: []PrudleBoardNight{}, People: []PrudleStanding{}}
	if from > tonight {
		return out, nil
	}
	last := min(to, tonight)
	if tonight <= to {
		// tonight is open once your game of it is over
		g, err := s.store.PrudleGame(ctx, viewer, tonight)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return out, err
		}
		if err != nil || g.Status == store.PrudlePlaying {
			last = tonight.AddDays(-1)
		}
	}
	if last < from {
		return out, nil
	}
	p, err := s.parsFor(ctx, from, to)
	if err != nil {
		return out, err
	}
	ls, err := s.lightings(r, from, last)
	if err != nil {
		return out, err
	}
	possible := 0
	for _, l := range ls {
		if !l.Scheduled || l.Cause == "" || len(l.Colors) == 0 {
			continue // no Prudle that night
		}
		t := p.of(l.Date, l.Colors).Tier
		out.Nights = append(out.Nights, PrudleBoardNight{Date: l.Date, Tier: string(t), Worth: t.Worth()})
		possible += t.Worth()
	}
	games, err := s.store.PrudleSeason(ctx, viewerFrom(ctx), from, last)
	if err != nil {
		return out, err
	}
	byUser := map[int64]*PrudleStanding{}
	played := map[int64][]store.PrudleGame{}
	var order []int64
	for _, g := range games {
		game, err := prudle.Replay(g.Answer, g.Guesses)
		if err != nil {
			return out, err
		}
		sc := prudle.Score(game, p.of(g.Date, g.Answer).Tier)
		st := byUser[g.UserID]
		if st == nil {
			st = &PrudleStanding{UserID: g.UserID, Name: g.Name, Mine: g.UserID == viewer, Possible: possible,
				Nights: []PrudleBoardGame{}}
			byUser[g.UserID] = st
			order = append(order, g.UserID)
		}
		st.Total += sc.Total
		st.Played++
		st.Wrong += sc.Wrong
		if g.Status == store.PrudleWon {
			st.Wins++
		}
		if sc.CalledIt {
			st.CalledIts++
		}
		st.Nights = append(st.Nights, PrudleBoardGame{Date: g.Date, Tier: string(sc.Tier), Status: string(g.Status),
			Turns: len(g.Guesses), Points: sc.Total, CalledIt: sc.CalledIt})
		played[g.UserID] = append(played[g.UserID], g)
	}
	for _, id := range order {
		st := byUser[id]
		_, st.Streak = prudleRecord(played[id], tonight)
		out.People = append(out.People, *st)
	}
	rankStandings(out.People)
	return out, nil
}

// rankStandings orders standings by points, then fewer wrong colors, then
// more Called its; people still level share a rank (1, 2, 2, 4).
func rankStandings(ps []PrudleStanding) {
	cmp := func(a, b PrudleStanding) int {
		if a.Total != b.Total {
			return b.Total - a.Total
		}
		if a.Wrong != b.Wrong {
			return a.Wrong - b.Wrong
		}
		return b.CalledIts - a.CalledIts
	}
	slices.SortStableFunc(ps, func(a, b PrudleStanding) int {
		if c := cmp(a, b); c != 0 {
			return c
		}
		return int(a.UserID - b.UserID)
	})
	for i := range ps {
		ps[i].Rank = i + 1
		if i > 0 && cmp(ps[i-1], ps[i]) == 0 {
			ps[i].Rank = ps[i-1].Rank
		}
	}
}

// boardYear is the December a request asks about: ?year=, else this one, or
// last year's before this one starts.
func (s *Server) boardYear(w http.ResponseWriter, r *http.Request) (int, bool) {
	t := schedule.Tonight(s.now()).Time()
	year := t.Year()
	if t.Month() != 12 {
		year--
	}
	if q := r.URL.Query().Get("year"); q != "" {
		y, err := strconv.Atoi(q)
		if err != nil || y < 2000 || y > 2100 {
			writeError(w, http.StatusBadRequest, "year must be a year")
			return 0, false
		}
		year = y
	}
	return year, true
}

func (s *Server) getPrudleLeaderboard(w http.ResponseWriter, r *http.Request) {
	year, ok := s.boardYear(w, r)
	if !ok {
		return
	}
	b, err := s.prudleBoard(r, year, userFrom(r.Context()).ID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := PrudleLeaderboard{Year: year, Tonight: schedule.Tonight(s.now()), Nights: b.Nights, People: b.People}
	for _, n := range b.Nights {
		out.Possible += n.Worth
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}
