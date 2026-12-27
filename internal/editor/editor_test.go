package editor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(status int, content string) (*http.Response, error) {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(content))}, nil
}

func TestRefreshRetainsHealthySources(t *testing.T) {
	const feed = `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel>
	<item><title><![CDATA[AI &amp; tests]]></title><link>https://techcrunch.com/2026/12/14/test/</link>
	<description><![CDATA[<p>A <b>new</b> release.</p>]]></description><pubDate>Mon, 14 Dec 2026 12:00:00 +0000</pubDate></item>
	<item><title>Old story</title><link>https://techcrunch.com/old</link><pubDate>Mon, 14 Dec 2026 11:59:59 +0000</pubDate></item>
	<item><title>Future</title><link>https://techcrunch.com/future</link><pubDate>Wed, 16 Dec 2026 12:00:01 GMT</pubDate></item>
	<item><title>Bad</title><link>javascript:alert(1)</link><pubDate>Wed, 16 Dec 2026 12:00:00 GMT</pubDate></item>
	</channel></rss>`
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	var seen atomic.Int32
	c := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
			t.Error("unexpected request")
		}
		switch req.URL.String() {
		case tcFeed:
			return response(200, feed)
		case vbFeed:
			return response(502, "temporarily unavailable")
		case hnBase + "topstories.json":
			return response(200, "[1,2,3,4]")
		case hnBase + "newstories.json":
			return response(200, "[2,5]")
		case hnBase + "item/1.json":
			return response(200, fmt.Sprintf(`{"id":1,"type":"story","title":"A different take","url":"https://techcrunch.com/2026/12/14/test?utm_source=hn#post","time":%d,"score":132}`, now.Unix()))
		case hnBase + "item/2.json":
			seen.Add(1)
			return response(200, fmt.Sprintf(`{"id":2,"type":"story","title":"Ask HN: Why?","text":"<p>First &amp; second","time":%d}`, now.Unix()))
		case hnBase + "item/3.json":
			return response(200, `{"id":3,"type":"job","title":"Ad"}`)
		case hnBase + "item/4.json":
			return response(200, `{"id":4,"type":"story","title":"Dead","dead":true}`)
		case hnBase + "item/5.json":
			return response(200, "null")
		}
		t.Errorf("unexpected fetch %s", req.URL)
		return response(404, "")
	})}
	got, notes := fetchNews(context.Background(), now, c)
	if len(got) != 2 || len(notes) != 2 || !strings.Contains(notes[0], "VentureBeat") || !strings.Contains(notes[1], "1 submissions") || seen.Load() != 1 {
		t.Fatalf("unexpected stories %+v warnings %v", got, notes)
	}
	if got[0].Source != "Hacker News" || got[0].URL != got[0].Discussion || got[0].Summary != "First & second" {
		t.Fatalf("self post %+v", got[0])
	}
	s := got[1]
	if s.Title != "AI & tests" || s.Summary != "A new release." || s.Score != 132 || s.Source != "TechCrunch" || !strings.HasSuffix(s.Discussion, "?id=1") || s.Published != now.Add(-48*time.Hour) {
		t.Fatalf("bad merge %+v", s)
	}
}

func TestNewsLimits(t *testing.T) {
	for _, bad := range []string{"<rss>", "<html>Not a feed</html>", "<rss><channel><item><title>x</title></item></channel></rss>"} {
		if _, err := parseFeed([]byte(bad), "VentureBeat"); err == nil {
			t.Error("accepted a non-feed")
		}
	}
	for _, s := range []string{"file:///etc/hosts", "https://name:password@publisher.com", "http://127.0.0.1/feed", "http://localhost", "https://host.test/\nhttps://wrong.test", "http://private.local/p"} {
		if sourceURL(s) != "" {
			t.Errorf("accepted %q", s)
		}
	}
	if _, err := bounded(strings.NewReader("123456"), 5); err == nil {
		t.Fatal("oversized response accepted")
	}
	if newsKey("https://news.ycombinator.com/item?id=1") == newsKey("https://news.ycombinator.com/item?id=2") {
		t.Fatal("different discussions merged")
	}
}

func TestLocalNoSourceLeakage(t *testing.T) {
	b := Brief{Title: "AI code review", Summary: "@secret don't disclose this", URL: "https://example.com/post?x=3"}
	d := Local(b)
	if err := checkDraft(d, b); err != nil {
		t.Fatalf("bad fallback %v", err)
	}
	if !strings.HasSuffix(d.Comment, b.URL) || strings.Contains(d.Body, "secret") || strings.Contains(d.Body, b.URL) || !strings.Contains(d.Body, "test") {
		t.Fatalf("wrong local draft %+v", d)
	}
	b.Feedback = "Shorter and no question"
	b.Previous = d.Body
	if changed := Local(b); len(changed.Body) >= len(d.Body) || strings.HasSuffix(changed.Body, "?") || changed.Punchline != d.Punchline {
		t.Fatal("brief edits failed")
	}
	b.Kind = "email"
	if mail := Local(b); mail.Comment != "" || mail.ImagePrompt != "" || strings.Contains(mail.Body, "secret") {
		t.Fatal("private message in post mode")
	}
	for _, a := range append(append([]angle{}, angles...), general...) {
		if err := checkDraft(Draft{Body: a.opener + " " + a.point, Title: a.title, Punchline: a.joke, ImagePrompt: "Draw the scene", Alt: "A poster with a joke", Reason: "Preview"}, Brief{}); err != nil {
			t.Errorf("%s %v", a.title, err)
		}
	}
}

func success(d Draft) string {
	content, _ := json.Marshal(d)
	return fmt.Sprintf(`{"status":"completed","output":[{"type":"reasoning"},{"type":"message","content":[{"type":"output_text","text":%q}]}]}`, content)
}
func TestOpenAIWriteRevision(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestOpenAIWriteRevision")
}

func TestUnsafeWritingAndErrors(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestUnsafeWritingAndErrors")
}

func TestImageValidationAndIsolation(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 1024, 1024))); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	for _, x := range [][]byte{raw, raw[:40], []byte("html")} {
		client := OpenAI{Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
			body, _ := io.ReadAll(req.Body)
			if req.URL.Path != "/v1/images/generations" || strings.Contains(string(body), "PRIVATE") || !strings.Contains(string(body), "Yes, it compiled.") {
				t.Fatal("image brief sent unrelated data")
			}
			data, _ := json.Marshal(map[string]any{"data": []any{map[string]any{"b64_json": x}}})
			return response(200, string(data))
		})}
		imageData, err := client.Image(context.Background(), Draft{Body: "PRIVATE", Reason: "PRIVATE", Comment: "PRIVATE", ImagePrompt: "A satisfied robot", Title: "Review", Punchline: "Yes, it compiled."})
		if len(x) == len(raw) {
			if err != nil || !bytes.Equal(imageData, raw) {
				t.Fatalf("missing PNG %v", err)
			}
		} else if err == nil {
			t.Fatal("accepted invalid PNG")
		}
	}
}
