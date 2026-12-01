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

// Replies are comments under someone's sighting: flat, oldest first, members
// only, on any night the sighting exists. You can change or take back your
// own; an admin can take down any. They go when the sighting does.

func (s *Server) mountComments(r chi.Router) {
	r.Post("/sightings/{date}/{user}/comments", s.requireUser(s.postComment))
	r.Put("/me/comments/{id}", s.requireUser(s.putComment))
	r.Delete("/me/comments/{id}", s.requireUser(s.deleteMyComment))
}

func (s *Server) mountAdminComments(r chi.Router) {
	r.Delete("/comments/{id}", s.adminDeleteComment)
}

func commentOf(x store.Comment, me int64) Comment {
	return Comment{ID: x.ID, UserID: x.ByID, Name: x.ByName, Body: x.Body, At: x.At, Edited: !x.EditedAt.IsZero(),
		Mine: x.ByID == me}
}

// commentBody reads and checks a reply's words.
func commentBody(w http.ResponseWriter, r *http.Request) (string, bool) {
	var req CommentRequest
	if !decode(w, r, &req) {
		return "", false
	}
	body := strings.TrimSpace(req.Body)
	switch {
	case body == "":
		writeError(w, http.StatusBadRequest, "say something")
		return "", false
	case utf8.RuneCountInString(body) > maxNoteLen:
		writeError(w, http.StatusBadRequest, "keep it to 280 characters")
		return "", false
	}
	return body, true
}

func commentID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "no such reply")
		return 0, false
	}
	return id, true
}

func (s *Server) postComment(w http.ResponseWriter, r *http.Request) {
	k, ok := s.sightingParam(w, r, true)
	if !ok {
		return
	}
	body, ok := commentBody(w, r)
	if !ok {
		return
	}
	me := userFrom(r.Context())
	id, err := s.store.AddComment(r.Context(), k, me.ID, body, s.now())
	if err != nil {
		s.internalError(w, err)
		return
	}
	slog.Info("reply", "user", me.ID, "to", k.UserID, "date", k.Date)
	s.answerComment(w, r, id, http.StatusCreated)
}

func (s *Server) putComment(w http.ResponseWriter, r *http.Request) {
	id, ok := commentID(w, r)
	if !ok {
		return
	}
	body, ok := commentBody(w, r)
	if !ok {
		return
	}
	err := s.store.EditComment(r.Context(), id, userFrom(r.Context()).ID, body, s.now())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no such reply of yours")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.answerComment(w, r, id, http.StatusOK)
}

func (s *Server) answerComment(w http.ResponseWriter, r *http.Request, id int64, status int) {
	x, err := s.store.CommentByID(r.Context(), id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, status, commentOf(x, userFrom(r.Context()).ID))
}

func (s *Server) deleteMyComment(w http.ResponseWriter, r *http.Request) {
	s.removeComment(w, r, userFrom(r.Context()).ID)
}

func (s *Server) adminDeleteComment(w http.ResponseWriter, r *http.Request) {
	s.removeComment(w, r, 0)
}

// removeComment takes a reply down: byID's own, or any (0, an admin).
func (s *Server) removeComment(w http.ResponseWriter, r *http.Request, byID int64) {
	id, ok := commentID(w, r)
	if !ok {
		return
	}
	err := s.store.DeleteComment(r.Context(), id, byID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no such reply")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	if byID == 0 {
		slog.Info("reply taken down", "id", id, "by", userFrom(r.Context()).ID)
	}
	w.WriteHeader(http.StatusNoContent)
}
