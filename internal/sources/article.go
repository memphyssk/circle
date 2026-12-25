package sources

import (
	"context"
	"net/http"
	"time"
	"unicode/utf8"
)

// ArticleExcerpts reads at most four public articles in parallel. Each output
// stays aligned with its input link, including empty slots for unreadable pages.
// Use the anonymous, DNS-pinned feed transport without following redirects,
// downloading embedded resources or sending credentials to a publisher.
func ArticleExcerpts(ctx context.Context, links []string) []string {
	return articleExcerpts(ctx, client().Transport, links)
}

func articleExcerpts(ctx context.Context, transport http.RoundTripper, links []string) []string {
	c := &http.Client{Transport: transport, Timeout: 6 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	out := make([]string, min(4, len(links)))
	feedBatch(len(out), func(i int) {
		data, source, kind, ok := feedGet(ctx, c, feedURL(links[i], false), 2<<20, "text/html", "application/xhtml+xml", "text/plain")
		if !ok || !utf8.Valid(data) || restrictedMarkup.Match(data) {
			return
		}
		var page feedArticle
		if kind == "text/plain" {
			page.body = feedText(string(data))
		} else {
			page = readFeedPage(data, source)
		}
		if !restrictedText.MatchString(page.title + " " + page.body) {
			out[i] = brief(page.body, 2400)
		}
	})
	return out
}
