package server

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"

	"github.com/evanofslack/pruhue/prudle"
	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
)

// Practice Prudle in rounds: five past nights ramped by size, dealt by the
// server the first time anyone reaches a round and kept, so Round 7 is the
// same for everyone. Past answers are public, so a round comes with its
// colors and the browser grades the game; signed in, a finished game is sent
// whole and the server replays and scores it. Signed out, games stay in the
// browser. Everyone plays from Round 1 up.

func (s *Server) mountPractice(r chi.Router) {
	r.With(httprate.Limit(s.cfg.PublicRateLimit, time.Minute, httprate.WithKeyFuncs(s.clientKey),
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusTooManyRequests, "too many requests, slow down")
		}))).Get("/prudle/practice/rounds/{round}", s.getPracticeRound)
	r.Get("/prudle/practice/rounds/{round}/results", s.requireUser(s.getPracticeResults))
	r.Get("/me/prudle/practice", s.requireUser(s.getMyPractice))
	r.Put("/me/prudle/practice/{round}/{slot}", s.requireUser(s.putPracticeGame))
}

// practicePool is the past year's nights worth dealing, and this December's
// list (a cause on it is never dealt).
func (s *Server) practicePool(r *http.Request) (pool, december []schedule.Lighting, err error) {
	tonight := schedule.Tonight(s.now())
	year := strconv.Itoa(tonight.Time().Year())
	if december, err = s.lightings(r, schedule.Date(year+"-12-01"), schedule.Date(year+"-12-31")); err != nil {
		return nil, nil, err
	}
	past, err := s.lightings(r, tonight.AddDays(-365), tonight.AddDays(-1))
	if err != nil {
		return nil, nil, err
	}
	return prudle.Pool(past, december), december, nil
}

// practiceNight is a pool night in a slot, with the tier it plays at.
func (s *Server) practiceNight(ctx context.Context, round, slot int, l schedule.Lighting) (store.PracticeNight, error) {
	answer := slices.Compact(slices.Clone(l.Colors))
	d, err := s.prudleDifficulty(ctx, l.Date, answer)
	if err != nil {
		return store.PracticeNight{}, err
	}
	return store.PracticeNight{Round: round, Slot: slot, Date: l.Date, Cause: l.Cause, Answer: answer, Tier: string(d.Tier)}, nil
}

var errNotDealt = errors.New("that round isn't dealt yet")

// practiceRound is a round, dealt now if it's the next one, with any night
// whose cause this December lists swapped for another of its size.
func (s *Server) practiceRound(r *http.Request, round int) ([]store.PracticeNight, error) {
	ctx := r.Context()
	s.practiceMu.Lock()
	defer s.practiceMu.Unlock()
	nights, err := s.store.PracticeRound(ctx, round)
	if err != nil {
		return nil, err
	}
	last, used, err := s.store.PracticeDealt(ctx)
	if err != nil {
		return nil, err
	}
	rnd := rand.New(rand.NewPCG(uint64(s.now().UnixNano()), uint64(round)))
	if len(nights) == 0 {
		if round > last+1 {
			return nil, errNotDealt
		}
		pool, _, err := s.practicePool(r)
		if err != nil {
			return nil, err
		}
		dealt, err := prudle.Deal(pool, used, rnd)
		if err != nil {
			return nil, err
		}
		for i, l := range dealt {
			n, err := s.practiceNight(ctx, round, i, l)
			if err != nil {
				return nil, err
			}
			nights = append(nights, n)
		}
		if err := s.store.DealPracticeRound(ctx, nights, s.now().UTC().Format(time.RFC3339)); err != nil {
			return nil, err
		}
		slog.Info("practice round dealt", "round", round)
		return nights, nil
	}
	var pool, december []schedule.Lighting
	for i, n := range nights {
		if december == nil {
			if pool, december, err = s.practicePool(r); err != nil {
				return nil, err
			}
		}
		if !prudle.Coming(n.Cause, december) {
			continue
		}
		skip := map[schedule.Date]bool{}
		for _, o := range nights {
			skip[o.Date] = true
		}
		l, err := prudle.PickNight(pool, len(n.Answer), used, skip, rnd)
		if errors.Is(err, prudle.ErrNoNights) {
			slog.Warn("practice night lists in December, nothing to swap it for", "round", round, "slot", n.Slot)
			continue // better the round than no round
		}
		if err != nil {
			return nil, err
		}
		if nights[i], err = s.practiceNight(ctx, round, n.Slot, l); err != nil {
			return nil, err
		}
		if err := s.store.SetPracticeNight(ctx, nights[i], s.now().UTC().Format(time.RFC3339)); err != nil {
			return nil, err
		}
		used[l.Date] = true
		slog.Info("practice night swapped", "round", round, "slot", n.Slot, "from", n.Date, "to", l.Date)
	}
	return nights, nil
}

// roundParam reads {round}: 1 up.
func roundParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	n, err := strconv.Atoi(chi.URLParam(r, "round"))
	if err != nil || n < 1 || n > 100000 {
		writeError(w, http.StatusBadRequest, "round must be a number from 1")
		return 0, false
	}
	return n, true
}

func (s *Server) getPracticeRound(w http.ResponseWriter, r *http.Request) {
	round, ok := roundParam(w, r)
	if !ok {
		return
	}
	nights, err := s.practiceRound(r, round)
	switch {
	case errors.Is(err, errNotDealt), errors.Is(err, prudle.ErrNoNights):
		writeError(w, http.StatusNotFound, err.Error())
		return
	case err != nil:
		s.internalError(w, err)
		return
	}
	out := PracticeRound{Round: round, Nights: []PracticeNight{}}
	for _, n := range nights {
		t := prudle.Tier(n.Tier)
		out.Nights = append(out.Nights, PracticeNight{Slot: n.Slot, Date: n.Date, Cause: n.Cause, Colors: n.Answer,
			Tier: n.Tier, Worth: t.Worth()})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) putPracticeGame(w http.ResponseWriter, r *http.Request) {
	round, ok := roundParam(w, r)
	if !ok {
		return
	}
	slot, err := strconv.Atoi(chi.URLParam(r, "slot"))
	if err != nil || slot < 0 || slot >= len(prudle.Ramp) {
		writeError(w, http.StatusBadRequest, "slot must be 0 to 4")
		return
	}
	var b PracticeGameBody
	if !decode(w, r, &b) {
		return
	}
	nights, err := s.store.PracticeRound(r.Context(), round)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if slot >= len(nights) {
		writeError(w, http.StatusNotFound, errNotDealt.Error())
		return
	}
	n := nights[slot]
	if b.Date != n.Date {
		writeError(w, http.StatusConflict, "that night was swapped for another")
		return
	}
	game, err := prudle.Replay(n.Answer, b.Guesses)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	status := store.PrudlePassed
	switch {
	case game.Solved():
		status = store.PrudleWon
	case game.Lost():
		status = store.PrudleLost
	case !b.Shown:
		writeError(w, http.StatusUnprocessableEntity, "that game isn't over")
		return
	}
	me := userFrom(r.Context())
	kept, err := s.store.SavePracticeGame(r.Context(), store.PracticeGame{UserID: me.ID, Round: round, Slot: slot,
		Date: n.Date, Answer: n.Answer, Tier: n.Tier, Guesses: b.Guesses, Status: status,
		FinishedAt: s.now().UTC().Format(time.RFC3339)})
	if err != nil {
		s.internalError(w, err)
		return
	}
	if kept {
		slog.Info("practice game", "user", me.ID, "round", round, "slot", slot, "status", status)
	}
	s.writeMyPractice(w, r)
}

// practiceResult is a finished game's line.
func practiceResult(g store.PracticeGame) (PracticeSlotResult, prudle.Points, error) {
	game, err := prudle.Replay(g.Answer, g.Guesses)
	if err != nil {
		return PracticeSlotResult{}, prudle.Points{}, err
	}
	p := prudle.Score(game, prudle.Tier(g.Tier))
	return PracticeSlotResult{Slot: g.Slot, Date: g.Date, Tier: g.Tier, Worth: p.Worth, Status: string(g.Status),
		Turns: len(g.Guesses), Points: p.Total, CalledIt: p.CalledIt}, p, nil
}

// practiceTally is one person's round.
type practiceTally struct {
	standing PrudleStanding // for rankStandings: Total, Wrong, CalledIts
	possible int
	nights   []PracticeSlotResult
}

// tallyPractice adds up games by round and person.
func tallyPractice(games []store.PracticeGame) (map[int]map[int64]*practiceTally, error) {
	out := map[int]map[int64]*practiceTally{}
	for _, g := range games {
		res, p, err := practiceResult(g)
		if err != nil {
			return nil, err
		}
		if out[g.Round] == nil {
			out[g.Round] = map[int64]*practiceTally{}
		}
		t := out[g.Round][g.UserID]
		if t == nil {
			t = &practiceTally{standing: PrudleStanding{UserID: g.UserID, Name: g.Name}, nights: []PracticeSlotResult{}}
			out[g.Round][g.UserID] = t
		}
		t.standing.Total += p.Total
		t.standing.Wrong += p.Wrong
		if p.CalledIt {
			t.standing.CalledIts++
		}
		t.possible += p.Worth
		t.nights = append(t.nights, res)
	}
	return out, nil
}

// rankRound ranks a round's finished players.
func rankRound(people map[int64]*practiceTally) []PrudleStanding {
	var ps []PrudleStanding
	for _, t := range people {
		if len(t.nights) == len(prudle.Ramp) {
			ps = append(ps, t.standing)
		}
	}
	rankStandings(ps)
	return ps
}

func (s *Server) getMyPractice(w http.ResponseWriter, r *http.Request) { s.writeMyPractice(w, r) }

func (s *Server) writeMyPractice(w http.ResponseWriter, r *http.Request) {
	out, err := s.myPractice(r.Context(), userFrom(r.Context()).ID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

// myPractice is a person's rounds, newest first, and the round to play next.
func (s *Server) myPractice(ctx context.Context, userID int64) (PracticeSummary, error) {
	out := PracticeSummary{Next: 1, Rounds: []PracticeRoundResult{}}
	mine, err := s.store.PracticeGames(ctx, userID)
	if err != nil {
		return out, err
	}
	var rounds []int
	for _, g := range mine {
		if !slices.Contains(rounds, g.Round) {
			rounds = append(rounds, g.Round)
		}
	}
	all, err := s.store.PracticeRoundGames(ctx, viewerFrom(ctx), rounds)
	if err != nil {
		return out, err
	}
	tally, err := tallyPractice(all)
	if err != nil {
		return out, err
	}
	for _, round := range rounds {
		t := tally[round][userID]
		res := PracticeRoundResult{Round: round, Points: t.standing.Total, Possible: t.possible, Nights: t.nights}
		if len(t.nights) == len(prudle.Ramp) {
			ranked := rankRound(tally[round])
			res.Players = len(ranked)
			for _, p := range ranked {
				if p.UserID == userID {
					res.Rank = p.Rank
				}
			}
			out.Next = max(out.Next, round+1)
		} else {
			out.Next = max(out.Next, round)
		}
		out.Rounds = append(out.Rounds, res)
	}
	// an unfinished round comes before any later one
	for _, res := range out.Rounds {
		if len(res.Nights) < len(prudle.Ramp) {
			out.Next = min(out.Next, res.Round)
		}
	}
	slices.Reverse(out.Rounds)
	return out, nil
}

// getPracticeResults is everyone's round, once you've finished it.
func (s *Server) getPracticeResults(w http.ResponseWriter, r *http.Request) {
	round, ok := roundParam(w, r)
	if !ok {
		return
	}
	me := userFrom(r.Context()).ID
	games, err := s.store.PracticeRoundGames(r.Context(), viewerFrom(r.Context()), []int{round})
	if err != nil {
		s.internalError(w, err)
		return
	}
	tally, err := tallyPractice(games)
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := PracticeResults{Round: round, Players: []PracticePlayer{}}
	if t := tally[round][me]; t == nil || len(t.nights) < len(prudle.Ramp) {
		out.Locked = true
	} else {
		for _, p := range rankRound(tally[round]) {
			t := tally[round][p.UserID]
			out.Players = append(out.Players, PracticePlayer{UserID: p.UserID, Name: p.Name, Mine: p.UserID == me,
				Rank: p.Rank, Points: p.Total, Possible: t.possible, Nights: t.nights})
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

// practiceRecord is how many rounds someone finished and their best.
func (s *Server) practiceRecord(ctx context.Context, userID int64) (rounds, best int, err error) {
	games, err := s.store.PracticeGames(ctx, userID)
	if err != nil {
		return 0, 0, err
	}
	tally, err := tallyPractice(games)
	if err != nil {
		return 0, 0, err
	}
	for _, people := range tally {
		if t := people[userID]; t != nil && len(t.nights) == len(prudle.Ramp) {
			rounds++
			best = max(best, t.standing.Total)
		}
	}
	return rounds, best, nil
}
