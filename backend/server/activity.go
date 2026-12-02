package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// Activity is the header's bell: reactions and replies on your sightings,
// replies after yours under someone else's, and replies that mention you,
// newest first. Unread is what came
// since you last opened it.

const activityLimit = 30

func (s *Server) mountActivity(r chi.Router) {
	r.Get("/me/activity", s.requireUser(s.getActivity))
	r.Post("/me/activity/seen", s.requireUser(s.postActivitySeen))
}

func (s *Server) getActivity(w http.ResponseWriter, r *http.Request) {
	me := userFrom(r.Context()).ID
	xs, err := s.store.Activities(r.Context(), viewerFrom(r.Context()), activityLimit)
	if err != nil {
		s.internalError(w, err)
		return
	}
	seen, err := s.store.ActivitySeen(r.Context(), me)
	if err != nil {
		s.internalError(w, err)
		return
	}
	var ids []int64
	for _, x := range xs {
		if x.CommentID != 0 {
			ids = append(ids, x.CommentID)
		}
	}
	mentions, err := s.store.CommentMentions(r.Context(), viewerFrom(r.Context()), ids)
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := ActivityResponse{Items: []ActivityItem{}}
	for _, x := range xs {
		names := map[int64]string{}
		for _, m := range mentions[x.CommentID] {
			names[m.ID] = m.Name
		}
		item := ActivityItem{Kind: x.Kind, Date: x.Date, OwnerID: x.OwnerID, OwnerName: x.OwnerName, ByID: x.ByID,
			ByName: x.ByName, Emoji: x.Emoji, Body: writeMentions(x.Body, names), At: x.At, Unread: x.At.After(seen)}
		if item.Unread {
			out.Unread++
		}
		out.Items = append(out.Items, item)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) postActivitySeen(w http.ResponseWriter, r *http.Request) {
	if err := s.store.MarkActivitySeen(r.Context(), userFrom(r.Context()).ID, s.now()); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
