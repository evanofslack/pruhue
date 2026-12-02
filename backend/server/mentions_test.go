package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/evanofslack/pruhue/store"
)

// TestMentions: a reply tags people as <@id>; only someone the writer sees,
// who sees the writer and the sighting, is mentioned, and they hear of it in
// the bell once.
func TestMentions(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	const night = "2026-12-10"
	momU, mom := person(t, s, "Mom", false)
	evanU, evan := person(t, s, "Evan", false)
	dadU, dad := person(t, s, "Dad", false)
	annU, ann := personIn(t, s, "Ann", false, store.GroupPublic)
	call(t, s, "PUT", "/api/v1/me/sightings/"+night, `{}`, mom)
	on := fmt.Sprintf("/api/v1/sightings/%s/%d/comments", night, momU.ID)
	tag := func(u store.User) string { return fmt.Sprintf("<@%d>", u.ID) }
	bell := func(token string) []ActivityItem {
		return decodeAs[ActivityResponse](t, call(t, s, "GET", "/api/v1/me/activity", "", token).Body.Bytes()).Items
	}
	reply := func(token, body string) Comment {
		t.Helper()
		rec := call(t, s, "POST", on, fmt.Sprintf(`{"body":%q}`, body), token)
		if rec.Code != http.StatusCreated {
			t.Fatalf("reply %q = %d %s", body, rec.Code, rec.Body)
		}
		return decodeAs[Comment](t, rec.Body.Bytes())
	}

	// Dad is kept; Ann (another group), nobody (999) and Evan himself aren't
	c := reply(evan, "look "+tag(dadU)+" "+tag(annU)+" <@999> "+tag(evanU)+" "+tag(dadU))
	if want := "look " + tag(dadU) + "   @Evan " + tag(dadU); c.Body != want {
		t.Errorf("body = %q, want %q", c.Body, want)
	}
	if len(c.Mentions) != 1 || c.Mentions[0] != (PersonName{ID: dadU.ID, Name: "Dad"}) {
		t.Errorf("mentions = %+v", c.Mentions)
	}
	items := bell(dad)
	if len(items) != 1 || items[0].Kind != store.ActivityMention || items[0].ByName != "Evan" ||
		items[0].Body != "look @Dad   @Evan @Dad" || items[0].OwnerID != momU.ID || !items[0].Unread {
		t.Errorf("Dad's bell = %+v", items)
	}
	if items := bell(mom); len(items) != 1 || items[0].Kind != store.ActivityReply || items[0].Body != "look @Dad   @Evan @Dad" {
		t.Errorf("Mom's bell = %+v", items)
	}
	if len(bell(ann)) != 0 {
		t.Error("Ann hears of a reply she can't see")
	}

	// mentioning the owner, or someone in the thread, is one item, a mention
	call(t, s, "POST", on, `{"body":"me too"}`, dad)
	reply(evan, "thanks "+tag(momU)+" and "+tag(dadU))
	for who, want := range map[string][3]int{"Mom": {1, 2, 0}, "Dad": {2, 0, 0}} {
		token := map[string]string{"Mom": mom, "Dad": dad}[who]
		xs := bell(token)
		got := [3]int{countKind(xs, store.ActivityMention), countKind(xs, store.ActivityReply), countKind(xs, store.ActivityThreadReply)}
		if got != want {
			t.Errorf("%s's bell (mention, reply, thread) = %v, want %v", who, got, want)
		}
	}

	// a tag counts as the name it reads as, not as the tag
	long := strings.Repeat("a", 280-len("@Dad"))
	if rec := call(t, s, "POST", on, fmt.Sprintf(`{"body":"%s%s"}`, long, tag(dadU)), evan); rec.Code != http.StatusCreated {
		t.Errorf("280 as read = %d", rec.Code)
	}
	if rec := call(t, s, "POST", on, fmt.Sprintf(`{"body":"%sa%s"}`, long, tag(dadU)), evan); rec.Code != http.StatusBadRequest {
		t.Errorf("281 as read = %d", rec.Code)
	}
	if rec := call(t, s, "POST", on, fmt.Sprintf(`{"body":"%s"}`, tag(annU)), evan); rec.Code != http.StatusBadRequest {
		t.Errorf("only a dropped tag = %d", rec.Code)
	}

	// editing rewrites who's mentioned; the bell follows
	edit := fmt.Sprintf("/api/v1/me/comments/%d", c.ID)
	if rec := call(t, s, "PUT", edit, `{"body":"hi `+tag(dadU)+`"}`, dad); rec.Code != http.StatusNotFound {
		t.Errorf("editing someone else's = %d", rec.Code)
	}
	rec := call(t, s, "PUT", edit, `{"body":"look at it"}`, evan)
	if e := decodeAs[Comment](t, rec.Body.Bytes()); rec.Code != 200 || len(e.Mentions) != 0 {
		t.Errorf("edit = %d %+v", rec.Code, e)
	}
	if n := countKind(bell(dad), store.ActivityMention); n != 2 {
		t.Errorf("Dad's mentions after the edit = %d", n)
	}
	rec = call(t, s, "PUT", edit, `{"body":"look `+tag(dadU)+`"}`, evan)
	if e := decodeAs[Comment](t, rec.Body.Bytes()); rec.Code != 200 || len(e.Mentions) != 1 {
		t.Errorf("edit back = %d %+v", rec.Code, e)
	}

	// Dad goes private: nobody else sees his name in a tag, and he can't be tagged
	if err := s.store.SetPrivate(ctx, dadU.ID, true); err != nil {
		t.Fatal(err)
	}
	for _, x := range decodeAs[NightSightings](t, call(t, s, "GET", "/api/v1/sightings/"+night, "", mom).Body.Bytes()).Sightings[0].Comments {
		for _, m := range x.Mentions {
			if m.ID == dadU.ID {
				t.Errorf("Mom sees Dad in %q", x.Body)
			}
		}
	}
	for _, x := range bell(mom) {
		if strings.Contains(x.Body, "Dad") {
			t.Errorf("Mom's bell names Dad: %q", x.Body)
		}
	}
	if c := reply(evan, "hey "+tag(dadU)); c.Body != "hey" || len(c.Mentions) != 0 {
		t.Errorf("tagging a private person = %+v", c)
	}

	// Ann's in the public; Evan joins it too. Ann doesn't see Mom, so tagging
	// her on Mom's night is just her name
	if err := s.store.SetOpen(ctx, evanU.ID, true); err != nil {
		t.Fatal(err)
	}
	if c := reply(evan, "hey "+tag(annU)); c.Body != "hey @Ann" || len(c.Mentions) != 0 {
		t.Errorf("tagging someone who can't see the night = %+v", c)
	}

	// mentions go with the reply, the sighting and the person
	mentions := func() (n int) {
		s.store.DB.QueryRowContext(ctx, `select count(*) from comment_mentions`).Scan(&n)
		return n
	}
	if n := mentions(); n != 4 { // Mom and Dad in "thanks", Dad in the long one and "look"
		t.Fatalf("mentions = %d", n)
	}
	call(t, s, "DELETE", edit, "", evan)
	if n := mentions(); n != 3 {
		t.Errorf("after deleting a reply, mentions = %d", n)
	}
	if err := s.store.DeleteUser(ctx, momU.ID); err != nil {
		t.Fatal(err)
	}
	if n := mentions(); n != 0 {
		t.Errorf("after the owner goes, mentions = %d", n)
	}
}

func countKind(xs []ActivityItem, kind string) (n int) {
	for _, x := range xs {
		if x.Kind == kind {
			n++
		}
	}
	return n
}

// TestPeople: who you can mention is everyone you see but you; nobody when
// you're private.
func TestPeople(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	_, mom := person(t, s, "mom", false)
	dadU, dad := person(t, s, "Dad", false)
	personIn(t, s, "Ann", false, store.GroupPublic)
	names := func(token string) string {
		var out []string
		for _, p := range decodeAs[People](t, call(t, s, "GET", "/api/v1/people", "", token).Body.Bytes()).People {
			out = append(out, p.Name)
		}
		return fmt.Sprint(out)
	}
	if got := names(mom); got != "[Dad]" {
		t.Errorf("Mom's people = %s", got)
	}
	if rec := call(t, s, "GET", "/api/v1/people", "", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("signed out = %d", rec.Code)
	}
	if err := s.store.SetPrivate(ctx, dadU.ID, true); err != nil {
		t.Fatal(err)
	}
	if got := names(mom); got != "[]" {
		t.Errorf("Mom's people with Dad private = %s", got)
	}
	if got := names(dad); got != "[]" {
		t.Errorf("private Dad's people = %s", got)
	}
}
