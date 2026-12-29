package store

import (
	"context"
	"strings"
	"time"
)

// AuditSeen is someone's latest request and how many they made lately.
type AuditSeen struct {
	User   User
	At     time.Time // zero with no request kept
	Recent int
	Origin // of the latest
}

// AuditSeen lists everyone, whoever was here last first, counting requests
// from since on.
func (s *Store) AuditSeen(ctx context.Context, since time.Time) ([]AuditSeen, error) {
	users, err := s.Users(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `select r.user_id, r.at, l.recent, r.ip, r.country, r.region, r.city, r.user_agent
		from (select max(id) as id, sum(at >= ?) as recent from requests where user_id is not null group by user_id) l
		join requests r on r.id = l.id order by r.id desc`, fmtTime(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := map[int64]User{}
	for _, u := range users {
		byID[u.ID] = u
	}
	var out []AuditSeen
	for rows.Next() {
		var x AuditSeen
		var id int64
		var at string
		if err := rows.Scan(&id, &at, &x.Recent, &x.IP, &x.Country, &x.Region, &x.City, &x.UserAgent); err != nil {
			return nil, err
		}
		u, ok := byID[id]
		if !ok { // removed between the two queries
			continue
		}
		delete(byID, id)
		x.User, x.At = u, parseTime(at)
		out = append(out, x)
	}
	for _, u := range users {
		if _, ok := byID[u.ID]; ok {
			out = append(out, AuditSeen{User: u})
		}
	}
	return out, rows.Err()
}

// UsualPlaces is where each person was on the most days (the latest, when two
// tie), by user id. Only the place is filled in. A day turns over at 4am
// Eastern standard time, near enough to a night here.
func (s *Store) UsualPlaces(ctx context.Context) (map[int64]Origin, error) {
	rows, err := s.DB.QueryContext(ctx, `select user_id, country, region, city from requests
		where user_id is not null and country || region || city <> ''
		group by user_id, country, region, city
		order by user_id, count(distinct date(at, '-9 hours')) desc, max(id) desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]Origin{}
	for rows.Next() {
		var id int64
		var o Origin
		if err := rows.Scan(&id, &o.Country, &o.Region, &o.City); err != nil {
			return nil, err
		}
		if _, ok := out[id]; !ok {
			out[id] = o
		}
	}
	return out, rows.Err()
}

// AuditHit is a request without what it asked for: just when and from where.
type AuditHit struct {
	DeviceID int64 // 0 unless a frame's
	At       time.Time
	Origin
}

// UserHits is every kept request by someone, oldest first.
func (s *Store) UserHits(ctx context.Context, userID int64) ([]AuditHit, error) {
	return s.hits(ctx, `select 0, at, ip, country, region, city, user_agent from requests where user_id = ? order by id`, userID)
}

// FrameHits is every kept request by someone's frames since they claimed each,
// so a frame that moved doesn't bring its last home along.
func (s *Store) FrameHits(ctx context.Context, userID int64) ([]AuditHit, error) {
	return s.hits(ctx, `select r.device_id, r.at, r.ip, r.country, r.region, r.city, r.user_agent
		from requests r join devices d on d.id = r.device_id
		where d.user_id = ? and r.at >= d.claimed_at order by r.id`, userID)
}

func (s *Store) hits(ctx context.Context, query string, args ...any) ([]AuditHit, error) {
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditHit
	for rows.Next() {
		var h AuditHit
		var at string
		if err := rows.Scan(&h.DeviceID, &at, &h.IP, &h.Country, &h.Region, &h.City, &h.UserAgent); err != nil {
			return nil, err
		}
		h.At = parseTime(at)
		out = append(out, h)
	}
	return out, rows.Err()
}

// SharedIPs is who else used the addresses someone or their frames did, by
// address.
func (s *Store) SharedIPs(ctx context.Context, userID int64) (map[string][]User, error) {
	rows, err := s.DB.QueryContext(ctx, `select distinct r.ip, u.id, u.name from requests r join users u on u.id = r.user_id
		where u.id <> ?1 and r.ip <> '' and r.ip in (
			select ip from requests where user_id = ?1
			union select f.ip from requests f join devices d on d.id = f.device_id where d.user_id = ?1 and f.at >= d.claimed_at)
		order by u.name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]User{}
	for rows.Next() {
		var ip string
		var u User
		if err := rows.Scan(&ip, &u.ID, &u.Name); err != nil {
			return nil, err
		}
		out[ip] = append(out[ip], u)
	}
	return out, rows.Err()
}

// EventFilter picks events; a zero field is any.
type EventFilter struct {
	UserID int64 // by them or about them
	Kind   string
	Before int64 // older than this id
}

// Events lists events newest first, at most limit.
func (s *Store) Events(ctx context.Context, f EventFilter, limit int) ([]Event, error) {
	var w filter
	if f.UserID != 0 {
		w.add(`(actor_id = ? or subject_id = ?)`, f.UserID, f.UserID)
	}
	if f.Kind != "" {
		w.add(`kind = ?`, f.Kind)
	}
	if f.Before != 0 {
		w.add(`id < ?`, f.Before)
	}
	rows, err := s.DB.QueryContext(ctx, `select id, at, kind, coalesce(actor_id, 0), actor_name, coalesce(subject_id, 0), subject_name,
		detail, ip, country, region, city, user_agent from audit_events`+w.where()+` order by id desc limit ?`, append(w.args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		var at string
		if err := rows.Scan(&e.ID, &at, &e.Kind, &e.ActorID, &e.ActorName, &e.SubjectID, &e.SubjectName,
			&e.Detail, &e.IP, &e.Country, &e.Region, &e.City, &e.UserAgent); err != nil {
			return nil, err
		}
		e.At = parseTime(at)
		out = append(out, e)
	}
	return out, rows.Err()
}

// RequestFilter picks requests; a zero field is any.
type RequestFilter struct {
	UserID int64
	IP     string
	Route  string
	Status int
	Errors bool  // 400 and up
	Before int64 // older than this id
}

// RequestRow is a request with the names of who made it.
type RequestRow struct {
	Request
	User  string
	Frame string
}

// Requests lists requests newest first, at most limit.
func (s *Store) Requests(ctx context.Context, f RequestFilter, limit int) ([]RequestRow, error) {
	var w filter
	if f.UserID != 0 {
		w.add(`r.user_id = ?`, f.UserID)
	}
	if f.IP != "" {
		w.add(`r.ip = ?`, f.IP)
	}
	if f.Route != "" {
		w.add(`r.route = ?`, f.Route)
	}
	if f.Status != 0 {
		w.add(`r.status = ?`, f.Status)
	}
	if f.Errors {
		w.add(`r.status >= 400 and r.status <> 499`) // 499: the browser left
	}
	if f.Before != 0 {
		w.add(`r.id < ?`, f.Before)
	}
	rows, err := s.DB.QueryContext(ctx, `select r.id, r.at, coalesce(r.user_id, 0), coalesce(u.name, ''), coalesce(r.device_id, 0),
		coalesce(d.name, ''), r.method, r.route, r.path, r.status, r.dur_ms, r.bytes, r.ip, r.country, r.region, r.city, r.user_agent
		from requests r left join users u on u.id = r.user_id left join devices d on d.id = r.device_id`+
		w.where()+` order by r.id desc limit ?`, append(w.args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RequestRow
	for rows.Next() {
		var r RequestRow
		var at string
		var ms int64
		if err := rows.Scan(&r.ID, &at, &r.UserID, &r.User, &r.DeviceID, &r.Frame, &r.Method, &r.Route, &r.Path, &r.Status,
			&ms, &r.Bytes, &r.IP, &r.Country, &r.Region, &r.City, &r.UserAgent); err != nil {
			return nil, err
		}
		r.At, r.Duration = parseTime(at), time.Duration(ms)*time.Millisecond
		out = append(out, r)
	}
	return out, rows.Err()
}

// filter builds a where clause.
type filter struct {
	conds []string
	args  []any
}

func (f *filter) add(cond string, args ...any) {
	f.conds = append(f.conds, cond)
	f.args = append(f.args, args...)
}

func (f *filter) where() string {
	if len(f.conds) == 0 {
		return ""
	}
	return ` where ` + strings.Join(f.conds, ` and `)
}
