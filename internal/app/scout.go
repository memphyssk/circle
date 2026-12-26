package app

import (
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
	return strings.TrimSpace(src.Profile) != ""
}
func (z *scoutIndex) route(row *scoutRow, source, other amplifySource) {
	if row.BridgeName != "" {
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

// Discovery interpretation belongs to the connected relationship agent. This
// index only binds a bounded set of public observations to a profile.
func (z *scoutIndex) assess(owner string, raw []amplifySource, track scoutTrack, now time.Time) (scoutRow, bool) {
	if len(raw) == 0 {
		return scoutRow{}, false
	}
	first := raw[0]
	person := z.people[first.Profile]
	if track.ID == "" {
		track = scoutTrack{ID: scoutID(owner, first.Profile), Owner: owner, Profile: first.Profile, Name: first.Name, Stage: "new"}
	}
	r := scoutRow{scoutTrack: track, Active: true, Network: first.Network, target: person, At: first.At, source: first,
		Lane: "Observed", Reason: "Public observations supplied to the relationship agent.", Eligible: true}
	for _, src := range raw {
		if len(r.Evidence) >= 4 {
			break
		}
		r.Evidence = append(r.Evidence, scoutProofOf(src))
	}
	_ = now
	return r, true
}
func scoutBalanced(rows []scoutRow) []scoutRow {
	return rows
}
