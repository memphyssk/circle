package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
)

// Deliberately separate from the two signed-in delivery protocols. Only
// public text searches and canonical discussion reads cross this channel.
type chromeDiscussion struct {
	URL, Title, Excerpt string
	Published           int64
	Comments            int
	Replies             []string
}
type roamBrowser struct {
	a            *Engine
	installation string
	session      uint64
}

func (a *Engine) roamChrome() bool {
	return a.Link != nil && a.Hello.RedditReader && a.Hello.Version == bridge.TabVersion && a.Hello.Installation != "" &&
		(a.st.Settings.Installation == "" || a.Hello.Installation == a.st.Settings.Installation) &&
		(a.st.Settings.XInstallation == "" || a.Hello.Installation == a.st.Settings.XInstallation)
}
func (c roamBrowser) request(ctx context.Context, query, url string, now time.Time) ([]sources.RedditHit, error) {
	cmd := Object{"type": "roam", "installation": c.installation}
	if url != "" {
		valid, _ := sources.RedditLink(url)
		if valid == "" || valid != url || query != "" {
			return nil, ErrStale
		}
		cmd["url"] = valid
	} else if name, ok := strings.CutPrefix(query, "subreddit:"); ok {
		target, e := sources.FeedURL("Reddit", "r/"+name)
		if e != nil || sources.PublicID("Reddit", target) != "r/"+name {
			return nil, ErrStale
		}
		cmd["query"] = query
	} else {
		clean, err := editor.CleanResearchQuery(query)
		if err != nil {
			return nil, err
		}
		cmd["query"] = clean
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	end, _ := ctx.Deadline()
	cmd["deadline"] = end.UnixMilli()
	a := c.a
	ready := func() bool {
		return ctx.Err() == nil && a.st.Live && !a.st.Paused && a.roamChrome() && a.bridgeSession == c.session && a.Hello.Installation == c.installation
	}
	a.mu.Lock()
	if !ready() || a.active != "" || a.busy["send"] || a.deliveryNearLocked(a.now()) {
		a.mu.Unlock()
		return nil, errRoamInterrupted
	}
	key := id()
	cmd["id"] = key
	q := make(chan Reply, 1)
	a.awaiting[key] = q
	a.active = key
	l := a.Link
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.awaiting, key)
		if a.active == key {
			a.active = ""
		}
		a.mu.Unlock()
	}()
	if l.Send(cmd) != nil {
		return nil, errRoamInterrupted
	}
	select {
	case <-ctx.Done():
		return nil, errRoamInterrupted
	case v := <-q:
		a.mu.Lock()
		ok := ready()
		a.mu.Unlock()
		if !ok || v.Type != "result" || v.ID != key || v.Installation != c.installation || len(v.Reddit) > 25 {
			return nil, errRoamInterrupted
		}
		switch v.Status {
		case "ok":
		case "closed":
			if url != "" {
				return nil, sources.ErrRedditClosed
			}
			return nil, errRoamInterrupted
		case "paused":
			return nil, errRoamInterrupted
		default:
			return nil, errRoamPermission
		}
		var rows []sources.RedditHit
		for _, item := range v.Reddit {
			target, sub := sources.RedditLink(item.URL)
			if target == "" || url != "" && url != target || len(item.Replies) > 6 || len(item.Excerpt) > 4500 || len(item.Title) > 1000 || item.Comments < -1 || item.Comments > 1000000 {
				continue
			}
			published := time.UnixMilli(item.Published)
			title := clip(strings.Join(strings.Fields(item.Title), " "), 240)
			if published.After(now.Add(2*time.Minute)) || now.Sub(published) > 48*time.Hour || title == "" || title == "[removed]" || title == "[deleted]" {
				continue
			}
			var replies []string
			if url != "" {
				for _, r := range item.Replies {
					if s := clip(strings.Join(strings.Fields(r), " "), 440); s != "" && s != "[removed]" && s != "[deleted]" {
						replies = append(replies, s)
					}
				}
			}
			rows = append(rows, sources.RedditHit{Community: sub, Comments: item.Comments, Replies: replies, Checked: url != "", Story: editor.Story{Source: "Reddit · " + sub, URL: target, Title: title, Summary: clip(item.Excerpt, 1000), Published: published}})
		}
		return rows, nil
	}
}

var (
	errRoamInterrupted = errors.New("The Chrome check was interrupted. Circle kept your recent matches.")
	errRoamPermission  = errors.New("Chrome couldn’t read Reddit. Check that Circle Bridge can access www.reddit.com and that Reddit opens in this Chrome profile.")
)

func (c roamBrowser) Search(ctx context.Context, query string, now time.Time) ([]sources.RedditHit, error) {
	return c.request(ctx, query, "", now)
}
func (c roamBrowser) Inspect(ctx context.Context, hit sources.RedditHit, now time.Time) (sources.RedditHit, error) {
	v, err := c.request(ctx, "", hit.Story.URL, now)
	if err != nil {
		return sources.RedditHit{}, err
	}
	if len(v) != 1 {
		return sources.RedditHit{}, errors.New("Discussion unavailable.")
	}
	return v[0], nil
}
