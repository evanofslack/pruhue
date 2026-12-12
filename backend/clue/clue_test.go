package clue

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
)

func TestCheck(t *testing.T) {
	keys := Keys()
	if err := Check(keys); err != nil {
		t.Errorf("the palette: %v", err)
	}
	dup := slices.Clone(keys)
	dup[1] = dup[0]
	for name, r := range map[string][]schedule.ColorKey{
		"short": keys[:13], "twice": dup, "unknown": append(slices.Clone(keys[:13]), "plaid"), "none": nil,
	} {
		if err := Check(r); !errors.Is(err, ErrBadOutput) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPick(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	newer := store.ClueRanking{Cause: "b", Ranking: Keys(), CreatedAt: t0.Add(2 * time.Hour)}
	older := store.ClueRanking{Cause: "a", Ranking: Keys(), CreatedAt: t0}
	failed := store.ClueRanking{Cause: "c", CreatedAt: t0}
	for _, c := range []struct {
		name     string
		rs       []store.ClueRanking
		finish   time.Time
		cause    string
		ok, late bool
	}{
		{"none", nil, time.Time{}, "", false, false},
		{"nobody finished: newest", []store.ClueRanking{newer, older}, time.Time{}, "b", true, false},
		{"before the first finish", []store.ClueRanking{newer, older}, t0.Add(time.Hour), "a", true, false},
		{"all late", []store.ClueRanking{newer}, t0.Add(time.Hour), "b", false, true},
		{"failed", []store.ClueRanking{failed}, time.Time{}, "c", false, false},
	} {
		r, ok, late := Pick(c.rs, c.finish)
		if r.Cause != c.cause || ok != c.ok || late != c.late {
			t.Errorf("%s: %q ok=%v late=%v", c.name, r.Cause, ok, late)
		}
	}
}

func lit(d schedule.Date, cause string, colors ...schedule.ColorKey) schedule.Lighting {
	return schedule.Lighting{Date: d, Cause: cause, Colors: colors, Kind: schedule.KindCivic,
		Program: schedule.ProgramRegular, Scheduled: true, SourceURL: "https://example.com/p"}
}

func TestExamples(t *testing.T) {
	nights := []schedule.Lighting{
		lit("2025-11-30", "too old", schedule.Red),
		lit("2025-12-01", "first", schedule.Blue),
		lit("2026-11-30", "last", schedule.Green),
		lit("2026-12-01", "this month", schedule.Pink),
		lit("2026-12-12", "the night", schedule.Gold),
		lit("2026-06-01", "", schedule.White),
	}
	var got []string
	for _, e := range Examples(nights, "2026-12-12") {
		got = append(got, e.Cause)
	}
	if !slices.Equal(got, []string{"first", "last"}) {
		t.Errorf("examples = %v", got)
	}
}

func TestExclude(t *testing.T) {
	examples := []Example{
		{Cause: "Gillian Reny Stepping Strong Center for Trauma Innovation"},
		{Cause: "Read to a Child Inc"},
		{Cause: "Boston Children's Hospital"},
	}
	var got []string
	for _, e := range Exclude(examples, "Gillian Remy Stepping Strong Center for Trauma Innovation") {
		got = append(got, e.Cause)
	}
	if !slices.Equal(got, []string{"Read to a Child Inc", "Boston Children's Hospital"}) {
		t.Errorf("excluded = %v", got)
	}
}

func TestOf(t *testing.T) {
	rs := []store.ClueRanking{{Cause: "a", Prompt: 2}, {Cause: "b", Prompt: 1}, {Cause: "c", Prompt: 2}}
	var got []string
	for _, r := range Of(rs, 2) {
		got = append(got, r.Cause)
	}
	if !slices.Equal(got, []string{"a", "c"}) {
		t.Errorf("Of = %v", got)
	}
}

func TestToRank(t *testing.T) {
	nights := []schedule.Lighting{
		lit("2026-01-05", "old"),
		lit("2026-03-01", "past", schedule.Red),
		lit("2026-04-01", "past, ranked", schedule.Red),
		lit("2026-05-01", "past, cause changed", schedule.Red),
		lit("2026-06-01", "four colors", schedule.Red, schedule.Blue, schedule.Green, schedule.Pink),
		lit("2026-07-01", "older past", schedule.Red),
		lit("2026-12-01", "ahead, cause changed", schedule.Red),
		lit("2026-12-02", "ahead, ranked", schedule.Red),
		lit("2026-12-03", "ahead", schedule.Red),
	}
	nights[5].Date = "2026-02-01"
	slices.SortFunc(nights, func(a, b schedule.Lighting) int { return strings.Compare(string(a.Date), string(b.Date)) })
	rankings := map[schedule.Date][]store.ClueRanking{
		"2026-03-01": {{Cause: "past", Prompt: 1}}, // an old prompt's ranking: ranked again
		"2026-04-01": {{Cause: "past, ranked", Prompt: Prompt}},
		"2026-05-01": {{Cause: "old cause", Prompt: Prompt}},
		"2026-12-01": {{Cause: "old cause", Prompt: Prompt}},
		"2026-12-02": {{Cause: "ahead, ranked", Prompt: Prompt}, {Cause: "ahead, ranked", Prompt: 1}},
	}
	var got []string
	for _, l := range ToRank(nights, rankings, "2026-12-01") {
		got = append(got, l.Cause)
	}
	want := []string{"ahead, cause changed", "ahead", "past", "older past"}
	if !slices.Equal(got, want) {
		t.Errorf("to rank = %v, want %v", got, want)
	}
}

func TestHost(t *testing.T) {
	for in, want := range map[string]string{
		"http://www.Komen.org/boston": "komen.org", "": "", "https://readtoachild.org/": "readtoachild.org",
	} {
		if got := Host(in); got != want {
			t.Errorf("Host(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestClient checks the request and reads the answers, against a fake api.
func TestClient(t *testing.T) {
	var reply string
	var status int
	var seen map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("request %s %s", r.URL.Path, r.Header.Get("Authorization"))
		}
		b, _ := io.ReadAll(r.Body)
		seen = nil
		json.Unmarshal(b, &seen)
		w.WriteHeader(status)
		io.WriteString(w, reply)
	}))
	defer srv.Close()
	c := NewClient(srv.URL+"/v1/", "k", "test/model")
	answer := func(content string) string {
		b, _ := json.Marshal(map[string]any{"model": "test/model-001",
			"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": content}, "finish_reason": "stop"}}})
		return string(b)
	}
	good, _ := json.Marshal(map[string]any{"ranking": Keys()})
	night := Night{Date: "2026-12-12", Cause: "Some Cause", Host: "cause.org"}
	examples := []Example{{Date: "2026-03-17", Cause: "St. Patrick's Day", Colors: []schedule.ColorKey{schedule.Green}}}

	status, reply = 200, answer(string(good))
	r, model, err := c.Rank(t.Context(), night, examples)
	if err != nil || !slices.Equal(r, Keys()) || model != "test/model-001" {
		t.Fatalf("good = %v %q %v", r, model, err)
	}
	msgs := seen["messages"].([]any)
	sys := msgs[0].(map[string]any)["content"].(string)
	usr := msgs[1].(map[string]any)["content"].(string)
	if seen["model"] != "test/model" || !strings.Contains(sys, "2026-03-17: St. Patrick's Day -> green") ||
		!strings.Contains(sys, "purple: Purple") || !strings.Contains(usr, "Saturday, December 12, 2026") ||
		!strings.Contains(usr, "cause.org") || seen["response_format"].(map[string]any)["type"] != "json_schema" {
		t.Errorf("request = %v", seen)
	}

	status, reply = 200, answer("```json\n"+string(good)+"\n```")
	if _, _, err := c.Rank(t.Context(), night, nil); err != nil {
		t.Errorf("fenced: %v", err)
	}
	for name, content := range map[string]string{"prose": "Blue, probably.", "short": `{"ranking":["blue"]}`} {
		status, reply = 200, answer(content)
		if _, _, err := c.Rank(t.Context(), night, nil); !errors.Is(err, ErrBadOutput) {
			t.Errorf("%s: %v", name, err)
		}
	}
	status, reply = 502, `{"error":{"message":"upstream"}}`
	if _, _, err := c.Rank(t.Context(), night, nil); err == nil || errors.Is(err, ErrBadOutput) {
		t.Errorf("502: %v", err)
	}
	status, reply = 200, `{"error":{"message":"no provider","code":404}}`
	if _, _, err := c.Rank(t.Context(), night, nil); err == nil || errors.Is(err, ErrBadOutput) {
		t.Errorf("error body: %v", err)
	}
}

// fake answers from a script, one per call.
type fake struct {
	answers []error // nil is a good ranking
	calls   []Night
}

func (f *fake) Rank(_ context.Context, n Night, _ []Example) ([]schedule.ColorKey, string, error) {
	f.calls = append(f.calls, n)
	err := f.answers[0]
	f.answers = f.answers[1:]
	if err != nil {
		return nil, "fake", err
	}
	return Keys(), "fake", nil
}

func TestPass(t *testing.T) {
	ctx := t.Context()
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.ApplyPage(ctx, "https://example.com/p", 2026, []schedule.Lighting{
		lit("2026-11-01", "Past", schedule.Red),
		lit("2026-12-01", "Ahead", schedule.Blue),
		lit("2026-12-02", "Also ahead", schedule.Green),
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return time.Date(2026, 11, 30, 20, 0, 0, 0, schedule.Boston) }
	bad := ErrBadOutput

	// ahead first; a bad answer is retried once, two give up (kept, so not asked again)
	f := &fake{answers: []error{bad, nil, bad, bad, nil}}
	l := &Loop{Store: st, Ranker: f, Now: now}
	res, err := l.Pass(ctx)
	if err != nil || res.Ranked != 2 || res.Failed != 1 {
		t.Fatalf("pass = %+v %v", res, err)
	}
	var order []string
	for _, n := range f.calls {
		order = append(order, string(n.Date))
	}
	if !slices.Equal(order, []string{"2026-12-01", "2026-12-01", "2026-12-02", "2026-12-02", "2026-11-01"}) {
		t.Errorf("asked = %v", order)
	}
	rs, _ := st.ClueRankings(ctx, "2026-11-01", "2026-12-31")
	if rs["2026-12-01"][0].Ranking == nil || rs["2026-12-02"][0].Ranking != nil || rs["2026-11-01"][0].Model != "fake" {
		t.Errorf("kept = %+v", rs)
	}

	// nothing left
	f = &fake{}
	l.Ranker = f
	if res, err := l.Pass(ctx); err != nil || res.Ranked+res.Failed != 0 || len(f.calls) != 0 {
		t.Errorf("second pass = %+v %v %d", res, err, len(f.calls))
	}

	// a cause changed ahead: ranked again; the api down ends the pass and keeps nothing
	if _, err := st.ApplyPage(ctx, "https://example.com/p", 2026, []schedule.Lighting{
		lit("2026-11-01", "Past, renamed", schedule.Red),
		lit("2026-12-01", "Ahead, renamed", schedule.Blue),
		lit("2026-12-02", "Also ahead", schedule.Green),
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	down := errors.New("502")
	l.Ranker = &fake{answers: []error{down}}
	if _, err := l.Pass(ctx); !errors.Is(err, down) {
		t.Errorf("down = %v", err)
	}
	f = &fake{answers: []error{nil}}
	l.Ranker = f
	if res, err := l.Pass(ctx); err != nil || res.Ranked != 1 || f.calls[0].Cause != "Ahead, renamed" {
		t.Errorf("renamed = %+v %v %v", res, err, f.calls)
	}
}
