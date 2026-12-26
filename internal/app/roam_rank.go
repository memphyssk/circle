package app

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
	"github.com/local/circle/internal/threads"
)

// Discovery has no publishing capability. A suggestion retains a verified
// destination. The model can select an existing ID, never provide its own URL.
type roamItem struct {
	ResearchKey                                                string `json:",omitempty"`
	ID, URL, Community, Title, Excerpt, Query, Why, Gap, Reply string
	Published                                                  int64
	Comments, Rev                                              int
	Checked, Useful, Edited                                    bool
	Replies                                                    []string
}
type roamSignal struct {
	At               int64
	Community, Topic string
	Useful           bool
}
type roamLog struct {
	Off                  bool
	Last                 int64
	Queries, Muted       []string
	Scanned, Communities int
	Message              string
	Items                []roamItem
	Signals              map[string]roamSignal
	ReviewedUntil        map[string]int64 `json:",omitempty"`
}
type discussionReader interface {
	Search(context.Context, string, time.Time) ([]sources.RedditHit, error)
	Inspect(context.Context, sources.RedditHit, time.Time) (sources.RedditHit, error)
}
type discussionWriter interface {
	Roam(context.Context, editor.RoamBrief) ([]editor.RoamIdea, error)
}
type discussionPlanner func(context.Context, editor.RoamSearchBrief) ([]string, error)
type discussionSearch func(context.Context, string, time.Time) ([]threads.Match, error)
type roamBatch struct {
	now      time.Time
	terms    []string
	planner  discussionPlanner
	evidence editor.RoamSearchBrief
	previous roamLog
	read     discussionReader
	threads  discussionSearch
	writer   discussionWriter
	brief    editor.RoamBrief
}
type roamResult struct {
	queries            []string
	count, communities int
	items              []roamItem
	drop               map[string]bool
	notices            []string
	searchDenied       bool
}

func (r *roamResult) note(text string) {
	if !slices.Contains(r.notices, text) {
		r.notices = append(r.notices, text)
	}
}

func (l *roamLog) clean(now time.Time) {
	l.Items = slices.DeleteFunc(l.Items, func(x roamItem) bool {
		return now.Sub(time.UnixMilli(x.Published)) > 48*time.Hour || slices.Contains(l.Muted, x.Community)
	})
	for k, until := range l.ReviewedUntil {
		if until < now.UnixMilli() {
			delete(l.ReviewedUntil, k)
		}
	}
	for k, v := range l.Signals {
		if now.Sub(time.UnixMilli(v.At)) > 28*24*time.Hour {
			delete(l.Signals, k)
		}
	}
}
func (l *roamLog) preference(group, query string, now time.Time) int {
	// Search preference interpretation belongs to the connected discussion
	// agent. Preserve the feedback records for that agent without ranking here.
	_ = l
	_ = group
	_ = query
	_ = now
	return 0
}
func (l *roamLog) topics(b *Board, now time.Time) []string {
	topics := b.roamTopics(now)
	// The agent chooses search priority. Native code only cleans and bounds
	// the supplied topics.
	var qs []string
	for _, q := range topics {
		if len(qs) >= 4 {
			break
		}
		clean, err := editor.CleanResearchQuery(q)
		if err != nil {
			continue
		}
		qs = append(qs, clean)
	}
	return qs
}

func (b *roamBatch) score(x roamItem) int {
	// Relevance, quality and fit are agent decisions. Native code retains a
	// candidate only when the transport supplied the required identity fields.
	_ = b
	if strings.TrimSpace(x.ID) == "" || strings.TrimSpace(x.Title) == "" {
		return 0
	}
	return 1
}

type roamChoice struct {
	x      roamItem
	points int
}

func rankedDiscussions(choices map[string]roamChoice) []roamChoice {
	var all []roamChoice
	for _, c := range choices {
		all = append(all, c)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].x.URL < all[j].x.URL })
	return all
}
func newRedditMatch(h sources.RedditHit, q string) roamItem {
	url, group := sources.RedditLink(h.Story.URL)
	if group != h.Community || url == "" {
		return roamItem{}
	}
	return roamItem{ID: digest([]byte(url)), URL: url, Community: group, Title: clip(h.Story.Title, 240), Excerpt: clip(h.Story.Summary, 1000), Query: q, Published: h.Story.Published.UnixMilli(), Comments: h.Comments, Replies: h.Replies, Checked: h.Checked, Rev: 1}
}
func (b *roamBatch) collect(ctx context.Context) (r roamResult) {
	r.drop = map[string]bool{}
	groups := map[string]bool{}
	seen := map[string]bool{}
	pool := map[string]roamChoice{}
	stored := map[string]roamItem{}
	for _, v := range b.previous.Items {
		stored[v.ID] = v
	}
	offer := func(x roamItem) {
		if x.ID == "" || x.Title == "" || x.Published > b.now.Add(2*time.Minute).UnixMilli() || b.now.Sub(time.UnixMilli(x.Published)) > 48*time.Hour || slices.Contains(b.previous.Muted, x.Community) {
			return
		}
		seen[x.ID] = true
		if x.Community != "Threads" {
			groups[x.Community] = true
		}
		if v, ok := b.previous.Signals[x.ID]; ok && !v.Useful {
			return
		}
		if old, ok := stored[x.ID]; ok && (old.Reply != "" || b.writer == nil) {
			return
		}
		if points := b.score(x); points > 0 && points > pool[x.ID].points {
			pool[x.ID] = roamChoice{x, points}
		}
	}
	read, meta := b.read, b.threads
	terms := b.terms
	if b.planner != nil {
		var err error
		terms, err = b.planner(ctx, b.evidence)
		if err != nil || ctx.Err() != nil {
			r.note("The agent couldn’t plan this search. No queries were sent.")
			return r
		}
		if len(terms) == 0 {
			r.note("The agent found no timely public topics to search this time.")
			return r
		}
	}
	for i, q := range terms[:min(len(terms), 4)] {
		if ctx.Err() != nil || read == nil && (meta == nil || i >= 2) {
			break
		}
		r.queries = append(r.queries, q)
		if read != nil {
			hits, err := read.Search(ctx, q, b.now)
			if err != nil {
				switch {
				case errors.Is(err, errRoamPermission), errors.Is(err, errRoamInterrupted):
					r.note(err.Error())
				case errors.Is(err, sources.ErrRedditStop):
					r.note("Reddit paused API access. Check your Reddit app access or switch to Chrome.")
				default:
					r.note("Reddit search was unavailable. Circle will try again at the next check.")
				}
				read = nil
			} else {
				for _, h := range hits {
					offer(newRedditMatch(h, q))
				}
			}
		}
		if meta != nil && i < 2 && ctx.Err() == nil {
			hits, err := meta(ctx, q, b.now)
			if err != nil {
				switch {
				case errors.Is(err, threads.ErrSearchPermission):
					r.searchDenied = true
				case errors.Is(err, threads.ErrSearchRate):
					r.note(err.Error())
				default:
					r.note("Threads search was unavailable. Circle will try again at the next check.")
				}
				meta = nil
			} else {
				for _, v := range hits {
					offer(roamItem{ID: digest([]byte(v.URL)), Community: "Threads", URL: v.URL, Query: q, Title: v.Title, Excerpt: v.Text, Published: v.Published.UnixMilli(), Comments: -1, Rev: 1})
				}
			}
		}
	}
	r.count = len(seen)
	r.communities = len(groups)
	var shortlist []roamItem
	inspected := 0
	for _, c := range rankedDiscussions(pool) {
		if ctx.Err() != nil {
			return r
		}
		x := c.x
		if x.Community != "Threads" {
			if read == nil || inspected >= 6 {
				continue
			}
			inspected++
			h, e := read.Inspect(ctx, sources.RedditHit{Community: x.Community, Comments: x.Comments, Story: editor.Story{Title: x.Title, Summary: x.Excerpt, URL: x.URL, Published: time.UnixMilli(x.Published)}}, b.now)
			if e != nil {
				if errors.Is(e, sources.ErrRedditClosed) {
					r.drop[x.ID] = true
					continue
				}
				if errors.Is(e, errRoamInterrupted) || errors.Is(e, errRoamPermission) || errors.Is(e, sources.ErrRedditStop) {
					read = nil
				}
				r.note("Some discussions couldn’t be opened and were skipped.")
				continue
			}
			full := newRedditMatch(h, x.Query)
			if full.ID != x.ID || !full.Checked || full.Title == "" || b.now.Sub(time.UnixMilli(full.Published)) > 48*time.Hour || full.Published > b.now.Add(2*time.Minute).UnixMilli() || b.score(full) <= 0 {
				continue
			}
			x = full
		}
		shortlist = append(shortlist, x)
		if len(shortlist) == 8 {
			break
		}
	}
	if len(shortlist) == 0 {
		return r
	}
	if b.writer != nil {
		byID := map[string]roamItem{}
		request := b.brief
		for _, x := range shortlist {
			byID[x.ID] = x
			request.Candidates = append(request.Candidates, editor.RoamCandidate{ID: x.ID, Community: x.Community, Match: x.Query, Title: x.Title, Excerpt: x.Excerpt, Replies: x.Replies, Comments: x.Comments})
		}
		ideas, err := b.writer.Roam(ctx, request)
		if err == nil {
			for _, idea := range ideas {
				if x, ok := byID[idea.ID]; ok && idea.Reply != "" {
					delete(byID, idea.ID)
					x.Reply = idea.Reply
					x.Why = idea.Why
					x.Gap = idea.Gap
					r.items = append(r.items, x)
					if len(r.items) == 4 {
						break
					}
				}
			}
			if len(r.items) == 0 {
				r.note("The writer found no clear contribution to add this time.")
			}
			return r
		}
		r.note("The writer was unavailable. You can still review the matched discussions.")
	}
	// A local fallback would make a semantic recommendation without the
	// connected agent. Keep the inspected discussions available for the next
	// agent pass instead of inventing a reason or reply.
	r.note("Connect the discussion agent to review these discussions.")
	return r
}
