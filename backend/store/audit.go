package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

const (
	// requestTTL is how long the request log is kept.
	requestTTL = 30 * 24 * time.Hour
	// MaxRequests is the most requests kept, so a flood can't fill the disk.
	MaxRequests = 500_000
)

// Origin is where a request came from: its address, Cloudflare's guess at the
// place, and the browser as it names itself.
type Origin struct {
	IP        string
	Country   string
	Region    string
	City      string
	UserAgent string
}

// Request is one /api request in the audit log.
type Request struct {
	ID       int64
	At       time.Time // when it was answered
	UserID   int64     // 0 when signed out
	DeviceID int64     // 0 unless a frame asked
	Method   string
	Route    string
	Path     string
	Status   int
	Duration time.Duration
	Bytes    int
	Origin
}

// AddRequests logs a batch of requests in one transaction. A person or frame
// removed since the request is left out of its row rather than failing the
// batch; so is a newer one that was given the same id.
func (s *Store) AddRequests(ctx context.Context, rs []Request) error {
	if len(rs) == 0 {
		return nil
	}
	return s.Tx(ctx, func(tx *sql.Tx) error {
		st, err := tx.PrepareContext(ctx, `insert into requests
			(at, user_id, device_id, method, route, path, status, dur_ms, bytes, ip, country, region, city, user_agent)
			values (?1, (select id from users where id = ?2 and created_at <= ?1),
				(select id from devices where id = ?3 and created_at <= ?1),
				?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14)`)
		if err != nil {
			return err
		}
		defer st.Close()
		for _, r := range rs {
			if _, err := st.ExecContext(ctx, fmtTime(r.At), r.UserID, r.DeviceID, r.Method, r.Route, r.Path, r.Status,
				r.Duration.Milliseconds(), r.Bytes, r.IP, r.Country, r.Region, r.City, r.UserAgent); err != nil {
				return err
			}
		}
		return nil
	})
}

// TrimRequests keeps only the newest max requests.
func (s *Store) TrimRequests(ctx context.Context, max int) error {
	_, err := s.DB.ExecContext(ctx, `delete from requests where id <= (select id from requests order by id desc limit 1 offset ?)`, max)
	return err
}

// deleteOldAudit drops the audit log past its keeping.
func (s *Store) deleteOldAudit(ctx context.Context, now time.Time) error {
	if _, err := s.DB.ExecContext(ctx, `delete from requests where at <= ?`, fmtTime(now.Add(-requestTTL))); err != nil {
		return fmt.Errorf("requests: %w", err)
	}
	return nil
}
