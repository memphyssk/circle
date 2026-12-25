package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func TestPlatformSubscriptionsIntoDailyNews(t *testing.T) {
	r, p := newApprovalRig(t, true)
	for _, row := range [][2]string{{"YouTube", "UC1234567890123456789012"}, {"Substack", "brief"}, {"Reddit", "r/dev"}} {
		p.Kind, p.URL = row[0], row[1]
		r.do(t, "sourcesSubscribe", p)
	}
	p.URL = "https://www.reddit.com/r/Dev/new/.rss"
	if _, err := r.Handle("sourcesSubscribe", p); err == nil {
		t.Fatal("duplicate subscription")
	}
	p.Kind, p.URL = "Substack", "https://localhost/feed"
	if _, err := r.Handle("sourcesSubscribe", p); err == nil {
		t.Fatal("private subscription")
	}
	feeds := r.st.Real.Sources.Feeds
	if len(feeds) != 3 || feeds[1].label() != "brief.substack.com" || feeds[2].label() != "r/dev" {
		t.Fatal(feeds)
	}
	broken := false
	check := func(ctx context.Context, kind, raw string, at time.Time) (string, []editor.Story, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("unbounded subscription")
		}
		if broken {
			return "", nil, errors.New("Feed unavailable.")
		}
		targets := map[string]string{"Substack": "https://brief.substack.com/p/test", "Reddit": "https://www.reddit.com/r/dev/comments/abc/", "YouTube": "https://www.youtube.com/watch?v=example"}
		return "Journal", []editor.Story{
			{Source: kind + " · Journal", Title: kind + " announcement", Summary: "A new release from " + kind, URL: targets[kind], Published: at.Add(-time.Hour)},
			{Source: kind + " · Journal", Title: "Old", URL: targets[kind] + "-archive", Published: at.Add(-50 * time.Hour)},
		}, nil
	}
	if err := r.refreshSubscriptions(context.Background(), "", check); err != nil {
		t.Fatal(err)
	}
	b := &r.st.Real
	if len(b.News) != 3 || len(b.matchesSources("release")) != 3 || len(b.sourceStories(r.clock)) != 3 {
		t.Fatal(b.News)
	}
	for _, item := range b.News {
		if item.Title == "Old" || !strings.HasPrefix(item.URL, "https://") || item.Summary == "" {
			t.Fatal("incomplete evidence", item)
		}
	}
	// Current subscription information is available across the Mac bridge.
	shown, err := r.Handle("sourcesShow", Params{Live: true, ID: b.Sources.Feeds[1].ID})
	if err != nil || shown.(sourceFeed).Title != "Journal" || !strings.Contains(shown.(sourceFeed).Items[0].URL, "/p/test") {
		t.Fatal(shown, err)
	}
	if err := r.refreshSubscriptions(context.Background(), "new", func(context.Context, string, string, time.Time) (string, []editor.Story, error) {
		t.Error("polled previously checked feed while subscribing")
		return "", nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	broken = true
	if err := r.refreshSubscriptions(context.Background(), "", check); err != nil {
		t.Fatal(err)
	}
	if len(b.News) != 2 || b.Sources.Feeds[2].Issue == "" || len(b.Sources.Feeds[2].Items) != 0 {
		t.Fatal(b.News)
	}
	r.do(t, "sourcesRemove", Params{Live: true, ID: b.Sources.Feeds[1].ID})
	if len(b.News) != 1 || len(b.Sources.Feeds) != 2 || b.News[0].Source != "YouTube · Journal" {
		t.Fatal(b.News)
	}
}

func TestRedditAccessLocalAndExpiry(t *testing.T) {
	r, p := newApprovalRig(t, true)
	p.Name = "u/sample"
	p.ClientID = "bad\r\ninput"
	if _, e := r.Handle("sourcesReddit", p); e == nil {
		t.Fatal("unsafe user agent field")
	}
	p.ClientID = "client_demo"
	r.do(t, "sourcesReddit", p)
	if v := r.st.Settings.Reddit; !v.Valid() || v.Username != "sample" {
		t.Fatal(v)
	}
	p.Clear = true
	r.do(t, "sourcesReddit", p)
	if r.st.Settings.Reddit.Valid() {
		t.Fatal("registered client retained")
	}
	p = Params{Live: true, Kind: "Reddit", URL: "dev"}
	r.do(t, "sourcesSubscribe", p)
	b := &r.st.Real
	old := editor.Story{Source: "Reddit · r/dev", Published: r.clock.Add(-49 * time.Hour)}
	b.Sources.Feeds[0].Items = []editor.Story{old}
	b.News = []editor.Story{old, {Source: "Substack · publication", Published: old.Published}}
	r.st.Paused = true
	if _, err := r.Handle("sourcesShow", Params{Live: true, ID: b.Sources.Feeds[0].ID}); err != nil {
		t.Fatal(err)
	}
	if len(b.Sources.Feeds[0].Items) != 0 || len(b.News) != 1 || b.News[0].Source != "Substack · publication" {
		t.Fatal("community cache did not expire")
	}
	demo, _ := newApprovalRig(t, false)
	if _, err := demo.Handle("sourcesSubscribe", Params{Kind: "YouTube", URL: "@test"}); err == nil {
		t.Fatal("demo attempted live resolution")
	}
}
