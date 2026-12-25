package threads

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

type searchTransport func(*http.Request) (*http.Response, error)

func (f searchTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

var testNow = time.Date(2026, 12, 17, 19, 5, 20, 0, time.UTC)
var testWho = Profile{"19", "my_name"}

func searchResult(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Location": []string{"https://attacker.example/redirect"}}}
}
func TestThreadsSearchRecent(t *testing.T) {
	now := testNow
	makePost := func(id, name, body, stamp string) map[string]any {
		return map[string]any{"username": name, "permalink": "https://www.threads.com/@" + name + "/post/abc_" + id + "/", "id": id, "text": body, "timestamp": stamp}
	}
	stamp := now.Add(-time.Hour).Format("2006-01-02T15:04:05-0700")
	previous := now.Add(-48 * time.Hour).Format(time.RFC3339)
	spoof := makePost("3", "kim", "foo", stamp)
	spoof["permalink"] = "https://www.threads.com/@other/post/abc_3/"
	bogus := makePost("4", "sam", "foo", stamp)
	bogus["permalink"] = "https://threads.com.evil.test/@sam/post/abc_4/"
	reply := makePost("5", "jim", "This is a reply", stamp)
	reply["is_reply"] = true
	posts := []map[string]any{
		makePost("1", "anne", "A strong idea", previous),
		makePost("2", "bob", strings.Repeat("Ġ", 180), stamp),
		spoof, bogus, reply,
		makePost("6", "MY_name", "Should not match", stamp),
		makePost("7", "ally", "Too late", now.Add(-48*time.Hour-time.Second).Format(time.RFC3339)),
		makePost("8", "sam", "Future", now.Add(time.Second).Format(time.RFC3339)),
		makePost("9", "sam", "Bad", "invalid"),
		makePost("10", "sam", "   ", stamp),
		makePost("1", "anne", "Duplicate", previous)}
	raw, _ := json.Marshal(map[string]any{"data": posts, "paging": map[string]string{"next": "https://example.org/no"}})
	count := 0
	client := Client{Transport: searchTransport(func(req *http.Request) (*http.Response, error) {
		count++
		if req.Method != "GET" || req.URL.Host != "graph.threads.com" || req.URL.Scheme != "https" || req.URL.Path != "/v1.0/keyword_search" || req.Header.Get("Authorization") != "Bearer secret-token" || strings.Contains(req.URL.String(), "secret-token") || req.Body != nil {
			t.Fatal("wrong endpoint or auth")
		}
		q := req.URL.Query()
		if q.Get("q") != "C++ & Go" || q.Get("search_type") != "RECENT" || q.Get("limit") != "25" || q.Get("since") != strconv.FormatInt(now.Add(-48*time.Hour).Unix(), 10) {
			t.Fatal(q)
		}
		return searchResult(200, string(raw)), nil
	})}
	hits, err := client.Search(context.Background(), "secret-token", testWho, "C++ & Go", now)
	if err != nil || count != 1 || len(hits) != 2 || hits[0].URL != "https://www.threads.com/@bob/post/abc_2" || utf8.RuneCountInString(hits[0].Title) != 120 || !utf8.ValidString(hits[0].Title) || hits[1].Title != "A strong idea" || !hits[1].Published.Equal(now.Add(-48*time.Hour)) {
		t.Fatal(count, hits, err)
	}
}
func TestThreadsSearchErrors(t *testing.T) {
	for _, tc := range []struct {
		code int
		body string
		want error
	}{
		{400, `{"error":{"code":10,"message":"token-leak"}}`, ErrSearchPermission},
		{400, `{"error":{"code":190}}`, errSearchToken},
		{403, "", ErrSearchPermission}, {429, "", ErrSearchRate},
		{400, `{"error":{"code":613}}`, ErrSearchRate},
		{302, "", errSearchUnavailable}, {200, "null", errSearchUnavailable},
		{200, `{"data":[]}` + strings.Repeat(" ", 512<<10), errSearchUnavailable},
		{200, `{"data":[]}`, nil},
	} {
		count := 0
		c := Client{Transport: searchTransport(func(req *http.Request) (*http.Response, error) {
			count++
			if req.URL.Host != "graph.threads.com" {
				t.Fatal("redirect followed")
			}
			return searchResult(tc.code, tc.body), nil
		})}
		h, err := c.Search(context.Background(), "token-leak", testWho, "distributed training", testNow)
		if !errors.Is(err, tc.want) || len(h) != 0 || count != 1 || err != nil && strings.Contains(err.Error(), "token-leak") {
			t.Fatal(tc.code, h, err)
		}
	}
}
func TestThreadsSearchScope(t *testing.T) {
	c := Client{Transport: searchTransport(func(*http.Request) (*http.Response, error) { t.Fatal("must not send"); return nil, nil })}
	for _, q := range []string{"", "https://example.org", "a@b.test", "two\nparts", strings.Repeat("a", 141)} {
		if _, e := c.Search(context.Background(), "token", testWho, q, testNow); e == nil {
			t.Fatal(q)
		}
	}
	for _, token := range []string{"", "bad token", "bad\r\ntoken"} {
		if _, e := c.Search(context.Background(), token, testWho, "load balancing", testNow); e == nil {
			t.Fatal("invalid token")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := c.Search(ctx, "token", testWho, "load balancing", testNow); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
