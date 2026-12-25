package app

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/local/circle/internal/sources"
)

type businessRule struct {
	kind, reason string
	explicit     bool
	pattern      *regexp.Regexp
}

func businessPattern(kind, reason string, explicit bool, pattern string) businessRule {
	return businessRule{kind, reason, explicit, regexp.MustCompile(`\b(?:` + pattern + `)\b`)}
}

// The labels describe the observed language, never a verified deal or
// assessment of the particular person. No rule assumes the owner's interests.
var businessRules = []businessRule{
	businessPattern("venture", "Fundraising language", true, `(?:raising|opening|seeking|looking for) (?:our |a |an |the |their )?(?:new |first |next )?(?:seed|pre[- ]seed|series [a-e]|funding|round|capital|angel investors?|investors?|investment|venture financing|\$[0-9]+[mkb]?)|fundraising (?:for|now)|round is (?:now )?open`),
	businessPattern("venture", "Reported funding", false, `(?:raises|raised|secures|secured|closes|closed|lands|bags) (?:another |its |our |a |an )?(?:(?:[$€£][0-9][0-9.,]*[mbk]?)(?: (?:million|billion))?(?: (?:seed|series [a-e]|in (?:new )?funding|round))?|(?:seed|series [a-e]|pre[- ]seed|funding) (?:round|financing))`),
	businessPattern("venture", "Growth claim", false, `(?:doubled|tripled|quadrupled|[0-9]+x) (?:our |their |in )?(?:arr|mrr|revenue|growth|paying customers|users|sales)|(?:crossed|passed|surpassed|hit|reached|grew to|scaled to) [\d$.,]+[kmb]?\+? (?:in )?(?:paying customers|active users|subscribers|arr|mrr|revenue)|(?:revenue|arr|mrr|active users) (?:has |have )?(?:doubled|tripled|grew by)`),
	businessPattern("venture", "Founder launch", false, `(?:i|we) (?:just |recently |have )?(?:founded|co-founded|started a (?:new )?(?:company|startup)|launched (?:my|our) (?:first |new )?(?:startup|company))|(?:first[- ]time founder|emerged from stealth|coming out of stealth)`),
	businessPattern("partner", "Technology or distribution request", true, `(?:looking for|seeking|recruiting|need|inviting) (?:[a-z-]+ ){0,4}(?:partners?|partnerships?|resellers?|distributors?|integrators?)|partner with us|(?:integration|distribution|reseller|channel) partners? (?:wanted|needed)`),
	businessPattern("partner", "Expansion signal", false, `(?:expanding|bringing our platform|entering|rolling out) (?:our distribution |our business |our operations )?(?:into|to) (?:the )?[a-z]{2,}|(?:opened|launching|launched) (?:our |a )?(?:partner program|reseller program|developer api)`),
	businessPattern("customer", "Problem or purchasing request", true, `(?:we|i|our team|our customers) (?:are |am |keep |still |have been |currently )?(?:struggling (?:to|with)|struggle (?:to|with)|need (?:a |an )?(?:solution|tool|service|provider|vendor|way to)|spend(?:ing)? (?:too much time|hours|days|[0-9]+ hours)|waste (?:time|hours)|cannot|can't|have trouble|keep hitting|are stuck)|(?:our|my) (?:biggest |main |current )?(?:pain point|challenge|bottleneck|problem|blocker) is|(?:seeking|looking for) (?:a |an )?(?:tool|software|vendor|provider|solution|alternative) (?:to|for|that)|(?:request for proposals?|running an rfp)`),
	businessPattern("advisory", "Advisory search", true, `(?:looking for|seeking|recruiting|hiring|need|inviting|adding) (?:[a-z-]+ ){0,4}(?:advis[eo]rs?|advisory board members?|independent directors?|board members?|non-executive directors?)|join (?:our|the) advisory board|advisory (?:role|position|board) (?:open|vacancy)`),
	businessPattern("ma", "Strategic transaction language", false, `exploring (?:a |an )?(?:strategic (?:alternatives|options)|sale|merger|acquisition)|(?:looking|planning|seeking) to acquire|seeking (?:an? )?(?:buyer|acquirer|acquisition targets?)|(?:merger|acquisition) talks|(?:potential|possible|proposed) (?:merger|acquisition|takeover)|(?:agrees|plans|offers|in talks|set) to (?:acquire|buy|merge with)|(?:acquires|acquisition of|merges with)|(?:sale process|acqui-?hire|acquisition opportunities|m&a opportunities|open to acquisition|up for sale)`),
	businessPattern("talent", "Public work or recognition", false, `(?:i|my team and i) (?:just |recently |have |personally )?(?:built|created|designed|developed|implemented|maintain|open[- ]sourced|won|published my first|led the development of)|(?:received|won) (?:the |a |an )?(?:best paper|engineering award|hackathon)|(?:principal|staff|founding) (?:engineer|designer|researcher) (?:open to|looking for)`),
	businessPattern("speaking", "Call for contributors", true, `call for (?:speakers|talks|proposals|presentations)|(?:looking for|inviting|seeking|need|accepting) (?:[a-z-]+ ){0,4}(?:panelists?|speakers?|podcast guests?|keynotes?|talk proposals?)|(?:guests?|experts?) (?:for|on) (?:our |my |the )?(?:next )?podcast|(?:speaker|cfp) (?:applications? |submissions? )?(?:is |are )?open`),
	businessPattern("intro", "Request for an introduction", true, `(?:looking for|seeking|would love|need|appreciate) (?:a |an |warm |some |any |direct ){0,3}(?:intros?|introductions?) to|(?:can|could|would) (?:you|someone|anyone) (?:please )?(?:connect|introduce) (?:us|me) (?:with|to)|(?:know|knows) someone (?:at|in charge of)`),
}
var businessContractions = strings.NewReplacer("we're ", "we are ", "i'm ", "i am ", "we've ", "we have ", "i've ", "i have ")
var businessNegative = regexp.MustCompile(`\b(?:never|not|no longer|already filled|closed our round|no plans|cancelled|canceled|applications closed|last year|role filled|deadline passed|solved this|no need|rumor denied|have stopped|isn't|aren't|won't|wasn't|didn't|don't|doesn't)\b`)
var businessEntity = regexp.MustCompile(`^([A-Z][A-Za-z0-9&-]{2,40}(?: [A-Z][A-Za-z0-9&-]{1,40}){0,2}) (?:is |seeks |wants |launches |explores |opens |has |announces |plans |needs |in |may |grows |looks |raises |raised |secures |lands |acquires |closes |merges |agrees |offers )`)
var businessBoilerplate = regexp.MustCompile(`^(?:Our|The|We|My|Your|New|Today|This|An|Some|Why|How|What|Hiring|Breaking|They)(?: |$)`)
var businessNoise = func() map[string]bool {
	out := map[string]bool{}
	for _, s := range strings.Fields("problem pain biggest point seeking hours spending spend days looking tool need current using solution struggling struggle challenge keep stuck team takes work tools vendor another already help with time still teams way every customer customers workflow provider business company anyone recommend please should project work current willing interested across someone having cannot using manual manually wasted process") {
		out[s] = true
	}
	return out
}()

func businessTokens(text string) []string {
	var out []string
	for _, w := range topicWord.FindAllString(strings.ToLower(text), 120) {
		w = strings.TrimPrefix(w, "#")
		if (!termCandidate(w) && w != "ai" && w != "api" && w != "b2b" && w != "saas" && w != "crm") || businessNoise[w] {
			continue
		}
		out = append(out, w)
	}
	return out
}
func businessNormalize(s string) string {
	return " " + strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ") + " "
}

type businessIndex struct {
	now             time.Time
	live, personal  bool
	cfg             Config
	people          map[string]Person
	identities      map[string]string
	groups          map[string]*businessGroup
	byTopic         map[string][]string
	employers       map[string][]string
	interests       map[string]bool
	avoid           []string
	public, private int
}
type businessGroup struct {
	lead   radarLead
	direct bool
	topic  string
}

func newBusinessIndex(b *Board, live bool, cfg Config, now time.Time) *businessIndex {
	x := &businessIndex{now: now, live: live, cfg: cfg, people: map[string]Person{}, identities: map[string]string{}, groups: map[string]*businessGroup{}, byTopic: map[string][]string{}, employers: map[string][]string{}, interests: map[string]bool{}}
	if !live {
		x.cfg = Config{}
	}
	if b.ownerReady() {
		for _, field := range []string{"criteria", "geography", "goals", "topics", "relationships", "audience"} {
			for _, w := range businessTokens(b.ownerAnswer(field)) {
				x.interests[w] = true
			}
		}
		for _, s := range strings.FieldsFunc(b.ownerAnswer("avoid"), func(r rune) bool { return strings.ContainsRune(",;\n", r) }) {
			if v := businessNormalize(s); len(v) > 3 && v != " none " {
				x.avoid = append(x.avoid, v)
			}
		}
		x.personal = len(x.interests)+len(x.avoid) > 0
	}
	for _, p := range b.People {
		if p.ID == "" || p.Name == "" {
			continue
		}
		blocked := p.Muted || p.Email != "" && strings.EqualFold(p.Email, x.cfg.Email) || p.Profile != "" && strings.EqualFold(p.Profile, x.cfg.Account) || p.XProfile != "" && p.XProfile == x.cfg.XAccount
		for _, u := range []string{p.Profile, p.XProfile, p.Email} {
			if u == "" {
				continue
			}
			key := relIdentity(u)
			if old := x.identities[key]; blocked || old != "" && old != p.ID {
				x.identities[key] = "-"
			} else {
				x.identities[key] = p.ID
			}
		}
		if blocked {
			continue
		}
		x.people[p.ID] = p
		if p.Export != nil && len(p.Export.Company) > 2 {
			org := businessNormalize(p.Export.Company)
			if len(org) > 4 && len(x.employers[org]) < 8 {
				x.employers[org] = append(x.employers[org], p.ID)
			}
		}
	}
	return x
}
func (x *businessIndex) fresh(at int64) bool {
	return at > 0 && at <= x.now.UnixMilli() && at >= x.now.Add(-30*24*time.Hour).UnixMilli()
}
func (x *businessIndex) discover(b *Board) {
	seen := map[string]bool{}
	for i := len(b.Items) - 1; i >= 0; i-- {
		o := b.Items[i]
		if (o.Kind != "post" && o.Kind != "own" && o.Kind != "reshare") || o.URL == "" || seen[o.URL] {
			continue
		}
		seen[o.URL] = true
		if !o.Public || o.Kind != "post" || o.Author == "" || o.ID == "" {
			continue
		}
		channel := "LinkedIn"
		if xOwnedStatus(o.URL, o.Profile) {
			channel = "X"
		} else if !postRE.MatchString(o.URL) || mentionKey(o.Profile) == "" {
			continue
		}
		person := x.identities[relIdentity(o.Profile)]
		if person == "-" || sameProfile(o.Profile, x.cfg.Account) || sameProfile(o.Profile, x.cfg.XAccount) {
			continue
		}
		t, e := time.Parse(time.RFC3339, o.Date)
		if e != nil || !x.fresh(t.UnixMilli()) {
			continue
		}
		author := relIdentity(o.Profile)
		if person != "" {
			author = person
		}
		text := clip(authorWords(clip(o.Text, 1600)), 950)
		if text == "" {
			continue
		}
		if person != "" {
			for _, topic := range strategyLabels(text) {
				if len(x.byTopic[topic]) < 16 && !slices.Contains(x.byTopic[topic], person) {
					x.byTopic[topic] = append(x.byTopic[topic], person)
				}
			}
		}
		idea := ""
		if x.now.Sub(t) <= 14*24*time.Hour && len(o.ID) <= 256 {
			idea = o.ID
		}
		x.public++
		x.detect(radarProof{Source: channel, Text: text, URL: o.URL, Name: clip(o.Author, 100), PersonID: person, At: t.UnixMilli(), IdeaID: idea, sourceKey: author}, false)
	}
	for _, n := range b.News {
		if !x.fresh(n.Published.UnixMilli()) || n.Title == "" || seen[n.URL] || !sources.PublicURL(n.URL) {
			continue
		}
		seen[n.URL] = true
		idea := ""
		if x.now.Sub(n.Published) <= 7*24*time.Hour {
			idea = "news-" + digest([]byte(n.URL))
		}
		x.public++
		x.detect(radarProof{Source: "News", Text: clip(strings.TrimSpace(n.Title+". "+n.Summary), 950), Name: clip(n.Source, 100), URL: n.URL, At: n.Published.UnixMilli(), sourceKey: "news/" + strings.ToLower(n.Source), IdeaID: idea}, false)
	}
	// Direct messages stay local. Group conversations are not attributed to
	// one sender as individual business requests.
	var inbox []radarProof
	add := func(person, channel, text string, at int64) {
		p, ok := x.people[person]
		if !ok || !x.fresh(at) || text == "" {
			return
		}
		text = clip(relationQuote.Split(text, 2)[0], 550)
		if text != "" {
			inbox = append(inbox, radarProof{Source: channel, Text: text, Name: p.Name, PersonID: person, At: at, sourceKey: person})
		}
	}
	for _, rows := range [][]relationEvent{b.Relations.Entries, b.Archive.Messages} {
		for _, r := range rows {
			if r.Direction == "in" && !r.Approx {
				add(x.identities[relIdentity(r.Identity)], r.Source, r.Text, r.At)
			}
		}
	}
	for _, ch := range b.Sources.Chats {
		if len(ch.Participants) != 2 || ch.Owner == "" {
			continue
		}
		for _, row := range ch.Items {
			if row.Author != ch.Owner && x.fresh(row.At) {
				add(ch.Links[row.Author], ch.Channel, row.Text, row.At)
			}
		}
	}
	for _, f := range b.Memory.Facts {
		if !f.Done && f.Kind != "style" {
			add(f.Person, "Saved memory", f.Text, f.At)
		}
	}
	sort.Slice(inbox, func(i, j int) bool {
		a, b := inbox[i], inbox[j]
		if a.At != b.At {
			return a.At > b.At
		}
		return a.sourceKey+a.Source+a.Text < b.sourceKey+b.Source+b.Text
	})
	per := map[string]int{}
	for _, e := range inbox {
		if x.private >= 1200 {
			break
		}
		if per[e.PersonID] >= 40 {
			continue
		}
		k := relKey(e.PersonID, strings.ToLower(e.Text))
		if seen[k] {
			continue
		}
		per[e.PersonID]++
		seen[k] = true
		x.private++
		x.detect(e, true)
	}
}
func (x *businessIndex) detect(e radarProof, private bool) {
	who := e.Name
	group := e.sourceKey
	entity := ""
	if e.Source == "News" {
		who = clip(strings.Split(e.Text, ". ")[0], 98)
		group = e.URL
		if match := businessEntity.FindStringSubmatch(e.Text); len(match) > 1 && !businessBoilerplate.MatchString(match[1]) {
			entity = match[1]
			group = "org" + businessNormalize(entity)
			who = entity
		}
	}
	text := businessContractions.Replace(strings.ToLower(strings.ReplaceAll(e.Text, "’", "'")))
	if businessNegative.MatchString(text) {
		return
	}
	found := map[string]bool{}
	for _, rule := range businessRules {
		if found[rule.kind] || !rule.pattern.MatchString(text) {
			continue
		}
		found[rule.kind] = true
		e.Cue = rule.reason
		if e.Source == "Saved memory" {
			e.Cue = "Saved note · " + rule.reason
		}
		title := who
		if e.Source != "News" {
			title = who + " · " + rule.reason
		}
		x.insert(rule.kind, group, title, entity, e, private, rule.explicit && e.Source != "News" && e.Source != "Saved memory")
		if rule.kind == "customer" && e.Source != "News" && e.Source != "Saved memory" {
			words := businessTokens(text)
			for j := 0; j+1 < len(words) && j < 12; j++ {
				phrase := strings.Join(words[j:j+2], " ")
				if words[j] == words[j+1] {
					continue
				}
				e.Cue = "Shared wording · " + phrase
				x.insert("need", "word/"+phrase, "Repeated difficulty · "+phrase, "", e, private, false)
			}
		}
	}
}
func (x *businessIndex) insert(kind, key, title, entity string, e radarProof, private, direct bool) {
	id := relKey("business", kind, key, fmt.Sprint(private))
	g := x.groups[id]
	if g == nil {
		g = &businessGroup{lead: radarLead{ID: id, Kind: kind, Title: title, Private: private}, topic: entity}
		x.groups[id] = g
	}
	g.direct = g.direct || direct
	for _, old := range g.lead.Proof {
		if old.sourceKey == e.sourceKey && old.Text == e.Text {
			return
		}
	}
	if e.At > g.lead.At {
		g.lead.Title = title
		g.lead.At = e.At
	}
	g.lead.Proof = append(g.lead.Proof, e)
}
