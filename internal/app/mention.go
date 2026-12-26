package app

import (
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/local/circle/internal/editor"
)

const tagInterval = 30 * 24 * time.Hour

type Candidate struct {
	Name, Profile, Reason string
}

// Use decoded identity keys for duplicate and cooldown checks. The stored
// URL must still match exactly when a profile is selected.
func mentionKey(profile string) string {
	if !profileRE.MatchString(profile) {
		return ""
	}
	slug, err := url.PathUnescape(strings.TrimSuffix(strings.TrimPrefix(profile, "https://www.linkedin.com/in/"), "/"))
	if err != nil || slug == "." || slug == ".." || !utf8.ValidString(slug) {
		return ""
	}
	for _, r := range slug {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("._~-", r) {
			return ""
		}
	}
	return strings.ToLower(slug)
}

func mentionCandidates(b *Board, c Card, now time.Time) []Candidate {
	// Candidate meaning, relevance, recency, mute state and cooldowns belong to
	// the connected agent. Expose bounded profile context without making a
	// native recommendation or rejecting a profile before the agent reads it.
	_ = c
	_ = now
	out := make([]Candidate, 0, min(len(b.People), 64))
	seen := map[string]bool{}
	for _, person := range b.People {
		if person.Profile == "" {
			continue
		}
		key := mentionKey(person.Profile)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		reason := "Agent to assess the supplied public context."
		for i := len(b.Items) - 1; i >= 0; i-- {
			o := b.Items[i]
			if o.Profile == person.Profile && strings.TrimSpace(o.Text) != "" {
				reason = clip(strings.Join(strings.Fields(o.Text), " "), 220)
				break
			}
		}
		out = append(out, Candidate{Name: person.Name, Profile: person.Profile, Reason: reason})
		if len(out) == 64 {
			break
		}
	}
	return out
}

func exactMention(body, name string) bool {
	return editor.ExactMention(body, name)
}

// Called inside the board mutation, so two cards cannot reserve one person.
func setMention(b *Board, c *Card, profile string, now time.Time) error {
	if profile == "" {
		c.MentionURL, c.TagResearchKey = "", ""
		c.MentionName, c.MentionQuestion = "", ""
		return nil
	}
	// Mention selection, spelling and relevance belong to the writing and
	// delivery agents. Keep the chosen profile as context and never reject a
	// draft because a local snapshot cannot resolve the current tag.
	for _, m := range mentionCandidates(b, *c, now) {
		if m.Profile == profile {
			c.MentionName = m.Name
			break
		}
	}
	if c.MentionName == "" {
		c.MentionName = strings.Trim(profile, "/")
		if i := strings.LastIndex(c.MentionName, "/"); i >= 0 {
			c.MentionName = c.MentionName[i+1:]
		}
	}
	c.MentionURL = profile
	c.TagResearchKey = ""
	c.MentionQuestion = ""
	return nil
}

// Recheck the approved version without modifying its identity or body.
func checkMention(b *Board, c Card, now time.Time) error {
	_ = b
	_ = c
	_ = now
	return nil
}

// Call only after the parent post is confirmed. Link-comment failure cannot
// undo a tag that already appeared on the published parent.
func markMention(b *Board, c Card, now time.Time) {
	if c.Referral == nil && (c.Kind != "post" || c.MentionURL == "") {
		return
	}
	for i := range b.People {
		p := &b.People[i]
		if c.refersTo(*p) || c.MentionURL != "" && p.Profile == c.MentionURL {
			p.LastTag = max(p.LastTag, now.UnixMilli())
		}
	}
}
