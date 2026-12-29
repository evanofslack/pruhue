package server

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/evanofslack/pruhue/store"
	"github.com/go-chi/chi/v5"
)

// Your name and your ideas: a member can change the name everyone sees, and
// send ideas for the site, which the admins read in /admin.

const maxFeedbackLen = 2000

func (s *Server) mountProfile(r chi.Router) {
	r.Put("/me/name", s.requireUser(s.putName))
	r.Put("/me/visibility", s.requireUser(s.putVisibility))
	r.Post("/me/feedback", s.requireUser(s.postFeedback))
}

func (s *Server) mountAdminFeedback(r chi.Router) {
	r.Get("/feedback", s.getFeedback)
	r.Put("/feedback/{id}", s.putFeedbackDone)
	r.Delete("/feedback/{id}", s.deleteFeedback)
}

func (s *Server) putName(w http.ResponseWriter, r *http.Request) {
	var req RenameRequest
	if !decode(w, r, &req) {
		return
	}
	name, ok := cleanName(req.Name)
	if !ok {
		writeError(w, http.StatusBadRequest, "a name is 1 to 40 characters")
		return
	}
	me := userFrom(r.Context())
	err := s.store.RenameUser(r.Context(), me.ID, name)
	if errors.Is(err, store.ErrNameTaken) {
		writeError(w, http.StatusConflict, "someone already has that name")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	slog.Info("renamed", "user", me.ID, "from", me.Name, "to", name)
	s.did(r, AuditRenamed, AuditDetail{Name: name})
	u := *me
	u.Name = name
	writeJSON(w, http.StatusOK, meOf(u))
}

// putVisibility changes who sees you: a closed group's people can open up,
// an open group's can go private.
func (s *Server) putVisibility(w http.ResponseWriter, r *http.Request) {
	var req VisibilityRequest
	if !decode(w, r, &req) {
		return
	}
	u, ok := s.setVisibility(w, r, *userFrom(r.Context()), req)
	if !ok {
		return
	}
	s.did(r, AuditVisibility, AuditDetail{Open: req.Open, Private: req.Private, Photos: req.Photos})
	writeJSON(w, http.StatusOK, meOf(u))
}

// putUserVisibility is an admin changing someone else's choices, the same
// switches they'd find in /settings.
func (s *Server) putUserVisibility(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number")
		return
	}
	var req VisibilityRequest
	if !decode(w, r, &req) {
		return
	}
	u, err := s.store.UserByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no such person")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	if _, ok := s.setVisibility(w, r, u, req); !ok {
		return
	}
	slog.Info("visibility set by an admin", "admin", userFrom(r.Context()).ID, "user", id)
	s.didTo(r, AuditVisibilitySet, u, AuditDetail{Open: req.Open, Private: req.Private, Photos: req.Photos})
	w.WriteHeader(http.StatusNoContent)
}

// setVisibility applies req to u, refusing a choice u's group doesn't offer
// (Open is a closed group's, Private an open group's), and returns u as they
// now are. On false it has written the error.
func (s *Server) setVisibility(w http.ResponseWriter, r *http.Request, u store.User, req VisibilityRequest) (store.User, bool) {
	if (req.Open != nil && u.GroupOpen) || (req.Private != nil && !u.GroupOpen) {
		writeError(w, http.StatusBadRequest, "that isn't a choice in their group")
		return u, false
	}
	var err error
	if req.Open != nil {
		err = s.store.SetOpen(r.Context(), u.ID, *req.Open)
	}
	if req.Private != nil && err == nil {
		err = s.store.SetPrivate(r.Context(), u.ID, *req.Private)
	}
	if req.Photos != nil && err == nil {
		err = s.store.SetPhotos(r.Context(), u.ID, *req.Photos)
	}
	if err == nil {
		u, err = s.store.UserByID(r.Context(), u.ID)
	}
	if err != nil {
		s.internalError(w, err)
		return u, false
	}
	slog.Info("visibility", "user", u.ID, "group", u.Group, "open", u.Open, "private", u.Private, "photos", u.Photos)
	return u, true
}

func (s *Server) postFeedback(w http.ResponseWriter, r *http.Request) {
	var req FeedbackRequest
	if !decode(w, r, &req) {
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		writeError(w, http.StatusBadRequest, "write your idea first")
		return
	}
	if utf8.RuneCountInString(text) > maxFeedbackLen {
		writeError(w, http.StatusBadRequest, "keep it to 2000 characters")
		return
	}
	me := userFrom(r.Context())
	if _, err := s.store.AddFeedback(r.Context(), me.ID, text, s.now()); err != nil {
		s.internalError(w, err)
		return
	}
	slog.Info("feedback", "user", me.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getFeedback(w http.ResponseWriter, r *http.Request) {
	xs, err := s.store.AllFeedback(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := make([]FeedbackInfo, 0, len(xs))
	for _, f := range xs {
		out = append(out, FeedbackInfo{ID: f.ID, Name: f.Name, Text: f.Body, CreatedAt: f.CreatedAt, Done: !f.DoneAt.IsZero()})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

func feedbackID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad id")
		return 0, false
	}
	return id, true
}

func (s *Server) putFeedbackDone(w http.ResponseWriter, r *http.Request) {
	id, ok := feedbackID(w, r)
	if !ok {
		return
	}
	var req FeedbackDone
	if !decode(w, r, &req) {
		return
	}
	s.changeFeedback(w, r, id, AuditFeedbackDone, AuditDetail{Done: &req.Done}, func() error {
		return s.store.SetFeedbackDone(r.Context(), id, req.Done, s.now())
	})
}

func (s *Server) deleteFeedback(w http.ResponseWriter, r *http.Request) {
	id, ok := feedbackID(w, r)
	if !ok {
		return
	}
	s.changeFeedback(w, r, id, AuditFeedbackDeleted, AuditDetail{}, func() error {
		return s.store.DeleteFeedback(r.Context(), id)
	})
}

// changeFeedback makes an admin's change to an idea, and logs it with whose
// idea it was.
func (s *Server) changeFeedback(w http.ResponseWriter, r *http.Request, id int64, kind AuditKind, d AuditDetail, change func() error) {
	by, err := s.store.FeedbackAuthor(r.Context(), id)
	if err == nil {
		err = change()
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "no such idea")
	case err != nil:
		s.internalError(w, err)
	default:
		s.didTo(r, kind, by, d)
		w.WriteHeader(http.StatusNoContent)
	}
}
