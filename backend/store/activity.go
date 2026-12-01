package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/evanofslack/pruhue/schedule"
)

// Activity kinds: someone reacted to your sighting, replied under it, or
// replied under someone else's where you'd replied too.
const (
	ActivityReaction    = "reaction"
	ActivityReply       = "reply"
	ActivityThreadReply = "thread_reply"
)

// Activity is one thing someone else did that concerns you.
type Activity struct {
	Kind      string
	Date      schedule.Date
	OwnerID   int64
	OwnerName string
	ByID      int64
	ByName    string
	Emoji     string // reactions
	Body      string // replies
	At        time.Time
}

// Activities is what others did on your sightings, and replies after yours
// under others', newest first. It's worked out from the reactions and
// comments themselves, so a taken-back reaction or reply drops out.
// Only what people the user sees did, on sightings they see.
func (s *Store) Activities(ctx context.Context, v Viewer, limit int) ([]Activity, error) {
	userID := v.ID
	rows, err := s.DB.QueryContext(ctx, `
		select a.kind, a.date, a.owner_id, o.name, a.user_id, b.name, a.emoji, a.body, a.at from (
			select 'reaction' as kind, r.date, r.owner_id, r.user_id, r.emoji, '' as body, r.created_at as at
				from reactions r where r.owner_id = ?1 and r.user_id != ?1
			union all
			select 'reply', c.date, c.owner_id, c.user_id, '', c.body, c.created_at
				from comments c where c.owner_id = ?1 and c.user_id != ?1
			union all
			select 'thread_reply', c.date, c.owner_id, c.user_id, '', c.body, c.created_at
				from comments c
				join (select owner_id, date, min(created_at) as first from comments
					where user_id = ?1 and owner_id != ?1 group by owner_id, date) mine
					on mine.owner_id = c.owner_id and mine.date = c.date
				where c.user_id != ?1 and c.created_at >= mine.first
		) a
		join users o on o.id = a.owner_id
		join users b on b.id = a.user_id
		where `+v.Sees("o")+` and `+v.Sees("b")+`
		order by a.at desc limit ?2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Activity{}
	for rows.Next() {
		var x Activity
		var at string
		if err := rows.Scan(&x.Kind, &x.Date, &x.OwnerID, &x.OwnerName, &x.ByID, &x.ByName, &x.Emoji, &x.Body, &at); err != nil {
			return nil, err
		}
		x.At = parseTime(at)
		out = append(out, x)
	}
	return out, rows.Err()
}

// ActivitySeen is when someone last opened their activity (zero for never).
func (s *Store) ActivitySeen(ctx context.Context, userID int64) (time.Time, error) {
	var at sql.NullString
	if err := s.DB.QueryRowContext(ctx, `select activity_seen_at from users where id = ?`, userID).Scan(&at); err != nil {
		return time.Time{}, err
	}
	if !at.Valid {
		return time.Time{}, nil
	}
	return parseTime(at.String), nil
}

// MarkActivitySeen records that someone opened their activity now.
func (s *Store) MarkActivitySeen(ctx context.Context, userID int64, now time.Time) error {
	_, err := s.DB.ExecContext(ctx, `update users set activity_seen_at = ? where id = ?`, fmtTime(now), userID)
	return err
}
