package app

import (
	"encoding/json"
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestOvernightScheduler")
}
func TestWeeklyEdition(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestWeeklyEdition")
}
