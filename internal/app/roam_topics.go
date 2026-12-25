package app

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

// A search goes to a third party. Treat model inferences as local ranking
// hints. Only public evidence supplies the words that leave the workspace.
var (
	roamSensitive = regexp.MustCompile(`(?i)(?:\S*[\/@_\\]\S*|\S*\.[a-z]{2,}\b\S*|\S*\d{5,}\S*|\S*:[^\s]+|\b(?:sk-|bearer\s|token\s|password\s|secret\s)\S+)`)
	roamBreak     = regexp.MustCompile(`(?i)\b(?:a|an|the|or|and|but|as|at|of|to|for|by|on|it|is|was|are|be|has|had|have|do|can|may|if|in|my|our|us|we|you|how|why|who|not|out|any|all|its|get|use|using|used|see|new|now|try|they|say|says|need|such|useful|improve|help|find|learn|return|discuss|interesting|big|show|hn|ask|read|across|about|into|under|between|within|more|latest|news|industry|trends|including|explore|write|focus|analyze|author|reviewed|tried|discovered|found|launches|adds|introduces|introducing|announces|shares|reveals|raises|plans|backs|gets|goes|turns|brings|wants|makes|becomes|starts|offers|teams|look|trust|become|via)\b`)
)

// Keep version numbers, but never send an entire post or an operator typed
// in a headline. Prefer the same specific named events used by Intelligence.
func roamPhrases(raw string) []string {
	clean := roamSensitive.ReplaceAllString(authorWords(clip(raw, 900)), ",")
	var phrases []string
	seen := map[string]bool{}
	add := func(q string) {
		words := focusWords.FindAllString(q, 5)
		if len(words) < 2 || len(words) > 4 {
			return
		}
		for _, w := range words {
			if len(w) > 26 || topicStop[strings.ToLower(w)] {
				return
			}
		}
		q = strings.Join(words, " ")
		k := topicIdentity(q)
		if seen[k] || len(phrases) >= 6 {
			return
		}
		if !specificLabel(q) {
			// A broad interest can guide a concrete question. Never search for
			// the category itself, or amplify empty "AI news" variations.
			if subjects[strings.ToLower(q)] == "" || len(words) > 3 {
				return
			}
			q += " mistakes"
			k = topicIdentity(q)
			if seen[k] || !specificLabel(q) {
				return
			}
		}
		// A named entity and a longer version from the same headline should
		// not use two of the first few searches.
		for _, old := range phrases {
			a, b := strings.ToLower(q), strings.ToLower(old)
			if strings.HasPrefix(a, b+" ") || strings.HasPrefix(b, a+" ") {
				return
			}
		}
		seen[k] = true
		phrases = append(phrases, q)
	}
	for _, q := range textTopics(clean) {
		add(q)
	}
	for _, part := range breakClause.Split(roamBreak.ReplaceAllString(clean, ","), 40) {
		var chunk []string
		flush := func() {
			if len(chunk) == 1 && len(chunk[0]) >= 4 && focusName(chunk[0]) && subjects[strings.ToLower(chunk[0])] != "" {
				add(chunk[0] + " alternatives")
			}
			if len(chunk) > 4 {
				chunk = chunk[:3]
			}
			add(strings.Join(chunk, " "))
			chunk = nil
		}
		for _, w := range focusWords.FindAllString(part, 30) {
			if topicStop[strings.ToLower(w)] || len(w) == 1 && (w[0] < '0' || w[0] > '9') {
				flush()
				continue
			}
			chunk = append(chunk, w)
		}
		flush()
	}
	return phrases
}

type roamQuery struct {
	text         string
	score, times int
}

type roamPool map[string]roamQuery

func (p roamPool) add(text string, score int) {
	if _, err := editor.CleanResearchQuery(text); err != nil {
		return
	}
	k := topicIdentity(text)
	old, ok := p[k]
	if !ok || score > old.score || score == old.score && text < old.text {
		old.text, old.score = text, score
	}
	old.times++
	p[k] = old
}
func (p roamPool) ordered() []string {
	var keys []string
	for k := range p {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := p[keys[i]], p[keys[j]]
		a.score += min(8, a.times)
		b.score += min(8, b.times)
		if a.score == b.score {
			return a.text < b.text
		}
		return a.score > b.score
	})
	for i, k := range keys {
		keys[i] = p[k].text
	}
	return keys
}

// Interleave searches so the first small batch has more than one path to a
// conversation, even if a single publication dominates the news stream.
func (b *Board) roamPublicPools(now time.Time) [][]string {
	owner, network, news := roamPool{}, roamPool{}, roamPool{}
	hints := map[string]bool{}
	for _, s := range []string{b.LinkedInRun.Reading.Topics, b.XRun.Reading.Topics} {
		for _, word := range focusWords.FindAllString(strings.ToLower(s), 80) {
			if !topicStop[word] {
				hints[word] = true
			}
		}
	}
	boost := func(s string) int {
		points := 0
		for _, word := range strings.Fields(strings.ToLower(s)) {
			if hints[word] {
				points += 5
			}
		}
		return points
	}
	addOwner := func(s string, base int) {
		for i, q := range roamPhrases(s) {
			owner.add(q, base+boost(q)-i)
		}
	}
	addOwner(b.Mission.Focus, 20)
	h := &b.Interview
	if h.Automatic && !h.Imported && ownerProfileValid(h.Profile, h.Text) {
		if h.Headline != h.Name {
			addOwner(h.Headline, 13)
		}
		// The bio can establish a specialty even before there are any posts.
		addOwner(ownerField(h.Text, "About"), 11)
	}
	if ans := h.Answers["topics"]; ans.Field == "topics" && ans.PublicAllowed && ans.Scope == "public" && b.ownerReady() {
		addOwner(ans.Text, 22)
	}
	// Prefer published writing over unverified voice samples. A change of
	// visibility in the live feed wins over an older saved post.
	observed := map[string]bool{}
	for _, o := range b.Items {
		if o.Kind != "own" {
			continue
		}
		if o.URL != "" {
			observed[o.URL] = true
		}
		at, err := time.Parse(time.RFC3339, o.Date)
		if !o.Public || err != nil || at.After(now) || now.Sub(at) > 180*24*time.Hour {
			continue
		}
		addOwner(o.Text, 10-int(now.Sub(at)/(30*24*time.Hour)))
	}
	for _, p := range b.Strategy.Posts {
		at := time.UnixMilli(p.Published)
		if observed[p.URL] || !p.Public || at.After(now) || now.Sub(at) > 180*24*time.Hour {
			continue
		}
		addOwner(p.Body, 10-int(now.Sub(at)/(30*24*time.Hour)))
	}
	ownerQueries := owner.ordered()
	for _, q := range ownerQueries[:min(8, len(owner))] {
		for _, w := range strings.Fields(strings.ToLower(q)) {
			if len(w) > 2 {
				hints[w] = true
			}
		}
	}

	for i, t := range b.publicTopics(now) {
		if roamSensitive.MatchString(t.Name) {
			continue
		}
		words := focusWords.FindAllString(t.Name, 5)
		if len(words) > 4 || !specificLabel(t.Name) {
			continue
		}
		q := strings.Join(words, " ")
		// A handle such as r/Acme must not become "Acme" just because
		// the feed analyzer extracted it as a product name.
		for _, o := range t.Evidence {
			body := authorWords(o.Text)
			if !roamSensitive.MatchString(body) || strings.Contains(topicIdentity(roamSensitive.ReplaceAllString(body, " ")), topicIdentity(q)) {
				network.add(q, 20-min(12, i)+boost(q))
				break
			}
		}
	}
	for i, n := range b.News {
		if n.Published.After(now) || now.Sub(n.Published) > 48*time.Hour {
			continue
		}
		switch strings.SplitN(n.Source, " · ", 2)[0] {
		case "TechCrunch", "VentureBeat", "Hacker News", "YouTube", "Substack", "Podcast":
		default:
			continue
		}
		for j, q := range roamPhrases(n.Title) {
			news.add(q, 12-min(i, 12)-j*2+boost(q))
			if j == 1 {
				break
			}
		}
	}
	return [][]string{ownerQueries, network.ordered(), news.ordered()}
}

// Disconnected discovery uses local rotation. Connected discovery always
// receives the evidence pools before fallback topics and suffixes are added.
func (b *Board) roamTopics(now time.Time) []string {
	pools := b.roamPublicPools(now)
	var out []string
	seen := map[string]bool{}
	for len(out) < 12 {
		start := len(out)
		for i, p := range pools {
			for len(p) > 0 {
				q := p[0]
				p = p[1:]
				key := topicIdentity(q)
				if seen[key] {
					continue
				}
				seen[key] = true
				out = append(out, q)
				break
			}
			pools[i] = p
			if len(out) == 12 {
				break
			}
		}
		if len(out) == start {
			break
		}
	}
	if len(out) == 0 {
		return []string{"code review automation", "AI inference costs", "developer onboarding friction"}
	}
	// Short, open searches also surface requests for help beyond the author's
	// regular audience. Leave room for direct matches before adding variants.
	for _, q := range out[:min(len(out), 2)] {
		if len(out) >= 12 {
			break
		}
		words := strings.Fields(q)
		alt := q + " advice"
		event := eventWords[strings.ToLower(words[len(words)-1])]
		if event != "" {
			alt = q + " impact"
		}
		if len(words) >= 3 && (event == "" || event == "release") {
			if shorter := strings.Join(words[:len(words)-1], " "); specificLabel(shorter) && !seen[topicIdentity(shorter)] {
				alt = shorter
			}
		}
		if key := topicIdentity(alt); !seen[key] && len(strings.Fields(alt)) <= 4 && specificLabel(alt) {
			seen[key] = true
			out = append(out, alt)
		}
	}
	return out
}

func (b *Board) discussionSearchBrief(now time.Time, reddit bool) editor.RoamSearchBrief {
	out := editor.RoamSearchBrief{Limit: 2}
	if reddit {
		out.Limit = 4
	}
	source := []string{"author", "network", "news"}
	for i, pool := range b.roamPublicPools(now) {
		for _, q := range pool[:min(8, len(pool))] {
			if len(strings.Fields(q)) < 2 {
				continue
			}
			out.Interests = append(out.Interests, editor.RoamInterest{Topic: q, Source: source[i], Feedback: b.Roam.preference("", q, now)})
		}
	}
	if now.Sub(time.UnixMilli(b.Roam.Last)) < 20*time.Hour {
		for _, q := range b.Roam.Queries[:min(4, len(b.Roam.Queries))] {
			if _, err := editor.CleanResearchQuery(q); err != nil || roamSensitive.MatchString(q) || len(strings.Fields(q)) < 2 {
				continue
			}
			out.Recent = append(out.Recent, editor.RoamInterest{Topic: q, Source: "recent", Feedback: b.Roam.preference("", q, now)})
		}
	}
	return out
}
