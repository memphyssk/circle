package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type overnightHTTP func(*http.Request) (*http.Response, error)

func (f overnightHTTP) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func waitReading(t *testing.T, a *Engine) {
	t.Helper()
	for i := 0; i < 500; i++ {
		a.mu.Lock()
		done := !a.overnight.loading && !a.overnight.writing
		a.mu.Unlock()
		if done {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("reading did not finish")
}
func TestOvernightMatching(t *testing.T) {
	now := time.Now()
	secret := testCloudParams.Secret
	b := Board{People: []Person{{Star: true, Note: "Mercury Saturn"}, {Star: true, Muted: true, Note: "Uranus"}, {Note: "Neptune"}}}
	stack := "https://focus.substack.com/feed"
	b.Sources.Feeds = []sourceFeed{{Kind: "Substack", URL: stack}, {Kind: "Substack", URL: "https://newspaper.example.org/feed"}, {Kind: "Reddit", URL: "https://www.reddit.com/r/test/new/.rss"}}
	p := watchRequest(&b, briefingOptions{}, secret, now)
	if len(p.Feeds)+len(p.Terms) != 0 {
		t.Fatal("unexpected sharing")
	}
	p = watchRequest(&b, briefingOptions{Channels: true, Private: true}, secret, now)
	raw, _ := json.Marshal(p)
	if len(p.Feeds) != 1 || p.Feeds[0] != stack || len(p.Terms) != 2 || strings.Contains(strings.ToLower(string(raw)), "saturn") {
		t.Fatal("term or domain leakage")
	}
	r := cloudReading{Checked: now.UnixMilli(), Stories: []cloudHeadline{
		{Feed: stack, Title: "A clear example", URL: "https://focus.substack.com/p/one", Published: now.Add(-time.Hour)},
		{Feed: stack, Title: "Unsafe", URL: "https://localhost/admin", Published: now},
		{Feed: stack, Title: "Old story", URL: "https://focus.substack.com/p/two", Published: now.Add(-50 * time.Hour)},
		{Feed: "https://other.substack.com/feed", Title: "Not subscribed", URL: "https://other.substack.com/p/three", Published: now},
	}}
	if rows := r.fresh(&b, p, now); len(rows) != 1 || rows[0].Title != "A clear example" {
		t.Fatal(rows)
	}
}
func TestOvernightScheduler(t *testing.T) {
	skipLegacyContract(t)
	a, _ := testBackupApp(t, &testBucket{})
	now := time.Now()
	a.now = func() time.Time { return now }
	a.st.Backup = backupConfig{URL: testCloudParams.URL, Secret: testCloudParams.Secret}
	calls := 0
	a.backup.transport = overnightHTTP(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != testCloudParams.URL+"/v1/brief" || req.Header.Get("Authorization") != "Bearer "+testCloudParams.Secret {
			t.Error("request")
		}
		if calls == 2 {
			if req.Method != "DELETE" {
				t.Error("no delete")
			}
			return &http.Response{StatusCode: 204, Body: http.NoBody}, nil
		}
		data, _ := io.ReadAll(req.Body)
		if string(data) != `{"Feeds":[],"Terms":{}}` {
			t.Errorf("unexpected public inputs: %s", data)
		}
		raw, _ := json.Marshal(cloudReading{Checked: now.UnixMilli(), CheckedFeeds: 3, Stories: []cloudHeadline{{Feed: "https://techcrunch.com/feed/", Title: "A new planetary telescope", URL: "https://techcrunch.com/space", Published: now.Add(-time.Hour)}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw))}, nil
	})
	run := func() { a.mu.Lock(); a.tickOvernight(); a.mu.Unlock(); waitReading(t, a) }
	a.st.Paused = true
	run()
	if calls > 0 {
		t.Fatal("paused")
	}
	a.st.Paused = false
	run()
	run()
	if calls != 1 || len(a.st.Real.News) != 1 || len(a.overnightStories()) != 1 {
		t.Fatal(calls, a.overnight.message, a.st.Real.News)
	}
	if _, err := a.Handle("overnightOptions", Params{Live: true, Enabled: false}); err != nil {
		t.Fatal(err)
	}
	waitReading(t, a)
	if calls != 2 || !a.st.Briefing.Off || a.st.Briefing.PendingDelete || len(a.overnightStories()) != 0 {
		t.Fatal("disable")
	}
	if _, err := (cloudClient{"http://untrusted.test", testCloudParams.Secret, a.backup.transport}).readBrief(context.Background(), watchInputs{}, false); err == nil || calls != 2 {
		t.Fatal("bad origin")
	}
}
func TestWeeklyEdition(t *testing.T) {
	skipLegacyContract(t)
	a, _ := testBackupApp(t, &testBucket{})
	now := time.Now()
	a.st.Real.Strategy.Posts = map[string]strategyPost{}
	add := func(id, text string, public bool, days int) {
		a.st.Real.Strategy.Posts[id] = strategyPost{ID: id, Body: text, URL: "https://www.linkedin.com/feed/update/urn:li:activity:" + id + "/", Public: public, Published: now.AddDate(0, 0, -days).UnixMilli()}
	}
	add("12345678", "We lose hours to the weekly planning ritual.", true, 1)
	add("23456789", "This confidential project should never be sent.", false, 0)
	add("34567890", "That previous product was gone a long time ago.", true, 10)
	add("45678901", "We lose hours to the weekly planning ritual.", true, 2)
	if _, e := a.Handle("editionCreate", Params{Live: true}); e == nil {
		t.Fatal("relied on out of scope posts")
	}
	add("56789012", "I think removing our calendar invites might improve delivery.", true, 3)
	if _, e := a.Handle("editionCreate", Params{Live: true}); e != nil {
		t.Fatal(e)
	}
	waitReading(t, a)
	n := a.st.Real.Newsletter
	if !n.Extracts || n.Posts != 2 || strings.Contains(n.Body, "confidential") || strings.Contains(n.Body, "previous product") || !strings.Contains(n.Body, "56789012") || !strings.Contains(n.Body, "12345678") {
		t.Fatal(n)
	}
	if _, e := a.Handle("editionCreate", Params{Live: true}); e == nil {
		t.Fatal("replaced draft")
	}
	if _, e := a.Handle("editionSave", Params{Live: true, Rev: n.Rev, Title: "Edited", Body: "An update"}); e != nil {
		t.Fatal(e)
	}
	if _, e := a.Handle("editionClear", Params{Live: true, Rev: n.Rev}); e == nil {
		t.Fatal("stale clear")
	}
	if a.st.Real.Newsletter.Body != "An update" || len(a.st.Real.Cards) != 0 {
		t.Fatal("publication or loss of edits")
	}
}
