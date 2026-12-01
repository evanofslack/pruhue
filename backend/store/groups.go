package store

import (
	"context"
	"database/sql"
	"errors"
)

// The groups made by migration 015. Others can be added as rows.
const (
	GroupFamily int64 = 1
	GroupPublic int64 = 2
)

// Group is a set of people who see each other.
type Group struct {
	ID   int64
	Slug string
	Name string
	Open bool // the default for its members
}

// Groups lists every group, oldest first.
func (s *Store) Groups(ctx context.Context) ([]Group, error) {
	rows, err := s.DB.QueryContext(ctx, `select id, slug, name, open from groups order by id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Group{}
	for rows.Next() {
		var g Group
		if err := rows.Scan(&g.ID, &g.Slug, &g.Name, &g.Open); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// GroupBySlug finds a group.
func (s *Store) GroupBySlug(ctx context.Context, slug string) (Group, error) {
	var g Group
	err := s.DB.QueryRowContext(ctx, `select id, slug, name, open from groups where slug = ?`, slug).
		Scan(&g.ID, &g.Slug, &g.Name, &g.Open)
	if errors.Is(err, sql.ErrNoRows) {
		return g, ErrNotFound
	}
	return g, err
}

// SetUserGroup moves someone to another group. Their own choices (open,
// private) were about the old one, so they go back to the new group's.
func (s *Store) SetUserGroup(ctx context.Context, userID, groupID int64) error {
	res, err := s.DB.ExecContext(ctx, `update users set group_id = ?, open = null, private = 0
		where id = ? and exists (select 1 from groups where id = ?)`, groupID, userID, groupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
