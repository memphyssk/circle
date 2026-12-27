package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
	"github.com/local/circle/internal/threads"
)

type roamingWire struct {
	mu       sync.Mutex
	a        *Engine
	messages []Object
	wrong    bool
}

func (w *roamingWire) Send(data any) error {
	v, ok := data.(Object)
	if !ok {
		return errors.New("unexpected command")
	}
	if v["type"] == "navigator" {
		return nil
	}
	w.mu.Lock()
	w.messages = append(w.messages, v)
	w.mu.Unlock()
	if v["type"] != "roam" {
		return errors.New("not a discovery request")
	}
	install := v["installation"].(string)
	if w.wrong {
		install = "different"
	}
	rows := []chromeDiscussion{}
	title := "How would you check code review automation on a project?"
	link := "https://www.reddit.com/r/tooling/comments/abc123/"
	if q, _ := v["query"].(string); q == "code review automation" || q == "subreddit:tooling" || v["url"] == link {
		rows = append(rows, chromeDiscussion{Title: title, URL: link, Published: w.a.now().Add(-time.Hour).UnixMilli(), Comments: 1, Excerpt: "I want a measure of review quality.", Replies: []string{"Try running tests."}})
	}
	raw, _ := json.Marshal(Reply{Type: "result", ID: v["id"].(string), Status: "ok", Installation: install, Reddit: rows})
	w.a.Incoming(raw)
	return nil
}
func discussionApp(t *testing.T) (*Engine, *roamingWire) {
	t.Helper()
	a, _ := testBackupApp(t, &testBucket{})
	now := time.Date(2026, 12, 17, 9, 30, 0, 0, time.Local)
	a.now = func() time.Time { return now }
	w := &roamingWire{a: a}
	a.Link = w
	a.Hello = Reply{Version: bridge.TabVersion, Installation: "00000000-1111-2222-3333-444444444444", RedditReader: true}
	return a, w
}
func awaitRoam(t *testing.T, a *Engine) {
	t.Helper()
	for i := 0; i < 600; i++ {
		a.mu.Lock()
		busy := a.busy["roam"]
		a.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("scan did not finish")
}
func TestDiscussionChromeNoSubscription(t *testing.T) {
	skipLegacyContract(t)
	a, w := discussionApp(t)
	a.st.Real.People = []Person{{Name: "PrivateName", Note: "ProjectCanary", Star: true}}
	if _, err := a.Handle("roamScan", Params{Live: true}); err != nil {
		t.Fatal(err)
	}
	awaitRoam(t, a)
	l := a.st.Real.Roam
	if l.Scanned != 1 || len(l.Items) != 1 || l.Communities != 1 || !l.Items[0].Checked || len(l.Items[0].Replies) != 1 || len(a.st.Real.Sources.Feeds) > 0 || len(a.st.Real.Cards) > 0 {
		t.Fatalf("%+v", l)
	}
	if len(w.messages) < 2 {
		t.Fatal("expected inspect")
	}
	bytes, _ := json.Marshal(w.messages)
	if strings.Contains(string(bytes), "PrivateName") || strings.Contains(string(bytes), "ProjectCanary") {
		t.Fatal("private information in public request")
	}
	for _, p := range w.messages {
		if p["type"] != "roam" || len(p) != 5 || p["installation"] != a.Hello.Installation {
			t.Fatal("unsafe command", p)
		}
	}
	item := l.Items[0]
	old := Params{Live: true, ID: item.ID, Rev: item.Rev, Body: "I'd compare the same changes with and without automated review."}
	if _, err := a.Handle("roamSave", old); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Handle("roamDismiss", old); err == nil {
		t.Fatal("stale decision")
	}
	old.Rev++
	if _, err := a.Handle("roamUseful", old); err != nil {
		t.Fatal(err)
	}
	if !a.st.Real.Roam.Items[0].Useful || a.st.Real.Roam.preference(item.Community, item.Query, a.now()) <= 0 {
		t.Fatal("no positive learning")
	}
	if _, err := a.Handle("roamScan", Params{Live: true}); err != nil {
		t.Fatal(err)
	}
	awaitRoam(t, a)
	if a.st.Real.Roam.Items[0].Reply != old.Body {
		t.Fatal("lost edit")
	}
	if _, err := a.Handle("roamMute", Params{Live: true, Name: item.Community}); err != nil || len(a.st.Real.Roam.Items) != 0 {
		t.Fatal("mute", err)
	}
	if _, err := a.Handle("roamUnmute", Params{Live: true, Name: item.Community}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Handle("roamScan", Params{Live: true}); err != nil {
		t.Fatal(err)
	}
	awaitRoam(t, a)
	if len(a.st.Real.Roam.Items) != 1 {
		t.Fatal("unmute")
	}
	item = a.st.Real.Roam.Items[0]
	if _, err := a.Handle("roamDismiss", Params{Live: true, ID: item.ID, Rev: item.Rev}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Handle("roamScan", Params{Live: true}); err != nil {
		t.Fatal(err)
	}
	awaitRoam(t, a)
	if len(a.st.Real.Roam.Items) != 0 || a.st.Real.Roam.preference(item.Community, item.Query, a.now()) >= 0 {
		t.Fatal("dismissed discussion reappeared")
	}
}
func TestDiscussionSchedule(t *testing.T) {
	skipLegacyContract(t)
	a, w := discussionApp(t)
	run := func(brief bool) { a.mu.Lock(); a.scheduleDiscussions(brief); a.mu.Unlock(); awaitRoam(t, a) }
	run(false)
	if len(w.messages) != 0 {
		t.Fatal("daily checks disabled")
	}
	a.st.Settings.Auto = true
	a.st.Paused = true
	run(false)
	if len(w.messages) != 0 {
		t.Fatal("paused")
	}
	a.st.Paused = false
	run(false)
	first := len(w.messages)
	if first == 0 {
		t.Fatal("missed scan")
	}
	run(false)
	run(true)
	if len(w.messages) != first {
		t.Fatal("duplicate checks")
	}
	when := a.now()
	a.now = func() time.Time { return when.Add(4 * time.Hour) }
	run(false)
	if len(w.messages) == first {
		t.Fatal("missed second scan")
	}
	after := len(w.messages)
	a.now = func() time.Time { return when.Add(14 * time.Hour) }
	run(false)
	if len(w.messages) != after {
		t.Fatal("outside hours")
	}
	a.now = func() time.Time { return when.Add(49 * time.Hour) }
	a.mu.Lock()
	a.prune()
	a.mu.Unlock()
	if len(a.st.Real.Roam.Items) != 0 {
		t.Fatal("stale post retained")
	}
	if _, e := a.Handle("roamOptions", Params{Live: true}); e != nil {
		t.Fatal(e)
	}
	run(true)
	if len(w.messages) != after {
		t.Fatal("disabled scan")
	}
}
func TestDiscussionRejectsMismatchedBridge(t *testing.T) {
	a, w := discussionApp(t)
	a.st.Settings.Installation = "old"
	if _, err := a.Handle("roamScan", Params{Live: true}); err == nil {
		t.Fatal("unknown browser accepted")
	}
	a.st.Settings.Installation = a.Hello.Installation
	w.wrong = true
	if _, err := a.Handle("roamScan", Params{Live: true}); err != nil {
		t.Fatal(err)
	}
	awaitRoam(t, a)
	if len(a.st.Real.Roam.Items) > 0 || len(w.messages) != 1 || a.st.Real.Roam.Message == "" {
		t.Fatal("foreign reply")
	}
	a.Hello.RedditReader = false
	if _, err := a.Handle("roamScan", Params{Live: true}); err == nil {
		t.Fatal("old extension")
	}
}
func TestDiscussionSavedSubscription(t *testing.T) {
	a, _ := discussionApp(t)
	a.st.Real.Sources.Feeds = []sourceFeed{{Kind: "Reddit", Title: "Reddit", URL: "https://www.reddit.com/r/tooling/new/.rss", ID: "abc"}}
	if e := a.refreshSubscriptions(context.Background(), "Reddit", nil); e != nil {
		t.Fatal(e)
	}
	if len(a.st.Real.News) != 1 || a.st.Real.News[0].Source != "Reddit · r/tooling" {
		t.Fatal(a.st.Real.Sources.Feeds)
	}
}

type roamReadFixture struct {
	suggestions []sources.RedditHit
	checked     []string
}

func (r *roamReadFixture) Search(_ context.Context, _ string, _ time.Time) ([]sources.RedditHit, error) {
	return r.suggestions, nil
}
func (r *roamReadFixture) Inspect(_ context.Context, h sources.RedditHit, _ time.Time) (sources.RedditHit, error) {
	r.checked = append(r.checked, h.Community)
	if h.Community == "r/closed" {
		return sources.RedditHit{}, sources.ErrRedditClosed
	}
	h.Checked = true
	h.Replies = []string{"An existing reply."}
	return h, nil
}

type roamWriteFunc func(context.Context, editor.RoamBrief) ([]editor.RoamIdea, error)

func (f roamWriteFunc) Roam(ctx context.Context, b editor.RoamBrief) ([]editor.RoamIdea, error) {
	return f(ctx, b)
}
func TestDiscussionSelectionAndAbstention(t *testing.T) {
	skipLegacyContract(t)
	now := time.Now()
	hit := func(group, title string) sources.RedditHit {
		return sources.RedditHit{Community: "r/" + group, Story: editor.Story{URL: "https://www.reddit.com/r/" + group + "/comments/abc/", Title: title, Published: now.Add(-time.Hour)}}
	}
	valid := hit("tech", "How do you choose a database migration tool?")
	r := &roamReadFixture{suggestions: []sources.RedditHit{valid, valid, hit("closed", "Which database migration strategy should I try?"), hit("ads", "Database migration giveaway with my promo code?"), hit("muted", "Which database migration toolkit should I use?"), hit("music", "What are your favorite albums?")}}
	b := roamBatch{now: now, terms: []string{"database migration"}, read: r, previous: roamLog{Muted: []string{"r/muted"}}}
	b.threads = func(_ context.Context, q string, when time.Time) ([]threads.Match, error) {
		return []threads.Match{{Title: "Can an offline database migration work for these rows?", URL: "https://www.threads.com/@fiction/post/X9", Text: "We have one hour of downtime.", Published: when.Add(-time.Hour)}}, nil
	}
	calls := 0
	b.writer = roamWriteFunc(func(_ context.Context, brief editor.RoamBrief) ([]editor.RoamIdea, error) {
		calls++
		if len(brief.Candidates) != 2 {
			t.Fatal(brief)
		}
		var ideas []editor.RoamIdea
		for _, v := range brief.Candidates {
			if v.Community == "r/tech" && len(v.Replies) != 1 {
				t.Fatal("missing context")
			}
			ideas = append(ideas, editor.RoamIdea{ID: v.ID, Why: "Relevant subject", Gap: "A timing constraint", Reply: "What is the acceptable downtime?"})
		}
		return append(ideas, editor.RoamIdea{ID: "unknown", Reply: "Irrelevant"}), nil
	})
	got := b.collect(context.Background())
	if calls != 1 || len(got.items) != 2 || len(r.checked) != 2 || !slices.Contains(r.checked, "r/closed") {
		t.Fatal(got, r.checked)
	}
	b.writer = roamWriteFunc(func(context.Context, editor.RoamBrief) ([]editor.RoamIdea, error) { return nil, nil })
	if len(b.collect(context.Background()).items) != 0 {
		t.Fatal("writer abstention overridden")
	}
	b.writer = roamWriteFunc(func(context.Context, editor.RoamBrief) ([]editor.RoamIdea, error) {
		return nil, errors.New("connection")
	})
	if result := b.collect(context.Background()); len(result.items) != 2 || result.items[0].Reply != "" {
		t.Fatal("fallback")
	}
}
