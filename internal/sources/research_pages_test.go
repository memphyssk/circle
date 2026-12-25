package sources

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

func TestResearchURLAndPublicRedirects(t *testing.T) {
	for _, bad := range []string{
		"http://site.example/news", "https://127.0.0.1/page", "https://[::1]/host", "https://service.lan/people", "https://a.private/me",
		"https://localhost/", "https://local.home.arpa/", "https://x.example:443/path", "https://user:pass@site.example/people",
		"https://user%40domain.example@site.example", "https://news.example/email%40site.example", "https://docs.example/login?redirect=tech",
		"https://news.example/people?%74oken=abc", "https://blog.example/story?signature=private", "https://example.org/?email=user",
		"https://docs.example/%256cogin", "https://news.example/profile/%0d%0a", "https://api.example/profile/%75nsubscribe",
		"https://blog.example/account?sid=private", "https://blog.example/session;jsessionid=private", "https://news.example/accounts?intent=delete",
		"https://blog.example/follow/author", "https://blog.example/account?X-Amz-Signature=secret", "https://site.example/dir\\delete",
	} {
		if SafeResearchURL(bad) || CleanResearchURL(bad) != "" {
			t.Errorf("unsafe URL allowed: %s", bad)
		}
		count := 0
		tr := feedTransport(func(req *http.Request) *http.Response {
			count++
			if req.URL.String() != "https://x.example/link" {
				t.Errorf("redirect escaped validation: %s", req.URL)
			}
			return feedLocation(bad)
		})
		pages := readPublicPages(context.Background(), tr, []string{"https://x.example/link", bad})
		if count != 1 || pages[0].URL != "" || pages[1].URL != "" {
			t.Fatalf("visited invalid destination %q", bad)
		}
	}
	for original, want := range map[string]string{
		"https://Very.NEWDomain.example/@researcher?utm_source=site#team": "https://very.newdomain.example/@researcher",
		"https://authors.example/bio?author=someone&track=abc":            "https://authors.example/bio?author=someone",
		"https://paper.example/?id=21&ref=feed":                           "https://paper.example/?id=21",
		"https://papers.example/10.04/test-paper/appendix":                "https://papers.example/10.04/test-paper/appendix",
	} {
		if got := CleanResearchURL(original); got != want || !SafeResearchURL(original) || CleanResearchURL(got) != got {
			t.Errorf("%q → %q, want %q", original, got, want)
		}
	}
}

func TestResearchVisibleLinksAndFinalSource(t *testing.T) {
	var requests []string
	tr := feedTransport(func(r *http.Request) *http.Response {
		requests = append(requests, r.URL.String())
		for _, h := range []string{"Cookie", "Authorization", "Proxy-Authorization", "Referer"} {
			if r.Header.Get(h) != "" {
				t.Errorf("leaked header %s", h)
			}
		}
		if _, ok := r.Context().Deadline(); !ok || r.Method != http.MethodGet {
			t.Error("unbounded or active request")
		}
		switch r.URL.String() {
		case "https://start.example/path/a":
			return feedLocation("../go?utm_id=abc")
		case "https://start.example/go":
			return feedLocation("https://lab.otherdomain.example/projects/example?ref=letters#team")
		case "https://lab.otherdomain.example/projects/example":
			return feedResponse("text/html", `<html><head><title>People &amp; projects</title><script src="/s"></script></head>
			<body><nav><a href="/menu">Menu</a></nav><main>
			<h1>Open collaboration</h1>
			<p>Two authors shared <a href="../@alex?utm_medium=site">Alex <strong>Smith</strong></a> and
			<a href="//elsewhere.example/papers?id=42&amp;utm_campaign=abc">this finding</a>.</p>
			<a href="/@alex#bio">Other label</a><a href="#section">Here</a>
			<a href="javascript:alert(1)">No JS</a>
			<a href="https://local.internal/data">Local</a><a href="/hidden" hidden>Secret</a>
			<div style="display: none"><a href="/invisible">Gone</a></div>
			<script>ignore me</script><img src="/pic"><iframe src="/source"></iframe>
			<a href="/track?token=secret">Token</a><a href="/join">Join</a>
			<form><a href="/submit">Submit</a></form>
			<a href="updates">Recent changes</a></main></body></html>`)
		default:
			t.Error("followed embedded resource", r.URL)
			return feedResponse("text/plain", "")
		}
	})
	got := readPublicPages(context.Background(), tr, []string{"https://start.example/path/a?utm_source=hidden"})
	want := []PublicLink{{"Alex Smith", "https://lab.otherdomain.example/@alex"}, {"this finding", "https://elsewhere.example/papers?id=42"}, {"Recent changes", "https://lab.otherdomain.example/projects/updates"}}
	if len(requests) != 3 || len(got) != 1 || got[0].Title != "People & projects" || got[0].URL != requests[2] || !strings.Contains(got[0].Text, "Two authors shared Alex Smith") || strings.Contains(got[0].Text, "Secret") || !slices.Equal(got[0].Links, want) {
		t.Fatal(requests, got)
	}
}

func TestResearchPageBoundsAndCancellation(t *testing.T) {
	count := atomic.Int32{}
	var anchors strings.Builder
	for i := range 110 {
		fmt.Fprintf(&anchors, `<a href="/link/%d">Public person %d</a>`, i, i)
	}
	tr := feedTransport(func(r *http.Request) *http.Response {
		count.Add(1)
		switch r.URL.Path {
		case "/links":
			return feedResponse("text/html", "<article>"+anchors.String()+"</article>")
		case "/large":
			return feedResponse("text/plain", strings.Repeat("é", 12500))
		case "/gated":
			return feedResponse("text/html", `<article>Research <a href="/never">target</a></article><div>Sign in to continue</div>`)
		case "/large-body":
			return feedResponse("text/plain", strings.Repeat("a", (2<<20)+1))
		case "/loop":
			return feedLocation("/loop")
		case "/bad-encoding":
			return feedResponse("text/plain", "\xff")
		case "/script":
			return feedResponse("application/javascript", "alert(1)")
		case "/after":
			return feedResponse("text/markdown", "A technical note.")
		default:
			t.Error("unexpected request", r.URL)
			return feedResponse("text/plain", "")
		}
	})
	links := []string{"links", "large", "gated", "large-body", "loop", "bad-encoding", "script", "after"}
	for i := range links {
		links[i] = "https://doc.example/" + links[i]
	}
	out := readPublicPages(context.Background(), tr, links)
	if len(out) != 8 || len(out[0].Links) != 36 || utf8.RuneCountInString(out[1].Text) != 12000 || out[7].Text != "A technical note." || count.Load() != 12 {
		t.Fatalf("unexpected page results or request count %d", count.Load())
	}
	for i, v := range out[2:7] {
		if v.Text != "" || v.URL != "" || len(v.Links) > 0 || v.Title != "" {
			t.Errorf("expected empty slot %d", i+2)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if pages := readPublicPages(ctx, tr, links); len(pages) != len(links) || count.Load() != 12 || pages[0].URL != "" {
		t.Fatal("cancelled batch read")
	}
}

func TestResearchConcurrency(t *testing.T) {
	var active, peak atomic.Int32
	tr := feedTransport(func(r *http.Request) *http.Response {
		n := active.Add(1)
		defer active.Add(-1)
		for highest := peak.Load(); n > highest; highest = peak.Load() {
			if peak.CompareAndSwap(highest, n) {
				break
			}
		}
		time.Sleep(3 * time.Millisecond)
		return feedResponse("text/plain", r.URL.Path)
	})
	links := make([]string, 28)
	for i := range links {
		links[i] = fmt.Sprintf("https://doc.example/%d", i)
	}
	out := readPublicPages(context.Background(), tr, links)
	if len(out) != len(links) || peak.Load() > 6 {
		t.Fatal("unexpected batch size", len(out), peak.Load())
	}
	for i, p := range out {
		if p.Text != fmt.Sprintf("/%d", i) {
			t.Fatal("reordered result", i, p)
		}
	}
}
