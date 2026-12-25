package sources

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

// RedditHit contains only public discussion context. Comments is -1 if
// unavailable. Checked indicates a fresh thread read, distinct from search.
type RedditHit struct {
	Story     editor.Story
	Community string
	Comments  int
	Replies   []string
	Checked   bool
}

var (
	ErrRedditStop   = errors.New("Reddit discovery stopped for this check")
	ErrRedditClosed = errors.New("This Reddit discussion is no longer available for replies.")
	redditPostPath  = regexp.MustCompile(`^/r/([a-zA-Z0-9_]+)/comments/([a-zA-Z0-9]{1,16})(?:/([^/\\?#\p{C}]+))?/?$`)
)

// RedditLink reduces public submission links to the same stable ID as
// community subscriptions. A comment permalink cannot stand in for a post.
func RedditLink(raw string) (canonical, community string) {
	if !PublicURL(raw) {
		return "", ""
	}
	u, _ := url.Parse(raw)
	switch strings.ToLower(u.Host) {
	case "reddit.com", "www.reddit.com", "old.reddit.com":
	default:
		return "", ""
	}
	if strings.Contains(strings.ToLower(u.EscapedPath()), "%2f") {
		return "", ""
	}
	m := redditPostPath.FindStringSubmatch(u.Path)
	if m == nil {
		return "", ""
	}
	switch strings.ToLower(m[3]) {
	case ".", "..", ".rss", ".json":
		return "", ""
	}
	name := "r/" + strings.ToLower(m[1])
	if _, err := FeedURL("Reddit", name); err != nil {
		return "", ""
	}
	return "https://www.reddit.com/" + name + "/comments/" + strings.ToLower(m[2]) + "/", name
}

// Search covers public submissions across Reddit. The topic is public
// search input, never the user's notes, private conversations or mail.
func (r *RedditReader) Search(ctx context.Context, query string, now time.Time) ([]RedditHit, error) {
	return r.search(ctx, client(), query, now)
}

func (r *RedditReader) search(ctx context.Context, c *http.Client, query string, now time.Time) ([]RedditHit, error) {
	q, err := editor.CleanResearchQuery(query)
	if err != nil {
		return nil, err
	}
	var listing redditListing
	args := url.Values{
		"q": {q}, "sort": {"new"}, "restrict_sr": {"false"}, "type": {"link"},
		"limit": {"50"}, "t": {"week"}, "include_over_18": {"false"},
	}
	if err := r.get(ctx, c, "/search", args, &listing); err != nil {
		return nil, err
	}
	return listing.posts(now, "")
}

// Inspect revalidates the original submission and samples visible top-level
// replies. Never carry a search snippet forward if its parent disappeared.
func (r *RedditReader) Inspect(ctx context.Context, hit RedditHit, now time.Time) (RedditHit, error) {
	return r.inspect(ctx, client(), hit, now)
}

func (r *RedditReader) inspect(ctx context.Context, c *http.Client, hit RedditHit, now time.Time) (RedditHit, error) {
	link, community := RedditLink(hit.Story.URL)
	if link == "" || !strings.EqualFold(community, hit.Community) {
		return RedditHit{}, ErrRedditClosed
	}
	postID := strings.TrimSuffix(strings.TrimPrefix(link, "https://www.reddit.com/"+community+"/comments/"), "/")
	var reply []redditListing
	args := url.Values{"limit": {"16"}, "depth": {"1"}, "sort": {"top"}, "showmore": {"false"}}
	if err := r.get(ctx, c, "/comments/"+postID, args, &reply); err != nil {
		return RedditHit{}, err
	}
	if len(reply) != 2 || reply[1].Kind != "Listing" {
		return RedditHit{}, errUnreadableListing
	}
	posts, err := reply[0].posts(now, community)
	if err != nil {
		return RedditHit{}, err
	}
	if len(posts) != 1 || posts[0].Story.URL != link {
		return RedditHit{}, ErrRedditClosed
	}
	out := posts[0]
	out.Checked = true
	seen := map[string]bool{}
	for _, item := range reply[1].Data.Children {
		d := item.Data
		if item.Kind != "t1" || d.hidden() || d.LinkID != "t3_"+postID || d.ParentID != d.LinkID || !strings.EqualFold("r/"+d.Subreddit, community) || d.Stickied || strings.EqualFold(d.Author, "AutoModerator") {
			continue
		}
		text := cleanTitle(d.Body, 440)
		if unavailable(text) || seen[text] {
			continue
		}
		out.Replies = append(out.Replies, text)
		seen[text] = true
		if len(out.Replies) == 8 {
			break
		}
	}
	return out, nil
}

type redditListing struct {
	Kind string
	Data struct {
		Children []struct {
			Kind string
			Data redditContent
		}
	}
}

type redditContent struct {
	ID, Title, Selftext, Body, Permalink, Subreddit, Author string
	LinkID                                                  string `json:"link_id"`
	ParentID                                                string `json:"parent_id"`
	Score                                                   int
	ScoreHidden                                             bool    `json:"hide_score"`
	Created                                                 float64 `json:"created_utc"`
	Removed                                                 string  `json:"removed_by_category"`
	CommunityType                                           string  `json:"subreddit_type"`
	Adult                                                   bool    `json:"over_18"`
	Comments                                                *int    `json:"num_comments"`
	Quarantine, Locked, Archived, Stickied                  bool
}

var errUnreadableListing = errors.New("Reddit returned an unreadable listing.")

func unavailable(text string) bool {
	switch strings.ToLower(text) {
	case "", "[removed]", "[deleted]", "[removed by reddit]", "[unavailable]":
		return true
	}
	return false
}

func (d redditContent) hidden() bool {
	return d.Removed != "" || d.Adult || d.Quarantine || d.Archived || d.Locked || d.Author == "[deleted]" || d.CommunityType != "" && d.CommunityType != "public"
}

func (l redditListing) posts(now time.Time, community string) ([]RedditHit, error) {
	if l.Kind != "Listing" {
		return nil, errUnreadableListing
	}
	var hits []RedditHit
	seen := map[string]bool{}
	for _, item := range l.Data.Children {
		post := item.Data
		if item.Kind != "t3" || post.hidden() || !strings.HasPrefix(post.Permalink, "/r/") {
			continue
		}
		link, name := RedditLink("https://www.reddit.com" + post.Permalink)
		if link == "" || seen[link] || !strings.EqualFold("r/"+post.Subreddit, name) || community != "" && name != community {
			continue
		}
		if post.ID != "" && !strings.HasSuffix(link, "/comments/"+post.ID+"/") {
			continue
		}
		at := time.Unix(int64(post.Created), 0).UTC()
		if at.After(now) || now.Sub(at) > 48*time.Hour {
			continue
		}
		title, summary := cleanTitle(post.Title, 180), cleanTitle(post.Selftext, 700)
		if unavailable(title) || summary != "" && unavailable(summary) {
			continue
		}
		score, comments := 0, -1
		if !post.ScoreHidden {
			score = max(0, min(post.Score, 1000000))
		}
		if post.Comments != nil {
			comments = max(0, min(*post.Comments, 1000000))
		}
		story := editor.Story{Source: "Reddit · " + name, URL: link, Title: title, Summary: summary, Published: at, Score: score}
		hits = append(hits, RedditHit{Story: story, Community: name, Comments: comments})
		if len(hits) == 50 {
			break
		}
		seen[link] = true
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Story.Published.After(hits[j].Story.Published) })
	return hits, nil
}
