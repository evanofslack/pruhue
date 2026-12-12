package clue

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/evanofslack/pruhue/metrics"
	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
)

// The span of nights the loop looks at: everything kept.
const (
	firstNight schedule.Date = "2000-01-01"
	lastNight  schedule.Date = "2999-12-31"
)

// Loop ranks every Prudle-able night that has no ranking: tonight and ahead
// first (December), then the past newest first (the backfill: practice and
// past Decembers). A night ahead whose cause changed is ranked again; a past
// one never is.
type Loop struct {
	Store  *store.Store
	Ranker Ranker
	Now    func() time.Time
	Pause  time.Duration // between requests
	// AfterPass runs after each pass that ranked something (serve builds
	// practice rounds then, from the nights just ranked).
	AfterPass func()
}

// Result is what a pass did.
type Result struct {
	Ranked, Failed int // nights ranked, nights given up on (lights par)
}

// Playable is whether a night can be a Prudle: a cause and one to three colors.
func Playable(l schedule.Lighting) bool {
	return l.Cause != "" && len(l.Colors) > 0 && len(l.Colors) <= 3
}

// Nights are the listed nights, merged per date, oldest first.
func Nights(listed []schedule.Lighting) []schedule.Lighting {
	byDate := map[schedule.Date][]schedule.Lighting{}
	for _, l := range listed {
		byDate[l.Date] = append(byDate[l.Date], l)
	}
	out := make([]schedule.Lighting, 0, len(byDate))
	for _, ls := range byDate {
		out = append(out, schedule.Merge(ls))
	}
	slices.SortFunc(out, func(a, b schedule.Lighting) int { return strings.Compare(string(a.Date), string(b.Date)) })
	return out
}

// ToRank are the nights a pass ranks, in order.
func ToRank(nights []schedule.Lighting, rankings map[schedule.Date][]store.ClueRanking, tonight schedule.Date) []schedule.Lighting {
	var ahead, past []schedule.Lighting
	for _, l := range nights {
		if !Playable(l) {
			continue
		}
		rs := Of(rankings[l.Date], Prompt)
		switch {
		case len(rs) == 0:
		case l.Date >= tonight && !slices.ContainsFunc(rs, func(r store.ClueRanking) bool { return r.Cause == l.Cause }):
		default:
			continue
		}
		if l.Date >= tonight {
			ahead = append(ahead, l)
		} else {
			past = append(past, l)
		}
	}
	slices.Reverse(past)
	return append(ahead, past...)
}

// Pass ranks what needs it. An error other than a bad answer (the network, the
// api) ends the pass; the next one carries on.
func (l *Loop) Pass(ctx context.Context) (Result, error) {
	var res Result
	listed, err := l.Store.Lightings(ctx, firstNight, lastNight)
	if err != nil {
		return res, err
	}
	nights := Nights(listed)
	rankings, err := l.Store.ClueRankings(ctx, firstNight, lastNight)
	if err != nil {
		return res, err
	}
	for i, n := range ToRank(nights, rankings, schedule.Tonight(l.Now())) {
		if i > 0 && l.Pause > 0 {
			select {
			case <-ctx.Done():
				return res, ctx.Err()
			case <-time.After(l.Pause):
			}
		}
		ranked, err := l.rank(ctx, n, Exclude(Examples(nights, n.Date), n.Cause))
		if err != nil {
			return res, err
		}
		if ranked {
			res.Ranked++
		} else {
			res.Failed++
		}
	}
	return res, nil
}

// rank ranks one night, retrying a bad answer once, and keeps the result:
// a failed night is kept too, so it plays at lights par and isn't asked again.
func (l *Loop) rank(ctx context.Context, n schedule.Lighting, examples []Example) (bool, error) {
	night := Night{Date: n.Date, Cause: n.Cause, Host: Host(n.CauseURL)}
	var ranking []schedule.ColorKey
	var model string
	for try := 0; try < 2; try++ {
		var err error
		ranking, model, err = l.Ranker.Rank(ctx, night, examples)
		if err == nil {
			break
		}
		if !errors.Is(err, ErrBadOutput) {
			return false, err
		}
		metrics.ClueRankings.WithLabelValues("failed").Inc()
		slog.Warn("clue ranking", "date", n.Date, "try", try+1, "error", err)
		ranking = nil
	}
	if ranking == nil {
		metrics.ClueFallbacks.Inc()
	} else {
		metrics.ClueRankings.WithLabelValues("ranked").Inc()
	}
	return ranking != nil, l.Store.SaveClueRanking(ctx, store.ClueRanking{
		Date: n.Date, Cause: n.Cause, Prompt: Prompt, Ranking: ranking, Model: model, CreatedAt: l.Now()})
}

// Run makes a pass now and another each time kick fires, until ctx ends.
func (l *Loop) Run(ctx context.Context, kick <-chan struct{}) {
	for {
		res, err := l.Pass(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			slog.Error("clue ranking", "error", err, "ranked", res.Ranked, "failed", res.Failed)
		} else if res.Ranked+res.Failed > 0 {
			slog.Info("clue ranking", "ranked", res.Ranked, "failed", res.Failed)
		}
		if res.Ranked+res.Failed > 0 && l.AfterPass != nil {
			l.AfterPass()
		}
		select {
		case <-ctx.Done():
			return
		case <-kick:
		}
	}
}
