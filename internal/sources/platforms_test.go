package sources

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

const channelExample = "UC1234567890123456789012"

func TestPlatformCanonicalFeeds(t *testing.T) {
	for _, row := range [][3]string{
		{"YouTube", "m.youtube.com/channel/" + channelExample + "/videos?si=abc", "https://www.youtube.com/feeds/videos.xml?channel_id=" + channelExample},
		{"YouTube", "https://www.youtube.com/xml/feeds/videos.xml?channel_id=" + channelExample, "https://www.youtube.com/feeds/videos.xml?channel_id=" + channelExample},
		{"Substack", "A-brief", "https://a-brief.substack.com/feed"},
		{"Substack", "brief.substack.com/feed/", "https://brief.substack.com/feed"},
		{"Substack", "https://newsletter.example.org/", "https://newsletter.example.org/feed"},
		{"Reddit", "r/Programming", "https://www.reddit.com/r/programming/new/.rss"},
		{"Reddit", "https://old.reddit.com/r/Example_a/", "https://www.reddit.com/r/example_a/new/.rss"},
		{"Reddit", "reddit.com/r/technology/new/", "https://www.reddit.com/r/technology/new/.rss"},
	} {
		got, err := FeedURL(row[0], row[1])
		if err != nil || got != row[2] {
			t.Errorf("%q became %q (%v)", row[1], got, err)
		}
		if again, e := FeedURL(row[0], got); e != nil || again != got {
			t.Errorf("noncanonical URL %q (%v)", got, e)
		}
	}
	for _, row := range [][2]string{
		{"YouTube", "https://youtube.com.evil.test/channel/" + channelExample},
		{"YouTube", "https://www.youtube.com/watch?v=someid"},
		{"Substack", "https://localhost.local/feed"}, {"Substack", "https://169.254.169.254/feed"},
		{"Substack", "https://api.internal/"}, {"Substack", "https://substack.com/"}, {"Substack", "https://www.substack.com/"},
		{"Substack", "example.substack.com/feed?token=abc"}, {"Substack", "https://user:pass@public.org/feed"},
		{"Substack", "https://examples.org:/feed"}, {"Substack", "https://abc..example.org/feed"},
		{"Substack", "https://abc.example.org:8042/feed"}, {"Substack", "https://example.org/p/not-home"},
		{"Substack", "https://example.org/feed#key"}, {"Substack", "https://example.org/feed?"},
		{"Reddit", "https://reddit.com.evil.test/r/technology"}, {"Reddit", "r/tech+programming"},
		{"Reddit", "https://reddit.com/r/tech/comments/a1/fake_post"}, {"Reddit", "https://reddit.com/r/tech/?private=1"},
		{"Reddit", "r/all"}, {"Reddit", "r/u_user"}, {"Reddit", "@username"}, {"Reddit", "https://user@reddit.com/r/tech"},
	} {
		if _, e := FeedURL(row[0], row[1]); e == nil {
			t.Errorf("invalid %s URL accepted: %s", row[0], row[1])
		}
	}
}

func TestPlatformYouTubeResolution(t *testing.T) {
	for _, metadata := range []string{`<meta itemprop="channelId" content="` + channelExample + `">`, `<link rel="canonical" href="https://www.youtube.com/channel/` + channelExample + `">`,
		`<link rel="alternate" type="application/rss+xml" href="https://www.youtube.com/feeds/videos.xml?channel_id=` + channelExample + `">`} {
		c := client()
		c.Transport = feedTransport(func(r *http.Request) *http.Response {
			if r.URL.String() != "https://www.youtube.com/@Reviewer" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
				t.Fatalf("unexpected lookup %v", r.URL)
			}
			return feedResponse("text/html", "<html><head>"+metadata+"</head></html>")
		})
		target, e := resolveYouTube(context.Background(), c, "https://youtube.com/@Reviewer/videos?si=abc")
		if e != nil || !strings.HasSuffix(target, "channel_id="+channelExample) {
			t.Fatal(e, target)
		}
	}
	for _, redirect := range []string{"https://example.org/@user", "http://youtube.com/@user", "https://accounts.google.com/", "https://localhost/"} {
		count := 0
		c := client()
		c.Transport = feedTransport(func(r *http.Request) *http.Response { count++; return feedLocation(redirect) })
		if _, e := resolveYouTube(context.Background(), c, "@Reviewer"); e == nil || count != 1 {
			t.Errorf("unsafe redirect %q", redirect)
		}
	}
}

func TestPlatformFeedEvidence(t *testing.T) {
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	article := `<rss xmlns:content="http://purl.org/rss/1.0/modules/content/"><channel><title>Update</title><item>
	<title>Deterministic queues</title><content:encoded><![CDATA[<p>The queue <b>never</b> retries.</p>]]></content:encoded>
	<link>https://demo.substack.com/p/deterministic-queues?utm_medium=mail</link><pubDate>Wed, 16 Dec 2026 20:00:00 +0000</pubDate></item>
	<item><title>Duplicate</title><link>https://demo.substack.com/p/deterministic-queues#comments</link><pubDate>Wed, 16 Dec 2026 20:00:00 +0000</pubDate></item>
	<item><title>External</title><link>https://other.example.org/p/mistaken</link><pubDate>Wed, 16 Dec 2026 20:00:00 +0000</pubDate></item></channel></rss>`
	discussion := `<feed><title>Programming</title><entry><title>Which queue?</title>
	<link href="https://www.reddit.com/r/programming/comments/4a2c/which_queue/?context=1"/>
	<content type="html"><![CDATA[<!-- SC_ON --><p>Where did the task go?</p><!-- SC_OFF --> submitted by <a>u/some_person</a>]]></content>
	<published>2026-12-16T19:22:20Z</published></entry>
	<entry><title>Old topic</title><link href="https://reddit.com/r/programming/comments/4a8d/old/"/><published>2026-12-14T22:11:00Z</published></entry>
	<entry><title>Misattribution</title><link href="https://www.reddit.com/r/other/comments/4b8d/topic/"/><published>2026-12-16T22:11:00Z</published></entry></feed>`
	for _, item := range [][5]string{
		{"Reddit", "r/programming", discussion, "Where did the task go?", "https://www.reddit.com/r/programming/comments/4a2c/"},
		{"Substack", "demo", article, "The queue never retries.", "https://demo.substack.com/p/deterministic-queues"},
	} {
		c := client()
		c.Transport = feedTransport(func(*http.Request) *http.Response { return feedResponse("application/xml", item[2]) })
		title, rows, e := fetch(context.Background(), c, item[0], item[1], now)
		if e != nil || len(rows) != 1 || rows[0].Summary != item[3] || rows[0].URL != item[4] || rows[0].Source != item[0]+" · "+title {
			t.Fatal(rows, e)
		}
	}
}

func TestRedditReadOnlyInstalledGrant(t *testing.T) {
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	grants, calls := 0, 0
	c := client()
	c.Transport = feedTransport(func(r *http.Request) *http.Response {
		if r.UserAgent() != "macos:client_demo:1.0 (by /u/sample)" || r.Header.Get("Cookie") != "" {
			t.Fatal("wrong app identity")
		}
		switch r.URL.Host {
		case "www.reddit.com":
			grants++
			id, pass, ok := r.BasicAuth()
			if r.Method != "POST" || r.URL.Path != "/api/v1/access_token" || !ok || pass != "" || id != "client_demo" || r.FormValue("grant_type") != "https://oauth.reddit.com/grants/installed_client" || r.FormValue("device_id") != "DO_NOT_TRACK_THIS_DEVICE" {
				t.Fatal("wrong grant")
			}
			return feedResponse("application/json", `{"access_token":"fixture", "token_type":"bearer","expires_in":3600}`)
		case "oauth.reddit.com":
			calls++
			if r.Method != "GET" || r.URL.Path != "/r/dev/new" || r.Header.Get("Authorization") != "Bearer fixture" {
				t.Fatal("wrong route")
			}
			return feedResponse("application/json", fmt.Sprintf(`{"kind":"Listing","data":{"children":[
				{"kind":"t3","data":{"subreddit":"Dev","selftext":"Summary","title":"Discussion","score":45,"permalink":"/r/dev/comments/a01/topic/","created_utc":%d}},
				{"kind":"t3","data":{"subreddit":"Dev","selftext":"[removed]","title":"Removed","permalink":"/r/dev/comments/a02/topic/","created_utc":%d}},
				{"kind":"t3","data":{"subreddit":"Dev","title":"Old","permalink":"/r/dev/comments/a03/topic/","created_utc":%d}},
				{"kind":"t3","data":{"subreddit":"Dev","title":"Hidden","removed_by_category":"moderator","permalink":"/r/dev/comments/a04/topic/","created_utc":%d}}
			]}}`, now.Unix()-120, now.Unix()-180, now.Add(-60*time.Hour).Unix(), now.Unix()-300))
		}
		t.Fatal("unexpected server")
		return nil
	})
	reader := &RedditReader{Access: RedditAccess{"client_demo", "sample"}}
	for i := 0; i < 2; i++ {
		name, rows, err := reader.read(context.Background(), c, "r/dev", now)
		if err != nil || name != "r/dev" || len(rows) != 1 || rows[0].Source != "Reddit · r/dev" || rows[0].Title != "Discussion" || rows[0].Score != 45 || rows[0].URL != "https://www.reddit.com/r/dev/comments/a01/" {
			t.Fatal(rows, err)
		}
	}
	if calls != 2 || grants != 1 {
		t.Fatal(calls, grants)
	}
}

func TestRedditDenialNoRedirectOrAnonymousRetry(t *testing.T) {
	for _, status := range []int{302, 401, 403, 429} {
		calls := 0
		c := client()
		c.Transport = feedTransport(func(r *http.Request) *http.Response {
			calls++
			resp := feedLocation("https://www.reddit.com/r/dev/new/.rss")
			resp.StatusCode = status
			return resp
		})
		reader := &RedditReader{Access: RedditAccess{"client_demo", "sample"}}
		if _, _, err := reader.read(context.Background(), c, "dev", time.Now()); err == nil || calls != 1 || strings.Contains(err.Error(), "client_demo") {
			t.Fatal(err, calls)
		}
	}
}

func TestPlatformRedirectScope(t *testing.T) {
	for _, row := range [][3]string{
		{"YouTube", channelExample, "https://www.youtube.com/feeds/videos.xml?channel_id=UC1234567890123456789013"},
		{"Reddit", "dev", "https://www.reddit.com/r/other/new/.rss"},
		{"Reddit", "dev", "https://example.com/r/dev/new/.rss"},
		{"Substack", "daily", "https://example.org/feed?key=private"},
		{"Substack", "daily", "https://internal.lan/feed"},
	} {
		c := client()
		calls := 0
		c.Transport = feedTransport(func(*http.Request) *http.Response { calls++; return feedLocation(row[2]) })
		if _, _, e := fetch(context.Background(), c, row[0], row[1], time.Now()); e == nil || calls != 1 {
			t.Fatalf("followed invalid redirect %s", row[2])
		}
	}
	c := client()
	c.Transport = feedTransport(func(r *http.Request) *http.Response {
		if r.URL.Host == "daily.substack.com" {
			return feedLocation("https://daily.example.org/feed")
		}
		if r.Header.Get("Referer") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal("redirect leaked headers")
		}
		return feedResponse("application/rss+xml", `<rss><channel><title>Daily</title><item><title>One issue</title><link>https://daily.example.org/p/one</link><pubDate>Thu, 17 Dec 2026 01:10:00 +0000</pubDate></item></channel></rss>`)
	})
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	if title, items, e := fetch(context.Background(), c, "Substack", "daily", now); e != nil || len(items) != 1 || title != "Daily" {
		t.Fatal(title, items, e)
	}
}

func TestRedditOldOrDeletedNotRetained(t *testing.T) {
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	c := client()
	c.Transport = feedTransport(func(*http.Request) *http.Response {
		return feedResponse("application/atom+xml", `<feed><title>Dev</title>
		<entry><title>Old</title><link href="https://reddit.com/r/dev/comments/123/old"/><published>2026-12-14T08:34:00Z</published></entry>
		<entry><title>Deleted</title><content>[removed]</content><link href="https://www.reddit.com/r/dev/comments/abc/topic"/><published>2026-12-17T06:00:00Z</published></entry>
		</feed>`)
	})
	if title, items, e := fetch(context.Background(), c, "Reddit", "dev", now); e != nil || len(items) != 0 || title != "r/dev" {
		t.Fatal(title, items, e)
	}
}
