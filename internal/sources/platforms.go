package sources

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var (
	publication   = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	subreddit     = regexp.MustCompile(`^[a-z0-9][a-z0-9_]{1,20}$`)
	subredditPath = regexp.MustCompile(`^/r/([a-z0-9_]+)(?:/new)?(?:/\.rss)?$`)
	article       = regexp.MustCompile(`^/p/[a-zA-Z0-9_-]+/?$`)
	youtubeHandle = regexp.MustCompile(`^@[\p{L}\p{N}\p{M}_.·-]{1,40}$`)
	videoID       = regexp.MustCompile(`^[A-Za-z0-9_-]{1,48}$`)
)

func youtubeHost(host string) bool {
	switch strings.ToLower(host) {
	case "www.youtube.com", "youtube.com", "m.youtube.com":
		return true
	}
	return false
}

func platformURL(kind, raw string) (string, error) {
	raw = strings.ToLower(raw)
	if kind == "Substack" {
		if publication.MatchString(raw) && raw != "www" && raw != "substack" {
			return "https://" + raw + ".substack.com/feed", nil
		}
		if !strings.HasPrefix(raw, "https://") && strings.HasSuffix(strings.Split(raw, "/")[0], ".substack.com") {
			raw = "https://" + raw
		}
		if PublicURL(raw) && !strings.ContainsAny(raw, "?#") {
			u, _ := url.Parse(raw)
			path := strings.TrimSuffix(u.EscapedPath(), "/")
			if (path == "/feed" || path == "") && u.Host != "substack.com" && u.Host != "www.substack.com" {
				return "https://" + u.Host + "/feed", nil
			}
		}
		return "", errors.New("Enter a publication name, a publication.substack.com address or its public HTTPS home page. Leave off tracking codes and private links.")
	}
	if kind == "Reddit" {
		if strings.HasPrefix(raw, "reddit.com/") || strings.HasPrefix(raw, "www.reddit.com/") || strings.HasPrefix(raw, "old.reddit.com/") {
			raw = "https://" + raw
		}
		if PublicURL(raw) && !strings.ContainsAny(raw, "?#") {
			u, _ := url.Parse(raw)
			if u.Host == "reddit.com" || u.Host == "www.reddit.com" || u.Host == "old.reddit.com" {
				raw = u.EscapedPath()
			}
		}
		if strings.HasPrefix(raw, "r/") {
			raw = "/" + raw
		}
		if match := subredditPath.FindStringSubmatch(strings.TrimSuffix(raw, "/")); match != nil {
			raw = match[1]
		}
		if subreddit.MatchString(raw) && raw != "all" && raw != "popular" && raw != "friends" && raw != "mod" && !strings.HasPrefix(raw, "u_") {
			return "https://www.reddit.com/r/" + raw + "/new/.rss", nil
		}
		return "", errors.New("Enter one public community, such as r/programming, or its Reddit community URL.")
	}
	return "", errors.New("Unknown source.")
}

// PublicID returns a stable, useful label before the first successful fetch.
func PublicID(kind, raw string) string {
	if u, e := url.Parse(raw); e == nil {
		switch kind {
		case "Reddit":
			return strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), "/new/.rss")
		case "YouTube":
			return u.Query().Get("channel_id")
		case "Substack", "Podcast":
			return u.Hostname()
		}
	}
	return kind
}

// ResolveYouTube accepts handles only here, never in scheduled fetches. The
// saved feed has the immutable channel ID even if the owner changes handles.
func ResolveYouTube(ctx context.Context, raw string) (string, error) {
	return resolveYouTube(ctx, client(), strings.TrimSpace(raw))
}

func resolveYouTube(ctx context.Context, c *http.Client, raw string) (string, error) {
	if target, err := FeedURL("YouTube", raw); err == nil {
		return target, nil
	}
	handle := raw
	if strings.HasPrefix(raw, "youtube.com/") || strings.HasPrefix(raw, "www.youtube.com/") || strings.HasPrefix(raw, "m.youtube.com/") {
		raw = "https://" + raw
	}
	if u, e := url.Parse(raw); e == nil && u.Scheme == "https" && u.User == nil && youtubeHost(u.Host) {
		handle = strings.Split(strings.TrimPrefix(u.Path, "/"), "/")[0]
	}
	if !youtubeHandle.MatchString(handle) {
		return "", errors.New("Enter a YouTube @handle, a channel URL or a channel ID starting with UC.")
	}
	// Never send an input URL, userinfo, share parameters or cookies.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.youtube.com/"+url.PathEscape(handle), nil)
	if err != nil {
		return "", errors.New("Invalid channel handle.")
	}
	req.Header.Set("User-Agent", "Circle desktop feed reader")
	lookup := *c
	lookup.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		r.Header.Del("Referer")
		if len(via) > 3 || r.URL.Scheme != "https" || r.URL.User != nil || !youtubeHost(r.URL.Host) {
			return errors.New("Channel lookup redirected outside YouTube")
		}
		return nil
	}
	resp, e := lookup.Do(req)
	if e != nil {
		return "", errors.New("Could not reach YouTube. Try the channel ID starting with UC.")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		z := html.NewTokenizer(io.LimitReader(resp.Body, 2<<20))
		for {
			typ := z.Next()
			if typ == html.ErrorToken || typ == html.EndTagToken && z.Token().Data == "head" {
				break
			}
			if typ != html.StartTagToken && typ != html.SelfClosingTagToken {
				continue
			}
			t := z.Token()
			if t.Data == "body" {
				break
			}
			if t.Data != "link" && t.Data != "meta" {
				continue
			}
			attrs := map[string]string{}
			for _, a := range t.Attr {
				attrs[a.Key] = a.Val
			}
			candidate := ""
			switch {
			case t.Data == "link" && (attrs["rel"] == "canonical" || attrs["rel"] == "alternate" && attrs["type"] == "application/rss+xml"):
				candidate = attrs["href"]
			case t.Data == "meta" && (attrs["itemprop"] == "channelId" || attrs["property"] == "og:url"):
				candidate = attrs["content"]
			}
			if target, err := FeedURL("YouTube", candidate); err == nil {
				return target, nil
			}
		}
	}
	return "", errors.New("YouTube did not return a channel ID for that handle. Paste the /channel/ URL or the ID starting with UC.")
}

// Only carry canonical public links into the news index and evidence cards.
// A Reddit discussion is the source even for submissions linking elsewhere.
func entryURL(kind, raw, origin string) string {
	if !PublicURL(raw) {
		return ""
	}
	u, _ := url.Parse(raw)
	u.Host = strings.ToLower(u.Host)
	switch kind {
	case "Reddit":
		link, community := RedditLink(raw)
		if origin != "" && !strings.EqualFold(PublicID(kind, origin), community) {
			return ""
		}
		return link
	case "Substack":
		if !article.MatchString(u.Path) || origin != "" && u.Host != PublicID(kind, origin) {
			return ""
		}
		return "https://" + u.Host + strings.TrimSuffix(u.Path, "/")
	case "YouTube":
		if !youtubeHost(u.Host) {
			return ""
		}
		if id := u.Query().Get("v"); u.Path == "/watch" && videoID.MatchString(id) {
			return "https://www.youtube.com/watch?v=" + id
		}
		if id, ok := strings.CutPrefix(u.Path, "/shorts/"); ok && videoID.MatchString(id) {
			return "https://www.youtube.com/shorts/" + id
		}
		return ""
	}
	return raw
}
