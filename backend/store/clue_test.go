package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/evanofslack/pruhue/schedule"
)

// A night keeps a ranking per prompt, and rankings from before prompts
// (migration 019) come through as prompt 1.
func TestCluePrompts(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "p.db")
	s, err := Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	// back to how 013 left it, with one ranking
	for _, q := range []string{
		`drop table clue_rankings`,
		`create table clue_rankings (date text not null, cause text not null, ranking text, model text not null,
			created_at text not null, primary key (date, cause))`,
		`insert into clue_rankings values ('2026-12-12', 'Stepping Strong', '["blue"]', 'm', '2026-12-01T00:00:00Z')`,
		`delete from migrations where version = 19`,
	} {
		if _, err := s.DB.ExecContext(ctx, q); err != nil {
			t.Fatal(q, err)
		}
	}
	s.Close()

	s, err = Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	if err := s.SaveClueRanking(ctx, ClueRanking{Date: "2026-12-12", Cause: "Stepping Strong", Prompt: 2,
		Ranking: []schedule.ColorKey{schedule.Red}, Model: "m", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	rs, err := s.ClueRankings(ctx, "2026-12-12", "2026-12-12")
	if err != nil {
		t.Fatal(err)
	}
	got := rs["2026-12-12"]
	if len(got) != 2 || got[0].Prompt != 2 || !slices.Equal(got[0].Ranking, []schedule.ColorKey{schedule.Red}) ||
		got[1].Prompt != 1 || !slices.Equal(got[1].Ranking, []schedule.ColorKey{schedule.Blue}) {
		t.Errorf("rankings = %+v", got)
	}
}
