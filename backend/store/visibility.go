package store

import "fmt"

// Viewer is who's looking, for deciding whose sightings, notes, photos,
// reactions, replies, reports and games they see (plans/groups.md):
//
//  1. yourself, or you're an admin: always
//  2. a private person: never
//  3. your own group: always
//  4. another group: when you're both open
//
// Open is symmetric, so seeing is mutual except for private people, who see
// others without being seen.
type Viewer struct {
	ID    int64
	Group int64
	Open  bool
	Admin bool
}

// Anyone is the public api: nobody's group, open, so it sees exactly the
// people shown to the public.
var Anyone = Viewer{Open: true}

// Everyone sees everyone: for the admin pages and the server's own work.
var Everyone = Viewer{Admin: true}

// ViewerOf is a signed-in user as a viewer.
func ViewerOf(u User) Viewer {
	return Viewer{ID: u.ID, Group: u.GroupID, Open: u.Open, Admin: u.IsAdmin}
}

// CanSee is the rule for one person.
func (v Viewer) CanSee(u User) bool {
	switch {
	case v.Admin || (v.ID != 0 && v.ID == u.ID):
		return true
	case u.Private:
		return false
	case v.ID != 0 && u.GroupID == v.Group:
		return true
	default:
		return v.Open && u.Open
	}
}

// Sees is the rule as sql: true for the rows whose person (the users row
// aliased as alias) the viewer can see. The values are numbers the server
// already has, so they go in as literals and callers keep their own args.
func (v Viewer) Sees(alias string) string {
	if v.Admin {
		return "1"
	}
	cond := "0"
	if v.ID != 0 {
		cond = fmt.Sprintf("coalesce(%[1]s.group_id, 1) = %[2]d", alias, v.Group)
	}
	if v.Open {
		cond += fmt.Sprintf(` or coalesce(%[1]s.open,
			(select g.open from groups g where g.id = coalesce(%[1]s.group_id, 1))) = 1`, alias)
	}
	return fmt.Sprintf("(%[1]s.id = %[2]d or (%[1]s.private = 0 and (%[3]s)))", alias, v.ID, cond)
}

// CanSeePhotos is the rule for someone's photos: you see them, and they
// share their photos ("Include my photos") or you're both in their closed
// group (family's photos stay in the family). In an open group (public) a
// photo that isn't shared is only its owner's.
func (v Viewer) CanSeePhotos(u User) bool {
	if !v.CanSee(u) {
		return false
	}
	return v.Admin || (v.ID != 0 && v.ID == u.ID) || u.Photos ||
		(v.ID != 0 && u.GroupID == v.Group && !u.GroupOpen)
}

// SeesPhotos is CanSeePhotos as sql, for the person aliased as alias.
func (v Viewer) SeesPhotos(alias string) string {
	if v.Admin {
		return "1"
	}
	group := fmt.Sprintf("(select g.open from groups g where g.id = coalesce(%s.group_id, 1))", alias)
	cond := fmt.Sprintf("%[1]s.id = %[2]d or coalesce(%[1]s.photos, %[3]s) = 1", alias, v.ID, group)
	if v.ID != 0 {
		cond += fmt.Sprintf(" or (coalesce(%[1]s.group_id, 1) = %[2]d and %[3]s = 0)", alias, v.Group, group)
	}
	return fmt.Sprintf("(%s and (%s))", v.Sees(alias), cond)
}
