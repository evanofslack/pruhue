package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/evanofslack/pruhue/schedule"
)

// ClueRanking is the clue ranker's order of the palette for a night, most
// likely first (backend/clue). A nil Ranking is a night the model failed.
// Prompt is the version of the prompt it was ranked with (clue.Prompt).
type ClueRanking struct {
	Date      schedule.Date
	Cause     string
	Prompt    int
	Ranking   []schedule.ColorKey
	Model     string
	CreatedAt time.Time
}

// SaveClueRanking keeps a night's ranking for its cause and prompt.
func (s *Store) SaveClueRanking(ctx context.Context, r ClueRanking) error {
	var ranking sql.NullString
	if r.Ranking != nil {
		b, err := json.Marshal(r.Ranking)
		if err != nil {
			return err
		}
		ranking = sql.NullString{String: string(b), Valid: true}
	}
	_, err := s.DB.ExecContext(ctx, `insert into clue_rankings (date, cause, prompt, ranking, model, created_at)
		values (?, ?, ?, ?, ?, ?)
		on conflict (date, cause, prompt) do update set ranking = excluded.ranking, model = excluded.model,
			created_at = excluded.created_at`,
		r.Date, r.Cause, r.Prompt, ranking, r.Model, fmtTime(r.CreatedAt))
	return err
}

// ClueRankings are the rankings of nights between from and to, every prompt,
// by date, newest first.
func (s *Store) ClueRankings(ctx context.Context, from, to schedule.Date) (map[schedule.Date][]ClueRanking, error) {
	rows, err := s.DB.QueryContext(ctx, `select date, cause, prompt, ranking, model, created_at from clue_rankings
		where date between ? and ? order by date, created_at desc`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[schedule.Date][]ClueRanking{}
	for rows.Next() {
		var r ClueRanking
		var ranking sql.NullString
		var created string
		if err := rows.Scan(&r.Date, &r.Cause, &r.Prompt, &ranking, &r.Model, &created); err != nil {
			return nil, err
		}
		if ranking.Valid {
			if err := json.Unmarshal([]byte(ranking.String), &r.Ranking); err != nil {
				return nil, err
			}
		}
		r.CreatedAt = parseTime(created)
		out[r.Date] = append(out[r.Date], r)
	}
	return out, rows.Err()
}

// FirstPrudleFinish is when each night between from and to first had a game
// over, the first moment anyone could see its tier. Nights nobody has finished
// are left out.
func (s *Store) FirstPrudleFinish(ctx context.Context, from, to schedule.Date) (map[schedule.Date]time.Time, error) {
	rows, err := s.DB.QueryContext(ctx, `select date, min(finished_at) from prudle_games
		where date between ? and ? and finished_at is not null group by date`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[schedule.Date]time.Time{}
	for rows.Next() {
		var d schedule.Date
		var t string
		if err := rows.Scan(&d, &t); err != nil {
			return nil, err
		}
		out[d] = parseTime(t)
	}
	return out, rows.Err()
}
