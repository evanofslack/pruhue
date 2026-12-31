package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/wrapped"
)

// WrappedFacts fills in what people did between two nights (all of a season's,
// or up to a preview's last): sightings, reactions, replies and accepted
// reports. Everyone's, since its comparisons are anonymous; the games and the
// nights are the caller's.
func (s *Store) WrappedFacts(ctx context.Context, from, to schedule.Date, out *wrapped.Season) error {
	each := func(query string, scan func(*sql.Rows) error) error {
		rows, err := s.DB.QueryContext(ctx, query, from, to)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := scan(rows); err != nil {
				return err
			}
		}
		return rows.Err()
	}
	if err := each(`select s.user_id, s.date, coalesce(s.half_stars, 0), s.note, p.user_id is not null, s.created_at
		from sightings s left join photos p on p.user_id = s.user_id and p.date = s.date
		where s.date between ? and ? order by s.date, s.user_id`, func(r *sql.Rows) error {
		var x wrapped.Sighting
		var note, created string
		if err := r.Scan(&x.UserID, &x.Date, &x.HalfStars, &note, &x.Photo, &created); err != nil {
			return err
		}
		x.Note, x.CreatedAt = strings.TrimSpace(note) != "", parseTime(created)
		out.Sightings = append(out.Sightings, x)
		return nil
	}); err != nil {
		return err
	}
	if err := each(`select owner_id, date, user_id from reactions where date between ? and ?`, func(r *sql.Rows) error {
		var x wrapped.Reaction
		err := r.Scan(&x.Owner, &x.Date, &x.By)
		out.Reactions = append(out.Reactions, x)
		return err
	}); err != nil {
		return err
	}
	if err := each(`select c.owner_id, c.date, c.user_id, exists (select 1 from comment_mentions m where m.comment_id = c.id)
		from comments c where c.date between ? and ?`, func(r *sql.Rows) error {
		var x wrapped.Comment
		err := r.Scan(&x.Owner, &x.Date, &x.By, &x.Mentions)
		out.Comments = append(out.Comments, x)
		return err
	}); err != nil {
		return err
	}
	return each(`select distinct user_id from reports where date between ? and ? and status = '`+ReportAccepted+`'`,
		func(r *sql.Rows) error {
			var id int64
			err := r.Scan(&id)
			out.Accepted = append(out.Accepted, id)
			return err
		})
}

// WrappedSeen is what v sees of each night from from to to, for the most seen
// one: the sightings, and how many of each reaction and how many replies they
// got. A reaction or a reply counts when v sees both whose it is and whose
// sighting it's on, as on the night's page.
func (s *Store) WrappedSeen(ctx context.Context, v Viewer, from, to schedule.Date) (
	sightings []wrapped.Sighting, reactions map[schedule.Date][]wrapped.KindCount, replies map[schedule.Date]int, err error) {
	reactions, replies = map[schedule.Date][]wrapped.KindCount{}, map[schedule.Date]int{}
	each := func(query string, scan func(*sql.Rows) error) {
		if err != nil {
			return
		}
		var rows *sql.Rows
		if rows, err = s.DB.QueryContext(ctx, query, from, to); err != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			if err = scan(rows); err != nil {
				return
			}
		}
		err = rows.Err()
	}
	each(`select s.user_id, s.date, coalesce(s.half_stars, 0), s.note from sightings s join users u on u.id = s.user_id
		where s.date between ? and ? and `+v.Sees("u")+` order by s.date, s.user_id`, func(r *sql.Rows) error {
		var x wrapped.Sighting
		var note string
		err := r.Scan(&x.UserID, &x.Date, &x.HalfStars, &note)
		x.Note = strings.TrimSpace(note) != ""
		sightings = append(sightings, x)
		return err
	})
	each(`select r.date, r.emoji, count(*) from reactions r
		join users o on o.id = r.owner_id join users u on u.id = r.user_id
		where r.date between ? and ? and `+v.Sees("o")+` and `+v.Sees("u")+`
		group by r.date, r.emoji order by r.date, r.emoji`, func(r *sql.Rows) error {
		var d schedule.Date
		var k wrapped.KindCount
		err := r.Scan(&d, &k.Key, &k.Count)
		reactions[d] = append(reactions[d], k)
		return err
	})
	each(`select c.date, count(*) from comments c
		join users o on o.id = c.owner_id join users u on u.id = c.user_id
		where c.date between ? and ? and `+v.Sees("o")+` and `+v.Sees("u")+`
		group by c.date`, func(r *sql.Rows) error {
		var d schedule.Date
		var n int
		err := r.Scan(&d, &n)
		replies[d] = n
		return err
	})
	return sightings, reactions, replies, err
}

// Decembers is the years a person logged a December night, finished a Prudle or
// has a kept Wrapped, newest first.
func (s *Store) Decembers(ctx context.Context, userID int64) ([]int, error) {
	rows, err := s.DB.QueryContext(ctx, `select cast(substr(date, 1, 4) as integer) as year from sightings
			where user_id = ?1 and substr(date, 6, 2) = '12'
		union select cast(substr(date, 1, 4) as integer) from prudle_games
			where user_id = ?1 and substr(date, 6, 2) = '12' and status != 'playing'
		union select year from wrapped where user_id = ?1
		order by 1 desc`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int{}
	for rows.Next() {
		var y int
		if err := rows.Scan(&y); err != nil {
			return nil, err
		}
		out = append(out, y)
	}
	return out, rows.Err()
}

// Wrapped is a year's kept Wrappeds by person, empty when it hasn't been built.
func (s *Store) Wrapped(ctx context.Context, year int) (map[int64]wrapped.Wrapped, error) {
	rows, err := s.DB.QueryContext(ctx, `select user_id, data from wrapped where year = ?`, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]wrapped.Wrapped{}
	for rows.Next() {
		var id int64
		var data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var w wrapped.Wrapped
		if err := json.Unmarshal([]byte(data), &w); err != nil {
			return nil, err
		}
		out[id] = w
	}
	return out, rows.Err()
}

// KeepWrapped keeps a year's Wrappeds, unless it already has some: the first
// build stands. replace drops the old ones first.
func (s *Store) KeepWrapped(ctx context.Context, year int, ws map[int64]wrapped.Wrapped, replace bool, now time.Time) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		if replace {
			if _, err := tx.ExecContext(ctx, `delete from wrapped where year = ?`, year); err != nil {
				return err
			}
		}
		var n int
		if err := tx.QueryRowContext(ctx, `select count(*) from wrapped where year = ?`, year).Scan(&n); err != nil || n > 0 {
			return err
		}
		for id, w := range ws {
			data, err := json.Marshal(w)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `insert into wrapped (year, user_id, data, built_at) values (?, ?, ?, ?)`,
				year, id, string(data), fmtTime(now)); err != nil {
				return err
			}
		}
		return nil
	})
}
