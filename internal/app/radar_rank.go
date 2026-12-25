package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

func (x *businessIndex) excluded(g *businessGroup) bool {
	if len(x.avoid) == 0 {
		return false
	}
	text := g.lead.Title + " " + businessCategory(g.lead.Kind).Label
	for _, p := range g.lead.Proof {
		text += " " + p.Text
	}
	normalized := businessNormalize(text)
	for _, v := range x.avoid {
		if strings.Contains(normalized, v) {
			return true
		}
	}
	return false
}

// Priorities are explicit point adjustments, not predicted valuations,
// probabilities, or recommendations to make a transaction.
func (x *businessIndex) rank(g *businessGroup, flag radarFlag, seen map[string]bool) (radarLead, bool) {
	v := g.lead
	if v.Kind == "need" && len(v.Proof) < 2 {
		return v, false
	}
	sort.Slice(v.Proof, func(i, j int) bool {
		a, b := v.Proof[i], v.Proof[j]
		if a.At != b.At {
			return a.At > b.At
		}
		return a.sourceKey+a.URL+a.Text < b.sourceKey+b.URL+b.Text
	})
	keys := map[string]bool{}
	distinct := make([]radarProof, 0, 6)
	var others []radarProof
	var sources []string
	for _, p := range v.Proof {
		if !keys[p.sourceKey] {
			sources = append(sources, p.sourceKey)
			distinct = append(distinct, p)
			keys[p.sourceKey] = true
		} else {
			others = append(others, p)
		}
	}
	v.Reports, v.Voices = len(v.Proof), len(sources)
	if v.Kind == "need" {
		if len(sources) < 2 {
			return v, false
		}
		// Multiple matching phrases from the same reports count as one lead.
		var ids []string
		for _, p := range v.Proof {
			ids = append(ids, relKey(p.sourceKey, p.Text))
		}
		key := relKey(ids...)
		if seen[key] && !flag.Watched && flag.Note == "" {
			return v, false
		}
		seen[key] = true
	}
	v.Proof = append(distinct, others...)[:min(v.Reports, 6)]
	v.Confidence = "Single cue"
	score := func(label string, n int) {
		if n != 0 {
			v.Reasons = append(v.Reasons, fmt.Sprintf("%s +%d", label, n))
			v.Score += n
		}
	}
	switch {
	case v.Manual:
		v.Confidence = "Your hypothesis"
		score("Manual entry", 34)
	case g.direct:
		v.Confidence = "Explicit language"
		score("Direct wording", 44)
	default:
		score("Observed wording", 32)
	}
	if v.Voices > 1 {
		v.Confidence = "Multiple voices"
		score("Distinct sources", min(v.Voices-1, 3)*6)
	} else if v.Reports > 1 {
		v.Confidence = "Repeated by one source"
		score("Repeat mention", 4)
	}
	age := x.now.Sub(time.UnixMilli(v.At))
	switch {
	case age <= 72*time.Hour:
		score("Last 3 days", 16)
	case age <= 7*24*time.Hour:
		score("Last week", 11)
	case age <= 14*24*time.Hour:
		score("Last fortnight", 6)
	}
	if flag.Watched {
		score("Watching", 4)
	}
	context := businessCategory(v.Kind).Label
	actors := map[string]bool{}
	fit := func(id, why string) {
		p, ok := x.people[id]
		if !ok || actors[id] || len(v.Fit) >= 5 {
			return
		}
		actors[id] = true
		safe := x.identities[relIdentity(p.Profile)] == id && mentionKey(p.Profile) != ""
		v.Fit = append(v.Fit, radarConnection{ID: id, Name: p.Name, Reason: why, Star: p.Star, CanMessage: safe && (!x.live || x.cfg.Account != "" && x.cfg.Write)})
	}
	for _, p := range v.Proof {
		reason := "Wrote the public post"
		if v.Private {
			reason = "Linked to this conversation"
		}
		if p.Source == "Saved memory" {
			reason = "Named in your saved memory"
		}
		if v.Manual {
			reason = "Selected by you"
		}
		fit(p.PersonID, reason)
		context += " " + p.Text
	}
	if len(v.Fit) > 0 {
		score("Known contact", 8)
	}
	if g.topic != "" {
		for _, id := range x.employers[businessNormalize(g.topic)] {
			fit(id, "Listed employer in your export · "+g.topic)
		}
	}
	if !v.Private {
		for _, topic := range strategyLabels(context) {
			for _, id := range x.byTopic[topic] {
				fit(id, "Also wrote publicly about "+topic)
			}
		}
	}
	// Only matching tokens supplied by the owner are used. Never propagate
	// interview text, local relationship context or notes into research queries.
	var matches []string
	used := map[string]bool{}
	for _, word := range businessTokens(context) {
		if x.interests[word] && !used[word] {
			used[word] = true
			matches = append(matches, word)
		}
		if len(matches) == 3 {
			break
		}
	}
	if len(matches) > 0 {
		score("Ask Me · "+strings.Join(matches, ", "), 4*len(matches))
	}
	if !v.Private {
		anchor := v.Proof[0].Name
		if g.topic != "" {
			anchor = g.topic
		} else if v.Proof[0].Source == "News" {
			anchor = v.Title
		}
		terms := strings.Join(businessTokens(authorWords(v.Proof[0].Text)), " ")
		if words := strings.Fields(terms); len(words) > 4 {
			terms = strings.Join(words[:4], " ")
		}
		query := strings.Join(strings.Fields(clip(anchor, 65)+" "+businessCategory(v.Kind).Label+" "+terms), " ")
		if q, e := editor.CleanResearchQuery(query); e == nil {
			v.Query = q
		}
	}
	v.Score = min(99, v.Score)
	v.decorate(flag)
	return v, true
}

// The demo uses synthetic records and the same classifiers as the personal
// workspace. No foreground or scheduled discovery connects to real accounts.
func (b *Board) demoRadar(now time.Time) {
	if len(b.People) < 5 {
		return
	}
	samples := []struct {
		who  int
		text string
	}{
		{1, "We’re opening our seed round for a new accessibility tool. Our paying customers have doubled this quarter."},
		{0, "Our team is seeking integration partners for developer tools in Germany."},
		{3, "We struggle with invoice reconciliation every week, especially after a refund."},
		{4, "Our biggest bottleneck is invoice reconciliation across the three marketplaces."},
		{2, "We are looking for a technical advisor to help our engineering team scale."},
		{1, "We are exploring strategic alternatives for our legacy product line."},
		{4, "I built an open source compiler that runs on small devices and published the benchmarks."},
		{3, "Call for speakers for the developer community conference. We are looking for practical talks on accessibility."},
		{2, "Could someone introduce us to procurement teams at independent retailers?"},
	}
	for i, s := range samples {
		p := b.People[s.who]
		if mentionKey(p.Profile) == "" {
			continue
		}
		ref := fmt.Sprintf("https://www.linkedin.com/feed/update/urn:li:activity:97810000%d/", i)
		b.Items = append(b.Items, Observation{ID: ref, Author: p.Name, URL: ref, Profile: p.Profile, Kind: "post", Public: true, Text: s.text, Date: now.Add(-time.Duration(15+i*4) * time.Hour).Format(time.RFC3339)})
	}
}
