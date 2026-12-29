package server

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/evanofslack/pruhue/prudle"
	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
	"github.com/go-chi/chi/v5"
)

const (
	// LogWindow is how many nights back "I saw it" stays open, besides tonight.
	LogWindow = 7
	// recentLimit is how many sightings "Lately" shows.
	recentLimit = 8
	maxNoteLen  = 280
	maxCauseLen = 200
	// scrapeTimeout bounds a "scrape now" from the admin page.
	scrapeTimeout = 10 * time.Minute
)

// SetScraper gives the server a way to check the source pages on demand (the
// admin page's "scrape now").
func (s *Server) SetScraper(fn func(context.Context) error) { s.scrape = fn }

// mountSightings adds the signed-in sightings api and the admin pages' api,
// inside mountAccount's group.
func (s *Server) mountSightings(r chi.Router) {
	r.Get("/me/sightings", s.requireUser(s.getMySightings))
	r.Put("/me/sightings/{date}", s.requireUser(s.putSighting))
	r.Delete("/me/sightings/{date}", s.requireUser(s.deleteSighting))
	r.Get("/me/stats", s.requireUser(s.getMyStats))
	r.Get("/sightings/recent", s.requireUser(s.getRecentSightings))
	r.Get("/sightings/{date}", s.requireUser(s.getNightSightings))
	r.Get("/users/{id}", s.requireUser(s.getPerson))
}

func (s *Server) mountAdmin(r chi.Router) {
	r.Get("/users", s.getUsers)
	r.Put("/users/{id}/group", s.putUserGroup)
	r.Put("/users/{id}/visibility", s.putUserVisibility)
	r.Get("/groups", s.getGroups)
	r.Delete("/users/{id}", s.deleteUser)
	r.Get("/overrides", s.getOverrides)
	r.Put("/overrides/{date}", s.putOverride)
	r.Delete("/overrides/{date}", s.deleteOverride)
	r.Get("/scrape", s.getScrape)
	r.Post("/scrape", s.postScrape)
}

// canLog is whether a night is open for "I saw it": tonight and the week
// before it.
func canLog(d, tonight schedule.Date) bool {
	return d <= tonight && d >= tonight.AddDays(-LogWindow)
}

func dateParam(w http.ResponseWriter, r *http.Request) (schedule.Date, bool) {
	d, err := schedule.ParseDate(chi.URLParam(r, "date"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
		return "", false
	}
	return d, true
}

func sightingOf(x store.Sighting, me int64) Sighting {
	out := Sighting{Date: x.Date, UserID: x.UserID, Name: x.Name, Mine: x.UserID == me, Rating: x.Rating, Note: x.Note,
		At: x.CreatedAt, Reactions: []ReactionCount{}, Comments: []Comment{}}
	if x.Photo != nil {
		out.Photo = &SightingPhoto{SHA256: x.Photo.SHA256, Width: x.Photo.Width, Height: x.Photo.Height}
	}
	return out
}

func (s *Server) putSighting(w http.ResponseWriter, r *http.Request) {
	d, ok := dateParam(w, r)
	if !ok {
		return
	}
	var req SightingRequest
	if !decode(w, r, &req) {
		return
	}
	now := s.now()
	if !canLog(d, schedule.Tonight(now)) {
		writeError(w, http.StatusUnprocessableEntity, "you can log tonight and the week before it")
		return
	}
	if r := req.Rating; r != 0 && (r < 0.5 || r > 5 || r*2 != math.Trunc(r*2)) {
		writeError(w, http.StatusBadRequest, "rating is 0.5 to 5 in half stars, or 0 for none")
		return
	}
	req.Note = strings.TrimSpace(req.Note)
	if utf8.RuneCountInString(req.Note) > maxNoteLen {
		writeError(w, http.StatusBadRequest, "keep the note to 280 characters")
		return
	}
	me := userFrom(r.Context())
	if err := s.store.SaveSighting(r.Context(), me.ID, d, req.Rating, req.Note, now); err != nil {
		s.internalError(w, err)
		return
	}
	slog.Info("sighting", "user", me.ID, "date", d, "rating", req.Rating)
	out := Sighting{Date: d, UserID: me.ID, Name: me.Name, Mine: true, Rating: req.Rating, Note: req.Note, At: now}
	if err := s.addSocial(r.Context(), me.ID, &out); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteSighting(w http.ResponseWriter, r *http.Request) {
	d, ok := dateParam(w, r)
	if !ok {
		return
	}
	if !canLog(d, schedule.Tonight(s.now())) {
		writeError(w, http.StatusUnprocessableEntity, "you can change tonight and the week before it")
		return
	}
	if err := s.store.DeleteSighting(r.Context(), userFrom(r.Context()).ID, d); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getNightSightings(w http.ResponseWriter, r *http.Request) {
	d, ok := dateParam(w, r)
	if !ok {
		return
	}
	xs, err := s.store.NightSightings(r.Context(), viewerFrom(r.Context()), d)
	if err != nil {
		s.internalError(w, err)
		return
	}
	me := userFrom(r.Context()).ID
	out := NightSightings{Date: d, Sightings: []Sighting{}, CanLog: canLog(d, schedule.Tonight(s.now()))}
	for _, x := range xs {
		out.Sightings = append(out.Sightings, sightingOf(x, me))
	}
	ptrs := make([]*Sighting, len(out.Sightings))
	for i := range out.Sightings {
		ptrs[i] = &out.Sightings[i]
	}
	if err := s.addSocial(r.Context(), me, ptrs...); err != nil {
		s.internalError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

// getRecentSightings is everyone else's sightings from the nights that are
// still open for logging, with each night's lighting.
func (s *Server) getRecentSightings(w http.ResponseWriter, r *http.Request) {
	me := userFrom(r.Context()).ID
	tonight := schedule.Tonight(s.now())
	xs, err := s.store.RecentSightings(r.Context(), viewerFrom(r.Context()), tonight.AddDays(-LogWindow), tonight, recentLimit)
	if err != nil {
		s.internalError(w, err)
		return
	}
	out, err := s.withLightings(r, xs, me)
	if err != nil {
		s.internalError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, RecentSightings{Sightings: out})
}

// withLightings pairs sightings (newest first) with their nights.
func (s *Server) withLightings(r *http.Request, xs []store.Sighting, me int64) ([]LoggedNight, error) {
	if len(xs) == 0 {
		return []LoggedNight{}, nil
	}
	nights, err := s.lightings(r, xs[len(xs)-1].Date, xs[0].Date)
	if err != nil {
		return nil, err
	}
	byDate := map[schedule.Date]schedule.Lighting{}
	for _, l := range nights {
		byDate[l.Date] = l
	}
	out := make([]LoggedNight, len(xs))
	ptrs := make([]*Sighting, len(xs))
	for i, x := range xs {
		out[i] = LoggedNight{Sighting: sightingOf(x, me), Lighting: byDate[x.Date]}
		ptrs[i] = &out[i].Sighting
	}
	return out, s.addSocial(r.Context(), me, ptrs...)
}

// myNights is everything a user has logged, newest first, with each night's
// lighting, as the viewer (me) sees it.
func (s *Server) myNights(r *http.Request, userID, me int64) ([]LoggedNight, error) {
	tonight := schedule.Tonight(s.now())
	xs, err := s.store.UserSightings(r.Context(), viewerFrom(r.Context()), userID, "0001-01-01", tonight)
	if err != nil {
		return nil, err
	}
	return s.withLightings(r, xs, me)
}

func (s *Server) getMySightings(w http.ResponseWriter, r *http.Request) {
	nights, err := s.myNights(r, userFrom(r.Context()).ID, userFrom(r.Context()).ID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, MySightings{Nights: nights})
}

func (s *Server) getMyStats(w http.ResponseWriter, r *http.Request) {
	nights, err := s.myNights(r, userFrom(r.Context()).ID, userFrom(r.Context()).ID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, statsOf(nights, schedule.Tonight(s.now())))
}

// getPerson is someone's page: their stats, nights and Prudle record.
func (s *Server) getPerson(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number")
		return
	}
	u, err := s.store.UserByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !viewerFrom(r.Context()).CanSee(u)) {
		writeError(w, http.StatusNotFound, "no such person")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	me := userFrom(r.Context()).ID
	tonight := schedule.Tonight(s.now())
	nights, err := s.myNights(r, u.ID, me)
	if err != nil {
		s.internalError(w, err)
		return
	}
	games, err := s.seasonGames(r, u.ID, tonight)
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := Person{ID: u.ID, Name: u.Name, Mine: u.ID == me, Joined: u.CreatedAt, Stats: statsOf(nights, tonight), Nights: nights}
	out.PrudleWon, out.PrudleStreak = prudleRecord(games, tonight)
	if out.PracticeRounds, out.PracticeBest, err = s.practiceRecord(r.Context(), u.ID); err != nil {
		s.internalError(w, err)
		return
	}
	if out.Wrapped, err = s.personWrapped(r.Context(), u.ID); err != nil {
		s.internalError(w, err)
		return
	}
	if prudle.InSeason(tonight) {
		b, err := s.prudleBoard(r, tonight.Time().Year(), me)
		if err != nil {
			s.internalError(w, err)
			return
		}
		for _, p := range b.People {
			if p.UserID == u.ID {
				out.PrudlePoints, out.PrudlePossible, out.PrudleRank = p.Total, p.Possible, p.Rank
			}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

// statsOf sums up logged nights (newest first).
func statsOf(nights []LoggedNight, tonight schedule.Date) MyStats {
	st := MyStats{Seen: len(nights), LogFrom: tonight.AddDays(-LogWindow), Tonight: tonight}
	sum := 0.0
	seen := map[schedule.Date]bool{}
	for _, n := range nights {
		seen[n.Date] = true
		if n.Rating > 0 {
			st.Rated++
			sum += n.Rating
		}
	}
	if st.Rated > 0 {
		st.Average = sum / float64(st.Rated)
	}
	d := tonight
	if !seen[d] {
		d = d.AddDays(-1) // tonight isn't over yet
	}
	for ; seen[d]; d = d.AddDays(-1) {
		st.Streak++
	}
	return st
}

// getNightStats is public: a night's totals, with no names.
func (s *Server) getNightStats(w http.ResponseWriter, r *http.Request) {
	d, ok := dateParam(w, r)
	if !ok {
		return
	}
	n, err := s.store.NightStats(r.Context(), store.Anyone, d)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeCached(w, r, NightStatsResponse{Date: d, Seen: n.Seen, Rated: n.Rated, Average: n.Average}, time.Minute)
}

// --- admin

func (s *Server) getUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.Users(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	counts, err := s.store.SightingCounts(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := make([]UserInfo, len(users))
	for i, u := range users {
		out[i] = UserInfo{ID: u.ID, Name: u.Name, IsAdmin: u.IsAdmin, Group: u.Group, Open: u.Open, Private: u.Private, Photos: u.Photos,
			CreatedAt: u.CreatedAt, Sightings: counts[u.ID]}
	}
	writeJSON(w, http.StatusOK, out)
}

// deleteUser removes someone and everything they logged: for spam once anyone
// can sign up. Not yourself.
func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number")
		return
	}
	me := userFrom(r.Context())
	if id == me.ID {
		writeError(w, http.StatusBadRequest, "you can't remove yourself")
		return
	}
	u, err := s.store.UserByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no such person")
		return
	}
	if err == nil {
		err = s.store.DeleteUser(r.Context(), id)
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	slog.Info("removed a person", "user", u.ID, "name", u.Name, "group", u.Group, "by", me.ID)
	s.didTo(r, AuditPersonRemoved, store.User{Name: u.Name}, AuditDetail{Group: u.Group}) // the id is gone
	w.WriteHeader(http.StatusNoContent)
}

// getGroups lists the groups, for the admin's pickers.
func (s *Server) getGroups(w http.ResponseWriter, r *http.Request) {
	gs, err := s.store.Groups(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := make([]GroupInfo, len(gs))
	for i, g := range gs {
		out[i] = GroupInfo{Slug: g.Slug, Name: g.Name, Open: g.Open}
	}
	writeJSON(w, http.StatusOK, out)
}

// putUserGroup moves someone to another group.
func (s *Server) putUserGroup(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number")
		return
	}
	var req GroupRequest
	if !decode(w, r, &req) {
		return
	}
	g, err := s.store.GroupBySlug(r.Context(), req.Group)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "no such group")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	u, err := s.store.UserByID(r.Context(), id)
	if err == nil {
		err = s.store.SetUserGroup(r.Context(), id, g.ID)
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no such person")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	slog.Info("moved to a group", "user", id, "group", g.Slug)
	s.didTo(r, AuditPersonMoved, u, AuditDetail{From: u.Group, Group: g.Slug})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getOverrides(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.Overrides(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := make([]OverrideInfo, len(list))
	for i, o := range list {
		out[i] = OverrideInfo{Date: o.Date, UpdatedAt: o.UpdatedAt,
			OverrideBody: OverrideBody{Colors: o.Colors, Cause: o.Cause, CauseURL: o.CauseURL, Kind: o.Kind, Note: o.Note}}
	}
	writeJSON(w, http.StatusOK, out)
}

var kinds = []schedule.Kind{schedule.KindNonprofit, schedule.KindHoliday, schedule.KindSports, schedule.KindCivic}

func (s *Server) putOverride(w http.ResponseWriter, r *http.Request) {
	d, ok := dateParam(w, r)
	if !ok {
		return
	}
	var b OverrideBody
	if !decode(w, r, &b) {
		return
	}
	if !validColors(w, b.Colors) {
		return
	}
	b.Cause, b.CauseURL, b.Note = strings.TrimSpace(b.Cause), strings.TrimSpace(b.CauseURL), strings.TrimSpace(b.Note)
	if utf8.RuneCountInString(b.Cause) > maxCauseLen || utf8.RuneCountInString(b.Note) > maxNoteLen {
		writeError(w, http.StatusBadRequest, "cause or note too long")
		return
	}
	if b.CauseURL != "" && !strings.HasPrefix(b.CauseURL, "https://") && !strings.HasPrefix(b.CauseURL, "http://") {
		writeError(w, http.StatusBadRequest, "the link must start with https://")
		return
	}
	if b.Kind == "" {
		b.Kind = schedule.Classify(b.Cause)
	} else if !slices.Contains(kinds, b.Kind) {
		writeError(w, http.StatusBadRequest, "unknown kind")
		return
	}
	o := store.Override{Date: d, Colors: b.Colors, Cause: b.Cause, CauseURL: b.CauseURL, Kind: b.Kind, Note: b.Note}
	if err := s.store.SaveOverride(r.Context(), o, s.now()); err != nil {
		s.internalError(w, err)
		return
	}
	slog.Info("override saved", "date", d, "by", userFrom(r.Context()).ID)
	s.did(r, AuditOverrideSaved, AuditDetail{Date: d, Colors: b.Colors})
	writeJSON(w, http.StatusOK, OverrideInfo{Date: d, OverrideBody: b, UpdatedAt: s.now()})
}

func (s *Server) deleteOverride(w http.ResponseWriter, r *http.Request) {
	d, ok := dateParam(w, r)
	if !ok {
		return
	}
	found, err := s.store.DeleteOverride(r.Context(), d)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "no correction on that night")
		return
	}
	s.did(r, AuditOverrideDeleted, AuditDetail{Date: d})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getScrape(w http.ResponseWriter, r *http.Request) {
	runs, err := s.store.Runs(r.Context(), 20)
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := ScrapeStatus{Running: s.scraping.Load(), Runs: make([]ScrapeRunInfo, len(runs))}
	for i, x := range runs {
		out.Runs[i] = ScrapeRunInfo{ID: x.ID, StartedAt: x.StartedAt, FinishedAt: x.FinishedAt, Pages: x.Pages,
			Fetched: x.Fetched, Items: x.Items, Added: x.Added, Changed: x.Changed, Removed: x.Removed,
			Warnings: x.Warnings, Error: x.Error}
		if out.Runs[i].Warnings == nil {
			out.Runs[i].Warnings = []string{}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

// postScrape checks the source pages now, in the background.
func (s *Server) postScrape(w http.ResponseWriter, r *http.Request) {
	if s.scrape == nil {
		writeError(w, http.StatusServiceUnavailable, "the scraper isn't running here")
		return
	}
	if !s.scraping.CompareAndSwap(false, true) {
		writeError(w, http.StatusConflict, "already checking")
		return
	}
	slog.Info("scrape requested", "by", userFrom(r.Context()).ID)
	s.did(r, AuditScrapeRequested, AuditDetail{})
	go func() {
		defer s.scraping.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), scrapeTimeout)
		defer cancel()
		if err := s.scrape(ctx); err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("scrape now", "error", err)
		}
	}()
	w.WriteHeader(http.StatusAccepted)
}
