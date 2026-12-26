package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/evanofslack/pruhue/store"
	"github.com/go-chi/chi/v5"
)

// Replies are comments under someone's sighting: flat, oldest first, members
// only, on any night the sighting exists. You can change or take back your
// own; an admin can take down any. They go when the sighting does.
//
// A reply can mention people as <@id>: someone the writer sees, who sees the
// writer and the sighting's owner (so they can read it), and not the writer.
// Any other tag is written out as @Name when the writer sees them, or
// dropped, never refused. 280 characters counts the reply as read, tags as
// @Name.

func (s *Server) mountComments(r chi.Router) {
	r.Post("/sightings/{date}/{user}/comments", s.requireUser(s.postComment))
	r.Put("/me/comments/{id}", s.requireUser(s.putComment))
	r.Delete("/me/comments/{id}", s.requireUser(s.deleteMyComment))
	r.Get("/people", s.requireUser(s.getPeople))
}

func (s *Server) mountAdminComments(r chi.Router) {
	r.Delete("/comments/{id}", s.adminDeleteComment)
}

func commentOf(x store.Comment, me int64) Comment {
	return Comment{ID: x.ID, UserID: x.ByID, Name: x.ByName, Body: x.Body, Mentions: personNames(x.Mentions),
		At: x.At, Edited: !x.EditedAt.IsZero(), Mine: x.ByID == me}
}

func personNames(xs []store.Mention) []PersonName {
	out := make([]PersonName, len(xs))
	for i, x := range xs {
		out[i] = PersonName{ID: x.ID, Name: x.Name}
	}
	return out
}

// mentionTag is a mention in a reply's body.
var mentionTag = regexp.MustCompile(`<@(\d+)>`)

// writeMentions spells out a body's tags as @Name, from names (@someone for
// anyone not in it).
func writeMentions(body string, names map[int64]string) string {
	return mentionTag.ReplaceAllStringFunc(body, func(tag string) string {
		id, _ := strconv.ParseInt(mentionTag.FindStringSubmatch(tag)[1], 10, 64)
		if name, ok := names[id]; ok {
			return "@" + name
		}
		return "@someone"
	})
}

// commentBody reads a reply's words for owner's sighting, checks who it
// mentions and how long it is, and gives back the body to keep and the
// people it mentions.
func (s *Server) commentBody(w http.ResponseWriter, r *http.Request, ownerID int64) (string, []int64, bool) {
	var req CommentRequest
	if !decode(w, r, &req) {
		return "", nil, false
	}
	// tags are longer than names only for short names; this just bounds the work
	if utf8.RuneCountInString(req.Body) > 4*maxNoteLen {
		writeError(w, http.StatusBadRequest, "keep it to 280 characters")
		return "", nil, false
	}
	body, mentions, read, err := s.checkMentions(r.Context(), userFrom(r.Context()), ownerID, req.Body)
	if err != nil {
		s.internalError(w, err)
		return "", nil, false
	}
	switch {
	case body == "":
		writeError(w, http.StatusBadRequest, "say something")
		return "", nil, false
	case utf8.RuneCountInString(read) > maxNoteLen:
		writeError(w, http.StatusBadRequest, "keep it to 280 characters")
		return "", nil, false
	}
	return body, mentions, true
}

// checkMentions keeps the tags in body that me may make on owner's
// sighting and writes out the rest. It gives back the body, trimmed, the
// people kept, and the body as it reads.
func (s *Server) checkMentions(ctx context.Context, me *store.User, ownerID int64, body string) (string, []int64, string, error) {
	var owner *store.User
	users := map[int64]*store.User{} // nil: no such person
	var kept []int64
	keep := map[int64]bool{}
	var err error
	body = mentionTag.ReplaceAllStringFunc(body, func(tag string) string {
		id, perr := strconv.ParseInt(mentionTag.FindStringSubmatch(tag)[1], 10, 64)
		if perr != nil || err != nil {
			return ""
		}
		if owner == nil {
			o, oerr := s.store.UserByID(ctx, ownerID)
			if oerr != nil {
				err = oerr
				return ""
			}
			owner = &o
		}
		u, seen := users[id]
		if !seen {
			x, uerr := s.store.UserByID(ctx, id)
			switch {
			case errors.Is(uerr, store.ErrNotFound):
			case uerr != nil:
				err = uerr
				return ""
			default:
				u = &x
			}
			users[id] = u
		}
		mine := store.ViewerOf(*me)
		if u == nil || !mine.CanSee(*u) {
			return ""
		}
		theirs := store.ViewerOf(*u)
		if u.ID == me.ID || !theirs.CanSee(*me) || !theirs.CanSee(*owner) {
			return "@" + u.Name
		}
		if !keep[id] {
			keep[id] = true
			kept = append(kept, id)
		}
		return tag
	})
	if err != nil {
		return "", nil, "", err
	}
	body = strings.TrimSpace(body)
	names := map[int64]string{}
	for _, id := range kept {
		names[id] = users[id].Name
	}
	return body, kept, writeMentions(body, names), nil
}

func (s *Server) getPeople(w http.ResponseWriter, r *http.Request) {
	out := People{People: []PersonName{}}
	if me := userFrom(r.Context()); !me.Private {
		xs, err := s.store.People(r.Context(), viewerFrom(r.Context()))
		if err != nil {
			s.internalError(w, err)
			return
		}
		out.People = personNames(xs)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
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
	body, mentions, ok := s.commentBody(w, r, k.UserID)
	if !ok {
		return
	}
	me := userFrom(r.Context())
	id, err := s.store.AddComment(r.Context(), k, me.ID, body, mentions, s.now())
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
	me := userFrom(r.Context()).ID
	x, err := s.store.CommentByID(r.Context(), store.Everyone, id)
	if errors.Is(err, store.ErrNotFound) || (err == nil && x.ByID != me) {
		writeError(w, http.StatusNotFound, "no such reply of yours")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	body, mentions, ok := s.commentBody(w, r, x.UserID)
	if !ok {
		return
	}
	err = s.store.EditComment(r.Context(), id, me, body, mentions, s.now())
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
	x, err := s.store.CommentByID(r.Context(), viewerFrom(r.Context()), id)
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
	c, err := s.store.CommentByID(r.Context(), store.Everyone, id)
	if err == nil {
		err = s.store.DeleteComment(r.Context(), id, byID)
	}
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
		s.didTo(r, AuditReplyRemoved, store.User{ID: c.ByID, Name: c.ByName}, AuditDetail{Date: c.Date})
	}
	w.WriteHeader(http.StatusNoContent)
}
