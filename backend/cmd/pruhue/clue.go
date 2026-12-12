package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/evanofslack/pruhue/clue"
	"github.com/evanofslack/pruhue/config"
	"github.com/evanofslack/pruhue/history"
	"github.com/evanofslack/pruhue/prudle"
	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
)

func clueLoop(cfg config.Config, st *store.Store) *clue.Loop {
	return &clue.Loop{Store: st, Ranker: clue.NewClient(cfg.LLMEndpoint, cfg.LLMAPIKey, cfg.LLMModel),
		Now: time.Now, Pause: time.Second}
}

// clueCmd ranks every night the clue ranker hasn't (clue.Prompt), then prints
// how clue par spreads over the Decembers kept (counts only: no night's
// colors), and the clue cutoffs whose tiers, combined with lights par's
// (prudle.Combine), split them nearest thirds. That's how
// prudle.ClueCutoffsV2 is set.
func clueCmd(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("clue", flag.ExitOnError)
	only := fs.Bool("cutoffs", false, "only print the spread, rank nothing")
	fs.Parse(args)

	cfg := config.Load()
	st, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	if _, _, err := history.Apply(ctx, st, time.Now()); err != nil {
		return fmt.Errorf("history: %w", err)
	}
	if !*only {
		if !cfg.LLMEnabled() {
			return errors.New("set LLM_API_KEY and LLM_MODEL to rank")
		}
		l := clueLoop(cfg, st)
		l.Pause = 200 * time.Millisecond
		res, err := l.Pass(ctx)
		fmt.Printf("ranked %d, failed %d\n", res.Ranked, res.Failed)
		if err != nil {
			return err
		}
	}
	return printSpread(ctx, st)
}

func printSpread(ctx context.Context, st *store.Store) error {
	listed, err := st.Lightings(ctx, "2000-01-01", "2999-12-31")
	if err != nil {
		return err
	}
	nights := clue.Nights(listed)
	rankings, err := st.ClueRankings(ctx, "2000-01-01", "2999-12-31")
	if err != nil {
		return err
	}
	var clues, lights, paired []int // paired: lights par of the ranked nights, by clues' index
	models := map[string]int{}
	unranked := 0
	for _, year := range []string{"2024", "2025", "2026"} {
		dec := schedule.Date(year + "-12-01")
		var before [][]schedule.ColorKey
		for _, n := range nights {
			if n.Date < dec {
				before = append(before, n.Colors)
			}
		}
		order := prudle.LightsOrder(before)
		for _, n := range nights {
			if !strings.HasPrefix(string(n.Date), year+"-12-") || !clue.Playable(n) {
				continue
			}
			lights = append(lights, prudle.Par(order, n.Colors))
			r, ok, _ := clue.Pick(clue.Of(rankings[n.Date], clue.Prompt), time.Time{})
			if !ok {
				unranked++
				continue
			}
			models[r.Model]++
			clues = append(clues, prudle.Par(r.Ranking, n.Colors))
			paired = append(paired, lights[len(lights)-1])
		}
	}
	fmt.Printf("December nights 2024–26: %d, clue ranked %d, not %d; models %v\n", len(lights), len(clues), unranked, models)
	fmt.Println("lights par:", histogram(lights), split(lights, prudle.LightsCutoffs))
	fmt.Println("clue par:  ", histogram(clues), "mean", mean(clues))
	fmt.Printf("clue cutoffs %+v alone: %s; nearest thirds %+v\n", prudle.ClueCutoffsV2,
		split(clues, prudle.ClueCutoffsV2), thirds(clues))
	fmt.Printf("combined now, clue %+v: %s\n", prudle.ClueCutoffsV2, combined(clues, paired, prudle.ClueCutoffsV2))
	best := combinedThirds(clues, paired)
	fmt.Printf("combined nearest thirds, clue %+v: %s\n", best, combined(clues, paired, best))
	return nil
}

// combinedTiers counts the tiers of Combine(clue tier, lights tier).
func combinedTiers(clues, lights []int, c prudle.Cutoffs) (e, m, h int) {
	for i, cp := range clues {
		switch prudle.Combine(c.Tier(cp), prudle.LightsCutoffs.Tier(lights[i])) {
		case prudle.Easy:
			e++
		case prudle.Medium:
			m++
		default:
			h++
		}
	}
	return
}

func combined(clues, lights []int, c prudle.Cutoffs) string {
	e, m, h := combinedTiers(clues, lights, c)
	return fmt.Sprintf("easy %d / medium %d / hard %d", e, m, h)
}

// combinedThirds are the clue cutoffs whose combined tiers are nearest a third each.
func combinedThirds(clues, lights []int) prudle.Cutoffs {
	best, bestDev := prudle.Cutoffs{}, math.Inf(1)
	third := float64(len(clues)) / 3
	for a := 0; a <= 13; a++ {
		for b := a + 1; b <= 13; b++ {
			c := prudle.Cutoffs{Easy: a, Medium: b}
			e, m, h := combinedTiers(clues, lights, c)
			dev := math.Pow(float64(e)-third, 2) + math.Pow(float64(m)-third, 2) + math.Pow(float64(h)-third, 2)
			if dev < bestDev {
				best, bestDev = c, dev
			}
		}
	}
	return best
}

func histogram(pars []int) string {
	count := map[int]int{}
	for _, p := range pars {
		count[p]++
	}
	keys := make([]int, 0, len(count))
	for k := range count {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%d:%d ", k, count[k])
	}
	return strings.TrimSpace(b.String())
}

func tiers(pars []int, c prudle.Cutoffs) (e, m, h int) {
	for _, p := range pars {
		switch c.Tier(p) {
		case prudle.Easy:
			e++
		case prudle.Medium:
			m++
		default:
			h++
		}
	}
	return
}

func split(pars []int, c prudle.Cutoffs) string {
	e, m, h := tiers(pars, c)
	return fmt.Sprintf("easy %d / medium %d / hard %d", e, m, h)
}

func mean(pars []int) string {
	if len(pars) == 0 {
		return "-"
	}
	sum := 0
	for _, p := range pars {
		sum += p
	}
	return fmt.Sprintf("%.1f", float64(sum)/float64(len(pars)))
}

// thirds are the cutoffs whose tiers are nearest a third each.
func thirds(pars []int) prudle.Cutoffs {
	best, bestDev := prudle.Cutoffs{}, math.Inf(1)
	third := float64(len(pars)) / 3
	for a := 0; a <= 13; a++ {
		for b := a + 1; b <= 13; b++ {
			c := prudle.Cutoffs{Easy: a, Medium: b}
			e, m, h := tiers(pars, c)
			dev := math.Pow(float64(e)-third, 2) + math.Pow(float64(m)-third, 2) + math.Pow(float64(h)-third, 2)
			if dev < bestDev {
				best, bestDev = c, dev
			}
		}
	}
	return best
}
