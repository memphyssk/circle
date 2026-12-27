package app

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDiscussionChromeNoSubscription")
}
func TestDiscussionSchedule(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDiscussionSchedule")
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDiscussionSelectionAndAbstention")
}
