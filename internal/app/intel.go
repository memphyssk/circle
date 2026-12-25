package app

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// Derived on demand so changes to imported data, merged profiles or muting
// take effect immediately. Only opaque snooze IDs persist outside Archive.
type IntelLog struct{ Snoozed map[string]int64 }
type intelMove struct {
	Person, From, To string
	At               int64
}
type intelProof struct {
	Name, Person, Source, Text, URL, Item string
	At                                    int64
}
type intelSignal struct {
	ID, Kind, Person, Title, Detail, Topic, Metric string
	Current, Previous                              int
	Proof                                          []intelProof
	weight                                         int
}
type intelReport struct {
	Signals                                                                  []intelSignal
	People, Authors, Posts, Own, News, Connected, Excluded, Imports, Snoozed int
	WritingDays, IncomingDays                                                [2]int
}
type intelAuthor struct {
	id, name string
	direct   int64
	inbound  [2][]intelProof
	posts    [2][]intelProof
	subjects map[string]*intelMentions
}
type intelMentions struct{ sets [2][]intelProof }
type intelTopic struct {
	group   map[string]*intelMentions
	stories []intelProof
}
type intelIndex struct {
	now      time.Time
	authors  map[string]*intelAuthor
	subjects map[string]*intelTopic
	mine     map[string]intelProof
	sources  map[string][2]bool
	report   intelReport
}

const intelPeriod = 14 * 24 * time.Hour

func (x *intelIndex) period(at int64) int {
	diff := x.now.UnixMilli() - at
	if at <= 0 || diff < 0 || diff >= 2*intelPeriod.Milliseconds() {
		return -1
	}
	return int(diff / intelPeriod.Milliseconds())
}

// Account-relative 24-hour buckets have the same length through DST changes.
// Consecutive messages in one bucket contribute just once.
func (x *intelIndex) bucket(at int64) int64 {
	return (x.now.UnixMilli() - at) / (24 * time.Hour).Milliseconds()
}
func intelOrder(rows []intelProof) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.At != b.At {
			return a.At > b.At
		}
		if a.Person != b.Person {
			return a.Person < b.Person
		}
		if a.URL != b.URL {
			return a.URL < b.URL
		}
		return a.Source < b.Source
	})
}
func (x *intelIndex) days(rows []intelProof) int {
	unique := map[int64]bool{}
	for _, v := range rows {
		unique[x.bucket(v.At)] = true
	}
	return len(unique)
}
func intelTop(rows []intelProof, limit int) []intelProof {
	return rows[:min(limit, len(rows))]
}
func (x *intelIndex) signal(v intelSignal) {
	v.ID = relKey("intel", v.Kind, v.Person, v.Topic, v.Title)
	v.Proof = intelTop(v.Proof, 6)
	x.report.Signals = append(x.report.Signals, v)
}

func (b *Board) intelIndex(now time.Time) *intelIndex {
	x := &intelIndex{now: now, authors: map[string]*intelAuthor{}, subjects: map[string]*intelTopic{}, mine: map[string]intelProof{}, sources: map[string][2]bool{}}
	// IDs, not names, bind public observations to people. Ignore ambiguous
	// identities even when a conflicting contact has been muted.
	profiles := map[string]string{}
	blocked := map[string]bool{}
	for _, p := range b.People {
		if p.ID == "" {
			continue
		}
		if !p.Muted {
			x.report.People++
			if p.Export != nil {
				x.report.Imports++
			}
		}
		for _, raw := range []string{p.XProfile, p.Profile, p.Email} {
			if raw == "" {
				continue
			}
			key := relIdentity(raw)
			if prev := profiles[key]; prev != "" && prev != p.ID {
				blocked[prev] = true
				blocked[p.ID] = true
			}
			profiles[key] = p.ID
		}
	}
	names := map[string]string{}
	for _, p := range b.People {
		if p.ID != "" && !p.Muted && !blocked[p.ID] {
			names[p.ID] = p.Name
		}
	}
	author := func(id string) *intelAuthor {
		name, exists := names[id]
		if !exists {
			return nil
		}
		if x.authors[id] == nil {
			x.authors[id] = &intelAuthor{id: id, name: name, subjects: map[string]*intelMentions{}}
		}
		return x.authors[id]
	}
	// The relationship timeline also contains group chat messages. Keep those
	// out of one-to-one comparisons. Only channel and date leave this step.
	groups := map[string]bool{}
	for _, ch := range b.Sources.Chats {
		if len(ch.Participants) != 2 {
			for _, m := range ch.Items {
				groups[relKey(ch.Channel, ch.ID+"-"+m.ID)] = true
			}
		}
	}
	inboundDays := [2]map[int64]bool{{}, {}}
	for id, rows := range b.relationEvents(now) {
		for _, e := range rows {
			if groups[e.ID] || e.Approx || e.At <= 0 || e.Direction != "in" && e.Direction != "out" {
				continue
			}
			a := author(id)
			if a == nil {
				continue
			}
			a.direct = max(a.direct, e.At)
			i := x.period(e.At)
			if e.Direction != "in" || i < 0 {
				continue
			}
			coverage := x.sources[e.Source]
			coverage[i] = true
			x.sources[e.Source] = coverage
			day := x.bucket(e.At)
			inboundDays[i][day] = true
			a.inbound[i] = append(a.inbound[i], intelProof{Person: id, Name: a.name, At: e.At, Source: e.Source, Text: "Incoming interaction"})
		}
	}
	own := map[string]bool{}
	addOwn := func(url, body string, at int64) {
		if x.period(at) < 0 || own[url] || strings.TrimSpace(body) == "" {
			return
		}
		own[url] = true
		for _, t := range textTopics(authorWords(body)) {
			if prev := x.mine[t]; prev.At < at || prev.At == at && url < prev.URL {
				x.mine[t] = intelProof{Source: "Your public post", URL: url, At: at, Text: clip(authorWords(body), 200)}
			}
		}
	}
	for _, p := range b.Strategy.Posts {
		if p.Public {
			addOwn(p.URL, p.Body, p.Published)
		}
	}
	publicDays := [2]map[int64]bool{{}, {}}
	seen := map[string]bool{}
	for _, o := range b.Items {
		if o.Kind != "post" && o.Kind != "own" || !o.Public {
			continue
		}
		ts, err := time.Parse(time.RFC3339, o.Date)
		at := ts.UnixMilli()
		i := x.period(at)
		if err != nil || ts.After(now) {
			x.report.Excluded++
			continue
		}
		if i < 0 {
			continue
		}
		source := "LinkedIn"
		if xOwnedStatus(o.URL, o.Profile) {
			source = "X"
		} else if !postRE.MatchString(o.URL) || !profileRE.MatchString(o.Profile) {
			continue
		}
		text := authorWords(o.Text)
		if text == "" {
			continue
		}
		if o.Kind == "own" {
			addOwn(o.URL, text, at)
			continue
		}
		a := author(profiles[relIdentity(o.Profile)])
		if a == nil || seen[o.URL] {
			continue
		}
		seen[o.URL] = true
		x.report.Posts++
		publicDays[i][x.bucket(at)] = true
		proof := intelProof{Person: a.id, Name: a.name, At: at, URL: o.URL, Text: clip(text, 240), Source: source, Item: o.ID}
		a.posts[i] = append(a.posts[i], proof)
		for _, topic := range b.focused(o) {
			g := x.subjects[topic]
			if g == nil {
				g = &intelTopic{group: map[string]*intelMentions{}}
				x.subjects[topic] = g
			}
			v := a.subjects[topic]
			if v == nil {
				v = &intelMentions{}
				a.subjects[topic] = v
			}
			v.sets[i] = append(v.sets[i], proof)
			if i == 0 {
				g.group[a.id] = v
			}
		}
	}
	x.report.Own = len(own)
	for i := 0; i < 2; i++ {
		x.report.WritingDays[i], x.report.IncomingDays[i] = len(publicDays[i]), len(inboundDays[i])
	}
	for _, a := range x.authors {
		if len(a.posts[0])+len(a.posts[1]) > 0 {
			x.report.Authors++
		}
		if a.direct >= now.Add(-90*24*time.Hour).UnixMilli() {
			x.report.Connected++
		}
		for i := 0; i < 2; i++ {
			intelOrder(a.posts[i])
			for _, s := range a.subjects {
				intelOrder(s.sets[i])
			}
		}
	}
	for _, s := range b.News {
		if x.period(s.Published.UnixMilli()) != 0 || !validURL(s.URL) || strings.TrimSpace(s.Title) == "" {
			continue
		}
		x.report.News++
		for _, t := range textTopics(s.Title + " " + s.Summary) {
			if g := x.subjects[t]; g != nil {
				g.stories = append(g.stories, intelProof{Source: s.Source, URL: s.URL, Text: clip(s.Title, 180), At: s.Published.UnixMilli()})
			}
		}
	}
	return x
}

func (b *Board) intelReport(now time.Time) intelReport {
	x := b.intelIndex(now)
	x.peopleSignals()
	x.topicSignals()
	x.orgSignals(b)
	out := x.report
	sort.Slice(out.Signals, func(i, j int) bool {
		a, b := out.Signals[i], out.Signals[j]
		if a.weight != b.weight {
			return a.weight > b.weight
		}
		if a.Title != b.Title {
			return a.Title < b.Title
		}
		return a.ID < b.ID
	})
	counts := map[string]int{}
	keep := out.Signals[:0]
	for _, row := range out.Signals {
		if b.Intel.Snoozed[row.ID] > now.UnixMilli() {
			out.Snoozed++
			continue
		}
		if counts[row.Kind] >= 12 {
			continue
		}
		keep = append(keep, row)
		counts[row.Kind]++
	}
	out.Signals = keep
	return out
}
func (a *Engine) intelView() any { return a.st.board().intelReport(a.now()) }
func (a *Engine) intelCommand(method string, p Params) (any, error) {
	now := a.now()
	err := a.mutate(func(_ *State, b *Board) error {
		switch method {
		case "intelReset":
			b.Intel.Snoozed = nil
		case "intelSnooze":
			for _, v := range b.intelReport(now).Signals {
				if v.ID != p.ID {
					continue
				}
				if b.Intel.Snoozed == nil {
					b.Intel.Snoozed = map[string]int64{}
				}
				for key, until := range b.Intel.Snoozed {
					if until <= now.UnixMilli() {
						delete(b.Intel.Snoozed, key)
					}
				}
				b.Intel.Snoozed[p.ID] = now.AddDate(0, 0, 14).UnixMilli()
				return nil
			}
			return ErrStale
		default:
			return ErrStale
		}
		return nil
	})
	return true, err
}

var intelProject = regexp.MustCompile("(?i)\\b(?:we|i|our team)(?:['’](?:re|m|ve)| (?:are|am|have))?(?: just| finally| recently| currently)? (?:launch(?:ed|ing)|co-?founded|founded|started (?:my |our |a )?(?:company|startup|venture|project)|(?:building|prototyping|piloting|testing) (?:a |our |my )?new|opened early access (?:for|to)|released (?:a |our |my )?(?:new|first|beta))\\b")
var intelPast = regexp.MustCompile("(?i)\\b(?:if we|if i|years? ago|last year|shut down|abandoned|cancelled|canceled|in 20[012][0-9])\\b")

func (x *intelIndex) peopleSignals() {
	for _, a := range x.authors {
		x.dialogue(a)
		recent := a.posts[0]
		if len(recent) == 0 {
			continue
		}
		n, before := x.days(recent), x.days(a.posts[1])
		if before > 0 && n >= before+2 {
			proof := append(slices.Clone(intelTop(recent, 4)), intelTop(a.posts[1], 2)...)
			x.signal(intelSignal{Kind: "voice", Title: a.name, Person: a.id, Metric: "Posting days", Current: n, Previous: before, Detail: fmt.Sprintf("%d public posts in the latest 14 days and %d in the previous 14. They wrote on more days recently.", len(recent), len(a.posts[1])), Proof: proof, weight: n - before})
		}
		for _, p := range recent {
			if !intelProject.MatchString(p.Text) || intelPast.MatchString(p.Text) || relNegative.MatchString(p.Text) || strings.Contains(p.Text, "?") {
				continue
			}
			x.signal(intelSignal{Kind: "project", Title: a.name, Person: a.id, Detail: "A first-person announcement suggests a project or launch.", Proof: []intelProof{p}, weight: 14 - int(x.bucket(p.At))})
			break
		}
		var best string
		var focus int
		var overlap []string
		for topic, m := range a.subjects {
			count := x.days(m.sets[0])
			if count > 0 && x.mine[topic].At > 0 {
				overlap = append(overlap, topic)
			}
			if count < 3 || count*2 < n || count < x.days(m.sets[1])+2 || before == 0 {
				continue
			}
			if count > focus || count == focus && topic < best {
				best, focus = topic, count
			}
		}
		if best != "" {
			v := a.subjects[best].sets
			proof := append(slices.Clone(intelTop(v[0], 4)), intelTop(v[1], 2)...)
			x.signal(intelSignal{Kind: "expert", Title: a.name, Person: a.id, Topic: best, Metric: "Days on this topic", Previous: x.days(v[1]), Current: focus, Detail: fmt.Sprintf("Wrote about %s on %d of %d active days this fortnight.", best, focus, n), Proof: proof, weight: focus})
		}
		if len(overlap) > 0 && a.direct < x.now.Add(-90*24*time.Hour).UnixMilli() {
			sort.Strings(overlap)
			proof := append(slices.Clone(intelTop(a.subjects[overlap[0]].sets[0], 3)), x.mine[overlap[0]])
			x.signal(intelSignal{Kind: "untapped", Title: a.name, Person: a.id, Topic: overlap[0], Detail: "You both wrote publicly about " + strings.Join(overlap[:min(len(overlap), 3)], " and ") + ". No direct exchange observed in 90 days.", Proof: proof, weight: len(overlap)*3 + n})
		}
	}
}

func (x *intelIndex) dialogue(a *intelAuthor) {
	var rows [2][]intelProof
	// Suppress changes driven by adding or losing an entire source.
	for i, set := range a.inbound {
		seen := map[int64]bool{}
		intelOrder(set)
		for _, p := range set {
			if coverage := x.sources[p.Source]; coverage[0] && coverage[1] && !seen[x.bucket(p.At)] {
				seen[x.bucket(p.At)] = true
				rows[i] = append(rows[i], p)
			}
		}
		intelOrder(rows[i])
	}
	n, before := len(rows[0]), len(rows[1])
	delta := n - before
	if delta < 2 && delta > -2 {
		return
	}
	kind := "up"
	if delta < 0 {
		kind = "down"
		delta = -delta
	}
	proof := append(slices.Clone(intelTop(rows[0], 3)), intelTop(rows[1], 3)...)
	x.signal(intelSignal{Kind: kind, Title: a.name, Person: a.id, Metric: "Incoming days", Previous: before, Current: n, Detail: "Days with a direct message or response from them on sources seen in both periods.", Proof: proof, weight: delta})
}
