package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/wrapped"
)

// PhotoInfo is what a listing says about a sighting's photo.
type PhotoInfo struct {
	SHA256 string // of the full jpeg
	Width  int
	Height int
}

// Photo is a sighting's photo, ready to serve: the full picture and a thumbnail.
type Photo struct {
	PhotoInfo
	Full  []byte
	Thumb []byte
}

// SavePhoto sets a user's photo of a night, replacing any they had. Adding a
// photo says they saw it: a missing sighting is made, an existing one keeps
// its stars and note.
func (s *Store) SavePhoto(ctx context.Context, userID int64, date schedule.Date, p Photo, now time.Time) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	t := fmtTime(now)
	if _, err := tx.ExecContext(ctx, `insert into sightings (user_id, date, note, created_at, updated_at)
		values (?, ?, '', ?, ?) on conflict (user_id, date) do nothing`, userID, date, t, t); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `insert into photos (user_id, date, sha256, width, height, created_at, full, thumb)
		values (?, ?, ?, ?, ?, ?, ?, ?)
		on conflict (user_id, date) do update set sha256 = excluded.sha256, width = excluded.width,
			height = excluded.height, created_at = excluded.created_at, full = excluded.full, thumb = excluded.thumb`,
		userID, date, p.SHA256, p.Width, p.Height, t, p.Full, p.Thumb); err != nil {
		return err
	}
	return tx.Commit()
}

// DeletePhoto removes a user's photo of a night (the sighting stays). It
// reports whether there was one.
func (s *Store) DeletePhoto(ctx context.Context, userID int64, date schedule.Date) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `delete from photos where user_id = ? and date = ?`, userID, date)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// PhotoPosts is where a picture was posted: whose sighting, and which night.
func (s *Store) PhotoPosts(ctx context.Context, sha string) ([]SightingKey, error) {
	rows, err := s.DB.QueryContext(ctx, `select user_id, date from photos where sha256 = ? order by date, user_id`, sha)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SightingKey
	for rows.Next() {
		var k SightingKey
		if err := rows.Scan(&k.UserID, &k.Date); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// DeletePhotosBySHA removes a picture wherever it was posted (an admin
// taking one down). It reports how many there were.
func (s *Store) DeletePhotosBySHA(ctx context.Context, sha string) (int, error) {
	res, err := s.DB.ExecContext(ctx, `delete from photos where sha256 = ?`, sha)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// PhotoImage is a photo's jpeg by its hash: the thumbnail, or the full
// picture. It's ErrNotFound unless v sees the photos of someone who posted it.
func (s *Store) PhotoImage(ctx context.Context, v Viewer, sha string, thumb bool) ([]byte, error) {
	col := "full"
	if thumb {
		col = "thumb"
	}
	var b []byte
	err := s.DB.QueryRowContext(ctx, `select p.`+col+` from photos p join users u on u.id = p.user_id
		where p.sha256 = ? and `+v.SeesPhotos("u")+` limit 1`, sha).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return b, err
}

// SeasonPhotos is every photo of the nights from from to to that v sees, in
// date order, for Wrapped's collages. No image data.
func (s *Store) SeasonPhotos(ctx context.Context, v Viewer, from, to schedule.Date) ([]wrapped.Photo, error) {
	rows, err := s.DB.QueryContext(ctx, `select p.user_id, p.date, p.sha256, p.width, p.height
		from photos p join users u on u.id = p.user_id
		where p.date between ? and ? and `+v.SeesPhotos("u")+` order by p.date, p.user_id`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []wrapped.Photo
	for rows.Next() {
		var p wrapped.Photo
		if err := rows.Scan(&p.UserID, &p.Date, &p.SHA256, &p.Width, &p.Height); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
