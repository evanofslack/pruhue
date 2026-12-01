package store

import (
	"context"
	"strings"
	"time"

	"github.com/evanofslack/pruhue/schedule"
)

// SightingKey names one sighting: whose, and which night.
type SightingKey struct {
	UserID int64
	Date   schedule.Date
}

// Reaction is one person's emoji on a sighting.
type Reaction struct {
	SightingKey
	ByID   int64
	ByName string
	Emoji  string
	At     time.Time
}

// HasSighting is whether someone logged a night.
func (s *Store) HasSighting(ctx context.Context, k SightingKey) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `select count(*) from sightings where user_id = ? and date = ?`, k.UserID, k.Date).Scan(&n)
	return n > 0, err
}

// React puts an emoji on a sighting (again is fine).
func (s *Store) React(ctx context.Context, k SightingKey, byID int64, emoji string, now time.Time) error {
	_, err := s.DB.ExecContext(ctx, `insert into reactions (owner_id, date, user_id, emoji, created_at)
		values (?, ?, ?, ?, ?) on conflict do nothing`, k.UserID, k.Date, byID, emoji, fmtTime(now))
	return err
}

// Unreact takes an emoji back.
func (s *Store) Unreact(ctx context.Context, k SightingKey, byID int64, emoji string) error {
	_, err := s.DB.ExecContext(ctx, `delete from reactions where owner_id = ? and date = ? and user_id = ? and emoji = ?`,
		k.UserID, k.Date, byID, emoji)
	return err
}

// Reactions is every reaction by someone v sees on the given sightings,
// oldest first.
func (s *Store) Reactions(ctx context.Context, v Viewer, keys []SightingKey) (map[SightingKey][]Reaction, error) {
	out := map[SightingKey][]Reaction{}
	if len(keys) == 0 {
		return out, nil
	}
	args := make([]any, 0, 2*len(keys))
	for _, k := range keys {
		args = append(args, k.UserID, k.Date)
	}
	rows, err := s.DB.QueryContext(ctx, `select r.owner_id, r.date, r.user_id, u.name, r.emoji, r.created_at
		from reactions r join users u on u.id = r.user_id
		where (r.owner_id, r.date) in (values `+strings.TrimSuffix(strings.Repeat("(?, ?), ", len(keys)), ", ")+`)
		and `+v.Sees("u")+`
		order by r.created_at, r.rowid`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var x Reaction
		var at string
		if err := rows.Scan(&x.UserID, &x.Date, &x.ByID, &x.ByName, &x.Emoji, &at); err != nil {
			return nil, err
		}
		x.At = parseTime(at)
		out[x.SightingKey] = append(out[x.SightingKey], x)
	}
	return out, rows.Err()
}
