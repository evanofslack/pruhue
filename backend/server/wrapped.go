package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/evanofslack/pruhue/prudle"
	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
	"github.com/evanofslack/pruhue/wrapped"
	"github.com/go-chi/chi/v5"
)

// Pruhue Wrapped: each person's December as a story (backend/wrapped has the
// rules). A year's opens on Jan 1 and is worked out on each read while its last
// night can still be logged, then built once for everyone and kept.

func (s *Server) mountWrapped(r chi.Router) {
	r.Get("/me/wrapped", s.requireUser(s.getMyWrapped))
	r.Get("/me/wrapped/{year}", s.requireUser(s.getWrapped))
}

func (s *Server) mountAdminWrapped(r chi.Router) {
	r.Post("/wrapped/{year}/rebuild", s.postWrappedRebuild)
}

func december(year int) (from, to schedule.Date) {
	y := strconv.Itoa(year)
	return schedule.Date(y + "-12-01"), schedule.Date(y + "-12-31")
}

// wrappedOpen is whether a year's December is over, and wrappedFinal whether
// its last night can no longer be logged.
func wrappedOpen(year int, tonight schedule.Date) bool {
	_, last := december(year)
	return tonight > last
}

func wrappedFinal(year int, tonight schedule.Date) bool {
	_, last := december(year)
	return wrappedOpen(year, tonight) && !canLog(last, tonight)
}

// buildWrapped works out everyone's Wrapped for a year from what's logged now,
// counting nights up to through.
func (s *Server) buildWrapped(ctx context.Context, year int, through schedule.Date) (map[int64]wrapped.Wrapped, error) {
	from, to := december(year)
	through = min(through, to)
	season := wrapped.Season{Year: year, Through: through, Places: map[int64]wrapped.Standing{}}
	ls, err := s.lightingsBetween(ctx, from, to)
	if err != nil {
		return nil, err
	}
	for _, l := range ls {
		season.Nights = append(season.Nights, wrapped.Night{Date: l.Date, Colors: l.Colors, Cause: l.Cause, LightsOn: l.LightsOn,
			Prudle: l.Scheduled && l.Cause != "" && len(l.Colors) > 0})
	}
	if err := s.store.WrappedFacts(ctx, from, through, &season); err != nil {
		return nil, err
	}
	p, err := s.parsFor(ctx, from, to)
	if err != nil {
		return nil, err
	}
	games, err := s.store.PrudleSeason(ctx, store.Everyone, from, through)
	if err != nil {
		return nil, err
	}
	totals := map[int64]*PrudleStanding{}
	for _, g := range games {
		game, err := prudle.Replay(g.Answer, g.Guesses)
		if err != nil {
			return nil, err
		}
		tier := p.of(g.Date, g.Answer).Tier
		season.Games = append(season.Games, wrapped.Game{UserID: g.UserID, Date: g.Date, Tier: tier, Game: game,
			Passed: g.Status == store.PrudlePassed})
		st := totals[g.UserID]
		if st == nil {
			st = &PrudleStanding{UserID: g.UserID}
			totals[g.UserID] = st
		}
		sc := prudle.Score(game, tier)
		st.Total += sc.Total
		st.Wrong += sc.Wrong
		if sc.CalledIt {
			st.CalledIts++
		}
	}
	// everyone's place is the one on the leaderboard they see
	users, err := s.store.Users(ctx)
	if err != nil {
		return nil, err
	}
	for _, u := range users {
		if totals[u.ID] == nil {
			continue
		}
		var board []PrudleStanding
		for _, o := range users {
			if st := totals[o.ID]; st != nil && store.ViewerOf(u).CanSee(o) {
				board = append(board, *st)
			}
		}
		rankStandings(board)
		var place wrapped.Standing
		for _, st := range board {
			if st.UserID == u.ID {
				place.Rank = st.Rank
			}
		}
		for _, st := range board {
			switch {
			case st.Rank == place.Rank:
				place.Level++
			case st.Rank > place.Rank:
				place.Below++
			}
		}
		season.Places[u.ID] = place
	}
	return wrapped.Build(season), nil
}

// wrappedYear is everyone's Wrapped for a year that's open: the kept ones once
// it's final (building them the first time), else as things stand.
func (s *Server) wrappedYear(ctx context.Context, year int) (map[int64]wrapped.Wrapped, error) {
	_, last := december(year)
	final := wrappedFinal(year, schedule.Tonight(s.now()))
	if final {
		ws, err := s.store.Wrapped(ctx, year)
		if err != nil || len(ws) > 0 {
			return ws, err
		}
	}
	ws, err := s.buildWrapped(ctx, year, last)
	if err != nil || !final || len(ws) == 0 {
		return ws, err
	}
	if err := s.store.KeepWrapped(ctx, year, ws, false, s.now()); err != nil {
		return nil, err
	}
	slog.Info("kept wrapped", "year", year, "people", len(ws))
	return s.store.Wrapped(ctx, year) // what's kept, should two reads have raced
}

// openWrappedYears is the open years a person has a December in.
func (s *Server) openWrappedYears(ctx context.Context, userID int64) ([]int, error) {
	years, err := s.store.Decembers(ctx, userID)
	if err != nil {
		return nil, err
	}
	tonight := schedule.Tonight(s.now())
	out := []int{}
	for _, y := range years {
		if wrappedOpen(y, tonight) {
			out = append(out, y)
		}
	}
	return out, nil
}

func (s *Server) getMyWrapped(w http.ResponseWriter, r *http.Request) {
	years, err := s.openWrappedYears(r.Context(), userFrom(r.Context()).ID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	tonight := schedule.Tonight(s.now())
	year := tonight.Time().Year()
	if !prudle.InSeason(tonight) {
		year--
	}
	_, last := december(year)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, MyWrapped{Years: years, Year: year, Opens: last.AddDays(1), Open: wrappedOpen(year, tonight)})
}

func wrappedYearParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	y, err := strconv.Atoi(chi.URLParam(r, "year"))
	if err != nil || y < 2000 || y > 2100 {
		writeError(w, http.StatusBadRequest, "year must be a year")
		return 0, false
	}
	return y, true
}

func (s *Server) getWrapped(w http.ResponseWriter, r *http.Request) {
	year, ok := wrappedYearParam(w, r)
	if !ok {
		return
	}
	ctx, me, tonight := r.Context(), userFrom(r.Context()), schedule.Tonight(s.now())
	var ws map[int64]wrapped.Wrapped
	var err error
	from, through := december(year)
	preview := r.URL.Query().Get("preview") != ""
	switch {
	case preview && !me.IsAdmin:
		writeError(w, http.StatusForbidden, "only admins can preview")
		return
	case preview:
		// up to tonight, once your game of it is over: like the leaderboard,
		// it would give tonight's colors away
		through = min(through, tonight)
		if prudle.InSeason(tonight) {
			g, gerr := s.store.PrudleGame(ctx, me.ID, tonight)
			if gerr != nil && !errors.Is(gerr, store.ErrNotFound) {
				s.internalError(w, gerr)
				return
			}
			if gerr != nil || g.Status == store.PrudlePlaying {
				through = min(through, tonight.AddDays(-1))
			}
		}
		ws, err = s.buildWrapped(ctx, year, through)
	case wrappedOpen(year, tonight):
		ws, err = s.wrappedYear(ctx, year)
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	mine, ok := ws[me.ID]
	if !ok {
		writeError(w, http.StatusNotFound, "no Wrapped for that year")
		return
	}
	out := WrappedResponse{Name: me.Name, Wrapped: mine, Final: !preview && wrappedFinal(year, tonight)}
	if b := mine.Best; b != nil {
		xs, err := s.store.UserSightings(ctx, viewerFrom(ctx), me.ID, b.Date, b.Date)
		if err != nil {
			s.internalError(w, err)
			return
		}
		if len(xs) == 1 {
			x := sightingOf(xs[0], me.ID)
			out.BestNight = &x
		}
	}
	// an admin's collage and most seen night have what they'd see as anyone else:
	// not the people or photos that chose not to be
	v := viewerFrom(ctx)
	v.Admin = false
	photos, err := s.store.SeasonPhotos(ctx, v, from, through)
	if err != nil {
		s.internalError(w, err)
		return
	}
	out.Photos = wrappedPhotos(wrapped.PickMine(photos, me.ID))
	out.Everyone = wrappedPhotos(wrapped.PickEveryone(photos))
	if out.SeenNight, err = s.seenNight(ctx, v, from, through, photos); err != nil {
		s.internalError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

func wrappedPhotos(count int, picks []wrapped.Photo) *WrappedPhotos {
	if count == 0 {
		return nil
	}
	return &WrappedPhotos{Count: count, Picks: photosOf(picks)}
}

func photosOf(picks []wrapped.Photo) []WrappedPhoto {
	out := []WrappedPhoto{}
	for _, p := range picks {
		out = append(out, WrappedPhoto{Date: p.Date,
			SightingPhoto: SightingPhoto{SHA256: p.SHA256, Width: p.Width, Height: p.Height}})
	}
	return out
}

// seenNight is the night the most people v sees saw, as it is now; nil when no
// two saw the same one. photos are the season's that v sees.
func (s *Server) seenNight(ctx context.Context, v store.Viewer, from, through schedule.Date, photos []wrapped.Photo) (*WrappedNight, error) {
	sightings, reactions, replies, err := s.store.WrappedSeen(ctx, v, from, through)
	if err != nil {
		return nil, err
	}
	n := wrapped.PickSeen(sightings, reactions, replies, photos)
	if n == nil {
		return nil, nil
	}
	ls, err := s.lightingsBetween(ctx, n.Date, n.Date)
	if err != nil {
		return nil, err
	}
	out := &WrappedNight{Date: n.Date, Colors: ls[0].Colors, Cause: ls[0].Cause, People: n.People, Average: n.Average,
		Notes: n.Notes, Replies: n.Replies, Reactions: []WrappedReaction{}, Photos: photosOf(n.Photos)}
	for _, k := range n.Reactions {
		out.Reactions = append(out.Reactions, WrappedReaction{Key: k.Key, Count: k.Count})
	}
	return out, nil
}

// personWrapped is the badges someone earned, newest December first. Whoever
// can see their page sees these.
func (s *Server) personWrapped(ctx context.Context, userID int64) ([]PersonWrapped, error) {
	years, err := s.openWrappedYears(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := []PersonWrapped{}
	for _, y := range years {
		ws, err := s.wrappedYear(ctx, y)
		if err != nil {
			return nil, err
		}
		x, ok := ws[userID]
		if !ok || len(x.Badges.Earned) == 0 {
			continue
		}
		p := PersonWrapped{Year: y}
		for _, b := range x.Badges.Earned {
			p.Badges = append(p.Badges, b.Key)
		}
		out = append(out, p)
	}
	return out, nil
}

// postWrappedRebuild builds a kept year again, to fix a bug in it.
func (s *Server) postWrappedRebuild(w http.ResponseWriter, r *http.Request) {
	year, ok := wrappedYearParam(w, r)
	if !ok {
		return
	}
	if !wrappedFinal(year, schedule.Tonight(s.now())) {
		writeError(w, http.StatusBadRequest, "that year isn't kept yet, so there's nothing to rebuild")
		return
	}
	_, last := december(year)
	ws, err := s.buildWrapped(r.Context(), year, last)
	if err == nil {
		err = s.store.KeepWrapped(r.Context(), year, ws, true, s.now())
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	slog.Info("rebuilt wrapped", "year", year, "people", len(ws), "by", userFrom(r.Context()).ID)
	s.did(r, AuditWrappedRebuilt, AuditDetail{Year: year})
	w.WriteHeader(http.StatusNoContent)
}
