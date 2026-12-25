package app

import (
	"errors"
	"net/url"
	"sort"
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
	out := []Candidate{}
	if c.Network != "" || c.Kind != "post" {
		return out
	}
	blocked := map[string]bool{"": true, mentionKey(c.Account): true}
	reserved := b.tagReservations(c)
	known := map[string]Person{}
	for _, person := range b.People {
		key := mentionKey(person.Profile)
		if blocked[key] || person.Muted || tagReserved(reserved, person) {
			continue
		}
		if _, duplicate := known[key]; duplicate || person.LastTag > 0 && person.LastTag > now.Add(-tagInterval).UnixMilli() {
			blocked[key] = true
			continue
		}
		known[key] = person
	}
	// The draft and the contact's own public words are the only evidence.
	// Exclude names, private notes, email and passive engagement.
	body := strings.ReplaceAll(strings.TrimSuffix(c.Body, generatedInvitation(c)), "@"+c.MentionName, "")
	target := topicFeatures(authorWords(c.Title + "\n" + body))
	if len(target) == 0 {
		return out
	}
	type match struct {
		candidate Candidate
		shared    int
		when      time.Time
	}
	best := map[string]match{}
	seen := map[string]bool{}
	// Replies in other people's public discussions can establish relevance
	// too. Never let a reaction or someone else's post do so on its own.
	observations := func(yield func(Observation) bool) {
		for i := len(b.Items) - 1; i >= 0; i-- {
			if !yield(b.Items[i]) {
				return
			}
		}
		for _, reply := range b.tagReplies(c.Account, now) {
			if !yield(reply) {
				return
			}
		}
	}
	for o := range observations {
		isReply := o.Kind == "comment" && commentParent(o.URL) != ""
		if !isReply && (o.Kind != "post" || !postRE.MatchString(o.URL)) {
			continue
		}
		id := activityID(o.URL)
		if seen[id] {
			continue
		}
		seen[id] = true
		key := mentionKey(o.Profile)
		p, ok := known[key]
		if !o.Public || !ok || blocked[key] || p.Profile != o.Profile || p.Name != o.Author || p.Name == "" || strings.TrimSpace(p.Name) != p.Name || strings.ContainsAny(p.Name, "@\r\n") || strings.EqualFold(p.Name, "LinkedIn Member") || strings.EqualFold(p.Name, "unknown") {
			continue
		}
		when, err := time.Parse(time.RFC3339, o.Date)
		if err != nil {
			when, err = time.ParseInLocation(time.DateOnly, o.Date, now.Location())
		}
		if err != nil || when.After(now) || now.Sub(when) >= topicWindow {
			continue
		}
		text := authorWords(o.Text)
		shared := []string{}
		for label := range topicFeatures(text) {
			if _, ok := target[label]; ok {
				shared = append(shared, label)
			}
		}
		if len(shared) == 0 {
			continue
		}
		sort.Strings(shared)
		if prev, ok := best[key]; ok && (prev.shared > len(shared) || prev.shared == len(shared) && !when.After(prev.when)) {
			continue
		}
		excerpt := strings.Join(strings.Fields(text), " ")
		if utf8.RuneCountInString(excerpt) > 110 {
			excerpt = clip(excerpt, 109) + "…"
		}
		label := "Public post on "
		if isReply {
			label = "Public reply on "
		}
		reason := label + when.Format("2 Jan") + " · " + strings.Join(shared[:min(2, len(shared))], ", ") + " · “" + excerpt + "”"
		best[key] = match{Candidate{p.Name, p.Profile, reason}, len(shared), when}
	}
	rows := make([]match, 0, len(best))
	for _, m := range best {
		rows = append(rows, m)
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.shared != b.shared {
			return a.shared > b.shared
		}
		if !a.when.Equal(b.when) {
			return a.when.After(b.when)
		}
		return a.candidate.Profile < b.candidate.Profile
	})
	for _, m := range rows {
		out = append(out, m.candidate)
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
	for _, m := range mentionCandidates(b, *c, now) {
		if m.Profile != profile {
			continue
		}
		if !exactMention(c.Body, m.Name) {
			return errors.New("Include exactly one @" + m.Name + " in the post, with the same spelling as the selected profile.")
		}
		c.MentionName = m.Name
		if c.MentionURL != m.Profile {
			c.TagResearchKey = ""
		}
		c.MentionURL = m.Profile
		if generatedInvitation(*c) == "" {
			c.MentionQuestion = ""
		}
		return nil
	}
	return errors.New("That profile is unavailable. Check recent public writing, pending invitations and 30-day mention history.")
}

// Recheck the approved version without modifying its identity or body.
func checkMention(b *Board, c Card, now time.Time) error {
	if c.MentionURL == "" {
		if c.MentionName != "" || c.Kind == "post" && strings.Contains(c.Body, "@") {
			return errors.New("Choose a verified mention or remove the @name before approving.")
		}
		return nil
	}
	name := c.MentionName
	if err := setMention(b, &c, c.MentionURL, now); err != nil {
		return err
	}
	if c.MentionName != name {
		return ErrStale
	}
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
