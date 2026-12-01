package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/evanofslack/pruhue/schedule"
)

// PracticeNight is one slot of a practice round.
type PracticeNight struct {
	Round  int
	Slot   int
	Date   schedule.Date
	Cause  string
	Answer []schedule.ColorKey
	Tier   string
}

// PracticeGame is someone's finished game of a practice slot.
type PracticeGame struct {
	UserID     int64
	Name       string
	Round      int
	Slot       int
	Date       schedule.Date
	Answer     []schedule.ColorKey
	Tier       string
	Guesses    [][]schedule.ColorKey
	Status     PrudleStatus
	FinishedAt string
}

// PracticeRound is a round's nights by slot, none when it isn't dealt.
func (s *Store) PracticeRound(ctx context.Context, round int) ([]PracticeNight, error) {
	rows, err := s.DB.QueryContext(ctx, `select round, slot, date, cause, answer, tier from practice_rounds
		where round = ? order by slot`, round)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PracticeNight
	for rows.Next() {
		var n PracticeNight
		var answer string
		if err := rows.Scan(&n.Round, &n.Slot, &n.Date, &n.Cause, &answer, &n.Tier); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(answer), &n.Answer); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// PracticeDealt is the last round dealt (0 for none) and every night dealt.
func (s *Store) PracticeDealt(ctx context.Context) (int, map[schedule.Date]bool, error) {
	var last int
	if err := s.DB.QueryRowContext(ctx, `select coalesce(max(round), 0) from practice_rounds`).Scan(&last); err != nil {
		return 0, nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `select distinct date from practice_rounds`)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	used := map[schedule.Date]bool{}
	for rows.Next() {
		var d schedule.Date
		if err := rows.Scan(&d); err != nil {
			return 0, nil, err
		}
		used[d] = true
	}
	return last, used, rows.Err()
}

// SetPracticeNight deals a slot, or swaps the night in it.
func (s *Store) SetPracticeNight(ctx context.Context, n PracticeNight, now string) error {
	answer, err := json.Marshal(n.Answer)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `insert into practice_rounds (round, slot, date, cause, answer, tier, created_at)
		values (?, ?, ?, ?, ?, ?, ?)
		on conflict (round, slot) do update set date = excluded.date, cause = excluded.cause,
			answer = excluded.answer, tier = excluded.tier`,
		n.Round, n.Slot, n.Date, n.Cause, string(answer), n.Tier, now)
	return err
}

// DealPracticeRound keeps a new round's nights, all or none.
func (s *Store) DealPracticeRound(ctx context.Context, ns []PracticeNight, now string) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		for _, n := range ns {
			answer, err := json.Marshal(n.Answer)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `insert into practice_rounds (round, slot, date, cause, answer, tier, created_at)
				values (?, ?, ?, ?, ?, ?, ?)`, n.Round, n.Slot, n.Date, n.Cause, string(answer), n.Tier, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// SavePracticeGame keeps a finished game; one already kept for the slot
// stands. It says whether this one was kept.
func (s *Store) SavePracticeGame(ctx context.Context, g PracticeGame) (bool, error) {
	answer, err := json.Marshal(g.Answer)
	if err != nil {
		return false, err
	}
	guesses, err := json.Marshal(g.Guesses)
	if err != nil {
		return false, err
	}
	res, err := s.DB.ExecContext(ctx, `insert into practice_games
		(user_id, round, slot, date, answer, tier, guesses, status, finished_at) values (?, ?, ?, ?, ?, ?, ?, ?, ?)
		on conflict (user_id, round, slot) do nothing`,
		g.UserID, g.Round, g.Slot, g.Date, string(answer), g.Tier, string(guesses), g.Status, g.FinishedAt)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (s *Store) practiceGames(ctx context.Context, where string, args ...any) ([]PracticeGame, error) {
	rows, err := s.DB.QueryContext(ctx, `select g.user_id, u.name, g.round, g.slot, g.date, g.answer, g.tier,
		g.guesses, g.status, g.finished_at from practice_games g join users u on u.id = g.user_id `+where+`
		order by g.round, g.user_id, g.slot`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PracticeGame{}
	for rows.Next() {
		var g PracticeGame
		var answer, guesses string
		if err := rows.Scan(&g.UserID, &g.Name, &g.Round, &g.Slot, &g.Date, &answer, &g.Tier, &guesses, &g.Status,
			&g.FinishedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(answer), &g.Answer); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(guesses), &g.Guesses); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// PracticeGames are a user's practice games, by round and slot.
func (s *Store) PracticeGames(ctx context.Context, userID int64) ([]PracticeGame, error) {
	return s.practiceGames(ctx, `where g.user_id = ?`, userID)
}

// PracticeRoundGames are the games of everyone v sees of some rounds, by
// round, person and slot.
func (s *Store) PracticeRoundGames(ctx context.Context, v Viewer, rounds []int) ([]PracticeGame, error) {
	if len(rounds) == 0 {
		return []PracticeGame{}, nil
	}
	b, _ := json.Marshal(rounds)
	return s.practiceGames(ctx, `where g.round in (select value from json_each(?)) and `+v.Sees("u"), string(b))
}
