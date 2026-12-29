package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/evanofslack/pruhue/metrics"
	"github.com/evanofslack/pruhue/store"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// The audit log (plans/audit.md): every /api request, with who asked and from
// where, for the admins. Requests are kept in memory for a few seconds and
// written together, since the store has one connection.

const (
	// auditBuffer is the most requests waiting to be written; past it they're
	// dropped (and counted), never held up.
	auditBuffer = 1000
	// auditBatch is how many waiting requests are written without waiting for
	// auditEvery.
	auditBatch   = 200
	auditEvery   = 5 * time.Second
	auditTimeout = 5 * time.Second

	maxUserAgentLen = 300
	maxPathLen      = 200
	maxPlaceLen     = 100

	// unmatchedRoute is a request no route took. Its path isn't kept: a
	// mistyped address can hold a token.
	unmatchedRoute = "(unmatched)"

	// statusGone is a request whose browser left before the answer (nginx's code
	// for it), since the 500 its cancelled queries end in isn't a fault.
	statusGone = 499
)

// recorder holds requests until they're written.
type recorder struct {
	store *store.Store
	batch chan struct{} // auditBatch requests are waiting
	quit  chan struct{}

	mu  sync.Mutex // guards buf
	buf []store.Request

	flushMu sync.Mutex // held while writing, so stop waits for a write in progress
}

func newRecorder(st *store.Store) *recorder {
	return &recorder{store: st, batch: make(chan struct{}, 1), quit: make(chan struct{})}
}

// add queues a request. It never blocks on the database.
func (a *recorder) add(r store.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.buf) >= auditBuffer {
		metrics.AuditDropped.Inc()
		return
	}
	a.buf = append(a.buf, r)
	if len(a.buf) >= auditBatch {
		select {
		case a.batch <- struct{}{}:
		default:
		}
	}
}

// start writes what's queued every few seconds, or sooner when a batch is ready.
func (a *recorder) start() {
	go func() {
		t := time.NewTicker(auditEvery)
		defer t.Stop()
		for {
			select {
			case <-a.quit:
				return
			case <-t.C:
			case <-a.batch:
			}
			a.flush()
		}
	}()
}

// stop writes what's left. Call it once, before the store closes.
func (a *recorder) stop() {
	close(a.quit)
	a.flush()
}

func (a *recorder) flush() {
	a.flushMu.Lock()
	defer a.flushMu.Unlock()
	a.mu.Lock()
	rs := a.buf
	a.buf = nil
	a.mu.Unlock()
	if len(rs) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), auditTimeout)
	defer cancel()
	if err := a.store.AddRequests(ctx, rs); err != nil {
		metrics.AuditDropped.Add(float64(len(rs)))
		slog.Error("write the request log", "requests", len(rs), "error", err)
	}
}

// --- what a request learns on its way in

type auditKey struct{}

// auditNote is filled in by the handlers deeper in, for record to read once
// they return.
type auditNote struct {
	userID    int64
	deviceID  int64
	unmatched bool
	returned  bool // the handler didn't panic
}

func noteFrom(ctx context.Context) *auditNote {
	if n, ok := ctx.Value(auditKey{}).(*auditNote); ok {
		return n
	}
	return &auditNote{} // not recorded
}

func noteUser(ctx context.Context, id int64)   { noteFrom(ctx).userID = id }
func noteDevice(ctx context.Context, id int64) { noteFrom(ctx).deviceID = id }
func noteUnmatched(ctx context.Context)        { noteFrom(ctx).unmatched = true }

// noteReturned goes inside Recoverer, so record can tell a panic's 500 from a
// handler's.
func noteReturned(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		noteFrom(r.Context()).returned = true
	})
}

// record logs each request through slog, and puts the /api ones in the audit
// log.
func (s *Server) record(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			next.ServeHTTP(w, r)
			return
		}
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := time.Now()
		note := &auditNote{}
		// deferred, so an aborted response (http.ErrAbortHandler, which Recoverer
		// passes on) is recorded too
		defer func() {
			dur := time.Since(start)
			slog.Debug("request", "method", r.Method, "path", r.URL.Path, "status", ww.Status(),
				"bytes", ww.BytesWritten(), "dur", dur)
			if !strings.HasPrefix(r.URL.Path, "/api/") {
				return
			}
			status := ww.Status()
			if status == 0 {
				status = http.StatusOK // what net/http sends for a handler that wrote nothing
			}
			if status == http.StatusInternalServerError && note.returned && r.Context().Err() != nil {
				status = statusGone
			}
			route, path := auditRoute(chi.RouteContext(r.Context()), note)
			if r.Method == http.MethodGet && strings.HasPrefix(route, auditRoutes+"/") {
				return // an admin reading the log would fill it
			}
			s.audit.add(store.Request{At: s.now(), UserID: note.userID, DeviceID: note.deviceID,
				Method: truncate(r.Method, 10), Route: route, Path: path, Status: status, Duration: dur,
				Bytes: ww.BytesWritten(), Origin: s.origin(r)})
		}()
		next.ServeHTTP(ww, r.WithContext(context.WithValue(r.Context(), auditKey{}, note)))
	})
}

// auditParams are the path parameters the log keeps. Any other stays as its
// name, like {token} (invites) and {code} (frames waiting to be claimed), so a
// new secret isn't kept by default.
var auditParams = []string{"id", "date", "user", "emoji", "sha", "file", "year", "round", "slot"}

var paramPattern = regexp.MustCompile(`\{(\w+)[^}]*\}`)

// auditRoute is the route that took a request and its path, rebuilt from the
// route so nothing outside auditParams gets in. A request turned away before
// its route was known (admins only, too many sign-ins) ends in /*.
func auditRoute(rctx *chi.Context, note *auditNote) (route, path string) {
	route = rctx.RoutePattern()
	if note.unmatched || !strings.HasPrefix(route, "/api/") {
		return unmatchedRoute, ""
	}
	path = paramPattern.ReplaceAllStringFunc(route, func(p string) string {
		name := paramPattern.FindStringSubmatch(p)[1]
		if !slices.Contains(auditParams, name) {
			return p
		}
		return rctx.URLParam(name)
	})
	return route, clip(path, maxPathLen)
}

// origin is where r came from. The place is Cloudflare's ("Add visitor location
// headers"), believed only behind the proxy, like the address.
func (s *Server) origin(r *http.Request) store.Origin {
	o := store.Origin{IP: clip(s.clientIP(r), maxPlaceLen), UserAgent: clip(r.UserAgent(), maxUserAgentLen)}
	if s.cfg.TrustProxy {
		place := func(h string) string { return clip(strings.TrimSpace(r.Header.Get(h)), maxPlaceLen) }
		o.Country, o.Region, o.City = place("CF-IPCountry"), place("CF-Region"), place("CF-IPCity")
		if o.Country == "XX" { // Cloudflare doesn't know
			o.Country = ""
		}
	}
	return o
}

// event logs something actor did, to or about subject (either can be nobody, the
// zero User). It's written straight away, even if the browser has gone, and a
// failure doesn't fail what was done.
func (s *Server) event(r *http.Request, kind AuditKind, actor, subject store.User, d AuditDetail) {
	detail, err := json.Marshal(d)
	if err == nil {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), auditTimeout)
		defer cancel()
		err = s.store.AddEvent(ctx, store.Event{At: s.now(), Kind: string(kind), ActorID: actor.ID, ActorName: actor.Name,
			SubjectID: subject.ID, SubjectName: subject.Name, Detail: detail, Origin: s.origin(r)})
	}
	if err != nil {
		slog.Error("write an audit event", "kind", kind, "error", err)
	}
}

// didTo is event by whoever is signed in.
func (s *Server) didTo(r *http.Request, kind AuditKind, subject store.User, d AuditDetail) {
	s.event(r, kind, *userFrom(r.Context()), subject, d)
}

// did is event by whoever is signed in, about nobody else.
func (s *Server) did(r *http.Request, kind AuditKind, d AuditDetail) {
	s.didTo(r, kind, store.User{}, d)
}

// ownerOf is a frame's owner, as an event's subject.
func ownerOf(d store.Device) store.User { return store.User{ID: d.UserID, Name: d.Owner} }

// clip is at most n characters of s, as valid utf-8.
func clip(s string, n int) string {
	return truncate(strings.ToValidUTF8(s, "\uFFFD"), n)
}
