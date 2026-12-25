package app

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// A feed capture can create a Person just to remember an author's name.
// Only explicit relationship evidence removes that author from discovery.
type feedAffinity struct {
	alias                              string
	star, connected, muted, self, skip bool
}
type feedRelationships map[string]*feedAffinity

func feedProfileKey(raw string) string {
	if strings.HasPrefix(raw, xBase) {
		return normalizeXProfile(raw)
	}
	if key := mentionKey(raw); key != "" {
		return "li/" + key
	}
	return ""
}

func (r feedRelationships) person(key string) *feedAffinity {
	if r[key] == nil {
		r[key] = &feedAffinity{alias: key}
	}
	return r[key]
}

func (r feedRelationships) observe(o Observation) {
	if o.Kind != "own" && o.Kind != "follower" && o.Kind != "following" && o.Degree != 1 {
		return
	}
	if k := feedProfileKey(o.Profile); k != "" {
		if o.Kind == "own" {
			r.person(k).self = true
		} else {
			r.person(k).connected = true
		}
	}
}

func (b *Board) feedRelationships() feedRelationships {
	r := feedRelationships{}
	for _, p := range b.People {
		li, x := feedProfileKey(p.Profile), feedProfileKey(p.XProfile)
		key := li
		if key == "" {
			key = x
		}
		if key == "" {
			continue
		}
		a := r.person(key)
		if x != "" {
			r[x] = a // Explicit cross-channel merge in the address book.
		}
		a.star = a.star || p.Star
		a.muted = a.muted || p.Muted
		a.connected = a.connected || p.Export != nil || p.Email != "" || p.Following || p.Follower
	}
	for _, o := range b.Items {
		r.observe(o)
	}
	for _, raw := range []string{b.LinkedInRun.Account, b.XRun.Account, b.Archive.Owner, b.Interview.Profile} {
		if k := feedProfileKey(raw); k != "" {
			r.person(k).self = true
		}
	}
	for _, t := range b.Scout.Tracks {
		if k := feedProfileKey(t.Profile); k != "" && t.Skip {
			r.person(k).skip = true
		}
	}
	return r
}

func (r feedRelationships) lookup(profile string) (star, connected bool) {
	if a := r[feedProfileKey(profile)]; a != nil {
		return a.star, a.connected
	}
	return false, false
}

func (b *Board) feedRelationship(profile string) (star, connected bool) {
	return b.feedRelationships().lookup(profile)
}

var feedTrendWindows = [...]struct {
	key  string
	span time.Duration
}{
	{"1h", time.Hour}, {"6h", 6 * time.Hour}, {"24h", 24 * time.Hour},
	{"7d", 7 * 24 * time.Hour}, {"30d", 30 * 24 * time.Hour}, {"90d", 90 * 24 * time.Hour},
}

type feedTrendCount struct{ authors, priorAuthors, posts, before int }
type feedTopicCount struct {
	label string

	periods [len(feedTrendWindows)]feedTrendCount
}
type feedTopicAuthor struct {
	topic  *feedTopicCount
	author string
}

// Two bits per window track authors in the current and previous sample.
// The baseline is the post count from the immediately preceding equal span.
func (t *feedTopicCount) add(author string, age time.Duration, seen map[feedTopicAuthor]uint16) {
	pair := feedTopicAuthor{t, author}
	mask := seen[pair]
	for i, win := range feedTrendWindows {
		if age >= 2*win.span {
			continue
		}
		c := &t.periods[i]
		bit := uint16(1) << i
		if age < win.span {
			c.posts++
			if mask&bit == 0 {
				c.authors++
			}
			mask |= bit
		} else {
			bit <<= len(feedTrendWindows)
			if mask&bit == 0 {
				c.priorAuthors++
			}
			mask |= bit
			c.before++
		}
	}
	seen[pair] = mask
}

// Keep presentation work bounded even when thousands of subjects occur.
func feedBest[T any](out []T, v T, limit int, higher func(a, b T) bool) []T {
	n := len(out)
	if n == limit && !higher(v, out[n-1]) {
		return out
	}
	i := sort.Search(n, func(j int) bool { return higher(v, out[j]) })
	if n < limit {
		out = append(out, v)
	}
	copy(out[i+1:], out[i:])
	out[i] = v
	return out
}

func feedTrendRows(topics map[string]*feedTopicCount, coverage *feedTopicCount) []Object {
	out := []Object{}
	for i, win := range feedTrendWindows {
		var ranked []*feedTopicCount
		higher := func(a, b *feedTopicCount) bool {
			x, y := a.periods[i], b.periods[i]
			if x.authors-x.priorAuthors != y.authors-y.priorAuthors {
				return x.authors-x.priorAuthors > y.authors-y.priorAuthors
			}
			if x.authors != y.authors {
				return x.authors > y.authors
			}
			if x.before != y.before {
				return x.before < y.before
			}
			if x.posts != y.posts {
				return x.posts > y.posts
			}
			return a.label < b.label
		}
		base := coverage.periods[i]
		for _, t := range topics {
			n := t.periods[i]
			if n.authors >= 2 && (base.priorAuthors == 0 || growingTopic(n.authors, n.priorAuthors, base.authors, base.priorAuthors)) {
				ranked = feedBest(ranked, t, 20, higher)
			}
		}
		for _, t := range ranked {
			c := t.periods[i]
			out = append(out, Object{"Window": win.key, "Topic": t.label, "Authors": c.authors, "Posts": c.posts, "Before": c.before, "BeforeAuthors": c.priorAuthors, "Growing": base.priorAuthors > 0, "Sample": base.authors, "PriorSample": base.priorAuthors})
		}
	}
	return out
}

// Project old broad model labels through the same filter as new analysis.
// When the model explicitly found no subject, respect its empty result.
func feedSearchTopics(p *feedPost) []string {
	if p.Analyzed > 0 && len(p.Insight.Topics) == 0 {
		return nil
	}
	return focusLabels(p.Text, p.Insight.Topics)
}

func feedTopicKey(s string) string {
	return strings.ToLower(strings.TrimPrefix(s, "#"))
}

func (b *Board) feedInterests() map[string]bool {
	interests := map[string]bool{}
	add := func(text string) {
		for label := range topicFeatures(authorWords(text)) {
			interests[feedTopicKey(label)] = true
		}
	}
	for _, v := range []string{b.LinkedInRun.Reading.Topics, b.XRun.Reading.Topics, b.ownerAnswer("topics"), b.ownerAnswer("audience"), b.ownerAnswer("goals"), b.ownerAnswer("criteria")} {
		add(v)
		for _, label := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
			interests[feedTopicKey(strings.TrimSpace(label))] = true
		}
	}
	for _, o := range b.Items {
		if o.Kind == "own" && o.Public {
			add(o.Text)
		}
	}
	return interests
}

// Model labels can be more specific than the broad subjects extracted
// from the owner's writing. Cache matches separately to avoid expanding
// the owner's interest set based on other people's posts.
func feedInterestMatch(interests, cache map[string]bool, label string) bool {
	k := feedTopicKey(label)
	if interests[k] {
		return true
	}
	if v, ok := cache[k]; ok {
		return v
	}
	for subject := range topicFeatures(label) {
		if interests[feedTopicKey(subject)] {
			cache[k] = true
			return true
		}
	}
	cache[k] = false
	return false
}

type feedCandidate struct {
	name, profile, site, topic             string
	star                                   bool
	count, posts, matches, influence, peak int
	latest                                 int64
	networkAuthors                         map[string]bool
}

func (c *feedCandidate) score() int {
	// Recurrence, topic fit and participation in distinct network members'
	// conversations outweigh any single post's popularity.
	return min(c.count, 10)*4 + min(c.matches, 4)*5 + min(len(c.networkAuthors), 5)*3 + c.influence
}

func (c *feedCandidate) object() Object {
	reason := []string{}
	if c.posts > 0 {
		reason = append(reason, fmt.Sprintf("Original posts · %d", c.posts))
	}
	if c.count > c.posts {
		reason = append(reason, fmt.Sprintf("Discussions joined · %d", c.count-c.posts))
	}
	if n := len(c.networkAuthors); n > 0 {
		reason = append(reason, fmt.Sprintf("Authors you know · %d", n))
	}
	if c.topic != "" {
		reason = append(reason, "Interest overlap · "+c.topic)
	}
	if c.peak > 0 {
		reason = append(reason, fmt.Sprintf("Most interactions on one post · %d", c.peak))
	}
	return Object{"Name": c.name, "Profile": c.profile, "Site": c.site, "Reason": strings.Join(reason, "  /  "), "Star": c.star, "Count": c.count}
}

func feedDiscoveryRows(candidates map[string]*feedCandidate) []Object {
	var ranked []*feedCandidate
	for _, c := range candidates {
		ranked = feedBest(ranked, c, 50, func(a, b *feedCandidate) bool {
			if a.score() != b.score() {
				return a.score() > b.score()
			}
			if a.count != b.count {
				return a.count > b.count
			}
			return a.profile < b.profile
		})
	}
	out := []Object{}
	for _, c := range ranked {
		out = append(out, c.object())
	}
	return out
}

func (r feedRelationships) discoverPost(candidates map[string]*feedCandidate, row *feedPost, author *feedAffinity, match string) {
	seen := map[string]bool{}
	add := func(name, profile string, original bool) {
		key := feedProfileKey(profile)
		if key == "" || strings.TrimSpace(name) == "" || strings.HasPrefix(key, xBase) != (row.Site == "x") {
			return
		}
		a := r.person(key)
		if a.self || a.connected || a.muted || a.skip || seen[a.alias] || !original && a.alias == author.alias {
			return
		}
		seen[a.alias] = true
		c := candidates[a.alias]
		if c == nil {
			c = &feedCandidate{star: a.star}
			candidates[a.alias] = c
		}
		// A confirmed merge has a single suggestion. Prefer its most recently
		// observed destination, breaking ties consistently across refreshes.
		at := max(row.Seen, row.Updated)
		if c.profile == "" || at > c.latest || at == c.latest && (profile < c.profile || profile == c.profile && name < c.name) {
			c.profile, c.name, c.site, c.latest = profile, clip(name, 140), row.Site, at
		}
		c.count++
		if match != "" {
			c.matches++
			if c.topic == "" || match < c.topic {
				c.topic = match
			}
		}
		if original {
			c.posts++
			if e := row.Extra; e != nil {
				// Impressions are a much weaker signal than replies or shares.
				c.peak = max(c.peak, e.interactions())
				impact := float64(e.Likes) + 3*float64(e.Comments) + 2*float64(e.Shares) + float64(e.Views)/100 + row.Rate
				c.influence = max(c.influence, min(8, int(math.Log2(1+max(0., impact)))))
			}
		} else if author.connected {
			if c.networkAuthors == nil {
				c.networkAuthors = map[string]bool{}
			}
			c.networkAuthors[author.alias] = true
		}
	}
	add(row.Author, row.Profile, true)
	if row.Extra != nil {
		for _, p := range row.Extra.Discussants {
			add(p.Name, p.Profile, false)
		}
	}
}

// Use the latest visible version per permalink even if a browser capture
// changed its ID. A later visibility change can retire public evidence.
func feedCurrentPosts(rows []feedPost, links feedRelationships) map[string]int {
	current := make(map[string]int, len(rows))
	owners := map[string]bool{}
	for i := range rows {
		row := &rows[i]
		if row.Owner != "" && !owners[row.Owner] {
			owners[row.Owner] = true
			if key := feedProfileKey(row.Owner); key != "" {
				links.person(key).self = true
			}
		}
		links.observe(row.Observation)
		key := row.URL
		if key == "" {
			key = row.Site + ":" + row.ID
		}
		if last, ok := current[key]; ok {
			old := &rows[last]
			lastAt, at := max(old.Updated, old.Seen), max(row.Updated, row.Seen)
			if lastAt > at || lastAt == at && (!old.Public && row.Public || old.Public == row.Public && old.Analyzed > row.Analyzed) {
				continue
			}
		}
		current[key] = i
	}
	return current
}

func (b *Board) feedAnalytics(rows []feedPost, now time.Time) (trends, discover []Object) {
	links := b.feedRelationships()
	interests, excluded := b.feedInterests(), b.scoutExcluded()
	matches := map[string]bool{}
	topics := map[string]*feedTopicCount{}
	seen := map[feedTopicAuthor]uint16{}
	coverage := &feedTopicCount{}
	candidates := map[string]*feedCandidate{}
	for _, i := range feedCurrentPosts(rows, links) {
		row := &rows[i]
		if row.Kind != "post" || repost.MatchString(strings.TrimSpace(row.Text)) {
			continue
		}
		key := feedProfileKey(row.Profile)
		if key == "" {
			name := strings.ToLower(strings.Join(strings.Fields(row.Author), " "))
			if row.Profile != "" || name == "" || name == "unknown" || name == "linkedin member" {
				continue
			}
			key = row.Site + ":name:" + name
		}
		author := links.person(key)
		if author.self || author.muted {
			continue
		}
		date, err := time.Parse(time.RFC3339, row.Date)
		if err != nil {
			date, err = time.ParseInLocation(time.DateOnly, row.Date, now.Location())
		}
		if err != nil {
			// Seen is useful for recent discovery but never dates a trend.
			date = time.UnixMilli(row.Seen)
		}
		age := now.Sub(date)
		if age < 0 || age >= 180*24*time.Hour {
			continue
		}
		match := ""
		counted := map[string]bool{}
		if err == nil && strings.Contains(row.Date, "T") {
			coverage.add(author.alias, age, seen)
		}
		for _, label := range feedSearchTopics(row) {
			k := feedTopicKey(label)
			if interests[k] || len(interests) > 0 && len(row.Insight.Topics) > 0 && feedInterestMatch(interests, matches, label) {
				if match == "" || label < match {
					match = label
				}
			}
			if err != nil || !strings.Contains(row.Date, "T") {
				continue
			}
			k = topicIdentity(label)
			t := topics[k]
			if t == nil {
				t = &feedTopicCount{label: label}
				topics[k] = t
			}
			if label < t.label {
				t.label = label
			}

			if !counted[k] {
				t.add(author.alias, age, seen)
				counted[k] = true
			}
		}
		if row.Public && age < 90*24*time.Hour && (len(excluded) == 0 || !scoutContains(excluded, row.Text)) {
			links.discoverPost(candidates, row, author, match)
		}
	}
	return feedTrendRows(topics, coverage), feedDiscoveryRows(candidates)
}
