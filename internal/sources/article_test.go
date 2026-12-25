package sources

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func TestArticleExcerptsStayOnOriginalPage(t *testing.T) {
	var calls atomic.Int32
	tr := feedTransport(func(r *http.Request) *http.Response {
		calls.Add(1)
		if r.Header.Get("Authorization")+r.Header.Get("Referer")+r.Header.Get("Cookie") != "" || r.Method != "GET" {
			t.Error("not an anonymous read")
		}
		switch r.URL.String() {
		case "https://n.example/news":
			return feedResponse("text/html", `<head><meta property="og:image" content="/image"></head><article><script>hidden</script>Matched details.<track src="/captions" kind="captions"></article>`)
		case "https://n.example/hop":
			return feedLocation("https://n.example/next")
		case "https://n.example/gated":
			return feedResponse("text/html", `<article>Subscribe to continue reading</article>`)
		default:
			t.Error("unexpected request", r.URL)
			return feedResponse("text/plain", "unexpected")
		}
	})
	got := articleExcerpts(context.Background(), tr, []string{"https://n.example/hop", "https://n.example/news?utm_source=abc", "https://n.example/gated", "https://n.example/unsubscribe", "https://n.example/excess"})
	if len(got) != 4 || got[1] != "Matched details." || strings.Join(got, "") != got[1] || calls.Load() != 3 {
		t.Errorf("mixed or unexpected excerpts %q", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	articleExcerpts(ctx, tr, []string{"https://n.example/cancelled"})
	articleExcerpts(context.Background(), tr, []string{"https://n.example/page?token=abc", "http://n.example/unsafe", "https://127.0.0.1/secret", "https://internal.local/admin"})
	if calls.Load() != 3 {
		t.Error("unsafe destination or cancelled request fetched")
	}
}
