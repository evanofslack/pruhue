package server

import (
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"

	"github.com/evanofslack/pruhue/clue"
	"github.com/evanofslack/pruhue/prudle"
	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
)

// Practice Prudle in rounds of past nights, built ahead (BuildPractice) and
// only ever added to, so Round 7 is the same nights for everyone. Past answers
// are public, so a round comes with its colors and the browser grades the
// game; signed in, a finished game is sent whole and the server replays and
// scores it. Signed out, games stay in the browser. Any round can be played.
// A night whose cause the coming December lists rests until January: its
// round plays as four, or, with two resting, not at all.

func (s *Server) mountPractice(r chi.Router) {
	limited := r.With(httprate.Limit(s.cfg.PublicRateLimit, time.Minute, httprate.WithKeyFuncs(s.clientKey),
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusTooManyRequests, "too many requests, slow down")
		})))
	limited.Get("/prudle/practice/rounds", s.getPracticeRounds)
	limited.Get("/prudle/practice/rounds/{round}", s.getPracticeRound)
	r.Get("/prudle/practice/rounds/{round}/results", s.requireUser(s.getPracticeResults))
	r.Get("/me/prudle/practice", s.requireUser(s.getMyPractice))
	r.Put("/me/prudle/practice/{round}/{slot}", s.requireUser(s.putPracticeGame))
}

// BuildPractice adds the rounds the past nights make now: the pool's nights
// no round has, five at a time in date order. With a clue ranker it waits for
// a night's prompt 2 ranking (the backfill goes newest first), so a tier is set
// by the combined rule and never from lights par a few minutes before. serve runs it at
// startup and after each scrape and clue pass.
func (s *Server) BuildPractice(ctx context.Context) error {
	s.practiceMu.Lock()
	defer s.practiceMu.Unlock()
	tonight := schedule.Tonight(s.now())
	listed, err := s.store.Lightings(ctx, "2000-01-01", tonight.AddDays(-1))
	if err != nil {
		return err
	}
	pool := prudle.Pool(clue.Nights(listed), tonight)
	if len(pool) == 0 {
		return nil
	}
	built, err := s.store.PracticeRounds(ctx)
	if err != nil {
		return err
	}
	used := map[schedule.Date]bool{}
	for _, n := range built {
		used[n.Date] = true
	}
	if s.cfg.LLMEnabled() {
		ranked, err := s.store.ClueRankings(ctx, pool[0].Date, tonight)
		if err != nil {
			return err
		}
		for i, l := range pool {
			if !used[l.Date] && clue.Playable(l) && len(clue.Of(ranked[l.Date], clue.Prompt)) == 0 {
				pool = pool[:i]
				break
			}
		}
	}
	var rounds [][]store.PracticeNight
	for _, ls := range prudle.Build(pool, used) {
		var ns []store.PracticeNight
		for _, l := range ls {
			answer := slices.Compact(slices.Clone(l.Colors))
			d, err := s.practiceDifficulty(ctx, l.Date, answer)
			if err != nil {
				return err
			}
			ns = append(ns, store.PracticeNight{Date: l.Date, Cause: l.Cause, Answer: answer, Tier: string(d.Tier)})
		}
		rounds = append(rounds, ns)
	}
	if len(rounds) == 0 {
		return nil
	}
	if err := s.store.AddPracticeRounds(ctx, rounds, s.now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	slog.Info("practice rounds built", "rounds", len(rounds))
	return nil
}

// practiceShown is every round as it plays now, by number: its nights less
// any resting one. A round resting whole isn't in it.
func (s *Server) practiceShown(ctx context.Context) (map[int][]store.PracticeNight, error) {
	built, err := s.store.PracticeRounds(ctx)
	if err != nil {
		return nil, err
	}
	year := strconv.Itoa(schedule.Tonight(s.now()).Time().Year())
	december, err := s.store.Lightings(ctx, schedule.Date(year+"-12-01"), schedule.Date(year+"-12-31"))
	if err != nil {
		return nil, err
	}
	byRound := map[int][]store.PracticeNight{}
	for _, n := range built {
		byRound[n.Round] = append(byRound[n.Round], n)
	}
	out := map[int][]store.PracticeNight{}
	for round, ns := range byRound {
		causes := make([]string, len(ns))
		for i, n := range ns {
			causes[i] = n.Cause
		}
		rest, whole := prudle.Resting(causes, december)
		if whole {
			continue
		}
		for i, n := range ns {
			if !rest[i] {
				out[round] = append(out[round], n)
			}
		}
	}
	return out, nil
}

// possibleOf is the most a round's nights are worth.
func possibleOf(ns []store.PracticeNight) int {
	total := 0
	for _, n := range ns {
		total += prudle.Tier(n.Tier).Worth()
	}
	return total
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
	shown, err := s.practiceShown(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	nights, ok := shown[round]
	if !ok {
		writeError(w, http.StatusNotFound, "no such round, or it rests until January")
		return
	}
	out := PracticeRound{Round: round, Possible: possibleOf(nights), Nights: []PracticeNight{}}
	for _, n := range nights {
		out.Nights = append(out.Nights, PracticeNight{Slot: n.Slot, Date: n.Date, Cause: n.Cause, Colors: n.Answer,
			Tier: n.Tier, Worth: prudle.Tier(n.Tier).Worth()})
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
	if err != nil || slot < 0 || slot >= prudle.RoundNights {
		writeError(w, http.StatusBadRequest, "slot must be 0 to 4")
		return
	}
	var b PracticeGameBody
	if !decode(w, r, &b) {
		return
	}
	shown, err := s.practiceShown(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	i := slices.IndexFunc(shown[round], func(n store.PracticeNight) bool { return n.Slot == slot })
	if i < 0 {
		writeError(w, http.StatusNotFound, "no such night, or it rests until January")
		return
	}
	n := shown[round][i]
	if b.Date != n.Date {
		writeError(w, http.StatusConflict, "that isn't the night in this slot")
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
		Turns: len(g.Guesses), Points: p.Total, CalledIt: p.CalledIt, Rows: rowsOf(game.Turns)}, p, nil
}

// practiceTally is one person's round.
type practiceTally struct {
	standing PrudleStanding // for rankStandings: Total, Wrong, CalledIts
	possible int
	nights   []PracticeSlotResult
}

// done is whether the tally has a game of every night shown. A game of a
// night that rests now still counts in the total.
func (t *practiceTally) done(shown []store.PracticeNight) bool {
	if t == nil || len(shown) == 0 {
		return false
	}
	for _, n := range shown {
		if !slices.ContainsFunc(t.nights, func(r PracticeSlotResult) bool { return r.Slot == n.Slot }) {
			return false
		}
	}
	return true
}

// played is how many of the nights shown the tally has a game of.
func (t *practiceTally) played(shown []store.PracticeNight) int {
	if t == nil {
		return 0
	}
	n := 0
	for _, r := range t.nights {
		if slices.ContainsFunc(shown, func(s store.PracticeNight) bool { return s.Slot == r.Slot }) {
			n++
		}
	}
	return n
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

// rankRound ranks the people who finished a round.
func rankRound(people map[int64]*practiceTally, shown []store.PracticeNight) []PrudleStanding {
	var ps []PrudleStanding
	for _, t := range people {
		if t.done(shown) {
			ps = append(ps, t.standing)
		}
	}
	rankStandings(ps)
	return ps
}

// practiceOrder sorts rounds the way the list shows them first: ones you've
// started, then ones you haven't played, easiest first, then the ones you've
// finished.
func practiceOrder(rounds []PracticeRoundCard) {
	stage := func(c PracticeRoundCard) int {
		switch {
		case c.Played > 0 && c.Played < len(c.Nights):
			return 0
		case c.Played == 0:
			return 1
		}
		return 2
	}
	slices.SortStableFunc(rounds, func(a, b PracticeRoundCard) int {
		return cmp.Or(cmp.Compare(stage(a), stage(b)), cmp.Compare(a.Possible, b.Possible), cmp.Compare(a.Round, b.Round))
	})
}

// practiceCards is every round that plays now, in practiceOrder, with how
// everyone the viewer sees did and, signed in, how you did.
func (s *Server) practiceCards(ctx context.Context, me int64) ([]PracticeRoundCard, error) {
	shown, err := s.practiceShown(ctx)
	if err != nil {
		return nil, err
	}
	rounds := make([]int, 0, len(shown))
	for round := range shown {
		rounds = append(rounds, round)
	}
	games, err := s.store.PracticeRoundGames(ctx, viewerFrom(ctx), rounds)
	if err != nil {
		return nil, err
	}
	tally, err := tallyPractice(games)
	if err != nil {
		return nil, err
	}
	out := make([]PracticeRoundCard, 0, len(shown))
	for round, ns := range shown {
		c := PracticeRoundCard{Round: round, From: ns[0].Date, To: ns[len(ns)-1].Date, Possible: possibleOf(ns),
			Nights: make([]PracticeNightTier, len(ns))}
		for i, n := range ns {
			c.Nights[i] = PracticeNightTier{Slot: n.Slot, Date: n.Date, Tier: n.Tier, Worth: prudle.Tier(n.Tier).Worth()}
		}
		ranked := rankRound(tally[round], ns)
		c.Finished = len(ranked)
		for _, p := range ranked {
			c.Average += p.Total
			c.Best = max(c.Best, p.Total)
		}
		if c.Finished > 0 {
			c.Average = (c.Average + c.Finished/2) / c.Finished
		}
		if t := tally[round][me]; me != 0 && t != nil {
			c.Played = t.played(ns)
			c.Points = t.standing.Total
			for _, p := range ranked {
				if p.UserID == me {
					c.Rank = p.Rank
				}
			}
		}
		out = append(out, c)
	}
	practiceOrder(out)
	return out, nil
}

// getPracticeRounds is every round that plays now, as cards.
func (s *Server) getPracticeRounds(w http.ResponseWriter, r *http.Request) {
	var me int64
	if u := userFrom(r.Context()); u != nil {
		me = u.ID
	}
	cards, err := s.practiceCards(r.Context(), me)
	if err != nil {
		s.internalError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, PracticeRounds{Rounds: cards})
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

// myPractice is a person's rounds, newest first, the round to play next (the
// first in practiceOrder, 0 when none is left), how many are left to finish
// and every point scored.
func (s *Server) myPractice(ctx context.Context, userID int64) (PracticeSummary, error) {
	out := PracticeSummary{Rounds: []PracticeRoundResult{}}
	cards, err := s.practiceCards(ctx, userID)
	if err != nil {
		return out, err
	}
	for _, c := range cards {
		if c.Played < len(c.Nights) {
			out.Left++
			if out.Next == 0 {
				out.Next = c.Round
			}
		}
	}
	mine, err := s.store.PracticeGames(ctx, userID)
	if err != nil {
		return out, err
	}
	tally, err := tallyPractice(mine)
	if err != nil {
		return out, err
	}
	shown, err := s.practiceShown(ctx)
	if err != nil {
		return out, err
	}
	byRound := map[int]PracticeRoundCard{}
	for _, c := range cards {
		byRound[c.Round] = c
	}
	var rounds []int
	for round := range tally {
		rounds = append(rounds, round)
	}
	slices.Sort(rounds)
	slices.Reverse(rounds)
	for _, round := range rounds {
		t := tally[round][userID]
		out.Total += t.standing.Total
		res := PracticeRoundResult{Round: round, Points: t.standing.Total, Possible: t.possible, Nights: t.nights,
			Done: t.done(shown[round])}
		if c, ok := byRound[round]; ok && res.Done {
			res.Rank, res.Players = c.Rank, c.Finished
		}
		out.Rounds = append(out.Rounds, res)
	}
	return out, nil
}

// getPracticeResults is everyone's round, once you've finished it.
func (s *Server) getPracticeResults(w http.ResponseWriter, r *http.Request) {
	round, ok := roundParam(w, r)
	if !ok {
		return
	}
	me := userFrom(r.Context()).ID
	shown, err := s.practiceShown(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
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
	if !tally[round][me].done(shown[round]) {
		out.Locked = true
	} else {
		for _, p := range rankRound(tally[round], shown[round]) {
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
	shown, err := s.practiceShown(ctx)
	if err != nil {
		return 0, 0, err
	}
	for round, people := range tally {
		if t := people[userID]; t.done(shown[round]) {
			rounds++
			best = max(best, t.standing.Total)
		}
	}
	return rounds, best, nil
}
