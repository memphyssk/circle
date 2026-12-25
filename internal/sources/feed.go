package sources

import (
	"context"
	"encoding/xml"
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

var channelID = regexp.MustCompile(`^UC[0-9A-Za-z_-]{22}$`)
var dnsName = regexp.MustCompile(`^[A-Za-z0-9.\-]+\.[A-Za-z]{2,63}$`)
var markup = regexp.MustCompile(`<[^>]*>`)
var notInternet = []string{
	"0.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24",
	"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/3",
	"64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20",
}

func PublicURL(raw string) bool {
	if len(raw) > 1600 || !strings.HasPrefix(raw, "https://") || strings.ContainsAny(raw, "@\r\n \t\\<>") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Host != u.Hostname() || !dnsName.MatchString(u.Hostname()) {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if !publication.MatchString(label) {
			return false
		}
	}
	for _, suffix := range []string{".internal", ".local", ".localhost", ".lan", ".home.arpa", ".onion"} {
		if strings.HasSuffix(host, suffix) {
			return false
		}
	}
	return true
}
func internet(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, raw := range notInternet {
		if netip.MustParsePrefix(raw).Contains(ip) {
			return false
		}
	}
	return true
}

// Resolve once and dial the exact validated address. TLS still authenticates
// the URL host. No local proxies, cookies or account headers are involved.
func publicDial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, e := net.SplitHostPort(addr)
	if e != nil || port != "443" {
		return nil, errors.New("HTTPS only")
	}
	ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if e != nil || len(ips) == 0 {
		return nil, errors.New("Could not resolve the feed host")
	}
	for _, ip := range ips {
		if !internet(ip) {
			return nil, errors.New("Feed resolved to a nonpublic address")
		}
	}
	d := net.Dialer{Timeout: 4 * time.Second}
	for _, ip := range ips {
		if c, e := d.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), port)); e == nil {
			return c, nil
		}
	}
	return nil, errors.New("Could not connect to the feed")
}
func client() *http.Client {
	return &http.Client{Timeout: 14 * time.Second, Transport: &http.Transport{DialContext: publicDial, DisableKeepAlives: true, MaxResponseHeaderBytes: 64 << 10, TLSHandshakeTimeout: 6 * time.Second},
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			r.Header.Del("Referer")
			if len(via) > 4 || !PublicURL(r.URL.String()) {
				return errors.New("Unsafe redirect")
			}
			return nil
		}}
}

func FeedURL(kind, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if kind == "Substack" || kind == "Reddit" {
		return platformURL(kind, raw)
	}
	if kind == "YouTube" {
		if strings.HasPrefix(raw, "youtube.com/") || strings.HasPrefix(raw, "www.youtube.com/") || strings.HasPrefix(raw, "m.youtube.com/") {
			raw = "https://" + raw
		}
		channel := raw
		if PublicURL(raw) {
			u, _ := url.Parse(raw)
			if youtubeHost(u.Host) {
				if strings.HasPrefix(u.Path, "/channel/") {
					channel = strings.Split(strings.TrimPrefix(u.Path, "/channel/"), "/")[0]
				}
				if u.Path == "/feeds/videos.xml" || u.Path == "/xml/feeds/videos.xml" {
					channel = u.Query().Get("channel_id")
				}
			}
		}
		if !channelID.MatchString(channel) {
			return "", errors.New("Paste the YouTube channel ID starting with UC or a youtube.com/channel/… link.")
		}
		return "https://www.youtube.com/feeds/videos.xml?channel_id=" + channel, nil
	}
	if kind != "Podcast" || !PublicURL(raw) {
		return "", errors.New("Enter a public HTTPS podcast RSS or Atom feed address.")
	}
	u, _ := url.Parse(raw)
	if u.Fragment != "" || u.RawQuery != "" {
		return "", errors.New("Use a public podcast feed without query tokens or a fragment.")
	}
	return raw, nil
}

type feedEntry struct {
	Content     string `xml:"content"`
	Encoded     string `xml:"encoded"`
	Title       string `xml:"title"`
	Summary     string `xml:"summary"`
	Description string `xml:"description"`
	Published   string `xml:"published"`
	Updated     string `xml:"updated"`
	PubDate     string `xml:"pubDate"`
	Links       []struct {
		Href string `xml:"href,attr"`
		Rel  string `xml:"rel,attr"`
		Body string `xml:",chardata"`
	} `xml:"link"`
	Media struct {
		Description string `xml:"description"`
	} `xml:"group"`
	GUID string `xml:"guid"`
}

func cleanTitle(raw string, n int) string {
	return brief(strings.Join(strings.Fields(clean(markup.ReplaceAllString(html.UnescapeString(raw), " "))), " "), n)
}
func parseFeed(reader io.Reader, kind string, now time.Time) (string, []editor.Story, error) {
	return parseFeedFrom(reader, kind, "", now)
}
func parseFeedFrom(reader io.Reader, kind, origin string, now time.Time) (string, []editor.Story, error) {
	var root struct {
		Title    string      `xml:"title"`
		Episodes []feedEntry `xml:"entry"`
		Channel  struct {
			Title string      `xml:"title"`
			Items []feedEntry `xml:"item"`
		} `xml:"channel"`
	}
	data, e := io.ReadAll(io.LimitReader(reader, (5<<20)+1))
	if e != nil || len(data) > 5<<20 || xml.Unmarshal(data, &root) != nil {
		return "", nil, errors.New("Expected a readable RSS or Atom feed under 5 MB.")
	}
	title, entries := root.Title, root.Episodes
	if len(root.Channel.Items) > 0 {
		title, entries = root.Channel.Title, root.Channel.Items
	}
	title = cleanTitle(title, 90)
	if kind == "Reddit" && origin != "" {
		title = PublicID(kind, origin)
	}
	if title == "" {
		title = kind
	}
	seen := map[string]bool{}
	var stories []editor.Story
	hasDiscussion := false
	for _, item := range entries {
		target := ""
		for _, l := range item.Links {
			if l.Rel != "" && l.Rel != "alternate" {
				continue
			}
			v := strings.TrimSpace(l.Href)
			if v == "" {
				v = strings.TrimSpace(l.Body)
			}
			if PublicURL(v) {
				target = v
				break
			}
		}
		if target == "" && PublicURL(item.GUID) {
			target = item.GUID
		}
		target = entryURL(kind, target, origin)
		if target == "" || seen[target] {
			continue
		}
		entryTitle := cleanTitle(item.Title, 180)
		if entryTitle == "" {
			continue
		}
		var at time.Time
		for _, raw := range []string{item.Published, item.PubDate, item.Updated} {
			if t, e := clock(raw); e == nil {
				at = t
				break
			}
		}
		if at.IsZero() || at.After(now) {
			continue
		}
		summary := item.Summary
		if summary == "" {
			summary = item.Description
		}
		if summary == "" {
			summary = item.Media.Description
		}
		if summary == "" {
			summary = item.Content
		}
		if summary == "" {
			summary = item.Encoded
		}
		if kind == "Reddit" {
			hasDiscussion = true
			if now.Sub(at) > 48*time.Hour {
				continue
			}
			summary = redditExcerpt(summary)
		}
		summary = cleanTitle(summary, 700)
		if kind == "Reddit" && (summary == "[removed]" || summary == "[deleted]" || entryTitle == "[deleted]" || entryTitle == "[removed]") {
			continue
		}
		stories = append(stories, editor.Story{Source: kind + " · " + title, URL: target, Title: entryTitle, Summary: summary, Published: at})
		seen[target] = true
	}
	if len(stories) == 0 && !hasDiscussion {
		return "", nil, errors.New("No dated items with public links were found in this feed.")
	}
	sort.SliceStable(stories, func(i, j int) bool { return stories[i].Published.After(stories[j].Published) })
	return title, stories[:min(20, len(stories))], nil
}
func Fetch(ctx context.Context, kind, raw string, now time.Time) (string, []editor.Story, error) {
	// Keep existing Reddit subscription IDs stable after RSS retirement.
	// Live reads go through RedditReader with an authorized API client.
	if kind == "Reddit" {
		return "", nil, ErrRedditStop
	}
	return fetch(ctx, client(), kind, raw, now)
}
func fetch(ctx context.Context, c *http.Client, kind, raw string, now time.Time) (string, []editor.Story, error) {
	target, err := FeedURL(kind, raw)
	if err != nil {
		return "", nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", nil, errors.New("Invalid subscription URL.")
	}
	req.Header.Set("Accept", "application/atom+xml,application/rss+xml,application/xml,text/xml")
	req.Header.Set("User-Agent", "Circle desktop feed reader")
	// Avoid silently following redirects to an unrelated publisher.
	// Substack can legitimately redirect to a custom publication domain.
	reader := *c
	reader.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		next.Header.Del("Referer")
		if len(via) > 4 || !PublicURL(next.URL.String()) {
			return http.ErrUseLastResponse
		}
		switch kind {
		case "YouTube", "Reddit":
			redirect, e := FeedURL(kind, next.URL.String())
			if e != nil || redirect != target {
				return http.ErrUseLastResponse
			}
		case "Substack":
			if _, e := FeedURL(kind, next.URL.String()); e != nil {
				return http.ErrUseLastResponse
			}
		}
		if c.CheckRedirect != nil {
			return c.CheckRedirect(next, via)
		}
		return nil
	}
	resp, err := reader.Do(req)
	if err != nil {
		return "", nil, errors.New("Could not reach the public HTTPS feed. Check the URL and connection.")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		if kind == "Reddit" && ((resp.StatusCode >= 300 && resp.StatusCode < 400) || resp.StatusCode == 401 || resp.StatusCode == 403) {
			return "", nil, errors.New("Reddit declined public RSS access. Confirm the community is public or set up Reddit API access.")
		}
		if resp.StatusCode == 429 {
			return "", nil, errors.New(kind + " asked Circle to slow down. Wait until the next daily refresh.")
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return "", nil, errors.New("The feed redirected to an unsupported address. Use the publisher’s current public URL.")
		}
		return "", nil, errors.New("Feed unavailable. Server returned " + http.StatusText(resp.StatusCode) + ".")
	}
	if kind == "Substack" && resp.Request != nil {
		target = resp.Request.URL.String()
	}
	return parseFeedFrom(resp.Body, kind, target, now)
}
