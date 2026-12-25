package app

import (
	"strings"

	"github.com/local/circle/internal/editor"
)

// Changes to the target, public replies and Adjust all use the same voice.
// Only a linked social identity can give a person Tier 1 treatment. Never use
// contact notes, direct messages or a name match as public writing material.
func (b *Board) replyTier1(c Card) bool {
	for _, p := range b.People {
		if !p.Star {
			continue
		}
		if c.Network == "x" && sameProfile(c.Profile, p.XProfile) ||
			c.Network == "" && sameProfile(c.Profile, p.Profile) {
			return true
		}
	}
	return false
}

func (b *Board) enrichReply(brief *editor.Brief, c Card, cfg Config) {
	if (c.Kind != "reply" && c.Kind != "comment") || (c.Network != "" && c.Network != "x") {
		return
	}
	brief.Samples, brief.Recent, brief.Thread, brief.Tier1 = nil, nil, nil, false
	brief.Style = cfg.Style
	owner := cfg.ownerID(c.Network)
	if c.Account == "" || c.Account != owner.profile {
		return
	}
	brief.Tier1 = b.replyTier1(c)
	brief.Recent = b.recentWriting(c)
	brief.Thread = b.replyThread(c)
	if run := b.profileRun(c.Network); run.Account != "" && run.Account != c.Account {
		return
	}
	voice := b
	if c.Network == "x" {
		voice = &Board{Samples: b.XSamples, Voice: b.XVoice}
	}
	brief.Style = b.replyStyle(voice, c.Network, cfg.Style)
	if cfg.Account != "" && cfg.Account == b.Interview.Profile {
		if prefs := b.ownerContext(true); prefs != "" {
			brief.Style += "\n" + clip(prefs, 400)
		}
	}
	if views := b.opinionContext(c.Target + " " + strings.Join(brief.Thread, " ")); views != "" {
		brief.Style += "\n" + views
	}
	for _, sample := range strings.Split(voice.Samples, "\n\n") {
		sample = authorWords(sample)
		if len(strings.Fields(sample)) >= 3 && !voiceReject.MatchString(sample) {
			brief.Samples = append(brief.Samples, sample)
		}
	}
}

// LinkedIn exposes native parent permalinks. Comment rows inherit the
// enclosing post's visibility. X status observations do not carry a parent
// identifier, so no thread is inferred from timing, handles or similar text.
func (b *Board) replyThread(c Card) []string {
	if c.Network != "" {
		return nil
	}
	parent, author, kind := c.URL, c.Profile, "post"
	if c.Kind == "reply" {
		parent, author, kind = commentParent(c.URL), c.Account, "own"
	}
	if !postRE.MatchString(parent) {
		return nil
	}
	var root *Observation
	for i := len(b.Items) - 1; i >= 0; i-- {
		o := &b.Items[i]
		if o.URL == parent && o.Kind == kind && o.Profile == author {
			root = o
			break
		}
	}
	if root == nil || !root.Public {
		return nil
	}
	var out []string
	key := func(v string) string { return strings.ToLower(strings.Join(strings.Fields(v), " ")) }
	seen := map[string]bool{key(c.Target): true}
	add := func(label, body string, limit int) {
		text := authorWords(body)
		k := key(text)
		if k != "" && !seen[k] {
			out = append(out, label+clip(text, limit))
			seen[k] = true
		}
	}
	if c.Kind == "reply" {
		add("My original post: ", root.Text, 1600)
	}
	for i := len(b.Items) - 1; i >= 0 && len(out) < 6; i-- {
		o := &b.Items[i]
		if o.Kind != "comment" || !profileRE.MatchString(o.Profile) || o.ID == c.EvidenceID ||
			sameCommentURL(o.URL, c.URL) || commentParent(o.URL) != parent || b.isMuted(o.Profile, "") {
			continue
		}
		label := "Another participant: "
		if sameProfile(o.Profile, c.Account) {
			label = "My comment: "
		} else if sameProfile(o.Profile, c.Profile) {
			label = "Same person: "
		}
		add(label, o.Text, 500)
	}
	return out
}
