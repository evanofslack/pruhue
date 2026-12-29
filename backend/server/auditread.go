package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
	"github.com/go-chi/chi/v5"
)

// The audit page's api, admins only. Reading it isn't recorded.

const (
	auditRoutes = "/api/v1/admin/audit"
	auditPage   = 50
	// visitGap is how long someone is idle before their next request is a new
	// visit; maxVisits is how many are listed.
	visitGap  = 30 * time.Minute
	maxVisits = 50
)

func (s *Server) mountAdminAudit(r chi.Router) {
	r.Get("/audit/people", s.getAuditPeople)
	r.Get("/audit/people/{id}", s.getAuditPerson)
	r.Get("/audit/events", s.getAuditEvents)
	r.Get("/audit/requests", s.getAuditRequests)
}

func placeOf(o store.Origin) AuditPlace {
	return AuditPlace{City: o.City, Region: o.Region, Country: o.Country}
}

func (s *Server) getAuditPeople(w http.ResponseWriter, r *http.Request) {
	seen, err := s.store.AuditSeen(r.Context(), s.now().Add(-7*24*time.Hour))
	if err != nil {
		s.internalError(w, err)
		return
	}
	usual, err := s.store.UsualPlaces(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := make([]AuditPerson, len(seen))
	for i, x := range seen {
		out[i] = AuditPerson{ID: x.User.ID, Name: x.User.Name, Group: x.User.Group, Place: placeOf(usual[x.User.ID]),
			Device: deviceName(x.UserAgent), Requests: x.Recent}
		if !x.At.IsZero() {
			out[i].LastSeen = &x.At
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getAuditPerson(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number")
		return
	}
	ctx := r.Context()
	u, err := s.store.UserByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no such person")
		return
	}
	var hits, frameHits []store.AuditHit
	var shared map[string][]store.User
	var frames []store.Device
	if err == nil {
		hits, err = s.store.UserHits(ctx, id)
	}
	if err == nil {
		frameHits, err = s.store.FrameHits(ctx, id)
	}
	if err == nil {
		shared, err = s.store.SharedIPs(ctx, id)
	}
	if err == nil {
		frames, err = s.store.UserDevices(ctx, id)
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := AuditPersonDetail{ID: u.ID, Name: u.Name, Group: u.Group, Requests: len(hits), Places: placesOf(hits),
		IPs: ipsOf(hits, shared), Devices: devicesOf(hits), Visits: visitsOf(hits), Frames: []AuditFrame{}}
	for _, d := range frames {
		var own []store.AuditHit
		for _, h := range frameHits {
			if h.DeviceID == d.ID {
				own = append(own, h)
			}
		}
		f := AuditFrame{ID: d.ID, Name: d.Name, Requests: len(own), IPs: ipsOf(own, shared)}
		if len(own) > 0 {
			f.LastSeen = &own[len(own)-1].At
		}
		out.Frames = append(out.Frames, f)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

// The rest work over someone's requests, oldest first. A day is a Boston
// night, turning over at 4am.

// visitsOf splits requests where nothing happened for visitGap, newest first.
func visitsOf(hits []store.AuditHit) []AuditVisit {
	out := []AuditVisit{}
	for _, h := range hits {
		if n := len(out); n == 0 || h.At.Sub(out[n-1].End) >= visitGap {
			out = append(out, AuditVisit{Start: h.At, Places: []AuditPlace{}, Devices: []string{}})
		}
		v := &out[len(out)-1]
		v.End = h.At
		v.Requests++
		if p := placeOf(h.Origin); p != (AuditPlace{}) && !slices.Contains(v.Places, p) {
			v.Places = append(v.Places, p)
		}
		if d := deviceName(h.UserAgent); d != "" && !slices.Contains(v.Devices, d) {
			v.Devices = append(v.Devices, d)
		}
	}
	slices.Reverse(out)
	return out[:min(len(out), maxVisits)]
}

// placesOf is where the requests came from, the most days first.
func placesOf(hits []store.AuditHit) []AuditPlaceUse {
	out := []AuditPlaceUse{}
	at := map[AuditPlace]int{}
	last := map[AuditPlace]schedule.Date{}
	for _, h := range hits {
		p := placeOf(h.Origin)
		if p == (AuditPlace{}) {
			continue
		}
		i, ok := at[p]
		if !ok {
			i = len(out)
			at[p] = i
			out = append(out, AuditPlaceUse{AuditPlace: p})
		}
		if day := schedule.Tonight(h.At); last[p] != day {
			last[p] = day
			out[i].Days++
		}
		out[i].Requests++
		out[i].LastSeen = h.At
	}
	slices.SortStableFunc(out, func(a, b AuditPlaceUse) int {
		if a.Days != b.Days {
			return b.Days - a.Days
		}
		return b.LastSeen.Compare(a.LastSeen)
	})
	return out
}

// ipsOf is the addresses the requests came from, the latest first, with who
// else used each.
func ipsOf(hits []store.AuditHit, shared map[string][]store.User) []AuditIP {
	out := []AuditIP{}
	at := map[string]int{}
	last := map[string]schedule.Date{}
	for _, h := range hits {
		if h.IP == "" {
			continue
		}
		i, ok := at[h.IP]
		if !ok {
			i = len(out)
			at[h.IP] = i
			x := AuditIP{IP: h.IP, FirstSeen: h.At, Others: []AuditName{}}
			for _, u := range shared[h.IP] {
				x.Others = append(x.Others, AuditName{ID: u.ID, Name: u.Name})
			}
			out = append(out, x)
		}
		if day := schedule.Tonight(h.At); last[h.IP] != day {
			last[h.IP] = day
			out[i].Days++
		}
		out[i].Requests++
		out[i].LastSeen, out[i].Place = h.At, placeOf(h.Origin)
	}
	slices.SortStableFunc(out, func(a, b AuditIP) int { return b.LastSeen.Compare(a.LastSeen) })
	return out
}

// devicesOf is the browsers the requests came from, the latest first.
func devicesOf(hits []store.AuditHit) []AuditDeviceUse {
	out := []AuditDeviceUse{}
	for _, h := range hits {
		name := deviceName(h.UserAgent)
		if name == "" {
			continue
		}
		i := slices.IndexFunc(out, func(d AuditDeviceUse) bool { return d.Device == name })
		if i < 0 {
			i = len(out)
			out = append(out, AuditDeviceUse{Device: name})
		}
		out[i].Requests++
		out[i].LastSeen = h.At
	}
	slices.SortStableFunc(out, func(a, b AuditDeviceUse) int { return b.LastSeen.Compare(a.LastSeen) })
	return out
}

// intQuery reads a whole number from the query string, 0 when it's not there.
// On false it has written the error.
func intQuery(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		writeError(w, http.StatusBadRequest, name+" must be a number")
		return 0, false
	}
	return n, true
}

func (s *Server) getAuditEvents(w http.ResponseWriter, r *http.Request) {
	user, ok := intQuery(w, r, "user")
	if !ok {
		return
	}
	before, ok := intQuery(w, r, "before")
	if !ok {
		return
	}
	xs, err := s.store.Events(r.Context(), store.EventFilter{UserID: user, Kind: r.URL.Query().Get("kind"), Before: before}, auditPage+1)
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := AuditEvents{Events: []AuditEvent{}, More: len(xs) > auditPage}
	for _, x := range xs[:min(len(xs), auditPage)] {
		e := AuditEvent{ID: x.ID, At: x.At, Kind: AuditKind(x.Kind), ActorID: x.ActorID, Actor: x.ActorName,
			SubjectID: x.SubjectID, Subject: x.SubjectName, IP: x.IP, Place: placeOf(x.Origin),
			Device: deviceName(x.UserAgent), UserAgent: x.UserAgent}
		if err := json.Unmarshal(x.Detail, &e.Detail); err != nil {
			s.internalError(w, err)
			return
		}
		out.Events = append(out.Events, e)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getAuditRequests(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.RequestFilter{IP: strings.TrimSpace(q.Get("ip")), Route: strings.TrimSpace(q.Get("route"))}
	var ok bool
	if f.UserID, ok = intQuery(w, r, "user"); !ok {
		return
	}
	if f.Before, ok = intQuery(w, r, "before"); !ok {
		return
	}
	if q.Get("status") == "error" {
		f.Errors = true
	} else if status, ok := intQuery(w, r, "status"); ok {
		f.Status = int(status)
	} else {
		return
	}
	xs, err := s.store.Requests(r.Context(), f, auditPage+1)
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := AuditRequests{Requests: []AuditRequest{}, More: len(xs) > auditPage}
	for _, x := range xs[:min(len(xs), auditPage)] {
		out.Requests = append(out.Requests, AuditRequest{ID: x.ID, At: x.At, UserID: x.UserID, User: x.User, DeviceID: x.DeviceID,
			Frame: x.Frame, Method: x.Method, Route: x.Route, Path: x.Path, Status: x.Status, DurMS: x.Duration.Milliseconds(),
			Bytes: x.Bytes, IP: x.IP, Place: placeOf(x.Origin), Device: deviceName(x.UserAgent), UserAgent: x.UserAgent})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}
