package sources

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func TestRedditLink(t *testing.T) {
	const root = "https://www.reddit.com/r/dev_tools/comments/abc123/"
	for _, u := range []string{
		root, strings.TrimSuffix(root, "/"),
		"https://old.reddit.com/r/Dev_tools/comments/AbC123/queue_tips/?utm_source=foo#details",
		"https://reddit.com/r/DEV_tools/comments/abc123/übung",
	} {
		if link, sub := RedditLink(u); link != root || sub != "r/dev_tools" {
			t.Errorf("unexpected canonical link %q %q", link, sub)
		}
	}
	for _, u := range []string{
		"https://reddit.com.evil.test/r/dev/comments/a1/",
		"http://reddit.com/r/dev/comments/abc123/",
		"https://user:pass@reddit.com/r/dev/comments/a1/",
		"https://reddit.com:444/r/dev/comments/a1/",
		"https://reddit.com/r/all/comments/a1/",
		"https://reddit.com/r/u_somebody/comments/a1/",
		"https://reddit.com/r/dev/comments/",
		"https://reddit.com/r/dev/comments/abc123.json",
		root + "foo/somecomment/", root + "foo%2Fbar", root + ".rss", root + "../", root + "%2e%2E", root + "\n",
	} {
		if link, sub := RedditLink(u); link != "" || sub != "" {
			t.Errorf("accepted invalid link %q", u)
		}
	}
}

func redditJSON(t *testing.T, serve func(*http.Request) *http.Response) (*http.Client, *RedditReader) {
	t.Helper()
	c := client()
	c.Transport = feedTransport(func(r *http.Request) *http.Response {
		if r.Method != "GET" || r.URL.Host != "oauth.reddit.com" || r.Header.Get("Authorization") != "Bearer fixture" || r.Header.Get("Cookie") != "" || r.URL.Query().Get("raw_json") != "1" {
			t.Fatal("wrong app or request scope")
		}
		return serve(r)
	})
	return c, &RedditReader{Access: RedditAccess{"client_demo", "sample"}, token: "fixture"}
}

func TestRedditDiscoveryAcrossCommunities(t *testing.T) {
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	row := func(id, sub string, ago time.Duration, flags string) string {
		return fmt.Sprintf(`{"kind":"t3","data":{"id":"%s","subreddit":"%s","title":"Which queue?","score":44,"permalink":"/r/%s/comments/%s/queue/","created_utc":%d,%s}}`, id, sub, sub, id, now.Add(-ago).Unix(), flags)
	}
	data := []string{
		row("a", "Dev", 48*time.Hour, `"hide_score":true`),
		row("b", "Ops", time.Hour, `"num_comments":17,"selftext":"How do I handle <b>retries</b>?"`),
		row("b", "Ops", time.Hour, `"num_comments":17`),
		row("c", "Dev", 48*time.Hour+time.Second, `"num_comments":5`),
		row("d", "Ops", -time.Hour, `"num_comments":5`),
	}
	for i, flags := range []string{`"author":"[deleted]"`, `"selftext":"[removed]"`, `"over_18":true`, `"locked":true`, `"archived":true`, `"quarantine":true`, `"removed_by_category":"moderator"`, `"subreddit_type":"private"`} {
		data = append(data, row(fmt.Sprint(i), "Private", time.Minute, flags))
	}
	data = append(data, strings.Replace(row("z", "Dev", time.Hour, `"score":1`), "/r/Dev/", "/r/Wrong/", 1))
	c, r := redditJSON(t, func(q *http.Request) *http.Response {
		p := q.URL.Query()
		if q.URL.Path != "/search" || p.Get("sort") != "new" || p.Get("restrict_sr") != "false" || p.Get("q") != "queues & retries" || p.Get("include_over_18") != "false" || p.Get("limit") != "50" {
			t.Fatal(q.URL)
		}
		return feedResponse("application/json", `{"kind":"Listing","data":{"children":[`+strings.Join(data, ",")+`]}}`)
	})
	hits, err := r.search(context.Background(), c, "queues & retries", now)
	if err != nil || len(hits) != 2 {
		t.Fatal(hits, err)
	}
	if hits[0].Checked || hits[0].Community != "r/ops" || hits[0].Story.Source != "Reddit · r/ops" || hits[0].Comments != 17 || hits[0].Story.Summary != "How do I handle retries ?" || hits[1].Story.Score != 0 || hits[1].Community != "r/dev" || hits[1].Comments != -1 {
		t.Fatal(hits)
	}
}
func TestRedditInspectTopReplies(t *testing.T) {
	now := time.Now()
	hit := RedditHit{Community: "r/dev", Story: editor.Story{URL: "https://www.reddit.com/r/dev/comments/abc/", Title: "Old title"}}
	c, r := redditJSON(t, func(q *http.Request) *http.Response {
		if q.URL.Path != "/comments/abc" || q.URL.Query().Get("sort") != "top" || q.URL.Query().Get("depth") != "1" {
			t.Fatal(q.URL)
		}
		post := fmt.Sprintf(`{"kind":"Listing","data":{"children":[{"kind":"t3","data":{"id":"abc","title":"New title","permalink":"/r/dev/comments/abc/topic/","subreddit":"Dev","num_comments":18,"created_utc":%d}}]}}`, now.Add(-time.Hour).Unix())
		reply := func(sub, parent, body, author string) string {
			return fmt.Sprintf(`{"kind":"t1","data":{"link_id":"t3_abc","parent_id":"%s","subreddit":"%s","body":"%s","author":"%s"}}`, parent, sub, body, author)
		}
		items := []string{
			reply("Dev", "t3_abc", "Read the manual.", "AutoModerator"),
			reply("Dev", "t1_ab", "Deep reply.", "user1"),
			reply("elsewhere", "t3_abc", "Unrelated.", "user2"),
			reply("dev", "t3_abc", "[deleted]", "user2"),
			reply("dev", "t3_abc", "Worth checking the queue.", "user3"),
			reply("dev", "t3_abc", "Worth checking the queue.", "user4"),
		}
		return feedResponse("application/json", "["+post+`,{"kind":"Listing","data":{"children":[`+strings.Join(items, ",")+`]}}]`)
	})
	got, err := r.inspect(context.Background(), c, hit, now)
	if err != nil || !got.Checked || got.Story.Title != "New title" || got.Comments != 18 || len(got.Replies) != 1 || got.Replies[0] != "Worth checking the queue." {
		t.Fatal(got, err)
	}
}
func TestRedditInspectUnavailable(t *testing.T) {
	hit := RedditHit{Community: "r/dev", Story: editor.Story{URL: "https://www.reddit.com/r/dev/comments/abc/"}}
	now := time.Now()
	for _, flags := range []string{`"locked":true`, `"id":"wrong"`, `"removed_by_category":"moderator"`, `"subreddit":"other"`} {
		c, r := redditJSON(t, func(*http.Request) *http.Response {
			return feedResponse("application/json", fmt.Sprintf(`[{"kind":"Listing","data":{"children":[{"kind":"t3","data":{"title":"Active topic","permalink":"/r/dev/comments/abc/topic/","subreddit":"dev","created_utc":%d,%s}}]}},{"kind":"Listing","data":{"children":[]}}]`, now.Unix(), flags))
		})
		if got, err := r.inspect(context.Background(), c, hit, now); !errors.Is(err, ErrRedditClosed) || got.Checked {
			t.Fatal(got, err)
		}
	}
}
func TestRedditDiscoveryStops(t *testing.T) {
	for _, code := range []int{200, 302, 401, 403, 429} {
		calls := 0
		c, r := redditJSON(t, func(*http.Request) *http.Response {
			calls++
			res := feedResponse("application/json", `{"kind":"Listing","data":{"children":[]}}`)
			if code == 302 {
				res = feedLocation("https://news.example.org/")
			}
			res.Header.Set("X-Ratelimit-Remaining", "0.0")
			res.StatusCode = code
			return res
		})
		for i := 0; i < 2; i++ {
			_, err := r.search(context.Background(), c, "distributed retries", time.Now())
			if i == 0 && code == 200 && err != nil {
				t.Fatal(err)
			}
			if (i == 1 || code != 200) && !errors.Is(err, ErrRedditStop) {
				t.Fatal(code, i, err)
			}
		}
		if calls != 1 {
			t.Fatal("retried after quota or access denial")
		}
	}
}
func TestRedditDiscoveryInputAndCancellation(t *testing.T) {
	c, r := redditJSON(t, func(*http.Request) *http.Response { t.Fatal("unexpected request"); return nil })
	if _, err := r.search(context.Background(), c, "a@example.com", time.Now()); err == nil {
		t.Fatal("email in public query")
	}
	if _, err := (&RedditReader{}).search(context.Background(), c, "queue retries", time.Now()); !errors.Is(err, ErrRedditStop) {
		t.Fatal("anonymous fallback")
	}
	if _, _, err := (&RedditReader{}).read(context.Background(), c, "r/dev", time.Now()); !errors.Is(err, ErrRedditStop) {
		t.Fatal("attempted retired RSS route")
	}
	r.next = time.Now().Add(time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Millisecond)
	defer cancel()
	if _, err := r.search(ctx, c, "queue retries", time.Now()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("ignores cancelled request", err)
	}
}

func TestRedditSharedRateLimit(t *testing.T) {
	// A simultaneous multi-query batch gets only one denied call, including
	// requests already queued when the rate limit response arrived.
	calls := 0
	c, r := redditJSON(t, func(q *http.Request) *http.Response {
		calls++
		res := feedResponse("application/json", "{}")
		res.StatusCode = http.StatusTooManyRequests
		return res
	})
	const total = 8
	done := make(chan error, total)
	for i := 0; i < total; i++ {
		go func() {
			_, err := r.search(context.Background(), c, "consumer queues", time.Now())
			done <- err
		}()
	}
	for i := 0; i < total; i++ {
		if err := <-done; !errors.Is(err, ErrRedditStop) {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("made %d denied requests", calls)
	}
}
