package app

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

// Discovery is indexed by network profile within an account. Names, subject
// overlap and news headlines never establish identity or a mutual connection.
type ScoutLog struct {
	Growth         growthSettings
	SeparateLimits bool
	GrowthLastRun  int64
	GrowthStatus   string
	GrowthRecheck  map[string]int64
	Mode           string
	Tracks         map[string]scoutTrack
	LastRun        int64
	LastLane       string
}
type scoutTrack struct {
	ID, Owner, Profile, Name, Stage, LastSource string
	Watch, Skip                                 bool
	Held, Updated, LastContact                  int64
	Rev                                         int
	Events                                      []scoutEvent
}
type scoutEvent struct {
	At                     int64
	Action, Status, CardID string
}
type scoutParams struct {
	LinkedIn, X                   string
	LinkedInLimit, XLimit         int
	Note                          bool
	ID, Action, Fingerprint, Mode string
	Rev                           int
}
type scoutBinding struct {
	Growth, Automatic                                            bool   `json:",omitempty"`
	Headline, Topic                                              string `json:",omitempty"`
	ID, Owner, Profile, Name, Action, Source, Bridge, Other, URL string
}
type scoutProof struct {
	ID, URL, Channel, Kind, Text string
	At                           int64
}
type scoutRow struct {
	scoutTrack
	Network, Lane, Topic, Reason, Match, Fingerprint        string
	Score                                                   int
	At                                                      int64
	Evidence                                                []scoutProof
	News                                                    *scoutProof
	BridgeName, BridgeWhy, BridgeURL, CardID, Status, Block string
	Second, Active, Eligible                                bool
	Choices                                                 []string
	// Delivery bindings are private to the engine.
	source, bridge, other amplifySource
	comment               Observation
	target, mutual        Person
	responded             bool
}
type scoutPage struct {
	Growth            growthView
	Rows              []scoutRow
	Mode              string
	Ready, Live, Auto bool
	LastRun           int64
}

var scoutLanes = []string{"Influence", "Emerging", "Commercial", "Connector"}
var scoutCommercial = regexp.MustCompile(`(?i)\b(?:we(?:'re|’re| are) (?:hiring|raising|looking for|launching)|i(?:'m|’m| am) (?:hiring|raising|looking for)|we (?:just )?(?:launched|raised|need|shipped)|design partners?|open roles?|seeking (?:a |an )?(?:partner|vendor|investor)|looking for (?:a |an )?(?:vendor|supplier|partner|tool|solution)|request for proposals|pilot customers?)\b`)
var scoutConnector = regexp.MustCompile(`(?i)\b(?:i(?:'m|’m| am)|we(?:'re|’re| are)|i|we) (?:hosting|organizing|organising|host|organize|organise|connecting|bringing together|moderating|running a meetup)\b`)

func scoutOwner(cfg Config, live bool, network string) string {
	if !live {
		if network == "x" {
			return demoXAccount
		}
		return "Demo profile"
	}
	if network == "x" {
		return cfg.XAccount
	}
	return cfg.Account
}
func scoutID(owner, profile string) string { return relKey("discover", owner, ampPerson(profile)) }
func scoutLabels(text string) []string {
	var labels []string
	for name, named := range topicFeatures(authorWords(text)) {
		if named && !strings.HasPrefix(name, "#") {
			labels = append(labels, name)
		}
	}
	sort.Strings(labels)
	return labels
}
func scoutChannel(s amplifySource) string {
	if s.Network == "x" {
		return "X"
	}
	return "LinkedIn"
}
func scoutProofOf(src amplifySource) scoutProof {
	return scoutProof{ID: src.ID, URL: src.URL, At: src.At, Channel: scoutChannel(src), Kind: src.Kind, Text: clip(src.Text, 380)}
}
func scoutContains(terms []string, text string) bool {
	plain := " " + strings.Join(topicWord.FindAllString(strings.ToLower(text), -1), " ") + " "
	for _, term := range terms {
		if term != "" && strings.Contains(plain, " "+term+" ") {
			return true
		}
	}
	return false
}
func (b *Board) scoutExcluded() []string {
	var terms []string
	for _, term := range strings.FieldsFunc(strings.ToLower(b.ownerAnswer("avoid")), func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		term = strings.Join(topicWord.FindAllString(strings.TrimSpace(term), -1), " ")
		if term != "" {
			terms = append(terms, term)
		}
	}
	return terms
}
func (b *Board) scoutMode() string {
	if b.Scout.Mode == "" {
		return "daily"
	}
	return b.Scout.Mode
}

type scoutIndex struct {
	people       map[string]Person
	observations map[string]Observation
	byAuthor     map[string][]amplifySource
	posts        map[string]amplifySource
	replies      map[string][]amplifySource
	owned        map[string]bool
	interest     map[string]bool
	authors      map[string]map[string]bool
	news         map[string]scoutProof
}

func (b *Board) scoutIndex(now time.Time, cfg Config, live bool) scoutIndex {
	z := scoutIndex{people: map[string]Person{}, observations: map[string]Observation{}, byAuthor: map[string][]amplifySource{}, posts: map[string]amplifySource{}, replies: map[string][]amplifySource{}, owned: map[string]bool{}, interest: map[string]bool{}, authors: map[string]map[string]bool{}, news: map[string]scoutProof{}}
	for _, p := range b.People {
		if p.Profile != "" {
			z.people[p.Profile] = p
		}
		if p.XProfile != "" {
			z.people[p.XProfile] = p
		}
	}
	for _, key := range []string{"goals", "criteria", "audience", "relationships", "topics"} {
		for _, label := range scoutLabels(b.ownerAnswer(key)) {
			z.interest[label] = true
		}
	}
	for _, o := range b.Items {
		switch o.Kind {
		case "comment", "own", "post", "reshare":
			z.observations[o.URL] = o
		}
	}
	for _, o := range z.observations {
		if o.Kind != "own" || !o.Public {
			continue
		}
		if live && o.Profile != cfg.Account && o.Profile != cfg.XAccount {
			continue
		}
		z.owned[o.URL] = true
		for _, label := range scoutLabels(o.Text) {
			z.interest[label] = true
		}
	}
	excluded := b.scoutExcluded()
	// Reuse the same latest-visibility, public parent, canonical profile,
	// duplicate and mute checks as Amplify. No notes or mailbox text enter it.
	for _, src := range b.amplifySources(now) {
		if live && (sameProfile(src.Profile, cfg.Account) || sameProfile(src.Profile, cfg.XAccount)) {
			continue
		}
		if scoutContains(excluded, src.Text) {
			continue
		}
		z.byAuthor[src.Profile] = append(z.byAuthor[src.Profile], src)
		if src.Kind == "post" {
			z.posts[src.URL] = src
		} else {
			parent := commentParent(src.URL)
			z.replies[parent] = append(z.replies[parent], src)
		}
		for _, topic := range scoutLabels(src.Text) {
			if z.authors[topic] == nil {
				z.authors[topic] = map[string]bool{}
			}
			z.authors[topic][src.Profile] = true
		}
	}
	for _, story := range b.News {
		if story.Published.IsZero() || story.Published.After(now) || now.Sub(story.Published) > 7*24*time.Hour || !editor.XSource(story.URL) || story.Title == "" || scoutContains(excluded, story.Title) {
			continue
		}
		for _, label := range scoutLabels(story.Title + " " + story.Summary) {
			if current := z.news[label]; current.At < story.Published.UnixMilli() {
				z.news[label] = scoutProof{URL: story.URL, At: story.Published.UnixMilli(), Channel: story.Source, Kind: "article", Text: clip(story.Title, 170)}
			}
		}
	}
	return z
}
func (z *scoutIndex) known(src amplifySource) bool {
	p := z.people[src.Profile]
	return p.ID != "" && !p.Muted && p.Name == src.Name && p.Profile == src.Profile && (p.Export != nil || z.observations[src.URL].Degree == 1)
}
func (z *scoutIndex) route(row *scoutRow, source, other amplifySource) {
	if row.BridgeName != "" || source.Profile == other.Profile || !z.known(other) {
		return
	}
	row.bridge, row.other = source, other
	row.mutual = z.people[other.Profile]
	row.BridgeName = other.Name
	if source.Kind == "comment" {
		row.BridgeWhy = row.Name + " commented on " + other.Name + "’s public post."
		row.BridgeURL = source.URL
	} else {
		row.BridgeWhy = other.Name + " commented on " + row.Name + "’s public post."
		row.BridgeURL = other.URL
	}
}

// The four lanes describe observed signals, never a person's reach or seniority.
func (z *scoutIndex) assess(owner string, raw []amplifySource, track scoutTrack, now time.Time) (scoutRow, bool) {
	sort.SliceStable(raw, func(i, j int) bool {
		if raw[i].At == raw[j].At {
			return raw[i].ID < raw[j].ID
		}
		return raw[i].At > raw[j].At
	})
	newest := raw[0]
	person := z.people[newest.Profile]
	known := newest.Network == "" && (person.Export != nil || z.known(newest)) || newest.Network == "x" && person.Following
	if known && track.ID == "" {
		return scoutRow{}, false
	}
	if person.Muted || person.ID != "" && person.Name != newest.Name || track.ID != "" && (track.Name != newest.Name || track.Profile != newest.Profile) {
		return scoutRow{}, false
	}
	if track.ID == "" {
		track = scoutTrack{ID: scoutID(owner, newest.Profile), Owner: owner, Profile: newest.Profile, Name: newest.Name, Stage: "new"}
	}
	r := scoutRow{scoutTrack: track, Active: true, Network: newest.Network, target: person, At: newest.At, source: newest}
	if known && r.Stage != "welcomed" && r.Stage != "followed" {
		r.Stage = "connected"
	}
	respondents := map[string]bool{}
	contributors := map[string]bool{}
	commercial, organizer := false, false
	var selected bool
	for _, src := range raw {
		if src.Name != r.Name {
			continue
		}
		o := z.observations[src.URL]
		if src.Kind == "post" {
			if !selected {
				r.source = src
				selected = true
			}
			if o.Degree == 2 && r.Network == "" && src.ID == r.source.ID {
				r.Second = true
			}
			for _, response := range z.replies[src.URL] {
				if response.Profile != src.Profile {
					respondents[response.Profile] = true
					z.route(&r, src, response)
				}
			}
		} else {
			parent := commentParent(src.URL)
			if z.owned[parent] {
				if r.comment.ID == "" {
					r.comment = o
				}
				if src.At > track.LastContact && track.LastContact != 0 {
					r.responded = true
				}
			}
			if author, ok := z.posts[parent]; ok && author.Profile != src.Profile {
				contributors[author.Profile] = true
				z.route(&r, src, author)
			}
		}
		plain := authorWords(src.Text)
		if !relNegative.MatchString(plain) && scoutCommercial.MatchString(plain) {
			commercial = true
		}
		if scoutConnector.MatchString(plain) {
			organizer = true
		}
		if len(r.Evidence) < 4 {
			r.Evidence = append(r.Evidence, scoutProofOf(src))
		}
	}
	if !selected && r.comment.ID != "" {
		for _, src := range raw {
			if src.URL == r.comment.URL {
				r.source = src
				break
			}
		}
	}
	if len(r.Evidence) > 0 && r.source.ID != r.Evidence[0].ID {
		// Always show the exact message target before the other activity.
		proofs := []scoutProof{scoutProofOf(r.source)}
		for _, e := range r.Evidence {
			if e.ID != r.source.ID && len(proofs) < 4 {
				proofs = append(proofs, e)
			}
		}
		r.Evidence = proofs
	}
	if len(respondents) >= 2 {
		r.Lane = "Influence"
		r.Reason = fmt.Sprintf("%d other people joined this author’s public discussions.", len(respondents))
	} else if organizer || len(contributors) >= 2 {
		r.Lane = "Connector"
		if organizer {
			r.Reason = "This author describes bringing people together in a public discussion."
		} else {
			r.Reason = fmt.Sprintf("Joined discussions started by %d different authors.", len(contributors))
		}
	} else if commercial {
		r.Lane = "Commercial"
		r.Reason = "The author mentioned a hiring, launch or partnership opportunity."
	} else {
		r.Lane = "Emerging"
		r.Reason = fmt.Sprintf("A voice to explore based on %d public contribution", len(raw))
		if len(raw) != 1 {
			r.Reason += "s"
		}
		r.Reason += " observed in 30 days."
	}
	best := -1
	for _, topic := range scoutLabels(r.source.Text) {
		value := min(12, len(z.authors[topic]))
		if z.interest[topic] {
			value += 16
		}
		if _, ok := z.news[topic]; ok {
			value += 4
		}
		if value > best {
			r.Topic = topic
			best = value
		}
	}
	if r.Topic != "" {
		if z.interest[r.Topic] {
			r.Match = "Matches your stated interests or public writing."
		} else if n := len(z.authors[r.Topic]); n > 1 {
			r.Match = fmt.Sprintf("%d authors in your feed discussed this subject.", n)
		}
		if news, ok := z.news[r.Topic]; ok {
			r.News = &news
		}
	}
	r.Score = 35 + max(0, 15-int(now.Sub(time.UnixMilli(r.At)).Hours()/24)) + max(0, best) + min(8, len(raw)*2)
	if r.Watch {
		r.Score += 8
	}
	if r.Second {
		r.Score += 4
	}
	if r.BridgeName != "" {
		r.Score += 5
	}
	r.Score = min(99, r.Score)
	r.Eligible = r.Topic != "" && (r.Match != "" || r.News != nil || r.Watch) && now.Sub(time.UnixMilli(r.source.At)) <= 7*24*time.Hour
	return r, true
}
func scoutBalanced(rows []scoutRow) []scoutRow {
	sort.Slice(rows, func(i, j int) bool {
		x, y := rows[i], rows[j]
		if x.Active != y.Active {
			return x.Active
		}
		if x.Score != y.Score {
			return x.Score > y.Score
		}
		if x.At != y.At {
			return x.At > y.At
		}
		return x.ID < y.ID
	})
	buckets := map[string][]scoutRow{}
	for _, r := range rows {
		buckets[r.Lane] = append(buckets[r.Lane], r)
	}
	result := make([]scoutRow, 0, len(rows))
	for n := 0; n < len(rows); n++ {
		before := len(result)
		for _, lane := range scoutLanes {
			if n < len(buckets[lane]) {
				result = append(result, buckets[lane][n])
			}
		}
		if before == len(result) {
			break
		}
	}
	return append(result, buckets[""]...)
}
