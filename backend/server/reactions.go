package server

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
	"github.com/go-chi/chi/v5"
)

// Reactions are emoji on someone's sighting, from a small fixed set: the
// crown's colors as blocks, and a few for the night. Members only, on any
// night that has the sighting; they go when it does.

// reactionKinds is the set, in the picker's order: every crown color (a
// color's key is "c:" and its palette key; the web draws it as a swatch),
// then the emoji.
var reactionKinds = append(colorReactions(), []ReactionKind{
	{Key: "sparkles", Emoji: "✨", Name: "Sparkles"},
	{Key: "heart_eyes", Emoji: "😍", Name: "Love it"},
	{Key: "star_struck", Emoji: "🤩", Name: "Wow"},
	{Key: "wow", Emoji: "😮", Name: "Whoa"},
	{Key: "eyes", Emoji: "👀", Name: "Saw it too"},
	{Key: "heart", Emoji: "❤️", Name: "Heart"},
	{Key: "fire", Emoji: "🔥", Name: "Fire"},
	{Key: "clap", Emoji: "👏", Name: "Clap"},
	{Key: "party", Emoji: "🎉", Name: "Party"},
	{Key: "moon", Emoji: "🌙", Name: "Moon"},
	{Key: "night", Emoji: "🌃", Name: "Night city"},
	{Key: "glow", Emoji: "🌟", Name: "Glowing"},
	{Key: "camera", Emoji: "📸", Name: "Picture"},
	{Key: "tree", Emoji: "🎄", Name: "Tree"},
}...)

// spectrum is the order the colors sit in the picker.
var spectrum = []schedule.ColorKey{
	schedule.Red, schedule.Maroon, schedule.Orange, schedule.Gold, schedule.Yellow, schedule.Green, schedule.Teal,
	schedule.Blue, schedule.Purple, schedule.Pink, schedule.White, schedule.Silver, schedule.Black, schedule.Rainbow,
}

// colorReactions is a reaction for every palette color, spectrum first, then
// any color the spectrum doesn't place yet.
func colorReactions() []ReactionKind {
	colors := schedule.Palette()
	slices.SortStableFunc(colors, func(a, b schedule.Color) int {
		ia, ib := slices.Index(spectrum, a.Key), slices.Index(spectrum, b.Key)
		if ia < 0 {
			ia = len(spectrum)
		}
		if ib < 0 {
			ib = len(spectrum)
		}
		return ia - ib
	})
	out := make([]ReactionKind, len(colors))
	for i, c := range colors {
		out[i] = ReactionKind{Key: "c:" + string(c.Key), Color: c.Key, Name: c.Label}
	}
	return out
}

func isReaction(key string) bool {
	for _, k := range reactionKinds {
		if k.Key == key {
			return true
		}
	}
	return false
}

func (s *Server) mountReactions(r chi.Router) {
	r.Get("/reactions", s.requireUser(s.getReactionKinds))
	r.Put("/sightings/{date}/{user}/reactions/{emoji}", s.requireUser(s.putReaction))
	r.Delete("/sightings/{date}/{user}/reactions/{emoji}", s.requireUser(s.deleteReaction))
}

func (s *Server) getReactionKinds(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, ReactionKinds{Kinds: reactionKinds})
}

// sightingParam reads {date} and {user}, answering 404 when there's no such
// sighting.
//
// To add to a sighting (write) you and its owner must see each other: one
// you can't see is 404, and you can't add to one whose owner can't see you
// (you're private), or they'd never see it.
func (s *Server) sightingParam(w http.ResponseWriter, r *http.Request, write bool) (store.SightingKey, bool) {
	d, ok := dateParam(w, r)
	if !ok {
		return store.SightingKey{}, false
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "user"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "user must be a number")
		return store.SightingKey{}, false
	}
	k := store.SightingKey{UserID: id, Date: d}
	has, err := s.store.HasSighting(r.Context(), k)
	if err != nil {
		s.internalError(w, err)
		return k, false
	}
	if !has {
		writeError(w, http.StatusNotFound, "no such sighting")
		return k, false
	}
	if write {
		owner, err := s.store.UserByID(r.Context(), id)
		if err != nil {
			s.internalError(w, err)
			return k, false
		}
		if !viewerFrom(r.Context()).CanSee(owner) {
			writeError(w, http.StatusNotFound, "no such sighting")
			return k, false
		}
		if !store.ViewerOf(owner).CanSee(*userFrom(r.Context())) {
			writeError(w, http.StatusForbidden, "you're private, so others can't see you react or reply")
			return k, false
		}
	}
	return k, true
}

func (s *Server) putReaction(w http.ResponseWriter, r *http.Request) {
	s.changeReaction(w, r, true)
}

func (s *Server) deleteReaction(w http.ResponseWriter, r *http.Request) {
	s.changeReaction(w, r, false)
}

// changeReaction puts on or takes back an emoji and answers with the
// sighting's reactions as they are now.
func (s *Server) changeReaction(w http.ResponseWriter, r *http.Request, on bool) {
	emoji, err := url.PathUnescape(chi.URLParam(r, "emoji"))
	if err != nil || !isReaction(emoji) {
		writeError(w, http.StatusBadRequest, "not one of the reactions")
		return
	}
	k, ok := s.sightingParam(w, r, on)
	if !ok {
		return
	}
	me := userFrom(r.Context()).ID
	if on {
		err = s.store.React(r.Context(), k, me, emoji, s.now())
	} else {
		err = s.store.Unreact(r.Context(), k, me, emoji)
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	all, err := s.store.Reactions(r.Context(), viewerFrom(r.Context()), []store.SightingKey{k})
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, SightingReactions{Reactions: reactionCounts(all[k], me)})
}

// reactionCounts sums a sighting's reactions by emoji, in the order each
// emoji first came.
func reactionCounts(xs []store.Reaction, me int64) []ReactionCount {
	out := []ReactionCount{}
	at := map[string]int{}
	for _, x := range xs {
		i, ok := at[x.Emoji]
		if !ok {
			i = len(out)
			at[x.Emoji] = i
			out = append(out, ReactionCount{Emoji: x.Emoji, Names: []string{}})
		}
		out[i].Count++
		out[i].Names = append(out[i].Names, x.ByName)
		if x.ByID == me {
			out[i].Mine = true
		}
	}
	return out
}

// addSocial fills in the sightings' reactions and replies.
func (s *Server) addSocial(ctx context.Context, me int64, xs ...*Sighting) error {
	keys := make([]store.SightingKey, len(xs))
	for i, x := range xs {
		keys[i] = store.SightingKey{UserID: x.UserID, Date: x.Date}
	}
	reactions, err := s.store.Reactions(ctx, viewerFrom(ctx), keys)
	if err != nil {
		return err
	}
	comments, err := s.store.Comments(ctx, viewerFrom(ctx), keys)
	if err != nil {
		return err
	}
	for i, x := range xs {
		x.Reactions = reactionCounts(reactions[keys[i]], me)
		x.Comments = []Comment{}
		for _, c := range comments[keys[i]] {
			x.Comments = append(x.Comments, commentOf(c, me))
		}
	}
	return nil
}
