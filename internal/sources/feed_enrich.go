package sources

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	xhtml "golang.org/x/net/html"
)

// FeedEnrichment is transient evidence for a single post. All content is
// untrusted, including text in screenshots and transcripts.
type FeedEnrichment struct {
	Articles []string
	Images   []string
	Failed   int
}

// EnrichFeed reads only anonymous, public resources. Never reuse the browser's
// authenticated session. The transport in client pins DNS answers on each dial.
func EnrichFeed(ctx context.Context, links, images []string) FeedEnrichment {
	return enrichFeed(ctx, client().Transport, links, images)
}

const (
	maxFeedImageBytes = 6_000_000 // aggregate, including data URL overhead
	maxFeedImageSize  = 8 << 20   // downloaded, before decoding
)

var (
	cdnQuery    = regexp.MustCompile(`^e=[0-9]{9,13}&v=beta&t=[A-Za-z0-9_-]{16,128}$`)
	privatePath = regexp.MustCompile(`(?i)(^|/)(\.{1,2}|login|logout|sign-?(in|out|up)|oauth2?|auth|authorize|password|token|confirm|activate|verify|subscribe|unsubscribe|opt-?out|checkout|payment|invitations?|accept|decline|reset|delete)([/._-]|$)`)
	secretQuery = regexp.MustCompile(`(?i)(token|pass(word|wd)?|authorization|auth|secret|signature|session|credential|cookie|oauth|^((api[_-]?)?key|sig|code|jwt|ticket|t)$)`)
	publicParam = regexp.MustCompile(`^(id|item|story|article|article_id|p|page|v|format|name|w|h|width|height|quality|q|lang)$`)
	paramValue  = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,48}$`)
)

// Keep only public routing and image rendition parameters. Validate even the
// resolved destination of a relative link or shortener before requesting it.
func feedURL(raw string, media bool) *url.URL {
	if !PublicURL(raw) {
		return nil
	}
	u, _ := url.Parse(raw)
	if privatePath.MatchString(u.Path) || strings.ContainsAny(u.Path, "@\\\r\n\t%") {
		return nil
	}
	// LinkedIn serves feed photographs from this CDN using expiring rendition
	// URLs. Permit the signature for an image download on this host alone.
	// Never include it in article sources, redirects or model inputs.
	u.Host = strings.ToLower(u.Host)
	u.Fragment, u.RawFragment, u.ForceQuery = "", "", false
	if media && u.Host == "media.licdn.com" && strings.HasPrefix(u.EscapedPath(), "/dms/image/") && cdnQuery.MatchString(u.RawQuery) {
		return u
	}
	params, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil
	}
	for key, values := range params {
		if secretQuery.MatchString(key) {
			return nil
		}
		if !publicParam.MatchString(key) || len(values) != 1 || !paramValue.MatchString(values[0]) {
			params.Del(key)
		}
	}
	u.RawQuery = params.Encode()
	return u
}

func feedRedirect(r *http.Request, via []*http.Request) error {
	r.Header.Del("Referer")
	dest := feedURL(r.URL.String(), false)
	if len(via) > 4 || dest == nil {
		return errors.New("unsafe feed redirect")
	}
	r.URL = dest
	return nil
}

func feedTargets(input []string, limit int, media bool, result *FeedEnrichment) []*url.URL {
	var targets []*url.URL
	seen := map[string]bool{}
	for _, raw := range input {
		if len(targets) >= limit {
			break
		}
		u := feedURL(raw, media)
		if u == nil {
			result.Failed++
			continue
		}
		if key := u.String(); !seen[key] {
			targets = append(targets, u)
			seen[key] = true
		}
	}
	return targets
}

// Each slot is unique to its worker, so completion order never changes which
// photo or article is associated with which input.
func feedBatch(n int, work func(int)) {
	var wg sync.WaitGroup
	const workers = 3
	for i := 0; i < min(n, workers); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := i; j < n; j += workers {
				work(j)
			}
		}()
	}
	wg.Wait()
}

func enrichFeed(ctx context.Context, transport http.RoundTripper, links, images []string) FeedEnrichment {
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	c := &http.Client{Transport: transport, Timeout: 7 * time.Second, CheckRedirect: feedRedirect}
	var out FeedEnrichment
	targets := feedTargets(links, 3, false, &out)
	articles := make([]feedArticle, len(targets))
	feedBatch(len(targets), func(i int) {
		articles[i] = fetchArticle(ctx, c, targets[i])
	})
	photos := append([]string(nil), images...)
	seen := make(map[string]bool)
	for _, a := range articles {
		if a.body == "" {
			out.Failed++
			continue
		}
		if seen[a.body] {
			continue
		}
		seen[a.body] = true
		out.Articles = append(out.Articles, a.body)
		if a.image != "" {
			photos = append(photos, a.image)
		}
	}
	targets = feedTargets(photos, 8, true, &out)
	data := make([]string, len(targets))
	// Reserve room for every photo, even when the first few are detailed charts.
	perImage := min(1_500_000, maxFeedImageBytes/max(1, len(targets)))
	feedBatch(len(targets), func(i int) {
		src, _, _, ok := feedGet(ctx, c, targets[i], maxFeedImageSize, "image/jpeg", "image/png", "image/webp", "image/gif")
		if ok && ctx.Err() == nil {
			data[i] = compactFeedImage(src, perImage)
		}
	})
	for _, photo := range data {
		if photo == "" {
			out.Failed++
			continue
		}
		key := Key(photo)
		if !seen[key] {
			out.Images = append(out.Images, photo)
			seen[key] = true
		}
	}
	return out
}

func feedGet(ctx context.Context, c *http.Client, u *url.URL, limit int64, types ...string) ([]byte, *url.URL, string, bool) {
	if u == nil || ctx.Err() != nil {
		return nil, nil, "", false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, nil, "", false
	}
	req.Header.Set("Accept", strings.Join(types, ", "))
	req.Header.Set("User-Agent", "Circle/1.0 (public feed reader)")
	res, err := c.Do(req)
	if err != nil {
		return nil, nil, "", false
	}
	defer res.Body.Close()
	kind, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil || res.StatusCode != http.StatusOK || res.ContentLength > limit {
		return nil, nil, "", false
	}
	for _, allowed := range types {
		if kind == allowed {
			b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
			return b, res.Request.URL, kind, err == nil && len(b) > 0 && int64(len(b)) <= limit
		}
	}
	return nil, nil, "", false
}

// Bound the decoded surface before allocation. Flatten transparency and
// re-encode so no original animation, EXIF data or remote URL reaches the model.
func compactFeedImage(b []byte, budget int) string {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width < 16 || cfg.Height < 16 || cfg.Width > 16000 || cfg.Height > 16000 || int64(cfg.Width)*int64(cfg.Height) > 16_000_000 {
		return ""
	}
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return ""
	}
	const prefix = "data:image/jpeg;base64,"
	long := max(cfg.Width, cfg.Height)
	for size := min(1440, long); size >= 16; size /= 2 {
		dst := image.NewRGBA(image.Rect(0, 0, max(1, cfg.Width*size/long), max(1, cfg.Height*size/long)))
		draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
		var encoded bytes.Buffer
		if jpeg.Encode(&encoded, dst, &jpeg.Options{Quality: 80}) != nil {
			return ""
		}
		if base64.StdEncoding.EncodedLen(encoded.Len())+len(prefix) <= budget {
			return prefix + base64.StdEncoding.EncodeToString(encoded.Bytes())
		}
	}
	return ""
}

type feedArticle struct {
	title, body, image string
	captions           *url.URL
}

var (
	restrictedMarkup = regexp.MustCompile(`(?i)"isAccessibleForFree"\s*:\s*"?false|(?:id|class)\s*=\s*["'][^"']*(?:paywall|login-wall|regwall|subscription-wall)|<input\s[^>]*type\s*=\s*["']?password\b`)
	restrictedText   = regexp.MustCompile(`(?i)\b(?:subscribe|sign in|log ?in|register|create (?:a |an )?(?:free )?account)(?: for free)? to (?:continue|read|unlock|access|view)|\b(?:subscriber|member)s?[- ]only (?:article|story|content)|(?:enable javascript and cookies|verify you are human|checking your browser)`)
)

func fetchArticle(ctx context.Context, c *http.Client, target *url.URL) feedArticle {
	data, source, kind, ok := feedGet(ctx, c, target, 2<<20, "text/html", "application/xhtml+xml", "text/plain", "text/vtt", "application/x-subrip")
	if !ok || !utf8.Valid(data) || restrictedMarkup.Match(data) {
		return feedArticle{}
	}
	var a feedArticle
	switch kind {
	case "text/vtt", "application/x-subrip":
		a.title, a.body = "Transcript", feedCaptions(data)
	case "text/plain":
		a.body = feedText(string(data))
	default:
		a = readFeedPage(data, source)
	}
	if restrictedText.MatchString(a.title + " " + a.body) {
		return feedArticle{}
	}
	if a.captions != nil {
		track, _, _, ok := feedGet(ctx, c, a.captions, 512<<10, "text/vtt", "application/x-subrip", "text/plain")
		if ok && utf8.Valid(track) {
			if transcript := feedCaptions(track); transcript != "" && !restrictedText.MatchString(transcript) {
				a.body = brief(a.body, 4800) + "\nTranscript\n" + transcript
			}
		}
	}
	if utf8.RuneCountInString(a.body) < 40 {
		return feedArticle{}
	}
	if a.title == "" {
		a.title = source.Host
	}
	a.body = brief(brief(a.title, 220)+"\n"+source.String()+"\n"+a.body, 10000)
	return a
}

func feedText(raw string) string {
	return strings.Join(strings.Fields(clean(raw)), " ")
}

func feedReference(source *url.URL, raw string) *url.URL {
	if raw == "" || len(raw) > 1600 {
		return nil
	}
	dest, err := source.Parse(raw)
	if err != nil {
		return nil
	}
	return feedURL(dest.String(), false)
}

// Tokenize only visible text. Do not execute scripts, inspect embedded state,
// follow links in the body, or substitute a description for a missing article.
func readFeedPage(data []byte, source *url.URL) feedArticle {
	return readVisiblePage(data, source, nil)
}

// Optional research callbacks receive the href and visible words inside an
// anchor. Hidden elements share the same exclusion rules as the article.
func readVisiblePage(data []byte, source *url.URL, onLink func(string, string)) feedArticle {
	z := xhtml.NewTokenizer(bytes.NewReader(data))
	type section struct {
		href                                  string
		anchorStart                           int
		tag                                   string
		hidden, article, main, title, heading bool
	}
	stack := []section{{}}
	var a feedArticle
	var title, heading, article, main, body strings.Builder
	var english bool
	for {
		current := stack[len(stack)-1]
		switch z.Next() {
		case xhtml.ErrorToken:
			if z.Err() != io.EOF {
				return feedArticle{}
			}
			if a.title == "" {
				a.title = feedText(title.String())
			}
			if a.title == "" {
				a.title = feedText(heading.String())
			}
			for _, text := range []*strings.Builder{&article, &main, &body} {
				if text.Len() > 0 {
					a.body = feedText(text.String())
					if a.body != "" {
						break
					}
				}
			}
			// Some sites keep the gate outside the article container.
			if restrictedText.MatchString(feedText(body.String())) {
				return feedArticle{}
			}
			if a.body == feedText(heading.String()) {
				a.body = ""
			}
			return a
		case xhtml.TextToken:
			if current.hidden {
				continue
			}
			text := strings.TrimSpace(string(z.Text()))
			if text == "" {
				continue
			}
			if current.title {
				title.WriteString(text + " ")
				continue
			}
			if current.heading {
				heading.WriteString(text + " ")
			}
			if current.article {
				article.WriteString(text + " ")
			}
			if current.main {
				main.WriteString(text + " ")
			}
			body.WriteString(text + " ")
		case xhtml.EndTagToken:
			name, _ := z.TagName()
			for i := len(stack) - 1; i > 0; i-- {
				if stack[i].tag == string(name) {
					if link := stack[i]; link.href != "" && onLink != nil {
						onLink(link.href, body.String()[link.anchorStart:])
					}
					stack = stack[:i]
					break
				}
			}
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			t := z.Token()
			attr := func(key string) string {
				for _, item := range t.Attr {
					if item.Key == key {
						return strings.TrimSpace(item.Val)
					}
				}
				return ""
			}
			switch t.Data {
			case "meta":
				if !current.hidden {
					switch strings.ToLower(attr("property")) {
					case "og:title":
						a.title = feedText(attr("content"))
					case "og:image", "og:image:secure_url":
						if href := feedReference(source, attr("content")); a.image == "" && href != nil {
							a.image = href.String()
						}
					}
				}
				continue
			case "track":
				kind := strings.ToLower(attr("kind"))
				en := strings.HasPrefix(strings.ToLower(attr("srclang")), "en")
				if !current.hidden && (kind == "captions" || kind == "subtitles") && (a.captions == nil || en && !english) {
					if href := feedReference(source, attr("src")); href != nil {
						a.captions, english = href, en
					}
				}
				continue
			case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "param", "source", "wbr":
				continue
			case "script", "style", "noscript", "template", "nav", "footer", "aside", "form", "button", "svg", "iframe", "dialog":
				current.hidden = true
			case "title":
				current.title = true
			case "h1":
				current.heading = true
			case "article":
				current.article = true
			case "main":
				current.main = true
			}
			if t.Type == xhtml.SelfClosingTagToken {
				continue
			}
			if len(stack) >= 256 {
				return feedArticle{}
			}
			current.tag = t.Data
			style := strings.Join(strings.Fields(strings.ToLower(attr("style"))), "")
			for _, item := range t.Attr {
				if item.Key == "hidden" {
					current.hidden = true
				}
			}
			current.hidden = current.hidden || strings.EqualFold(attr("aria-hidden"), "true") || strings.Contains(style, "display:none") || strings.Contains(style, "visibility:hidden")
			switch attr("role") {
			case "navigation", "contentinfo", "complementary":
				current.hidden = true
			case "main":
				current.main = true
			}
			current.href = ""
			if onLink != nil && !current.hidden && t.Data == "a" {
				current.href, current.anchorStart = attr("href"), body.Len()
			}
			stack = append(stack, current)
		}
	}
}

func feedCaptions(data []byte) string {
	text := strings.ReplaceAll(strings.TrimPrefix(string(data), "\ufeff"), "\r", "")
	var out strings.Builder
	var previous string
	for _, block := range strings.Split(text, "\n\n") {
		_, rest, found := strings.Cut(block, "-->")
		if !found || strings.HasPrefix(strings.TrimSpace(block), "NOTE") {
			continue
		}
		_, content, ok := strings.Cut(rest, "\n")
		line := cleanTitle(content, 1200)
		if ok && line != "" && line != previous {
			out.WriteString(line + " ")
			previous = line
		}
	}
	return feedText(out.String())
}
