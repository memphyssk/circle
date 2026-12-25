// Package creative supports the workspace and paired desktop. It reads public GIPHY pages
// without a session and returns only media and plain labels to the app.
package creative

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image/gif"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const maxClip = 12 << 20

var client = &http.Client{Timeout: 20 * time.Second, CheckRedirect: canonicalPage}

// GIPHY redirects /gifs/ID to /gifs/title-ID for titled uploads. Only
// follow that exact transition once. Never redirect a media download.
func canonicalPage(next *http.Request, previous []*http.Request) error {
	if len(previous) == 1 {
		from, to := previous[0].URL, next.URL
		id := strings.TrimPrefix(from.Path, "/gifs/")
		slug, ok := strings.CutPrefix(to.Path, "/gifs/")
		if from.Host == "giphy.com" && from.Path == "/gifs/"+id && idPattern.MatchString(id) &&
			to.Scheme == "https" && to.Host == "giphy.com" && to.User == nil && to.RawPath == "" && to.RawQuery == "" &&
			ok && !strings.Contains(slug, "/") && strings.HasSuffix(slug, "-"+id) {
			return nil
		}
	}
	return http.ErrUseLastResponse
}

var errRead = errors.New("Could not read the public media. Try a different result or retry later.")
var idPattern = regexp.MustCompile("^[A-Za-z0-9]{5,42}$")
var mediaHost = regexp.MustCompile(`^media[0-9]*\.giphy\.com$`)
var searchText = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9 -]{0,62}$`)

type Match struct{ ID, Title, Preview string }

func read(ctx context.Context, address string, limit int) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, errRead
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errRead
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.ContentLength > int64(limit) {
		return nil, errRead
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit+1)))
	if err != nil || len(b) == 0 || len(b) > limit {
		return nil, errRead
	}
	return b, nil
}

func safeMedia(address, id, ext string) bool {
	u, e := url.Parse(address)
	return e == nil && u.Scheme == "https" && u.User == nil && mediaHost.MatchString(u.Host) && u.Fragment == "" &&
		u.RawPath == "" && strings.HasPrefix(u.Path, "/media/") && !strings.Contains(u.Path, "..") && strings.HasSuffix(u.Path, "/"+id+"/giphy."+ext)
}
func attr(n *html.Node, k string) string {
	for _, a := range n.Attr {
		if a.Key == k {
			return a.Val
		}
	}
	return ""
}
func walk(n *html.Node, visit func(*html.Node)) {
	if n.Type == html.ElementNode {
		visit(n)
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, visit)
	}
}
func matches(page string) []Match {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil
	}
	var list []Match
	seen := map[string]bool{}
	walk(doc, func(n *html.Node) {
		if len(list) >= 6 || n.Data != "a" || attr(n, "data-giphy-is-sticker") != "0" {
			return
		}
		id := attr(n, "data-giphy-id")
		if seen[id] || !idPattern.MatchString(id) {
			return
		}
		link, err := url.Parse(attr(n, "href"))
		if err != nil || link.Scheme != "https" || link.User != nil || link.Host != "giphy.com" || !strings.HasPrefix(link.Path, "/gifs/") || !strings.HasSuffix(link.Path, id) {
			return
		}
		m := Match{ID: id}
		walk(n, func(img *html.Node) {
			if img.Data == "img" {
				m.Title = strings.Join(strings.Fields(attr(img, "alt")), " ")
			}
			if img.Data == "source" && safeMedia(attr(img, "srcset"), id, "webp") {
				m.Preview = attr(img, "srcset")
			}
		})
		if m.Preview != "" {
			if m.Title == "" || len(m.Title) > 220 {
				m.Title = "GIPHY reaction"
			}
			seen[id] = true
			list = append(list, m)
		}
	})
	return list
}

// Candidates returns public labels and preview URLs. The automatic picker
// only needs the original asset, so it avoids downloading six thumbnails.
func Candidates(ctx context.Context, q string) ([]Match, error) {
	q = strings.Join(strings.Fields(q), " ")
	if !searchText.MatchString(q) {
		return nil, errors.New("Use a short English reaction phrase without links, handles or punctuation.")
	}
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	raw, e := read(ctx, "https://giphy.com/search/"+strings.ReplaceAll(strings.ToLower(q), " ", "-"), 3<<20)
	if e != nil {
		return nil, e
	}
	list := matches(string(raw))
	if len(list) == 0 {
		return nil, errors.New("No playable GIFs found. Try a different reaction.")
	}
	return list, nil
}

// Search includes previews for the optional picker on the paired Mac.
func Search(ctx context.Context, q string) ([]Match, error) {
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	list, err := Candidates(ctx, q)
	if err != nil {
		return nil, err
	}
	done := make(chan bool, len(list))
	for i := range list {
		go func(m *Match) {
			b, err := read(ctx, m.Preview, 1200<<10)
			m.Preview = ""
			if err == nil && len(b) > 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP" {
				m.Preview = "data:image/webp;base64," + base64.StdEncoding.EncodeToString(b)
			}
			done <- true
		}(&list[i])
	}
	for range list {
		<-done
	}
	return list, nil
}
func Clip(ctx context.Context, id string) (string, error) {
	if !idPattern.MatchString(id) {
		return "", errRead
	}
	p, err := read(ctx, "https://giphy.com/gifs/"+id, 3<<20)
	if err != nil {
		return "", err
	}
	doc, err := html.Parse(strings.NewReader(string(p)))
	if err != nil {
		return "", errRead
	}
	var address string
	walk(doc, func(n *html.Node) {
		if n.Data == "meta" && attr(n, "property") == "og:video" {
			address = attr(n, "content")
		}
	})
	if !safeMedia(address, id, "mp4") {
		return "", errRead
	}
	return Movie(ctx, address)
}
func Movie(ctx context.Context, address string) (string, error) {
	raw, err := read(ctx, address, maxClip)
	if err != nil || len(raw) < 12 || string(raw[4:8]) != "ftyp" {
		return "", errors.New("This MP4 could not be opened or exceeds 12 MiB. Choose a shorter clip.")
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}

// Still fetches GIPHY's own representative frame for destinations that
// require PNGs (mention posts and X threads). Only the encoding changes.
func Still(ctx context.Context, id string) ([]byte, error) {
	if !idPattern.MatchString(id) {
		return nil, errRead
	}
	b, err := read(ctx, "https://media.giphy.com/media/"+id+"/giphy_s.gif", 5<<20)
	if err != nil {
		return nil, err
	}
	cfg, err := gif.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 2048 || cfg.Height > 2048 {
		return nil, errRead
	}
	frame, err := gif.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, errRead
	}
	var out bytes.Buffer
	if png.Encode(&out, frame) != nil || out.Len() > 5<<20 {
		return nil, errRead
	}
	return out.Bytes(), nil
}
