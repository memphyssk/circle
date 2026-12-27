package app

import (
	"bytes"
	"context"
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
	skipLegacyContract(t)
	r := newFeedRig(t)
	start := r.clock
	if ok, deep := r.feedDue(start); !ok || !deep {
		t.Fatal("missing initial deep scan")
	}
	if e := r.scanFeeds(context.Background(), true); e != nil {
		t.Fatal(e)
	}
	if len(r.frames) != 4 || len(r.feed.scans) != 4 || len(r.feed.posts) != 2 {
		t.Fatal("expected 4 scans, 2 posts", len(r.frames), len(r.feed.scans), len(r.feed.posts))
	}
	for i, lane := range []string{"relevant", "following", "forYou", "recent"} {
		frame := r.frames[i].Object
		plan := frame["feed"].(Object)
		if plan["lane"] != lane || plan["deep"] != true || frame["since"] != start.Add(-7*24*time.Hour).UnixMilli() {
			t.Fatal(frame)
		}
		if i >= 2 && len(plan["known"].([]string)) != 1 {
			t.Fatal("missing history", plan)
		}
	}
	for _, o := range r.st.Real.Items {
		if o.Details != nil {
			t.Fatal("media leaked into workspace")
		}
	}
	if ok, _ := r.feedDue(start.Add(29 * time.Minute)); ok {
		t.Fatal("too soon")
	}
	if ok, deep := r.feedDue(start.Add(30 * time.Minute)); !ok || deep {
		t.Fatal("quick scan due")
	}
	if ok, deep := r.feedDue(start.Add(4 * time.Hour)); !ok || !deep {
		t.Fatal("deep scan due")
	}
	if ok, _ := r.feedDue(start.Add(11 * time.Hour)); ok {
		t.Fatal("ran at 11pm")
	}
	r.clock = r.clock.Add(30 * time.Minute)
	original := r.transform
	r.transform = func(cmd Object, rp *Reply) { original(cmd, rp); rp.Scan.Partial = true; rp.Items[0].Details.Likes += 6 }
	if e := r.scanFeeds(context.Background(), false); e != nil {
		t.Fatal(e)
	}
	if len(r.frames) != 7 || r.frames[4].Object["since"] != start.Add(-24*time.Hour).UnixMilli() {
		t.Fatal("wrong overlap")
	}
	for _, p := range r.feed.posts {
		if p.Rate != 12 || p.Extra.Likes != 37 || p.Seen != start.UnixMilli() {
			t.Fatal("velocity or date lost", p.Rate, p.Seen)
		}
	}
	r.clock = r.clock.Add(30 * time.Minute)
	cmd := Object{"source": "feed", "account": xReaderSelf}
	r.prepareFeed(context.WithValue(context.Background(), feedCtxKey{}, feedRequest{Lane: "following"}), cmd, "x", r.clock)
	if cmd["since"] != start.Add(-24*time.Hour).UnixMilli() {
		t.Fatal("partial advanced watermark", cmd)
	}
	r.Hello.Version = "0.13.0"
	r.reject(t, "feedScan", Params{Live: true})
	if ok, _ := r.feedDue(r.clock); ok {
		t.Fatal("legacy bridge")
	}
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
	skipLegacyContract(t)
	r := newFeedRig(t)
	// Only the author of the selected public target is read. The other
	// discussion must inform the draft without becoming a new feed target.
	feed := r.transform
	var activity atomic.Int32
	r.transform = func(cmd Object, rp *Reply) {
		if cmd["source"] != "engagement" {
			feed(cmd, rp)
			return
		}
		if cmd["type"] != "read" || cmd["profile"] != xReaderPeer || cmd["url"] != xReaderPeer+"/with_replies" || cmd["account"] != xReaderSelf {
			t.Error("activity read left selected account")
		}
		activity.Add(1)
		rp.Account, rp.Status = xReaderSelf, "ok"
		rp.Items = []Observation{{Kind: "reply", Profile: xReaderPeer, Public: true, Author: "Bailey", ID: "third-party", URL: xReaderPeer + "/status/345", Text: "Have you tried keyboard navigation on that prototype?"}}
	}
	mock := &feedFakeWriter{}
	prev := http.DefaultTransport
	http.DefaultTransport = mock
	t.Cleanup(func() { http.DefaultTransport = prev })
	var alerts atomic.Int32
	r.emit = func(event string, value any) {
		if event == "feedAlert" {
			alerts.Add(1)
			if value.(Object)["id"] != "x:status:12345" {
				t.Error("wrong target")
			}
		}
	}
	r.st.Settings.AIKey = "fixture"
	r.st.Settings.FeedOffline = true
	run := func() {
		t.Helper()
		if e := r.readX(context.Background(), "feed", ""); e != nil {
			t.Fatal(e)
		}
		for n := 0; n < 500; n++ {
			r.mu.Lock()
			done := len(r.feed.running) == 0 && len(r.busy) == 0
			r.mu.Unlock()
			if done {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("analysis never finished")
	}
	run()
	run()
	if activity.Load() != 1 || mock.analyses.Load() != 1 || alerts.Load() != 1 || mock.drafts.Load() != 1 || len(r.st.Real.Cards) != 1 {
		t.Fatalf("analysis=%d alerts=%d drafts=%d cards=%d history=%v", mock.analyses.Load(), alerts.Load(), mock.drafts.Load(), len(r.st.Real.Cards), r.st.Real.History)
	}
	c := r.st.Real.Cards[0]
	if c.Status != "review" || c.ApprovedHash != "" || c.URL != xReaderPost || c.Network != "x" || c.Kind != "comment" {
		t.Fatal("missing approval gate")
	}
	if c.Feedback != "" {
		t.Fatal("feed instructions recorded as feedback")
	}
	original := r.transform
	r.transform = func(cmd Object, rp *Reply) {
		original(cmd, rp)
		rp.Items[0].Text = "Edited. Please review the product now."
	}
	run()
	if alerts.Load() != 1 || mock.analyses.Load() != 2 || mock.drafts.Load() != 1 {
		t.Fatal("missed edit or duplicate alert")
	}
}
func TestFeedNoStaleCompletions(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	if err := r.readX(context.Background(), "feed", ""); err != nil {
		t.Fatal(err)
	}
	k := feedKey("x", xReaderSelf, xReaderPost)
	p := r.feed.posts[k]
	r.st.Settings.AIKey = "old"
	for _, mode := range []string{"pause", "writer", "account", "offline", "settings"} {
		ctx, cancel := context.WithCancel(context.Background())
		start := r.st.Settings
		task := &feedTask{signature: r.feedSignature(p), cancel: cancel}
		r.feed.running[k] = task
		switch mode {
		case "pause":
			r.st.Paused = true
		case "writer":
			r.st.Settings.AIKey = "other"
		case "account":
			r.st.Settings.XInstallation = "other"
		case "offline":
			r.st.Settings.FeedOffline = true
		case "settings":
			r.st.Settings.FeedDisabled = true
		}
		r.syncFeed()
		r.finishFeed(task, k, editor.FeedInsight{Summary: "stale"}, 0, nil)
		if ctx.Err() == nil || r.feed.posts[k].Analyzed != 0 {
			t.Fatal(mode)
		}
		r.st.Paused = false
		r.st.Settings = start
	}
}

func TestFeedAdviceDuringScan(t *testing.T) {
	skipLegacyContract(t)
	mock, prev := &feedFakeWriter{}, http.DefaultTransport
	http.DefaultTransport = mock
	t.Cleanup(func() { http.DefaultTransport = prev })
	for _, site := range []string{"linkedin", "x"} {
		t.Run(site, func(t *testing.T) {
			r := newFeedRig(t)
			r.st.Settings.AIKey = "fixture"
			r.st.Real.Research.Off = true
			o := readerPeerItem("post", r.clock)
			o.Seen = r.clock.UnixMilli()
			o.Text = "Looking for someone with experience testing keyboard navigation."
			if site == "linkedin" {
				o.ID, o.URL, o.Profile = fixturePost, fixturePost, li+"in/bailey/"
			} else {
				r.st.Real.xPerson(o.Author, o.Profile).Following = true
			}
			r.st.Real.Items = []Observation{o}
			p := &feedPost{Observation: o, Site: site, Owner: r.st.Settings.ownerID(site).profile, Extra: &feedExtra{}}
			key := feedKey(site, p.Owner, p.URL)
			task := &feedTask{signature: r.feedSignature(p)}
			r.feed.posts[key], r.feed.running[key] = p, task
			r.busy["daily"] = true
			i := editor.FeedInsight{AdviceRequest: true, Confidence: 90, Urgency: 10, Opportunity: "The author needs accessibility advice.", Angle: "Which barriers came up in testing?"}
			r.finishFeed(task, key, i, 0, nil)
			if len(r.feed.pendingAdvice) != 1 || r.busy["suggest"] {
				t.Fatal("advice request should wait for the busy scan")
			}
			delete(r.busy, "daily")
			r.mu.Lock()
			r.kickFeed()
			r.mu.Unlock()
			b := r.settled(t, 0)
			if len(b.Cards) != 1 || b.Cards[0].URL != o.URL || b.Cards[0].Status != "review" || b.Cards[0].ApprovedHash != "" || site == "x" && b.Cards[0].Source != "X timeline" {
				t.Fatalf("expected one review card for %s, got %v, history %v", site, b.Cards, b.History)
			}
			if len(r.feed.pendingAdvice) != 0 || r.hotFeed(r.feed.posts[key], r.clock) {
				t.Fatal("duplicate suggestion after draining the pending advice")
			}
		})
	}
}

func TestXAdviceRankingAndLimits(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	b := &r.st.Real
	o := readerPeerItem("post", r.clock.Add(-23*time.Hour))
	o.Text = "Looking for a recommendation from someone who has tried this."
	other := readerPeerItem("post", r.clock)
	other.ID, other.URL, other.Text = "new", xReaderPeer+"/status/345", "How are you managing your cloud costs this year?"
	b.Items = []Observation{other, o}
	b.xPerson(o.Author, o.Profile).Follower = true
	p := &feedPost{Observation: o, Site: "x", Owner: xReaderSelf, Extra: &feedExtra{}, Analyzed: r.clock.UnixMilli(),
		Insight: editor.FeedInsight{AdviceRequest: true, Confidence: 90, Opportunity: "A request for advice."}}
	r.feed.posts[feedKey("x", p.Owner, p.URL)] = p
	selectTarget := func() string {
		t.Helper()
		r.refreshTopics()
		targets := b.replyTargets(r.st.Settings, r.clock, false, true)
		if len(targets) > 1 {
			t.Fatal("more than one reply to the same person")
		}
		if len(targets) == 1 {
			return targets[0].URL
		}
		return ""
	}
	if selectTarget() != o.URL || r.hotFeed(p, r.clock) {
		t.Fatal("older request should win the daily slot without an instant alert")
	}
	p.Insight.Confidence = 74
	if selectTarget() != other.URL {
		t.Fatal("low confidence request displaced a public question")
	}
	p.Insight.Confidence = 90
	b.Items[1].Text = "I have already found a solution."
	if selectTarget() != other.URL {
		t.Fatal("an edit reused stale request evidence")
	}
	b.Items[1] = o
	for range 2 {
		b.Cards = append(b.Cards, Card{Network: "x", Kind: "comment", Day: day(r.clock), Source: "X timeline"})
	}
	if selectTarget() != "" {
		t.Fatal("exceeded proactive X reply limit")
	}
}

func TestPendingAdviceRechecksEvidenceAndReviewLimit(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	r.st.Settings.AIKey = "fixture"
	o := readerPeerItem("post", r.clock)
	o.ID, o.URL, o.Profile, o.Seen = fixturePost, fixturePost, li+"in/bailey/", r.clock.UnixMilli()
	b := &r.st.Real
	b.Items = []Observation{o}
	p := &feedPost{Observation: o, Site: "linkedin", Owner: fixtureAccount, Extra: &feedExtra{}, Analyzed: o.Seen,
		Insight: editor.FeedInsight{AdviceRequest: true, Confidence: 90, Opportunity: "A request for advice."}}
	key := feedKey(p.Site, p.Owner, p.URL)
	r.feed.posts[key] = p
	checkSkipped := func() {
		t.Helper()
		r.feed.pendingAdvice = []adviceTask{{key, r.feedSignature(p)}}
		r.kickFeed()
		if len(r.feed.pendingAdvice) != 0 || r.busy["suggest"] {
			t.Fatal("ineligible request was kept or dispatched")
		}
	}
	b.Items[0].Public = false
	checkSkipped()
	b.Items[0] = o
	r.st.Settings.FeedQuiet = true
	checkSkipped()
	r.st.Settings.FeedQuiet = false
	b.Review.Minutes = 1
	for range b.reviewLimit() {
		b.Cards = append(b.Cards, Card{Kind: "comment", Day: day(r.clock), Status: "denied"})
	}
	checkSkipped()
}

func TestFeedStoryPublicProof(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	if err := r.scanFeeds(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	for _, p := range r.feed.posts {
		p.Insight = editor.FeedInsight{Confidence: 95, Topics: []string{"Design", "Aurora checkout redesign"}, Angle: "Who was involved?"}
		p.Analyzed = r.clock.UnixMilli()
	}
	story, ok := r.feedStory(r.clock)
	if !ok || story.Title != "Aurora checkout redesign" || story.Summary != "Who was involved?" {
		t.Fatal(story)
	}
	r.st.Real.Items[0].Public = false
	if _, ok = r.feedStory(r.clock); ok {
		t.Fatal("private evidence became a story")
	}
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
	skipLegacyContract(t)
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
	r := newFeedRig(t)
	r.db = db
	r.st.Settings.AIKey = "fixture"
	r.feed.backoff = r.clock.Add(time.Hour).UnixMilli()
	keys := []string{}
	for i := 0; i < 6; i++ {
		o := readerPeerItem("post", r.clock)
		o.Seen = r.clock.UnixMilli()
		o.URL = fmt.Sprintf("%s/status/%d", o.Profile, 10000+i)
		p := &feedPost{Observation: o, Site: "x", Owner: xReaderSelf, Attempts: 2, Retry: r.clock.Add(time.Duration(i+1) * time.Hour).UnixMilli(), Extra: &feedExtra{Images: []string{"https://example.org/a.png"}, Frames: []string{"frame"}}}
		if i == 4 {
			p.Analyzed = o.Seen
			p.Retry = 0
		}
		if i == 5 {
			p.Owner = xReaderPeer
		}
		k := feedKey(p.Site, p.Owner, p.URL)
		if !r.saveFeed(map[string]*feedPost{k: p}, nil) {
			t.Fatal("save")
		}
		keys = append(keys, k)
	}
	batch, id := r.feedRetryBatch("x")
	if len(batch) != 3 || id == "" || batch[0] != keys[0] || batch[2] != keys[2] {
		t.Fatal("wrong batch")
	}
	params := Params{ID: id, Live: true, Site: "x"}
	r.st.Paused = true
	r.reject(t, "feedRetry", params)
	r.st.Paused = false
	r.reject(t, "feedRetry", Params{ID: id, Live: true, Site: "linkedin"})
	r.reject(t, "feedRetry", Params{ID: id, Live: false, Site: "x"})
	r.feed.running[keys[0]] = &feedTask{}
	r.reject(t, "feedRetry", params)
	delete(r.feed.running, keys[0])
	r.st.Settings.FeedDisabled = true
	r.reject(t, "feedRetry", params)
	r.st.Settings.FeedDisabled = false
	r.do(t, "feedRetry", params)
	r.reject(t, "feedRetry", params)
	for i, k := range keys {
		p, err := r.feedFull(k, r.feed.posts[k])
		if err != nil || p.Attempts != 2 || (p.Retry == 0) != (i < 3 || i == 4) || len(p.Extra.Images) != 1 || len(p.Extra.Frames) != 1 {
			t.Fatal("wrong queue or evidence loss", i, err)
		}
	}
	if len(r.feed.running) != 0 || len(r.frames) != 0 || r.feed.backoff != r.clock.Add(time.Hour).UnixMilli() {
		t.Fatal("bypassed cooldown or touched the browser")
	}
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
