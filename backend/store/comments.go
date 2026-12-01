package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// Comment is a reply under someone's sighting.
type Comment struct {
	SightingKey
	ID       int64
	ByID     int64
	ByName   string
	Body     string
	At       time.Time
	EditedAt time.Time // zero when never edited
}

// AddComment replies under a sighting.
func (s *Store) AddComment(ctx context.Context, k SightingKey, byID int64, body string, now time.Time) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `insert into comments (owner_id, date, user_id, body, created_at)
		values (?, ?, ?, ?, ?)`, k.UserID, k.Date, byID, body, fmtTime(now))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// EditComment changes a reply's words; only its writer can. ErrNotFound when
// there's no such reply of theirs.
func (s *Store) EditComment(ctx context.Context, id, byID int64, body string, now time.Time) error {
	res, err := s.DB.ExecContext(ctx, `update comments set body = ?, edited_at = ? where id = ? and user_id = ?`,
		body, fmtTime(now), id, byID)
	return affected(res, err)
}

// DeleteComment takes back a reply: its writer's (byID), or any with byID 0
// (an admin's). ErrNotFound when there's no such reply.
func (s *Store) DeleteComment(ctx context.Context, id, byID int64) error {
	q, args := `delete from comments where id = ?`, []any{id}
	if byID != 0 {
		q, args = q+` and user_id = ?`, append(args, byID)
	}
	res, err := s.DB.ExecContext(ctx, q, args...)
	return affected(res, err)
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// CommentByID finds a reply.
func (s *Store) CommentByID(ctx context.Context, id int64) (Comment, error) {
	xs, err := s.comments(ctx, `where c.id = ?`, id)
	if err != nil {
		return Comment{}, err
	}
	if len(xs) == 0 {
		return Comment{}, ErrNotFound
	}
	return xs[0], nil
}

// Comments is every reply by someone v sees under the given sightings,
// oldest first.
func (s *Store) Comments(ctx context.Context, v Viewer, keys []SightingKey) (map[SightingKey][]Comment, error) {
	out := map[SightingKey][]Comment{}
	if len(keys) == 0 {
		return out, nil
	}
	args := make([]any, 0, 2*len(keys))
	for _, k := range keys {
		args = append(args, k.UserID, k.Date)
	}
	xs, err := s.comments(ctx, `where (c.owner_id, c.date) in (values `+
		strings.TrimSuffix(strings.Repeat("(?, ?), ", len(keys)), ", ")+`) and `+v.Sees("u"), args...)
	for _, x := range xs {
		out[x.SightingKey] = append(out[x.SightingKey], x)
	}
	return out, err
}

func (s *Store) comments(ctx context.Context, where string, args ...any) ([]Comment, error) {
	rows, err := s.DB.QueryContext(ctx, `select c.id, c.owner_id, c.date, c.user_id, u.name, c.body, c.created_at,
		coalesce(c.edited_at, '') from comments c join users u on u.id = c.user_id `+where+` order by c.created_at, c.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Comment
	for rows.Next() {
		var x Comment
		var at, edited string
		if err := rows.Scan(&x.ID, &x.UserID, &x.Date, &x.ByID, &x.ByName, &x.Body, &at, &edited); err != nil {
			return nil, err
		}
		x.At = parseTime(at)
		if edited != "" {
			x.EditedAt = parseTime(edited)
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
