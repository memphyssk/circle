package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/storage"
)

func newFeedRig(t *testing.T) *approvalRig {
	t.Helper()
	r := newXReaderFixture(t)
	r.Hello.Version = bridge.TabVersion
	r.loadFeed()
	r.transform = func(cmd Object, rp *Reply) {
		rp.Account = cmd["account"].(string)
		rp.Status = "ok"
		if cmd["type"] != "read" || cmd["source"] != "feed" {
			t.Errorf("unexpected browser action %v", cmd["type"])
			return
		}
		plan := cmd["feed"].(Object)
		item := readerPeerItem("post", r.clock)
		if rp.Account == fixtureAccount {
			item.URL = fixturePost
			item.ID = fixturePost
			item.Profile = li + "in/bailey/"
		}
		item.Details = &feedExtra{Likes: 31, Views: 1200, Caption: "Performance over ten releases", Media: "image"}
		rp.Scan = &feedScan{Lane: plan["lane"].(string), Seen: 1, Batches: 4, Stop: "end of feed"}
		rp.Items = []Observation{item}
	}
	return r
}
func TestFeedMultiLaneAndTiming(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFeedMultiLaneAndTiming")
}

func TestFeedEncryptedResumeAndExpiry(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CIRCLE_HOME", home)
	if err := os.Chmod(home, 0700); err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	create := func() *Engine {
		e, err := New(db, func(string, any) {})
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	a := create()
	if err = a.mutate(func(s *State, b *Board) error {
		s.Settings.XAccount = xReaderSelf
		s.Settings.XInstallation = fixtureInstall
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	o := readerPeerItem("post", a.now())
	o.Details = &feedExtra{Media: "image", Images: []string{"https://example.com/pending-visual.png"}, Caption: "Some private text"}
	o.ID = "x:status:12345"
	raw := o
	o.Details = nil
	if err = a.mutate(func(s *State, b *Board) error { b.Items = []Observation{o}; return nil }); err != nil {
		t.Fatal(err)
	}
	if err = a.recordFeed("x", feedRequest{"following", true}, Reply{Status: "ok", Items: []Observation{raw}, Scan: &feedScan{Lane: "following", Seen: 1}}, a.now()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		a = create()
		if len(a.feed.posts) != 1 || len(a.feed.scans) != 1 || a.feed.blocked {
			t.Fatal("could not restore archive", a.feed.status)
		}
		k := feedKey("x", xReaderSelf, o.URL)
		p := a.feed.posts[k]
		if p == nil || len(p.Extra.Images) > 0 {
			t.Fatal("kept downloaded media in working set")
		}
		full, err := a.feedFull(k, p)
		if err != nil || len(full.Extra.Images) != 1 {
			t.Fatal("lost pending images", err)
		}
		view, _ := json.Marshal(a.feedView())
		if bytes.Contains(view, []byte("pending-visual")) {
			t.Fatal("leaked private media URL")
		}
		dbData, _ := os.ReadFile(filepath.Join(home, "circle.sqlite3"))
		if bytes.Contains(dbData, []byte("Some private text")) || bytes.Contains(dbData, []byte(xReaderSelf)) {
			t.Fatal("plaintext on disk")
		}
		if i == 0 {
			future := time.Now().AddDate(1, 0, 1)
			a.now = func() time.Time { return future }
			a.syncFeed()
			if len(a.feed.posts) != 0 {
				t.Fatal("expired data kept")
			}
			a = create()
			if len(a.feed.posts) > 0 {
				t.Fatal("pruning did not persist")
			}
			if err = a.recordFeed("x", feedRequest{"following", true}, Reply{Status: "ok", Items: []Observation{raw}}, a.now()); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err = a.mutate(func(s *State, b *Board) error { s.Settings.XAccount = ""; return nil }); err != nil {
		t.Fatal(err)
	}
	if len(a.feed.posts) != 0 || len(create().feed.posts) != 0 {
		t.Fatal("unlinked data retained")
	}
}

type feedFakeWriter struct{ analyses, drafts atomic.Int32 }

func (f *feedFakeWriter) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	input, _ := io.ReadAll(req.Body)
	if req.URL.String() != "https://api.openai.com/v1/responses" {
		return nil, fmt.Errorf("unexpected URL")
	}
	text := ""
	switch {
	case bytes.Contains(input, []byte("feed_insight")):
		f.analyses.Add(1)
		text = `{"summary":"An accessible design review is open.","opinion":"","intent":"Feedback requested.","event":"","sentiment":"","expertise":"","opportunity":"The feedback window closes today.","angle":"What barriers came up during testing?","media":"","article":"","topics":["Design"],"urgency":95,"confidence":86,"adviceRequest":false}`
	case bytes.Contains(input, []byte("investigation_plan")):
		text = `{"links":[],"urls":[],"queries":[]}`
	case bytes.Contains(input, []byte("editorial_draft")) && bytes.Contains(input, []byte("barriers came up")) && bytes.Contains(input, []byte("keyboard navigation")):
		f.drafts.Add(1)
		text = `{"body":"Which step in the prototype needed the most work for keyboard users?","title":"","punchline":"","imagePrompt":"","alt":"","reason":"The author is asking for accessible design feedback."}`
	default:
		return nil, fmt.Errorf("unexpected prompt")
	}
	result, _ := json.Marshal(Object{"status": "completed", "output": []Object{{"type": "message", "content": []Object{{"type": "output_text", "text": text}}}}})
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(result))}, nil
}
func TestFeedPipelineDraftAndAlert(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFeedPipelineDraftAndAlert")
}
func TestFeedNoStaleCompletions(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFeedNoStaleCompletions")
}

func TestFeedAdviceDuringScan(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFeedAdviceDuringScan")
}

func TestXAdviceRankingAndLimits(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXAdviceRankingAndLimits")
}

func TestPendingAdviceRechecksEvidenceAndReviewLimit(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPendingAdviceRechecksEvidenceAndReviewLimit")
}

func TestFeedStoryPublicProof(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFeedStoryPublicProof")
}

func TestFeedLargeArchiveStartup(t *testing.T) {
	t.Run("with desktop", func(t *testing.T) { checkLargeArchiveStartup(t, true) })
	t.Run("scheduler alone", func(t *testing.T) { checkLargeArchiveStartup(t, false) })
}

func checkLargeArchiveStartup(t *testing.T, desktop bool) {
	home := t.TempDir()
	t.Setenv("CIRCLE_HOME", home)
	if err := os.Chmod(home, 0700); err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	state := State{Version: 1, Live: true, Settings: Config{XAccount: xReaderSelf, XInstallation: fixtureInstall}}
	if err = db.Save(&state); err != nil {
		t.Fatal(err)
	}
	rows := map[string][]byte{}
	timestamps := map[string]int64{}
	now := time.Now()
	for i := 0; i <= 5000; i++ {
		o := readerPeerItem("post", now)
		o.Seen = now.Add(-time.Duration(i) * time.Hour).UnixMilli()
		o.URL = fmt.Sprintf("%s/status/%d", o.Profile, 10000+i)
		o.ID = fmt.Sprintf("x:status:%d", 10000+i)
		p := &feedPost{Observation: o, Owner: xReaderSelf, Site: "x", Extra: &feedExtra{}, Analyzed: o.Seen, Updated: o.Seen, Insight: editor.FeedInsight{Summary: "Authenticated fixture"}}
		k := feedKey(p.Site, p.Owner, p.URL)
		rows[k], _ = json.Marshal(feedRecord{Post: p})
		timestamps[k] = o.Seen
	}
	if err = db.FeedPut(rows, timestamps); err != nil {
		t.Fatal(err)
	}
	restored := make(chan struct{}, 1)
	a, err := New(db, func(name string, v any) {
		if name == "changed" {
			select {
			case restored <- struct{}{}:
			default:
			}
		}
	})
	if err != nil || !a.feed.loading {
		t.Fatal("expected deferred load", err)
	}
	if desktop {
		first, err := a.Handle("state", Params{})
		if err != nil || !bytes.Contains(first.(json.RawMessage), []byte("Opening encrypted feed")) {
			t.Fatal("missing startup state", err)
		}
	} else {
		a.Tick()
		a.Tick()
	}
	for deadline := time.After(12 * time.Second); ; {
		select {
		case <-deadline:
			t.Fatal("deferred feed restore stalled")
		case <-restored:
		}
		a.mu.Lock()
		if !a.feed.loading {
			break
		}
		a.mu.Unlock()
	}
	defer a.mu.Unlock()
	v := a.feedView()
	if v["Total"] != 5001 || v["Analyzed"] != 5001 || len(v["Posts"].([]Object)) != 400 {
		t.Fatal("missing records after restart")
	}
	k := feedKey("x", xReaderSelf, xReaderPeer+"/status/15000")
	if !a.feed.posts[k].compact {
		t.Fatal("old rows kept in full")
	}
	p, err := a.feedFull(k, a.feed.posts[k])
	if err != nil || p.Insight.Summary != "Authenticated fixture" {
		t.Fatal("lost older analysis", err)
	}
}

func TestFeedRetryBatchOwnerCooldownAndEvidence(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFeedRetryBatchOwnerCooldownAndEvidence")
}

func TestFeedAnalysisIsolatesValidationFailures(t *testing.T) {
	var f feedRuntime
	now := time.Unix(100000, 0)
	for i := 0; i < 2; i++ {
		f.analysisResult(now, false, true)
		f.analysisResult(now, false, true)
		if f.backoff != 0 {
			t.Fatal("one post delayed the queue")
		}
		f.analysisResult(now, true, false)
	}
	for i := 0; i < 3; i++ {
		f.analysisResult(now, false, true)
	}
	until := now.Add(time.Minute).UnixMilli()
	if f.backoff != until {
		t.Fatal("systemic failure did not slow down")
	}
	f.analysisResult(now, true, false)
	if f.backoff != until {
		t.Fatal("late success removed cooldown")
	}
	f = feedRuntime{}
	f.analysisResult(now, false, false)
	if f.backoff != until {
		t.Fatal("provider failure did not slow down")
	}
	f.backoff = now.Add(time.Hour).UnixMilli()
	f.analysisResult(now, false, false)
	if f.backoff != now.Add(time.Hour).UnixMilli() {
		t.Fatal("shortened existing cooldown")
	}
}
