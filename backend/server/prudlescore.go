package server

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/evanofslack/prulights/clue"
	"github.com/evanofslack/prulights/store"

	"github.com/evanofslack/prulights/prudle"
	"github.com/evanofslack/prulights/schedule"
	"github.com/go-chi/chi/v5"
)

// Prudle's difficulty and scores. Each night plays at a tier: the admin's
// call, else its clue par's (backend/clue), else its lights par's (backend/prudle). Par is worked out when scoring, from
// the answer the game kept at its first guess, so a later correction of the
// night's colors moves nobody's points. Tiers and points show only once your
// game is over; the admin sees them all.

func (s *Server) mountAdminPrudle(r chi.Router) {
	r.Get("/prudle", s.getAdminPrudle)
	r.Put("/prudle/difficulty/{date}", s.putPrudleDifficulty)
}

// firstNight is before any night the tower's schedule has been kept for.
const firstNight schedule.Date = "2000-01-01"

// lightsOrder is lights par's order for a December: every color by how many
// nights listed before Dec 1 of that year lit it.
func (s *Server) lightsOrder(ctx context.Context, d schedule.Date) ([]schedule.ColorKey, error) {
	listed, err := s.store.Lightings(ctx, firstNight, schedule.Date(string(d)[:4]+"-11-30"))
	if err != nil {
		return nil, err
	}
	byDate := map[schedule.Date][]schedule.Lighting{}
	for _, l := range listed {
		byDate[l.Date] = append(byDate[l.Date], l)
	}
	nights := make([][]schedule.ColorKey, 0, len(byDate))
	for _, ls := range byDate {
		nights = append(nights, schedule.Merge(ls).Colors)
	}
	return prudle.LightsOrder(nights), nil
}

// difficulty is a night's tier and where it comes from.
type difficulty struct {
	Tier      prudle.Tier
	Source    string // "override", "clue" or "lights"
	LightsPar int
	CluePar   *int // with a ranking made before the night's first game ended
	Ranking   []schedule.ColorKey
	Model     string
	Late      bool // ranked only after someone had seen the night's tier
	Failed    bool // the ranker gave up on the night
	Override  prudle.Tier
	Auto      prudle.Tier // the tier without the override
}

// pars is what a span of nights' tiers are worked out from: the season's
// lights order, the clue rankings, when each night's first game ended, and the
// admin's tiers.
type pars struct {
	order     []schedule.ColorKey
	rankings  map[schedule.Date][]store.ClueRanking
	finished  map[schedule.Date]time.Time
	overrides map[schedule.Date]string
}

// parsFor loads the pars of the nights from from to to, all in one December.
func (s *Server) parsFor(ctx context.Context, from, to schedule.Date) (p pars, err error) {
	if p.order, err = s.lightsOrder(ctx, from); err != nil {
		return p, err
	}
	if p.rankings, err = s.store.ClueRankings(ctx, from, to); err != nil {
		return p, err
	}
	if p.finished, err = s.store.FirstPrudleFinish(ctx, from, to); err != nil {
		return p, err
	}
	p.overrides, err = s.store.PrudleDifficulties(ctx, from, to)
	return p, err
}

// of is a night's difficulty on an answer: the admin's tier, else clue par's
// when the night was ranked before anyone finished it, else lights par's.
func (p pars) of(d schedule.Date, answer []schedule.ColorKey) difficulty {
	par := prudle.Par(p.order, answer)
	out := difficulty{Tier: prudle.LightsCutoffs.Tier(par), Source: "lights", LightsPar: par}
	r, ok, late := clue.Pick(p.rankings[d], p.finished[d])
	out.Ranking, out.Model, out.Late = r.Ranking, r.Model, late
	out.Failed = len(p.rankings[d]) > 0 && !ok && !late
	if ok {
		cp := prudle.Par(r.Ranking, answer)
		out.CluePar, out.Tier, out.Source = &cp, prudle.ClueCutoffs.Tier(cp), "clue"
	}
	out.Auto = out.Tier
	if t := prudle.Tier(p.overrides[d]); t.Valid() {
		out.Tier, out.Source, out.Override = t, "override", t
	}
	return out
}

// prudleDifficulty is one night's difficulty on an answer.
func (s *Server) prudleDifficulty(ctx context.Context, d schedule.Date, answer []schedule.ColorKey) (difficulty, error) {
	p, err := s.parsFor(ctx, d, d)
	if err != nil {
		return difficulty{}, err
	}
	return p.of(d, answer), nil
}

func scoreOf(p prudle.Points) *PrudleScore {
	return &PrudleScore{Tier: string(p.Tier), Worth: p.Worth, Wrong: p.Wrong, CalledIt: p.CalledIt, Bonus: p.Bonus, Points: p.Total}
}

func (s *Server) getAdminPrudle(w http.ResponseWriter, r *http.Request) {
	year := schedule.Tonight(s.now()).Time().Year()
	if q := r.URL.Query().Get("year"); q != "" {
		y, err := strconv.Atoi(q)
		if err != nil || y < 2000 || y > 2100 {
			writeError(w, http.StatusBadRequest, "year must be a year")
			return
		}
		year = y
	}
	from := schedule.Date(strconv.Itoa(year) + "-12-01")
	to := schedule.Date(strconv.Itoa(year) + "-12-31")
	p, err := s.parsFor(r.Context(), from, to)
	if err != nil {
		s.internalError(w, err)
		return
	}
	ls, err := s.lightings(r, from, to)
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := AdminPrudle{Year: year, Nights: []AdminPrudleNight{}}
	for _, l := range ls {
		if !l.Scheduled || l.Cause == "" || len(l.Colors) == 0 {
			continue // no Prudle that night
		}
		d := p.of(l.Date, l.Colors)
		out.Nights = append(out.Nights, AdminPrudleNight{Date: l.Date, Cause: l.Cause, LightsPar: d.LightsPar,
			CluePar: d.CluePar, Ranking: d.Ranking, Model: d.Model, Late: d.Late, Failed: d.Failed,
			Tier: string(d.Tier), Source: d.Source, Override: string(d.Override), Auto: string(d.Auto)})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) putPrudleDifficulty(w http.ResponseWriter, r *http.Request) {
	d, ok := dateParam(w, r)
	if !ok {
		return
	}
	var b PrudleDifficultyBody
	if !decode(w, r, &b) {
		return
	}
	tier := ""
	if b.Tier != nil {
		if !prudle.Tier(*b.Tier).Valid() {
			writeError(w, http.StatusBadRequest, "tier must be easy, medium, hard or null")
			return
		}
		tier = *b.Tier
	}
	me := userFrom(r.Context())
	if err := s.store.SetPrudleDifficulty(r.Context(), d, tier, me.ID, s.now()); err != nil {
		s.internalError(w, err)
		return
	}
	slog.Info("prudle difficulty", "date", d, "tier", tier, "by", me.ID)
	writeJSON(w, http.StatusOK, b)
}
