package app

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Direct observations stay on the encrypted board. Public posts and linked
// chat imports are joined when rendering so deleting an import removes its
// text, derived suggestions and contribution to relationship health.
type RelationsLog struct {
	Entries  []relationEvent
	Resolved map[string]int64
	Pairs    map[string]introPair
	Ignored  map[string]int64
}
type relationEvent struct {
	ID, Source, Identity, Direction, Text, URL string
	At                                         int64
	Approx                                     bool
}
type relationSignal struct {
	ID, Person, Kind, Label, Source, Text, URL, Due string
	At                                              int64
	Done                                            bool
}
type relationPerson struct {
	ID, Name, Status                 string
	Star, Muted                      bool
	Last                             int64
	In, Out, Days, Interval, Overdue int
	Timeline                         []relationEvent
	Topics                           []string
}
type relationsSummary struct {
	People                                                 []relationPerson
	Signals                                                []relationSignal
	Pairs                                                  []introPair
	Incoming, Outgoing, Quiet, Open, Opportunities, Mutual int
	Unanswered                                             int
}

func relKey(fields ...string) string { return digest([]byte(strings.Join(fields, "\x00")))[:32] }
func relIdentity(s string) string    { return strings.ToLower(strings.TrimSpace(s)) }
func (b *Board) relationEntry(source, extID, identity, direction, body, url string, t time.Time) {
	if extID == "" || identity == "" || strings.TrimSpace(body) == "" || t.IsZero() {
		return
	}
	identity = relIdentity(identity)
	key := relKey(source, identity, extID)
	for _, e := range b.Relations.Entries {
		if e.ID == key {
			return
		}
	}
	if !validURL(url) {
		url = ""
	}
	b.Relations.Entries = append(b.Relations.Entries, relationEvent{ID: key, Source: source, Identity: identity, Direction: direction, Text: clip(body, 480), URL: url, At: t.UnixMilli()})
}
func (b *Board) forgetRelations(source string) {
	log := &b.Relations
	keep := log.Entries[:0]
	for _, e := range log.Entries {
		if e.Source != source {
			keep = append(keep, e)
		}
	}
	clear(log.Entries[len(keep):])
	log.Entries = keep
	if source == "LinkedIn" {
		log.Pairs = nil
	}
	if log.Ignored == nil {
		log.Ignored = map[string]int64{}
	}
	for _, c := range b.Cards {
		if relChannel(c) == source {
			log.Ignored[c.ID] = c.Created
		}
	}
}
func relChannel(c Card) string {
	if c.Network == "x" {
		return "X"
	}
	if c.Kind == "email" {
		return "Gmail"
	}
	return "LinkedIn"
}
func (b *Board) recordRelations(now time.Time) {
	log := &b.Relations
	for _, c := range b.Cards {
		if c.Status != "confirmed" || c.ID == "" {
			continue
		}
		if _, found := log.Ignored[c.ID]; found {
			continue
		}
		switch c.Kind {
		case "message", "comment", "reply", "email":
		default:
			continue
		}
		recipient := c.Profile
		if c.Kind == "email" {
			recipient = cardEmail(c)
		}
		link := c.Permalink
		if link == "" {
			link = c.URL
		}
		b.relationEntry(relChannel(c), "circle/"+c.ID, recipient, "out", c.Body, link, now)
	}
	floor := now.AddDate(-1, 0, 0).UnixMilli()
	keep := log.Entries[:0]
	for _, e := range log.Entries {
		if e.At >= floor && e.At <= now.UnixMilli() {
			keep = append(keep, e)
		}
	}
	clear(log.Entries[len(keep):])
	if len(keep) > 2000 {
		keep = append([]relationEvent(nil), keep[len(keep)-2000:]...)
	}
	log.Entries = keep
	for k, when := range log.Resolved {
		if when < floor {
			delete(log.Resolved, k)
		}
	}
	for k, when := range log.Ignored {
		if when < floor {
			delete(log.Ignored, k)
		}
	}
	b.checkIntros(now)
}

var relationPromise = regexp.MustCompile("(?i)\\b(?:I(?:['’]ll| will| can| promise to| am going to)|we(?:['’]ll| will)) (?:send|share|forward|check|follow up|arrange|call|connect|introduce|review|finish|deliver|schedule|book|make|provide|invite|post|write|email|reply|prepare|reach out|report|bring|get back|look into|return|confirm|update|summarize)\\b")
var relationQuote = regexp.MustCompile("(?im)^(?:on .{1,240} wrote:|from:|>+|[- ]{3,}.*forwarded)")
var relationOpportunities = []struct {
	label string
	match *regexp.Regexp
}{
	{"Hiring", regexp.MustCompile("(?i)\\b(?:we(?:['’]re| are) hiring|I(?:['’]m| am) hiring|recruiting for|join (?:my|our) team|open (?:roles?|positions?)|we need (?:a|an))\\b")},
	{"Fundraising", regexp.MustCompile("(?i)\\b(?:we(?:['’]re| are) raising|I(?:['’]m| am) raising|raising (?:a |our |the )?(?:seed|round|series|fund|capital)|looking for investors|opening our round)\\b")},
	{"New launch", regexp.MustCompile("(?i)\\b(?:we|i|our team) (?:just |recently |finally |are |have |am )*(?:launched|launching|started a company|founded|shipped|released|opened early access)\\b")},
	{"Looking for help", regexp.MustCompile("(?i)\\b(?:looking for (?:a |an |new )?(?:partner|cofounder|co-founder|expert|advisor|recommendation|intro|introduction|feedback|design partner)|can anyone recommend|would love (?:your |some )?feedback|seeking (?:partners?|advice|feedback|a co-founder)|who can recommend)\\b")},
}
var relNegative = regexp.MustCompile("(?i)\\b(no longer|not hiring|not looking|not raising|cancelled|canceled|position filled|role filled|closed applications|last year|already filled|sold out)\\b")
var relDate = regexp.MustCompile("(?i)\\b(20[0-9]{2}-[0-9]{2}-[0-9]{2}|today|tomorrow|(?:by|on) (?:Monday|Tuesday|Wednesday|Thursday|Friday|Saturday|Sunday))\\b")

func relationDue(body string, t time.Time) string {
	raw := strings.ToLower(relDate.FindString(body))
	switch raw {
	case "":
		return ""
	case "today":
		return day(t)
	case "tomorrow":
		return day(t.AddDate(0, 0, 1))
	}
	if date, err := time.Parse(time.DateOnly, raw); err == nil {
		return date.Format(time.DateOnly)
	}
	for d := 0; d < 7; d++ {
		date := t.AddDate(0, 0, d)
		if strings.HasSuffix(raw, strings.ToLower(date.Weekday().String())) {
			return day(date)
		}
	}
	return ""
}

func (b *Board) relationEvents(now time.Time) map[string][]relationEvent {
	byPerson := map[string][]relationEvent{}
	identities := map[string]string{}
	owned := map[string]bool{}
	for _, p := range b.People {
		for _, v := range []string{p.Email, p.XProfile, p.Profile} {
			if v != "" {
				key := relIdentity(v)
				if old, ok := identities[key]; ok && old != p.ID {
					identities[key] = ""
				} else {
					identities[key] = p.ID
				}
			}
		}
	}
	minAt := now.AddDate(-1, 0, 0).UnixMilli()
	push := func(person string, e relationEvent) {
		if person == "" || e.At < minAt || e.At > now.UnixMilli() {
			return
		}
		e.Identity = ""
		byPerson[person] = append(byPerson[person], e)
	}
	for _, e := range b.Relations.Entries {
		push(identities[e.Identity], e)
	}
	for _, e := range b.Archive.Messages {
		push(identities[e.Identity], e)
	}
	for _, m := range b.sourceInteractions(now) {
		direction := "in"
		if m.Outbound {
			direction = "out"
		}
		push(m.PersonID, relationEvent{ID: relKey(m.Channel, m.ID), At: m.At, Source: m.Channel, Direction: direction, Text: clip(m.Text, 480)})
	}
	for _, o := range b.Items {
		if o.Kind == "own" && postRE.MatchString(o.URL) {
			owned[o.URL] = true
		}
	}
	for _, o := range b.Items {
		if o.Profile == "" || o.Text == "" || o.Kind == "own" {
			continue
		}
		who := identities[relIdentity(o.Profile)]
		if who == "" {
			continue
		}
		source := "LinkedIn"
		if strings.HasPrefix(o.Profile, xBase) {
			source = "X"
		}
		date, err := time.Parse(time.RFC3339, o.Date)
		at := date.UnixMilli()
		if err != nil {
			at = o.Seen
		}
		d := "update"
		switch {
		case o.Kind == "post" && o.Public:
			d = "post"
		case o.Kind == "comment" && owned[commentParent(o.URL)], o.Kind == "notification" && source == "X" && o.Public:
			d = "in"
		case o.Kind == "profile", o.Kind == "notification":
		default:
			continue
		}
		push(who, relationEvent{ID: relKey(source, o.ID, o.URL), At: at, Source: source, Direction: d, Text: clip(o.Text, 480), URL: o.URL, Approx: err != nil})
	}
	return byPerson
}
func (b *Board) relationsView(now time.Time) relationsSummary {
	out := relationsSummary{}
	events := b.relationEvents(now)
	topicsByPerson := map[string]map[string]relationEvent{}
	for _, p := range b.People {
		history := events[p.ID]
		sort.SliceStable(history, func(i, j int) bool { return history[i].At > history[j].At })
		v := relationPerson{ID: p.ID, Name: p.Name, Star: p.Star, Muted: p.Muted, Last: p.LastTouch, Interval: p.Cadence, Days: -1}
		if v.Interval == 0 {
			v.Interval = 60
		}
		if v.Last > now.UnixMilli() {
			v.Last = 0
		}
		v.Timeline = history[:min(40, len(history))]
		topics := map[string]relationEvent{}
		for _, e := range history {
			if e.Approx {
				continue
			}
			at := time.UnixMilli(e.At).In(now.Location())
			age := now.Sub(at)
			if e.Direction == "in" || e.Direction == "out" {
				v.Last = max(v.Last, e.At)
				if age <= 90*24*time.Hour {
					if e.Direction == "in" {
						v.In++
						out.Incoming++
					} else {
						v.Out++
						out.Outgoing++
					}
				}
			}
			if e.Direction == "post" && age <= 90*24*time.Hour {
				for k, named := range topicFeatures(authorWords(e.Text)) {
					if named && !strings.HasPrefix(k, "#") {
						if _, exists := topics[k]; !exists {
							topics[k] = e
						}
					}
				}
			}
			if p.Muted || e.Direction == "event" || e.Direction == "update" {
				continue
			}
			plain := strings.TrimSpace(relationQuote.Split(e.Text, 2)[0])
			if plain == "" || relNegative.MatchString(plain) {
				continue
			}
			signal := relationSignal{Person: p.ID, Source: e.Source, Text: plain, URL: e.URL, At: e.At}
			if (e.Direction == "in" || e.Direction == "out" || e.Direction == "promise") && (relationPromise.MatchString(plain) || e.Direction == "promise") {
				signal.Kind, signal.Label = "promise", "You offered"
				if e.Direction == "in" {
					signal.Label = "They offered"
				}
				if e.Direction == "promise" {
					signal.Label = "Your reminder"
				}
				signal.Due = relationDue(plain, at)
			} else if (e.Direction == "in" || e.Direction == "post") && age <= 21*24*time.Hour {
				for _, rule := range relationOpportunities {
					if rule.match.MatchString(plain) {
						signal.Label = rule.label
						signal.Kind = "opportunity"
						break
					}
				}
			}
			if signal.Kind != "" {
				signal.ID = relKey(e.ID, signal.Kind, signal.Text)
				signal.Done = b.Relations.Resolved[signal.ID] != 0
				if !signal.Done {
					if signal.Kind == "promise" {
						out.Open++
					} else {
						out.Opportunities++
					}
				}
				out.Signals = append(out.Signals, signal)
			}
		}
		// Only a directly observed incoming question can open a reply
		// reminder. A public post, undated event or quote is insufficient.
		if q, ok := b.unanswered(p, history, now); ok {
			if !q.Done {
				out.Unanswered++
			}
			out.Signals = append(out.Signals, q)
		}
		topicsByPerson[p.ID] = topics
		for k := range topics {
			v.Topics = append(v.Topics, k)
		}
		sort.Strings(v.Topics)
		if v.In > 0 && v.Out > 0 {
			out.Mutual++
		}
		if v.Last > 0 {
			v.Days = int(now.Sub(time.UnixMilli(v.Last)).Hours() / 24)
		}
		switch {
		case p.Muted:
			v.Status = "Muted"
		case v.Last == 0:
			v.Status = "No history"
		case v.Days >= v.Interval:
			v.Status = "Quiet"
			v.Overdue = v.Days - v.Interval
			key := relKey(p.ID, "quiet", fmt.Sprint(v.Last))
			done := b.Relations.Resolved[key] != 0
			if !done {
				out.Quiet++
			}
			reason := fmt.Sprintf("Last observed exchange %d days ago. Your check-in interval is %d days.", v.Days, v.Interval)
			if len(v.Topics) > 0 {
				reason += " Recent public topic · " + v.Topics[0] + "."
			}
			out.Signals = append(out.Signals, relationSignal{ID: key, Person: p.ID, Source: "Conversation history", Text: reason, Kind: "quiet", Label: "Reconnect", At: v.Last, Done: done})
		case v.In > 0 && v.Out > 0:
			v.Status = "Two-way"
		case v.In > 0:
			v.Status = "They wrote"
		case v.Out > 0:
			v.Status = "You wrote"
		default:
			v.Status = "Recent"
		}
		out.People = append(out.People, v)
	}
	sort.SliceStable(out.People, func(i, j int) bool {
		a, c := out.People[i], out.People[j]
		if a.Star != c.Star {
			return a.Star
		}
		if a.Last != c.Last {
			return a.Last > c.Last
		}
		return a.Name < c.Name
	})
	sort.SliceStable(out.Signals, func(i, j int) bool {
		a, c := out.Signals[i], out.Signals[j]
		if a.Done != c.Done {
			return !a.Done
		}
		if (a.Kind == "question") != (c.Kind == "question") {
			return a.Kind == "question"
		}
		if (a.Due == "") != (c.Due == "") {
			return a.Due != ""
		}
		if a.Due != c.Due {
			return a.Due < c.Due
		}
		return a.At > c.At
	})
	out.Pairs = b.introSuggestions(topicsByPerson, now)
	return out
}
func (b *Board) demoRelations(now time.Time) {
	if len(b.People) < 6 {
		return
	}
	add := func(i, d int, direction, body string) {
		b.relationEntry("LinkedIn", id(), b.People[i].Profile, direction, body, "", now.AddDate(0, 0, -d))
	}
	add(0, 2, "in", "Could we compare notes on the code review pilot?")
	add(0, 1, "out", "I’ll share the review checklist tomorrow.")
	add(0, 14, "in", "We’re looking for a design partner for our testing workflow.")
	add(1, 4, "in", "We're hiring a developer advocate. Anyone working on this in your circle?")
	add(1, 17, "out", "How did the first interview go?")
	add(2, 84, "in", "We finished the rollout. Thanks for the introduction.")
	add(3, 8, "in", "I’ll send the event invitation by Friday.")
	add(4, 94, "out", "Enjoyed our conversation at the conference.")
}

func (a *Engine) relationsCommand(method string, p Params) (any, error) {
	if !strings.HasPrefix(method, "relations") {
		return nil, ErrStale
	}
	now := a.now()
	err := a.mutate(func(s *State, b *Board) error {
		switch method {
		case "relationsResolve", "relationsFollow":
			v := b.relationsView(now)
			for _, signal := range v.Signals {
				if signal.ID != p.ID || signal.Person != p.OtherID {
					continue
				}
				if method == "relationsResolve" {
					if b.Relations.Resolved == nil {
						b.Relations.Resolved = map[string]int64{}
					}
					if p.Allow {
						b.Relations.Resolved[p.ID] = now.UnixMilli()
					} else {
						delete(b.Relations.Resolved, p.ID)
					}
					return nil
				}
				if signal.Done {
					return ErrStale
				}
				i := b.contactIndex(signal.Person)
				if i < 0 {
					return ErrStale
				}
				person := b.People[i]
				if person.Profile == "" || person.Profile != p.Profile || person.Name != p.Name || person.Muted {
					return ErrStale
				}
				body := "What’s taking most of your attention these days? I’d love to catch up."
				if signal.Kind == "question" {
					if signal.Source != "LinkedIn" || b.engagementTaken(person, now) {
						return ErrStale
					}
					body = "Is your question still open? What would be most useful to you right now?"
					if topics := conversationTopics(signal.Text); len(topics) > 0 {
						body = "Is your question about " + topics[0] + " still open? What would be most useful to you right now?"
					}
				}
				if signal.Kind == "quiet" {
					for _, rp := range v.People {
						if rp.ID == person.ID && len(rp.Topics) > 0 {
							body = "How are you thinking about " + rp.Topics[0] + " these days? I’d love to catch up."
							break
						}
					}
				}
				if signal.Kind == "promise" {
					body = "Can we revisit the next steps we discussed? I’d like to check what would be most useful for you."
				}
				if signal.Kind == "opportunity" {
					body = map[string]string{"Hiring": "What would you most like to see in a candidate? I can keep an eye out for a good fit.", "Fundraising": "What kind of investor would be most useful to you right now?", "New launch": "Congratulations on the launch! What kind of early feedback would help most?", "Looking for help": "What would make a recommendation especially useful for you?"}[signal.Label]
				}
				if err := b.socialDraft(Params{ID: person.ID, Profile: person.Profile, Name: person.Name, Kind: "message", Body: body}, s.Settings.Account, s.Live, now); err != nil {
					return err
				}
				c := &b.Cards[len(b.Cards)-1]
				c.Title = "Follow up with " + person.Name
				if signal.Kind == "question" {
					c.QuestionSignal = signal.ID
				}
				c.Reason = signal.Label + " · " + signal.Source + "."
				return nil
			}
			return ErrStale
		case "relationsMemo":
			i := b.contactIndex(p.ID)
			if i < 0 {
				return ErrStale
			}
			person := b.People[i]
			if !contactMatchesRequest(Params{Kind: "verified", Profile: p.Profile, Email: p.Email, XProfile: p.XProfile}, person) {
				return ErrStale
			}
			identity := person.Profile
			if identity == "" {
				identity = person.Email
			}
			if identity == "" {
				identity = person.XProfile
			}
			if identity == "" || strings.TrimSpace(p.Text) == "" || len([]rune(p.Text)) > 480 {
				return errors.New("Choose someone and add up to 480 characters.")
			}
			if p.Kind != "promise" && p.Kind != "out" && p.Kind != "in" && p.Kind != "event" {
				return ErrStale
			}
			when := now
			if p.At != 0 {
				when = time.UnixMilli(p.At)
				if when.After(now) || when.Before(now.AddDate(-1, 0, 0)) {
					return errors.New("Choose a date within the past year.")
				}
			}
			b.relationEntry("Manual", id(), identity, p.Kind, p.Text, "", when)
			return nil
		case "relationsRemove":
			for i, e := range b.Relations.Entries {
				if e.Source == "Manual" && e.ID == p.ID {
					b.Relations.Entries = append(b.Relations.Entries[:i], b.Relations.Entries[i+1:]...)
					return nil
				}
			}
			return ErrStale
		default:
			return b.introAction(p, method, s, now)
		}
	})
	return err == nil, err
}

func (b *Board) unanswered(p Person, history []relationEvent, now time.Time) (relationSignal, bool) {
	var q relationSignal
	if !p.Star || p.Muted {
		return q, false
	}
	e := lastExchange(history)
	if e.Direction != "in" || e.Approx || e.At < p.LastTouch || e.At > now.Add(-24*time.Hour).UnixMilli() || e.At < now.AddDate(0, 0, -14).UnixMilli() {
		return q, false
	}
	for _, v := range history {
		if v.Direction == "out" && v.At >= e.At {
			return q, false
		}
	}
	plain := strings.TrimSpace(relationQuote.Split(e.Text, 2)[0])
	if !strings.ContainsAny(plain, "?？") || relNegative.MatchString(plain) || relationPromise.MatchString(plain) {
		return q, false
	}
	key := relKey(p.ID, e.ID, "question", plain)
	return relationSignal{ID: key, Person: p.ID, Kind: "question", Label: "Awaiting a reply", Text: clip(plain, 240), Source: e.Source, URL: e.URL, At: e.At, Done: b.Relations.Resolved[key] != 0}, true
}
