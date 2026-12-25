package sources

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// All fields are untrusted public evidence. Links are candidates for a later
// research step. Reading a page never implicitly loads any linked resources.
type PublicPage struct {
	Title, URL, Text string
	Links            []PublicLink
}

type PublicLink struct{ Title, URL string }

var (
	researchRoute  = regexp.MustCompile(`(?i)^(title|user|username|profile|author|person|paper|doi|doc|version|issue|year|pid|uid|index|view|locale)$`)
	researchAction = regexp.MustCompile(`(?i)(?:^|/)(?:register|follow|unfollow|join|leave|connect|disconnect|remove|revoke|approve|reject|purchase|cart|report-abuse|sign_out|sign_in|sign_up|consent|callback|webhooks?)(?:[/;.]|$)|(?:^|[;/])(?:sessionid|jsessionid|sid|token|signature)=`)
	researchSecret = regexp.MustCompile(`(?i)^(?:access|sid|sessionid|jwt|csrf|xsrf|otp|accesskey|email|mail|password|pwd|authkey|signature|action|intent|redirect_uri|callback|x-amz-.+|x-goog-.+)$`)
)

// CleanResearchURL accepts public HTTPS pages on any domain. Use only routing
// parameters, without credentials, tracking parameters or fragments. Handles
// in path segments (e.g. /@writer) are separate from HTTP user information.
func CleanResearchURL(raw string) string {
	if len(raw) > 1600 || !strings.HasPrefix(raw, "https://") || !utf8.ValidString(raw) ||
		strings.ContainsAny(raw, "\\\r\n\t <>\"") || strings.IndexFunc(raw, unicode.IsSpace) >= 0 {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || !PublicURL("https://"+u.Host) {
		return ""
	}
	u.Host = strings.ToLower(u.Host)
	for _, suffix := range []string{".arpa", ".home", ".corp", ".intranet", ".private", ".localdomain", ".alt"} {
		if strings.HasSuffix(u.Host, suffix) {
			return ""
		}
	}
	if !utf8.ValidString(u.Path) || privatePath.MatchString(u.Path) || researchAction.MatchString(u.Path) ||
		strings.ContainsAny(u.Path, "\\%<>") || strings.IndexFunc(u.Path, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
		return ""
	}
	for _, segment := range strings.Split(u.Path, "/") {
		if strings.Contains(strings.TrimPrefix(segment, "@"), "@") {
			return ""
		}
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return ""
	}
	for key, values := range q {
		route := researchRoute.MatchString(key)
		if researchSecret.MatchString(key) || (!route && secretQuery.MatchString(key)) {
			return ""
		}
		if (!route && !publicParam.MatchString(key)) || len(values) != 1 || !paramValue.MatchString(values[0]) {
			q.Del(key)
		}
	}
	u.Fragment, u.RawFragment, u.ForceQuery, u.RawQuery = "", "", false, q.Encode()
	return u.String()
}

// SafeResearchURL is only a lexical check. The publicDial transport also
// resolves and validates every address at connection time, including redirects.
func SafeResearchURL(s string) bool { return CleanResearchURL(s) != "" }

func researchRedirect(r *http.Request, via []*http.Request) error {
	r.Header.Del("Referer")
	dest := CleanResearchURL(r.URL.String())
	if len(via) > 4 || dest == "" {
		return errors.New("unsupported research redirect")
	}
	r.URL, _ = url.Parse(dest)
	return nil
}

// ReadPublicPages returns an aligned result for each URL, with empty entries
// for unavailable pages. One batch shares a deadline and at most six workers.
func ReadPublicPages(ctx context.Context, links []string) []PublicPage {
	return readPublicPages(ctx, client().Transport, links)
}

func readPublicPages(ctx context.Context, transport http.RoundTripper, links []string) []PublicPage {
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	c := &http.Client{Transport: transport, Timeout: 8 * time.Second, CheckRedirect: researchRedirect}
	out := make([]PublicPage, len(links))
	var wg sync.WaitGroup
	const workers = 6
	for i := 0; i < min(workers, len(links)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := i; j < len(links) && ctx.Err() == nil; j += workers {
				if raw := CleanResearchURL(links[j]); raw != "" {
					u, _ := url.Parse(raw)
					out[j] = readPublicPage(ctx, c, u)
				}
			}
		}()
	}
	wg.Wait()
	return out
}

func readPublicPage(ctx context.Context, c *http.Client, target *url.URL) PublicPage {
	raw, src, kind, ok := feedGet(ctx, c, target, 2<<20, "text/html", "application/xhtml+xml", "text/plain", "text/markdown")
	if !ok || src == nil || !utf8.Valid(raw) || restrictedMarkup.Match(raw) {
		return PublicPage{}
	}
	page := PublicPage{URL: src.String()}
	switch kind {
	case "text/plain", "text/markdown":
		page.Text = feedText(string(raw))
	default:
		seen := map[string]bool{page.URL: true}
		content := readVisiblePage(raw, src, func(href, text string) {
			if len(page.Links) >= 36 || len(href) > 1600 || href == "" || href[0] == '#' {
				return
			}
			u, err := src.Parse(href)
			if err != nil {
				return
			}
			dest := CleanResearchURL(u.String())
			if dest == "" || seen[dest] {
				return
			}
			label := brief(feedText(text), 180)
			if label == "" {
				return
			}
			seen[dest] = true
			page.Links = append(page.Links, PublicLink{Title: label, URL: dest})
		})
		page.Title, page.Text = content.title, content.body
	}
	if page.Text == "" || restrictedText.MatchString(page.Title+" "+page.Text) || ctx.Err() != nil {
		return PublicPage{}
	}
	if page.Title == "" {
		page.Title = src.Hostname()
	}
	page.Title, page.Text = brief(page.Title, 220), brief(page.Text, 12000)
	return page
}
