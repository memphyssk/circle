package app

import (
	"context"
	"errors"
	"fmt"
	"regexp"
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
	points := 0
	for _, s := range l.Signals {
		if s.At < now.Add(-28*24*time.Hour).UnixMilli() {
			continue
		}
		weight := 0
		if group != "" && s.Community == group {
			weight += 3
		}
		if s.Topic == digest([]byte(strings.ToLower(query))) {
			weight += 4
		}
		if !s.Useful {
			weight = -weight
		}
		points += weight
	}
	return min(12, max(-12, points))
}
func (l *roamLog) topics(b *Board, now time.Time) []string {
	topics := b.roamTopics(now)
	// Alternate through the search space. Rotate even if a manual check
	// happens early, without letting feedback hide emerging topics forever.
	type qscore struct {
		q string
		s int
	}
	choices := []qscore{}
	for i, q := range topics {
		clean, err := editor.CleanResearchQuery(q)
		if err != nil {
			continue
		}
		s := l.preference("", clean, now) - i
		if slices.Contains(l.Queries, clean) && now.Sub(time.UnixMilli(l.Last)) < 20*time.Hour {
			s -= 9
		}
		choices = append(choices, qscore{clean, s})
	}
	sort.SliceStable(choices, func(i, j int) bool { return choices[i].s > choices[j].s })
	var qs []string
	for _, x := range choices {
		qs = append(qs, x.q)
		if len(qs) == 4 {
			break
		}
	}
	return qs
}

var asksForHelp = regexp.MustCompile(`(?i)\?|\b(?:how (?:can|would|do|did|to)|advice|recommendations?|struggling|best way|help me|what works|looking for|tradeoffs?|alternatives?|opinions?|any tips|anyone tried|lessons learned|feedback|pros and cons|thoughts on)\b`)
var roamIgnore = regexp.MustCompile(`(?i)\b(?:giveaway|use my (?:link|code)|referral code|promo code|join my (?:discord|newsletter)|dm me for|sign up now|buy now|hiring now|discount code|promoted post)\b`)
var discussionWord = regexp.MustCompile(`[\p{L}\p{N}]+(?:\.[0-9]+)*`)

func wordBag(text string) map[string]bool {
	words := map[string]bool{}
	for _, word := range discussionWord.FindAllString(strings.ToLower(text), 380) {
		if len(word) < 2 || topicStop[word] && word != "ai" {
			continue
		}
		if len(word) > 4 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") {
			word = strings.TrimSuffix(word, "s")
		}
		words[word] = true
	}
	return words
}
func (b *roamBatch) score(x roamItem) int {
	body := x.Title + " " + x.Excerpt
	if roamIgnore.MatchString(body) || len(strings.Fields(body)) < 4 {
		return 0
	}
	bag := wordBag(body)
	q := wordBag(x.Query)
	n := 0
	for word := range q {
		if bag[word] {
			n++
		}
	}
	if n == 0 || n*2 < len(q) {
		return 0
	}
	question := asksForHelp.MatchString(body)
	if !question && (n < 2 || len(strings.Fields(body)) < 9) {
		return 0
	}
	// Count quality signals, never assume an unread thread has no replies.
	score := n*21/len(q) + max(0, 15-int(b.now.Sub(time.UnixMilli(x.Published)).Hours()/3))
	if question {
		score += 16
	}
	if x.Comments >= 1 && x.Comments <= 25 {
		score += 6
	}
	if x.Comments == 0 && question {
		score += 4
	}
	if x.Comments > 100 {
		score -= 9
	}
	if x.Checked {
		score += 3
	}
	if !question && x.Comments > 100 {
		return 0
	}
	return score + b.previous.preference(x.Community, x.Query, b.now)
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
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.points != b.points {
			return a.points > b.points
		}
		if a.x.Published != b.x.Published {
			return a.x.Published > b.x.Published
		}
		return a.x.URL < b.x.URL
	})
	var out, later []roamChoice
	groups := map[string]int{}
	titles := map[string]bool{}
	for _, c := range all {
		key := strings.ToLower(strings.Join(strings.Fields(c.x.Title), " "))
		if titles[key] || groups[c.x.Community] >= 2 {
			continue
		}
		titles[key] = true
		groups[c.x.Community]++
		if groups[c.x.Community] == 1 {
			out = append(out, c)
		} else {
			later = append(later, c)
		}
	}
	return append(out, later...)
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
	for _, x := range shortlist[:min(len(shortlist), 4)] {
		x.Why = fmt.Sprintf("Matches your search for “%s”.", x.Query)
		if asksForHelp.MatchString(x.Title + " " + x.Excerpt) {
			x.Why = fmt.Sprintf("A recent question about %s.", x.Query)
		}
		r.items = append(r.items, x)
	}
	return r
}
