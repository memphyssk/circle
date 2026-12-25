package sources

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
	"golang.org/x/net/html"
)

// A seed is a canonical feed or a public YouTube identity lookup. Never
// request a URL, query string or arbitrary publisher supplied in a post.
var sharedVideo = regexp.MustCompile(`^[a-zA-Z0-9_-]{11}$`)

func DiscoverySeed(raw string) (kind, seed string) {
	if len(raw) > 1600 || strings.ContainsAny(raw, "\r\n\t \\<>\"") {
		return "", ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host != u.Hostname() {
		return "", ""
	}
	host := strings.ToLower(u.Host)
	path := strings.TrimSuffix(u.Path, "/")
	if name, ok := strings.CutSuffix(host, ".substack.com"); ok && publication.MatchString(name) && name != "www" && name != "substack" && name != "app" && name != "open" && name != "api" {
		if path == "" || path == "/feed" || article.MatchString(path) {
			return "Substack", "https://" + host + "/feed"
		}
		return "", ""
	}
	var video string
	switch {
	case host == "youtu.be":
		video = strings.TrimPrefix(path, "/")
	case youtubeHost(host):
		p := strings.Split(strings.TrimPrefix(path, "/"), "/")
		switch {
		case path == "/watch":
			video = u.Query().Get("v")
		case len(p) == 2 && (p[0] == "shorts" || p[0] == "live"):
			video = p[1]
		case youtubeHandle.MatchString(p[0]):
			return "YouTube", "https://www.youtube.com/" + url.PathEscape(p[0])
		default:
			if feed, e := FeedURL("YouTube", raw); e == nil {
				return "YouTube", feed
			}
		}
	}
	if sharedVideo.MatchString(video) {
		return "YouTube", "https://www.youtube.com/watch?v=" + video
	}
	return "", ""
}

func discoveryClient() *http.Client {
	c := client()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}

func ResolveDiscovery(ctx context.Context, seed string) (string, error) {
	return resolveDiscovery(ctx, discoveryClient(), seed)
}

func resolveDiscovery(ctx context.Context, c *http.Client, seed string) (string, error) {
	kind, target := DiscoverySeed(seed)
	if kind == "" || target != seed {
		return "", errors.New("Unknown publication or channel.")
	}
	if feed, e := FeedURL(kind, target); e == nil && feed == target {
		return feed, nil
	}
	if kind == "YouTube" && strings.HasPrefix(target, "https://www.youtube.com/@") {
		return resolveYouTube(ctx, c, target)
	}
	// For individual videos read the publisher identifier from the page's
	// structured metadata. Do not treat recommended-channel links as ownership.
	if kind != "YouTube" || !strings.HasPrefix(target, "https://www.youtube.com/watch?v=") {
		return "", errors.New("Unrecognized video address.")
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if e != nil {
		return "", e
	}
	req.Header.Set("User-Agent", "Circle desktop feed reader")
	resp, e := c.Do(req)
	if e != nil {
		return "", errors.New("Video metadata unavailable.")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		z := html.NewTokenizer(io.LimitReader(resp.Body, 2<<20))
		for {
			typ := z.Next()
			if typ == html.ErrorToken {
				break
			}
			if typ == html.TextToken {
				// Some watch pages supply structured player data instead of a meta
				// element. Bind the channel to this video, ignoring recommendations.
				if player, ok := strings.CutPrefix(strings.TrimSpace(string(z.Text())), "var ytInitialPlayerResponse ="); ok {
					var data struct {
						VideoDetails struct{ VideoID, ChannelID string }
					}
					if json.NewDecoder(strings.NewReader(player)).Decode(&data) == nil &&
						data.VideoDetails.VideoID == strings.TrimPrefix(target, "https://www.youtube.com/watch?v=") &&
						channelID.MatchString(data.VideoDetails.ChannelID) {
						return FeedURL("YouTube", data.VideoDetails.ChannelID)
					}
				}
				continue
			}
			if typ != html.StartTagToken && typ != html.SelfClosingTagToken {
				continue
			}
			t := z.Token()
			if t.Data != "meta" {
				continue
			}
			var prop, content string
			for _, attr := range t.Attr {
				switch attr.Key {
				case "itemprop":
					prop = attr.Val
				case "content":
					content = attr.Val
				}
			}
			if prop == "channelId" && channelID.MatchString(content) {
				return FeedURL("YouTube", content)
			}
		}
	}
	return "", errors.New("Video metadata did not identify a channel.")
}

// Automatic subscriptions use a narrower scope than manually entered custom
// domains, including on later refreshes and after restoring a saved workspace.
func FetchDiscovered(ctx context.Context, kind, raw string, now time.Time) (string, []editor.Story, error) {
	k, target := DiscoverySeed(raw)
	if k == "" || k != kind || target != raw {
		return "", nil, errors.New("Unsupported discovery address.")
	}
	if canonical, e := FeedURL(kind, target); e != nil || canonical != target {
		return "", nil, errors.New("Missing canonical feed.")
	}
	return fetch(ctx, discoveryClient(), kind, target, now)
}
