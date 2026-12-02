package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/evanofslack/pruhue/config"
	"github.com/evanofslack/pruhue/history"
	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
)

// seedPool is who the seed command can make up.
var seedPool = []string{"Logan", "Kendall", "Roman", "Shiv", "Connor", "Tom", "Greg", "Gerri"}

const (
	seedMax    = 5  // in each group
	seedNights = 60 // how far back the seeded sightings go
)

var seedNotes = []string{
	"Dad would hate this color.",
	"Saw it from the Mass Pike.",
	"Very on brand.",
	"Fine. It's fine. It's a building.",
	"Could see it from the hotel bar.",
	"Ludicrously tall. Respect.",
	"Greg says it's pretty. Greg.",
	"Not a real color. Ask me how I know.",
	"Took the long way down Boylston for this.",
	"Love that for the tower.",
	"The eldest boy approves.",
	"Wonderful. Truly. Moving on.",
}

// seedCmd fills a dev database with made-up people's sightings,
// to see the social parts of the site with company.
func seedCmd(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("seed", flag.ExitOnError)
	namesFlag := fs.String("names", "Logan,Shiv,Roman,Greg", "family, comma-separated, from "+strings.Join(seedPool, ", ")+"; the first logs most nights")
	publicFlag := fs.String("public", "Connor,Tom,Gerri", "people in the public group, as -names (empty for none)")
	openFlag := fs.String("open", "Greg", "family who joined the public")
	privateFlag := fs.String("private", "Gerri", "public people who are private")
	reset := fs.Bool("reset", false, "delete these people first, with everything they logged")
	seedN := fs.Uint64("seed", 0, "random seed for repeatable data (0: by the clock)")
	fs.Parse(args)

	cfg := config.Load()
	if !cfg.Dev {
		return errors.New("seed is dev only (set DEV=1)")
	}
	people, err := parseSeedPeople(*namesFlag, *publicFlag, *openFlag, *privateFlag)
	if err != nil {
		return err
	}
	st, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	// the server's clock: DEV_NOW when it's set, so a December server has games
	now := time.Now()
	if !cfg.DevNow.IsZero() {
		now = cfg.DevNow
	}
	// past Decembers' schedule, for their Prudle games (serve does this too)
	if _, _, err := history.Apply(ctx, st, now); err != nil {
		return fmt.Errorf("history: %w", err)
	}

	n := *seedN
	if n == 0 {
		n = uint64(time.Now().UnixNano())
	}
	out, err := seed(ctx, st, people, *reset, rand.New(rand.NewPCG(n, n)), now)
	if err != nil {
		return err
	}
	for i, s := range out {
		fmt.Printf("%-8s %-17s %2d nights, %2d notes, %2d Prudles (%d won)\n", s.Name, people[i].label(), s.Nights, s.Notes,
			s.Games, s.Wins)
	}
	return nil
}

// seedPerson is someone to make up, and who sees them.
type seedPerson struct {
	Name    string
	Group   int64
	Rank    int // in their group: the first logs most
	Open    bool
	Private bool
}

func (p seedPerson) label() string {
	switch {
	case p.Private:
		return "public, private"
	case p.Group == store.GroupPublic:
		return "public"
	case p.Open:
		return "family, in public"
	}
	return "family"
}

// family is names as family members, in order.
func family(names ...string) []seedPerson {
	out := make([]seedPerson, len(names))
	for i, n := range names {
		out[i] = seedPerson{Name: n, Group: store.GroupFamily, Rank: i}
	}
	return out
}

// parseSeedPeople reads the flags: family, then public.
func parseSeedPeople(fam, public, open, private string) ([]seedPerson, error) {
	names, err := parseSeedNames(fam)
	if err != nil {
		return nil, err
	}
	people := family(names...)
	if strings.TrimSpace(public) != "" {
		pub, err := parseSeedNames(public)
		if err != nil {
			return nil, err
		}
		for i, n := range pub {
			people = append(people, seedPerson{Name: n, Group: store.GroupPublic, Rank: i})
		}
	}
	seen := map[string]bool{}
	for _, p := range people {
		if seen[p.Name] {
			return nil, fmt.Errorf("%s is in both groups", p.Name)
		}
		seen[p.Name] = true
	}
	mark := func(list string, group int64, set func(*seedPerson)) error {
		if strings.TrimSpace(list) == "" {
			return nil
		}
		names, err := parseSeedNames(list)
		if err != nil {
			return err
		}
		for _, n := range names {
			found := false
			for i := range people {
				if people[i].Name == n && people[i].Group == group {
					set(&people[i])
					found = true
				}
			}
			if !found {
				return fmt.Errorf("%s isn't in that group", n)
			}
		}
		return nil
	}
	if err := mark(open, store.GroupFamily, func(p *seedPerson) { p.Open = true }); err != nil {
		return nil, fmt.Errorf("-open: %w", err)
	}
	if err := mark(private, store.GroupPublic, func(p *seedPerson) { p.Private = true }); err != nil {
		return nil, fmt.Errorf("-private: %w", err)
	}
	return people, nil
}

// parseSeedNames reads "logan, Shiv" into pool names, in order.
func parseSeedNames(s string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name := ""
		for _, p := range seedPool {
			if strings.EqualFold(p, part) {
				name = p
			}
		}
		if name == "" {
			return nil, fmt.Errorf("%q isn't one of %s", part, strings.Join(seedPool, ", "))
		}
		if seen[name] {
			return nil, fmt.Errorf("%s is listed twice", name)
		}
		seen[name] = true
		out = append(out, name)
	}
	if len(out) == 0 {
		return nil, errors.New("name at least one person")
	}
	if len(out) > seedMax {
		return nil, fmt.Errorf("at most %d people", seedMax)
	}
	return out, nil
}

type seedSummary struct {
	Name          string
	Nights, Notes int
	Games, Wins   int // Prudle
}

// seed makes (or reuses) the people and logs their nights: in each group the
// first most nights, the second about half, the rest a handful. Only people
// who see each other react and reply.
func seed(ctx context.Context, st *store.Store, people []seedPerson, reset bool, rng *rand.Rand, now time.Time) ([]seedSummary, error) {
	tonight := schedule.Tonight(now)
	out := make([]seedSummary, len(people))
	ids := make([]int64, len(people))
	ranks := make([]int, len(people))
	users := map[int64]store.User{}
	var noted []store.SightingKey
	for i, p := range people {
		name := p.Name
		u, err := st.UserByName(ctx, name)
		switch {
		case err == nil && reset:
			if err := st.DeleteUser(ctx, u.ID); err != nil {
				return nil, err
			}
			u, err = st.CreateUserIn(ctx, name, p.Group, now)
			if err != nil {
				return nil, err
			}
		case errors.Is(err, store.ErrNotFound):
			if u, err = st.CreateUserIn(ctx, name, p.Group, now); err != nil {
				return nil, err
			}
		case err != nil:
			return nil, err
		}
		if err := st.SetUserGroup(ctx, u.ID, p.Group); err != nil {
			return nil, err
		}
		if p.Open {
			err = st.SetOpen(ctx, u.ID, true)
		}
		if err == nil && p.Private {
			err = st.SetPrivate(ctx, u.ID, true)
		}
		if err == nil {
			u, err = st.UserByID(ctx, u.ID)
		}
		if err != nil {
			return nil, err
		}
		out[i].Name = u.Name
		ids[i], ranks[i], users[u.ID] = u.ID, p.Rank, u

		for _, d := range seedDates(p.Rank, rng, tonight) {
			rating := 0.0
			if rng.Float64() >= 0.2 {
				rating = []float64{3, 3.5, 4, 4.5, 5, 5}[rng.IntN(6)]
			}
			note := ""
			if rng.Float64() < 0.3 {
				note = seedNotes[rng.IntN(len(seedNotes))]
				out[i].Notes++
				noted = append(noted, store.SightingKey{UserID: u.ID, Date: d})
			}
			if err := st.SaveSighting(ctx, u.ID, d, rating, note, seedTime(d, rng, now)); err != nil {
				return nil, err
			}
			out[i].Nights++
		}
	}

	// the others react to and answer some of the notes
	for _, k := range noted {
		for _, by := range ids {
			owner, them := users[k.UserID], users[by]
			if by == k.UserID || !store.ViewerOf(them).CanSee(owner) || !store.ViewerOf(owner).CanSee(them) {
				continue
			}
			at := seedTime(k.Date, rng, now).Add(time.Hour)
			if at.After(now) {
				at = now
			}
			if rng.Float64() < 0.5 {
				emoji := seedReactions[rng.IntN(len(seedReactions))]
				if err := st.React(ctx, k, by, emoji, at); err != nil {
					return nil, err
				}
			}
			if rng.Float64() < 0.25 {
				if _, err := st.AddComment(ctx, k, by, seedReplies[rng.IntN(len(seedReplies))], nil, at); err != nil {
					return nil, err
				}
			}
		}
	}
	if err := seedPrudle(ctx, st, ids, ranks, out, rng, now); err != nil {
		return nil, err
	}
	return out, nil
}

// seedReactions are keys from the server's set (server/reactions.go).
var seedReactions = []string{"sparkles", "heart_eyes", "eyes", "moon", "clap", "c:red", "c:blue", "c:gold"}

var seedReplies = []string{
	"Saw it from the Pike too!",
	"Gorgeous.",
	"Missed it, thanks for the picture in words.",
	"Agreed.",
	"That's a good one.",
}

// seedDates picks the nights the i-th person saw, newest first.
func seedDates(i int, rng *rand.Rand, tonight schedule.Date) []schedule.Date {
	var days []int // nights before tonight
	switch i {
	case 0, 1:
		p := map[int]float64{0: 0.85, 1: 0.45}[i]
		for back := range seedNights {
			// a couple of open nights each, so there's something in Lately
			if rng.Float64() < p || back == 1+i || back == 3+i {
				days = append(days, back)
			}
		}
	default:
		days = rng.Perm(seedNights)[:3+rng.IntN(4)]
	}
	out := make([]schedule.Date, len(days))
	for j, back := range days {
		out[j] = tonight.AddDays(-back)
	}
	return out
}

// seedTime is when someone said they saw a night: that evening, after
// lights on, but never in the future.
func seedTime(d schedule.Date, rng *rand.Rand, now time.Time) time.Time {
	t := d.Time().Add(19*time.Hour + time.Duration(rng.IntN(4*60))*time.Minute)
	if t.After(now) {
		return now
	}
	return t
}
