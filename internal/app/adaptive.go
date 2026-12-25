package app

import (
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

// Automatic learning is local to the board. A fixed editorial mix, paused
// goals, or an unfinished profile leave the existing draft choices intact.
func (b *Board) adaptiveEnabled() bool {
	return !b.Mission.FixedMix && (b.Mission.active("brand") || b.Mission.active("influence")) && b.missionReady()
}

// Periodically leave one dimension open instead of always playing the
// historical favorite. Dates give stable choices across restarts. A manually
// selected experiment always owns its own allocation.
func (b *Board) adaptiveTrial(net, kind string, now time.Time) bool {
	if b.Mission.Labs[net].Paused || b.Mission.options().Voice[7] < 50 || !b.adaptiveEnabled() {
		return false
	}
	if test := b.Strategy.Tests[net]; test.Kind != "" && !b.Mission.ownsTest(net, test) {
		return false
	}
	d := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Unix() / 86400
	if d < 0 || d%5 != 0 {
		return false
	}
	return []string{"topic", "hook", "format", "timing", "humor"}[d/5%5] == kind
}

// Topic labels are never copied to the decision ledger. Use only a few
// specific events in the headline, never an address, URL or the user's note.
func adaptiveTopics(text string) [3]string {
	var out [3]string
	for i, t := range textTopics(authorWords(clip(text, 500))) {
		if i >= len(out) {
			break
		}
		out[i] = impactID(topicIdentity(t))
	}
	return out
}

type adaptiveSample struct {
	topics [3]string
	rate   float64
}

type adaptiveHistory struct {
	posts     []adaptiveSample
	decisions map[string]objectiveDecisions
}

func (b *Board) adaptiveHistory(net, account string, now time.Time) adaptiveHistory {
	h := adaptiveHistory{decisions: map[string]objectiveDecisions{}}
	start := now.AddDate(0, 0, -56).UnixMilli()
	// Only posts with a paired exposure and reaction measurement contribute.
	// Never pool reaction rates from platforms with different counters.
	for _, p := range b.Strategy.Posts {
		if p.Network != net || !p.Public || p.Rate == nil || p.Published < start || p.Published > now.UnixMilli() {
			continue
		}
		h.posts = append(h.posts, adaptiveSample{adaptiveTopics(p.Body), *p.Rate})
	}
	first, last := day(now.AddDate(0, 0, -27)), day(now)
	owner := impactID(account)
	for _, d := range b.Impact.Cards {
		if d.Network != net || d.Owner != owner || d.Kind != "post" || d.Day < first || d.Day > last {
			continue
		}
		for _, key := range d.Topics {
			if key == "" {
				break
			}
			v := h.decisions[key]
			switch {
			case d.Status == "denied":
				v.Denied++
			case d.Approved > 0 && d.Post != "" && (d.Status == "confirmed" || d.Status == "partial"):
				if d.Edited {
					v.Edited++
				} else {
					v.AsIs++
				}
			}
			h.decisions[key] = v
		}
	}
	return h
}

// One subject contributes at most five points. Require an actual difference
// from this channel's other recent writing and several examples on both sides.
func (h adaptiveHistory) score(topics [3]string) int {
	score := 0
	for _, topic := range topics {
		if topic == "" {
			break
		}
		n := h.decisions[topic].weight()
		var same, other []float64
		for _, p := range h.posts {
			if slices.Contains(p.topics[:], topic) {
				same = append(same, p.rate)
			} else {
				other = append(other, p.rate)
			}
		}
		if len(same) >= 3 && len(other) >= 3 {
			gap := *impactMedian(same) - *impactMedian(other)
			if gap >= 1 {
				n += 3
			} else if gap <= -1 {
				n -= 3
			}
		}
		if n*n > score*score {
			score = n
		}
	}
	return score
}

func adaptiveLink(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	q := u.Query()
	for k := range q {
		if strings.HasPrefix(strings.ToLower(k), "utm_") || k == "fbclid" || k == "gclid" {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// The automatic planner runs LinkedIn, then X, then Threads. Prefer stories
// fitting this audience and leave a stronger match for a later channel when
// we have a good alternative. Never change a manually selected destination.
func (b *Board) adaptiveStories(news []editor.Story, net string, cfg Config, now time.Time) []editor.Story {
	var result []editor.Story
	titles, links := map[string]bool{}, map[string]bool{}
	remember := func(title, raw string) bool {
		name := strings.ToLower(strings.Join(topicWord.FindAllString(clip(title, 160), -1), " "))
		key := adaptiveLink(raw)
		seen := name != "" && titles[name] || key != "" && links[key]
		titles[name] = true
		links[key] = true
		return !seen
	}
	for _, c := range b.Cards {
		if c.Kind == "post" && c.Day == day(now) {
			remember(c.Title, c.URL)
		}
	}
	for _, s := range news {
		if !s.Published.IsZero() && (s.Published.After(now) || now.Sub(s.Published) > 48*time.Hour) {
			continue
		}
		if remember(s.Title, s.URL) {
			result = append(result, s)
		}
	}
	if len(result) < 2 || !b.adaptiveEnabled() || b.adaptiveTrial(net, "topic", now) {
		return result
	}
	accounts := map[string]string{"": cfg.Account, "x": cfg.XAccount, "threads": cfg.Threads.Profile.ID}
	here := b.adaptiveHistory(net, accounts[net], now)
	var later []adaptiveHistory
	if net == "" && cfg.XPosts > 0 && cfg.XAccount != "" {
		later = append(later, b.adaptiveHistory("x", cfg.XAccount, now))
	}
	if net != "threads" && cfg.Threads.connected() && cfg.Threads.Daily {
		later = append(later, b.adaptiveHistory("threads", cfg.Threads.Profile.ID, now))
	}
	type ranked struct {
		story editor.Story
		score int
	}
	// Only the leading candidates can move. Source recency and network
	// relevance still supply the starting order and break ties.
	rows := make([]ranked, min(12, len(result)))
	for i := range rows {
		s := result[i]
		topics := adaptiveTopics(s.Title)
		strength := here.score(topics)
		best := strength
		for _, other := range later {
			best = max(best, other.score(topics))
		}
		if best > max(0, strength) {
			strength -= best
		}
		rows[i] = ranked{s, strength - i}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].score > rows[j].score })
	for i, row := range rows {
		result[i] = row.story
	}
	return result
}

// Count only observed public replies on the matched account prior to the
// frozen reading. Missing comments are unknown. Do not penalize a connection
// based on silence or infer eligibility from a private exchange.
type adaptiveTags struct {
	discussed, answered int
	respondents         map[string]bool
}

func (b *Board) adaptiveTags(account string, now time.Time) adaptiveTags {
	owner := impactID(account)
	start := now.AddDate(0, 0, -56).UnixMilli()
	tags := map[string]string{}
	for _, d := range b.Impact.Cards {
		if d.Kind != "post" || d.Network != "" || d.Post == "" || d.Tag == "" || d.Approved <= 0 || d.Status != "confirmed" && d.Status != "partial" {
			continue
		}
		p := b.Impact.Posts[d.Post]
		if p.Owner == owner && p.Sampled > 0 && p.Sampled <= now.UnixMilli() && p.Published >= start && b.Strategy.Posts[d.Post].Public {
			tags[d.Post] = d.Tag
		}
	}
	seen, answered := map[string]bool{}, map[string]bool{}
	v := adaptiveTags{respondents: map[string]bool{}}
	if len(tags) == 0 {
		return v
	}
	for _, r := range b.Impact.Responses {
		tag := tags[r.Parent]
		if tag == "" || r.Actor == "" || r.Actor == owner {
			continue
		}
		p := b.Impact.Posts[r.Parent]
		if r.Published < p.Published || r.Seen < r.Published || r.Seen > p.Sampled {
			continue
		}
		seen[r.Parent] = true
		if tag == r.Actor {
			answered[r.Parent] = true
			v.respondents[tag] = true
		}
	}
	v.discussed, v.answered = len(seen), len(answered)
	return v
}

func (b *Board) adaptiveMentions(c Card, now time.Time) []Candidate {
	rows := mentionCandidates(b, c, now)
	if len(rows) == 0 || !b.adaptiveEnabled() || c.Account == "" {
		return rows
	}
	stats := b.adaptiveTags(c.Account, now)
	if stats.discussed >= 4 && stats.answered == 0 {
		// With visible conversation but no tagged respondents, use fewer tags.
		// Leave one day in five available for fresh evidence.
		date := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		if (date.Unix()/86400)%5 != 0 {
			return nil
		}
	}
	// Preserve topical eligibility, cooldown and all existing identity checks.
	// Prior participation may only break a close call among the leading two.
	if len(rows) > 1 && !stats.respondents[impactID(rows[0].Profile)] && stats.respondents[impactID(rows[1].Profile)] {
		rows[0], rows[1] = rows[1], rows[0]
	}
	return rows
}

// A human image label supersedes the requested direction. A direction is
// evidence of what was requested, not proof of what appeared in an image.
func (b *Board) adaptiveArt(net string, now time.Time) string {
	if net != "" && net != "x" {
		return ""
	}
	v := b.strategyComparison(net, "humor", now)
	if !v.Active && (!b.adaptiveEnabled() || b.Mission.Labs[net].Paused || b.Mission.options().Voice[7] < 50) {
		return ""
	}
	if test := b.Strategy.Tests[net]; !v.Active && test.Kind != "" && !b.Mission.ownsTest(net, test) {
		return ""
	}
	next := v.Next
	if !v.Active && v.Preferred >= 0 && b.adaptiveTrial(net, "humor", now) {
		next = 1 - next
	}
	if v.Preferred < 0 {
		counts := [2]int{v.Arms[0].Posts, v.Arms[1].Posts}
		for _, c := range b.Cards {
			if c.Network != net || c.Day != day(now) || c.Status == "denied" || c.Status == "closed" || c.Permalink != "" || c.ArtRevision != 0 {
				continue
			}
			if c.ImageCue == "dry" {
				counts[0]++
			} else if c.ImageCue == "absurd" {
				counts[1]++
			}
		}
		next = 0
		if counts[0] > counts[1] {
			next = 1
		}
	}
	return [2]string{"dry", "absurd"}[next]
}

func adaptiveArtPrompt(prompt, cue string) string {
	switch cue {
	case "dry":
		return clip(strategyDimensions["humor"].hints[0]+" "+prompt, 1200)
	case "absurd":
		return clip(strategyDimensions["humor"].hints[1]+" "+prompt, 1200)
	}
	return prompt
}

func (b *Board) adaptiveNotes(now time.Time, account string) []string {
	if !b.adaptiveEnabled() {
		return nil
	}
	var notes []string
	measured := map[string]int{}
	start := now.AddDate(0, 0, -56).UnixMilli()
	for _, p := range b.Strategy.Posts {
		if p.Public && p.Rate != nil && p.Published >= start && p.Published <= now.UnixMilli() {
			measured[p.Network]++
		}
	}
	for _, net := range []string{"", "x"} {
		if measured[net] < 6 {
			continue
		}
		for _, kind := range []string{"hook", "format", "timing", "humor"} {
			v := b.strategyComparison(net, kind, now)
			if v.Preferred < 0 {
				continue
			}
			high, low := v.Arms[v.Preferred], v.Arms[1-v.Preferred]
			measure := "reactions per 1,000 impressions"
			if net == "x" {
				measure = "likes per 1,000 views"
			}
			notes = append(notes, fmt.Sprintf("%s · %s · %s led %s by %.1f median %s (%d and %d measured posts).", strategyNetwork(net), v.Title, high.Name, low.Name, *high.Median-*low.Median, measure, high.Measured, low.Measured))
		}
	}
	if account != "" {
		t := b.adaptiveTags(account, now)
		if t.discussed >= 4 && t.answered == 0 {
			notes = append(notes, fmt.Sprintf("LinkedIn · Suggesting fewer mentions. Circle saw replies in %d discussions, but none from the tagged people by the time of measurement.", t.discussed))
		}
	}
	return notes
}
