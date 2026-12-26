package app

import (
	"fmt"
	"strings"
	"time"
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
	// Radar interpretation, confidence, relevance, contact fit and research
	// query selection belong to the connected planning agent. Preserve the
	// evidence bundle and only apply bounded transport decoration.
	_ = x
	_ = g
	_ = seen
	v.Reports = len(v.Proof)
	if v.Reports > 6 {
		v.Reports = 6
		v.Proof = v.Proof[:6]
	}
	v.Voices = 0
	v.Score = 0
	v.Confidence = ""
	v.Reasons = nil
	v.Fit = nil
	v.Query = ""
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
