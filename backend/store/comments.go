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
	// Mentions are the people the body tags as <@id> that the reader sees;
	// a tag of anyone else stays a bare token.
	Mentions []Mention
}

// Mention is someone a reply tags.
type Mention struct {
	ID   int64
	Name string
}

// AddComment replies under a sighting, mentioning the given people (already
// checked by the caller).
func (s *Store) AddComment(ctx context.Context, k SightingKey, byID int64, body string, mentions []int64, now time.Time) (int64, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `insert into comments (owner_id, date, user_id, body, created_at)
		values (?, ?, ?, ?, ?)`, k.UserID, k.Date, byID, body, fmtTime(now))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := setMentions(ctx, tx, id, mentions, now); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// EditComment changes a reply's words and who it mentions; only its writer
// can. ErrNotFound when there's no such reply of theirs. A mention kept from
// before keeps its time, so it isn't news again.
func (s *Store) EditComment(ctx context.Context, id, byID int64, body string, mentions []int64, now time.Time) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `update comments set body = ?, edited_at = ? where id = ? and user_id = ?`,
		body, fmtTime(now), id, byID)
	if err := affected(res, err); err != nil {
		return err
	}
	if err := setMentions(ctx, tx, id, mentions, now); err != nil {
		return err
	}
	return tx.Commit()
}

// setMentions makes a reply's mentions exactly users.
func setMentions(ctx context.Context, tx *sql.Tx, id int64, users []int64, now time.Time) error {
	q, args := `delete from comment_mentions where comment_id = ?`, []any{id}
	if len(users) > 0 {
		q += ` and user_id not in (` + strings.TrimSuffix(strings.Repeat("?, ", len(users)), ", ") + `)`
		for _, u := range users {
			args = append(args, u)
		}
	}
	if _, err := tx.ExecContext(ctx, q, args...); err != nil {
		return err
	}
	for _, u := range users {
		if _, err := tx.ExecContext(ctx, `insert or ignore into comment_mentions (comment_id, user_id, created_at)
			values (?, ?, ?)`, id, u, fmtTime(now)); err != nil {
			return err
		}
	}
	return nil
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

// CommentByID finds a reply, with the mentions v sees.
func (s *Store) CommentByID(ctx context.Context, v Viewer, id int64) (Comment, error) {
	xs, err := s.comments(ctx, v, `where c.id = ?`, id)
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
	xs, err := s.comments(ctx, v, `where (c.owner_id, c.date) in (values `+
		strings.TrimSuffix(strings.Repeat("(?, ?), ", len(keys)), ", ")+`) and `+v.Sees("u"), args...)
	for _, x := range xs {
		out[x.SightingKey] = append(out[x.SightingKey], x)
	}
	return out, err
}

func (s *Store) comments(ctx context.Context, v Viewer, where string, args ...any) ([]Comment, error) {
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	ids := make([]int64, len(out))
	for i, x := range out {
		ids[i] = x.ID
	}
	mentions, err := s.CommentMentions(ctx, v, ids)
	for i := range out {
		out[i].Mentions = mentions[out[i].ID]
	}
	return out, err
}

// CommentMentions is who each reply mentions, of the people v sees, by
// reply id.
func (s *Store) CommentMentions(ctx context.Context, v Viewer, ids []int64) (map[int64][]Mention, error) {
	out := map[int64][]Mention{}
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.DB.QueryContext(ctx, `select m.comment_id, u.id, u.name from comment_mentions m
		join users u on u.id = m.user_id
		where m.comment_id in (`+strings.TrimSuffix(strings.Repeat("?, ", len(ids)), ", ")+`) and `+v.Sees("u")+`
		order by m.comment_id, u.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var m Mention
		if err := rows.Scan(&id, &m.ID, &m.Name); err != nil {
			return nil, err
		}
		out[id] = append(out[id], m)
	}
	return out, rows.Err()
}

// People is everyone v sees but v, by name: who v can mention.
func (s *Store) People(ctx context.Context, v Viewer) ([]Mention, error) {
	rows, err := s.DB.QueryContext(ctx, `select u.id, u.name from users u where u.id != ? and `+v.Sees("u")+`
		order by u.name collate nocase, u.id`, v.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Mention{}
	for rows.Next() {
		var m Mention
		if err := rows.Scan(&m.ID, &m.Name); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
