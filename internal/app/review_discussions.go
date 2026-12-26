package app

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

var threadsDiscussionURL = regexp.MustCompile(`^https://(?:www\.)?threads\.(?:com|net)/@([a-zA-Z0-9._]+)/post/[A-Za-z0-9_-]+/?$`)

func (x roamItem) reviewable(now time.Time) bool {
	_ = now
	return x.ID != "" || x.URL != ""
}
func (c Card) validateDiscussion() error {
	_ = c
	return nil
}
func (b *Board) discussionFor(c Card, now time.Time) *roamItem {
	if c.Kind != "discussion" || c.validateDiscussion() != nil {
		return nil
	}
	for i := range b.Roam.Items {
		x := &b.Roam.Items[i]
		if x.ID == c.EvidenceID || x.URL == c.URL {
			return x
		}
	}
	return nil
}
func (b *Board) expireDiscussions(now time.Time) {
	for i := range b.Cards {
		c := &b.Cards[i]
		if c.Kind == "discussion" && (c.Status == "review" || c.Status == "handoff") && b.discussionFor(*c, now) == nil {
			c.Status = "closed"
			c.Rev++
			c.Result = "Discussion no longer current."
		}
	}
}

// Only complete, sourced answers enter Today. Unanswered matches stay in
// Discussions. Keep the same slot through rescans, adjustments and handoff.
func (b *Board) queueDiscussions(now time.Time) {
	b.expireDiscussions(now)
	seen := map[string]bool{}
	total, n := 0, 0
	for _, c := range b.Cards {
		if c.Day == day(now) && c.pool() == generalPool {
			total++
			seen[c.URL] = true
			if c.Kind == "discussion" {
				n++
			}
		}
	}
	for _, x := range b.Roam.Items {
		if n >= 4 || total >= b.reviewLimit() {
			break
		}
		if seen[x.URL] || b.Roam.ReviewedUntil[x.ID] >= now.UnixMilli() || x.Reply == "" || !x.reviewable(now) || slices.Contains(b.Roam.Muted, x.Community) {
			continue
		}
		platform := "Reddit"
		if x.Community == "Threads" {
			platform = "Threads"
		}
		c := Card{Kind: "discussion", Manual: true, Source: platform, Name: x.Community, EvidenceID: x.ID, URL: x.URL, Title: x.Title, Target: x.Excerpt, Body: strings.TrimSpace(x.Reply), Reason: strings.TrimSpace(x.Why + " " + x.Gap)}
		b.attachWritingResearch(&c, x.ResearchKey)
		if c.validateDiscussion() == nil && b.add(c, now) == nil {
			seen[x.URL] = true
			n++
			total++
		}
	}
}
func (b *Board) discussionDecision(c Card, useful bool, now time.Time) {
	x := b.discussionFor(c, now)
	if x == nil {
		return
	}
	// Keep decisions separate from the optional Useful vote. A thread can
	// remain fresh after the daily card ledger rolls over at midnight.
	if b.Roam.ReviewedUntil == nil {
		b.Roam.ReviewedUntil = map[string]int64{}
	}
	b.Roam.ReviewedUntil[x.ID] = now.Add(48 * time.Hour).UnixMilli()
	if b.Roam.Signals == nil {
		b.Roam.Signals = map[string]roamSignal{}
	}
	b.Roam.Signals[x.ID] = roamSignal{At: now.UnixMilli(), Community: x.Community, Topic: digest([]byte(strings.ToLower(x.Query))), Useful: useful}
	x.Useful = useful
	x.Rev++
	if !useful {
		b.Roam.Items = slices.DeleteFunc(b.Roam.Items, func(v roamItem) bool { return v.ID == c.EvidenceID })
	}
}
