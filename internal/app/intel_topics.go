package app

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

func (x *intelIndex) topicSignals() {
	for topic, g := range x.subjects {
		if len(g.group) < 2 {
			continue
		}
		recent, first := []intelProof{}, []intelProof{}
		for _, v := range g.group {
			rows := v.sets[0]
			recent = append(recent, rows[0])
			first = append(first, rows[len(rows)-1])
		}
		intelOrder(recent)
		if len(recent) >= 3 && x.report.Own > 0 && x.mine[topic].At == 0 {
			x.signal(intelSignal{Kind: "gap", Title: topic, Topic: topic, Detail: fmt.Sprintf("%d authors discussed this in the past fortnight. None of your %d observed public posts in 28 days covered it.", len(recent), x.report.Own), Proof: recent, weight: len(recent)})
		}
		if len(g.stories) == 0 {
			continue
		}
		// Compare the second distinct author with the earliest loaded story.
		// An earlier mention alone is too weak to call network-level activity.
		intelOrder(first)
		intelOrder(g.stories)
		a, b, article := first[len(first)-1], first[len(first)-2], g.stories[len(g.stories)-1]
		hours := (article.At - b.At) / time.Hour.Milliseconds()
		if hours < 6 {
			continue
		}
		x.signal(intelSignal{Kind: "early", Title: topic, Topic: topic, Detail: fmt.Sprintf("Two people had already discussed this subject %d hours before the earliest matching story loaded for this fortnight.", hours), Proof: []intelProof{a, b, article}, weight: int(hours)})
	}
	// A bridge needs *different* posts on each side. Authors who use two
	// related terms together in one post do not automatically connect clusters.
	for _, a := range x.authors {
		if len(a.subjects) < 2 || len(a.posts[0]) < 2 {
			continue
		}
		var labels []string
		for topic, v := range a.subjects {
			if len(v.sets[0]) > 0 && len(x.subjects[topic].group) >= 3 {
				labels = append(labels, topic)
			}
		}
		sort.Slice(labels, func(i, j int) bool {
			n, m := len(a.subjects[labels[i]].sets[0]), len(a.subjects[labels[j]].sets[0])
			if n != m {
				return n > m
			}
			return labels[i] < labels[j]
		})
		labels = labels[:min(8, len(labels))]
		best := intelSignal{}
		for i, t := range labels {
			for _, u := range labels[i+1:] {
				left, right := x.subjects[t].group, x.subjects[u].group
				var l, r []intelProof
				for id, v := range left {
					if right[id] == nil {
						l = append(l, v.sets[0][0])
					}
				}
				for id, v := range right {
					if left[id] == nil {
						r = append(r, v.sets[0][0])
					}
				}
				score := min(len(l), len(r))
				if score < 2 || score <= best.weight {
					continue
				}
				distinct := func(from, other []intelProof) intelProof {
					for _, p := range from {
						if !slices.ContainsFunc(other, func(q intelProof) bool { return p.URL == q.URL }) {
							return p
						}
					}
					return intelProof{}
				}
				lp := distinct(left[a.id].sets[0], right[a.id].sets[0])
				rp := distinct(right[a.id].sets[0], left[a.id].sets[0])
				if lp.URL == "" || rp.URL == "" {
					continue
				}
				intelOrder(l)
				intelOrder(r)
				best = intelSignal{Kind: "bridge", Title: a.name, Person: a.id, Topic: t + " + " + u, Detail: fmt.Sprintf("Posted separately on %s and %s. In the last 14 days, %d other writers covered only the first topic and %d only the second.", t, u, len(l), len(r)), Proof: []intelProof{lp, rp, l[0], l[1], r[0], r[1]}, weight: score}
			}
		}
		if best.Kind != "" {
			x.signal(best)
		}
	}
}

func intelCompany(value string) string {
	v := strings.ToLower(strings.Join(strings.Fields(value), " "))
	v = strings.TrimSuffix(v, ".")
	for _, ending := range []string{" inc", " llc", " ltd", " limited", " corp", " corporation"} {
		if strings.HasSuffix(v, ending) {
			v = strings.TrimSuffix(strings.TrimSuffix(v, ending), ",")
			break
		}
	}
	switch v {
	case "-", "–", "—", "n/a", "na", "self-employed", "self employed", "none", "unknown", "freelance", "independent", "unemployed", "retired", "confidential", "stealth", "stealth startup":
		return ""
	}
	return v
}

// Called inside the archive import transaction while the prior export
// snapshot is still available. A new record has no known prior employer.
func (b *Board) trackIntelMoves(next []Person, now time.Time) {
	prev := map[string]*Person{}
	for i := range b.People {
		p := &b.People[i]
		if p.Export != nil {
			prev[p.ID] = p
		}
	}
	floor := now.AddDate(0, 0, -180).UnixMilli()
	latest := map[string]intelMove{}
	for _, v := range b.Archive.Changes {
		if v.At >= floor && v.At <= now.UnixMilli() {
			latest[v.Person] = v
		}
	}
	for i := range next {
		p := &next[i]
		old := prev[p.ID]
		if old == nil || p.Export == nil || p.ID == "" {
			continue
		}
		// No homonyms or fuzzy matches. Require a stable profile or matching
		// email and name when the contact has no profile.
		if !sameProfile(p.Profile, old.Profile) && !(old.Email != "" && strings.EqualFold(old.Email, p.Email) && strings.EqualFold(old.Name, p.Name)) {
			continue
		}
		from, to := intelCompany(old.Export.Company), intelCompany(p.Export.Company)
		if from == to {
			continue
		}
		delete(latest, p.ID)
		if from == "" || to == "" {
			continue
		}
		latest[p.ID] = intelMove{Person: p.ID, From: old.Export.Company, To: p.Export.Company, At: now.UnixMilli()}
	}
	moves := make([]intelMove, 0, len(latest))
	for _, v := range latest {
		moves = append(moves, v)
	}
	sort.Slice(moves, func(i, j int) bool {
		if moves[i].At != moves[j].At {
			return moves[i].At > moves[j].At
		}
		return moves[i].Person < moves[j].Person
	})
	b.Archive.Changes = slices.Clone(moves[:min(len(moves), 10000)])
}

func (x *intelIndex) orgSignals(b *Board) {
	floor := x.now.AddDate(0, 0, -180).UnixMilli()
	changes := map[string]intelMove{}
	for _, v := range b.Archive.Changes {
		if v.At >= floor && v.At <= x.now.UnixMilli() {
			changes[v.Person] = v
		}
	}
	type group struct {
		name         string
		size         int
		moves, quiet []intelProof
	}
	orgs := map[string]*group{}
	for _, p := range b.People {
		if p.Export == nil || p.Muted || p.ID == "" {
			continue
		}
		org := intelCompany(p.Export.Company)
		if org == "" {
			continue
		}
		g := orgs[org]
		if g == nil {
			g = &group{name: p.Export.Company}
			orgs[org] = g
		}
		g.size++
		evidence := intelProof{Person: p.ID, Name: p.Name, Source: "LinkedIn export", Text: p.Export.Position, URL: p.Profile}
		if a := x.authors[p.ID]; a == nil || a.direct < x.now.Add(-90*24*time.Hour).UnixMilli() {
			g.quiet = append(g.quiet, evidence)
		}
		if v, ok := changes[p.ID]; ok && intelCompany(v.To) == org {
			evidence.At = v.At
			evidence.Text = v.From + " → " + v.To + " · observed on import"
			g.moves = append(g.moves, evidence)
		}
	}
	for _, g := range orgs {
		if len(g.moves) >= 2 {
			intelOrder(g.moves)
			x.signal(intelSignal{Kind: "moves", Title: g.name, Detail: fmt.Sprintf("%d contacts changed their listed company to %s across exports in the past 180 days.", len(g.moves), g.name), Proof: g.moves, weight: len(g.moves)})
		}
		if g.size >= 3 && len(g.quiet)*2 >= g.size && x.report.Connected > 0 {
			intelOrder(g.quiet)
			x.signal(intelSignal{Kind: "orggap", Title: g.name, Detail: fmt.Sprintf("%d of %d contacts have no recorded exchange with you in 90 days.", len(g.quiet), g.size), Proof: g.quiet, weight: len(g.quiet)})
		}
	}
}

func (a *Engine) intelOffers(view any) []offer {
	report, ok := view.(intelReport)
	if !ok {
		return nil
	}
	weights := map[string]int{"project": 80, "up": 76, "down": 71, "early": 79, "gap": 66, "voice": 64, "expert": 72, "bridge": 70, "moves": 74, "untapped": 69, "orggap": 60}
	labels := map[string]string{"project": "New project", "up": "More engagement", "down": "Less engagement", "early": "Early discussion", "gap": "Topic gap", "voice": "Rising voice", "expert": "Emerging expertise", "bridge": "Topic bridge", "moves": "Employer changes", "untapped": "Shared interest", "orggap": "Employer gap"}
	var list []offer
	for _, v := range report.Signals {
		o := offer{ID: v.ID, Title: labels[v.Kind] + " · " + v.Title, Why: v.Detail, Label: "See evidence", PersonID: v.Person, Score: weights[v.Kind] + min(9, v.weight)}
		for _, p := range v.Proof {
			o.At = max(o.At, p.At)
			if o.URL == "" && validURL(p.URL) {
				o.URL = p.URL
			}
		}
		if o.At == 0 {
			o.At = a.st.board().Archive.Last.At
		}
		if o.At > 0 {
			list = append(list, o)
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Score > list[j].Score })
	seen := map[string]bool{}
	out := list[:0]
	for _, o := range list {
		if o.PersonID != "" && seen[o.PersonID] {
			continue
		}
		seen[o.PersonID] = true
		out = append(out, o)
		if len(out) == 8 {
			break
		}
	}
	return out
}
