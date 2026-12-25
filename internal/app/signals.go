package app

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

var (
	signalComment     = regexp.MustCompile(`^urn:li:comment:\((activity|ugcPost):([0-9]{6,22}),[0-9]{1,22}\)$`)
	signalRole        = regexp.MustCompile(`^(?:(?:(?:(?:has |just |has just )?started |(?:is )?starting )(?:a )?|(?:their|her|his) )new (?:position|role|job) (?:at|as|with) |(?:has been |was |got )?promoted to |(?:their|her|his) promotion to )\pL`)
	signalTest        = regexp.MustCompile(`\b(tests?|testing|code reviews?|test suite)\b`)
	signalCost        = regexp.MustCompile(`\b(costs?|pricing)\b`)
	signalPlaceholder = regexp.MustCompile(`^(?:(?:an?|the|our|my|this|upcoming|online|live|virtual|next|new) )*(?:event|conference|panel|summit|meetup|webinar|workshop|roundtable|hackathon|session|fireside chat|seminar|symposium|forum|talk|expo)[.!]?$`)
	signalEvent       = regexp.MustCompile(`^(?:has )?(?:invited you to (?:attend |join )?|is hosting (?:an? )?|will be speaking at |is speaking at |is organizing (?:an? )?)(.+)$`)
	signalWarning     = regexp.MustCompile(`\b(?:cancelled|canceled|postponed|yesterday|belated|in memory of|passed away|memorial|last year|last month|looking for|layoffs?)\b`)
	signalName        = regexp.MustCompile(`^[\pL\pM][\pL\pM .’'-]{0,89}$`)
)

func commentParent(raw string) string {
	parent, q, ok := strings.Cut(raw, "?")
	if !ok || !postRE.MatchString(parent) || !strings.HasPrefix(q, "commentUrn=") {
		return ""
	}
	urn, err := url.QueryUnescape(strings.TrimPrefix(q, "commentUrn="))
	if err != nil {
		return ""
	}
	m := signalComment.FindStringSubmatch(urn)
	if m == nil || (m[1] == "activity" && !strings.HasSuffix(parent, ":"+m[2]+"/")) {
		return ""
	}
	return parent
}

type suggestion struct {
	card     Card
	priority int
	when     time.Time
	cooldown time.Duration
	key      string
}

// Notification actors are sometimes the first of several linked names. Match
// a statement about that exact actor, not a keyword anywhere in the notice.
func classifyNotice(o Observation, now time.Time) (suggestion, bool) {
	if o.URL != o.Profile && !postRE.MatchString(o.URL) {
		return suggestion{}, false
	}
	normalize := func(s string) string {
		return strings.ReplaceAll(strings.ToLower(strings.Join(strings.Fields(s), " ")), "’", "'")
	}
	body, name := normalize(o.Text), normalize(o.Author)
	if signalWarning.MatchString(body) {
		return suggestion{}, false
	}
	at, err := time.Parse(time.RFC3339, o.Date)
	if o.Date != "" && (err != nil || at.After(now) || now.Sub(at) > 7*24*time.Hour) {
		return suggestion{}, false
	}
	card := Card{Kind: "message", Source: "LinkedIn notification"}
	what, priority, wait := "", 0, 7*24*time.Hour
	if o.Kind == "notification" {
		today := strings.Contains(body, "today")
		for _, phrase := range []string{"wish " + name + " a happy birthday", "it's " + name + "'s birthday", "today is " + name + "'s birthday", name + "'s birthday is today", name + " is celebrating a birthday today", name + " is celebrating their birthday today"} {
			if body != phrase && !strings.HasPrefix(body, phrase+" today") && !strings.HasPrefix(body, phrase+".") && !strings.HasPrefix(body, phrase+"!") {
				continue
			}
			if (at.IsZero() && !today) || (!at.IsZero() && day(at.In(now.Location())) != day(now)) {
				return suggestion{}, false
			}
			card.Title = "Birthday note for " + o.Author
			card.Body = "Happy birthday! I hope you get to spend part of today doing something you love."
			card.Reason = "LinkedIn highlighted this birthday."
			what, priority, wait = "birthday", 4, 330*24*time.Hour
		}
	}
	if what == "" {
		detail := ""
		switch {
		case o.Kind == "profile" && o.URL == o.Profile:
			// A title, employer or changed headline alone cannot establish a new job.
			card.Source = "LinkedIn profile"
			for _, prefix := range []string{"i just started ", "i've just started ", "just started ", "i'm starting ", "i am starting "} {
				if after, ok := strings.CutPrefix(body, prefix); ok {
					detail = "started " + after
					break
				}
			}
		case o.Kind == "notification":
			if after, ok := strings.CutPrefix(body, name+" "); ok {
				detail = after
			}
			if after, ok := strings.CutPrefix(body, "congratulate "+name+" on "); ok {
				detail = after
			}
		}
		switch {
		case signalRole.MatchString(detail):
			card.Title = "Ask " + o.Author + " about the new role"
			card.Body = "Congratulations on the new role! What are you most excited to tackle first?"
			card.Reason = "The source mentions a new role or promotion."
			what, priority, wait = "role", 2, 30*24*time.Hour
		case signalEvent.MatchString(detail):
			event := signalEvent.FindStringSubmatch(detail)[1]
			if len(strings.Fields(event)) < 2 || signalPlaceholder.MatchString(event) || !regexpEventEvidence.MatchString(event) {
				return suggestion{}, false
			}
			card.Title = "Ask " + o.Author + " about the event"
			card.Body = "What question are you hoping people will bring to the event?"
			card.Reason = "The notice names an event or invitation."
			what, priority = "event", 1
		default:
			return suggestion{}, false
		}
	}
	if at.IsZero() {
		card.Reason += " The source has no timestamp."
	}
	return suggestion{card, priority, at, wait, what + "|" + o.Profile}, true
}

var regexpEventEvidence = regexp.MustCompile(`\b(event|conference|panel|summit|meetup|webinar|workshop|roundtable|hackathon|session|fireside chat|seminar|symposium|forum|talk|expo)\b`)

func commentDraft(text string) string {
	text = strings.ToLower(authorWords(text))
	if len(strings.Fields(text)) < 5 {
		return ""
	}
	switch {
	case signalTest.MatchString(text):
		return "Which failure would you most want a test to catch before the change ships?"
	case strings.Contains(text, "privacy"):
		return "Which piece of data would you leave out first to make this safer?"
	case signalCost.MatchString(text):
		return "What would you count in the total cost beyond the price on the invoice?"
	case strings.Contains(text, "?"):
		return "Thanks for asking. What would a good outcome look like in your case?"
	default:
		if len(strings.Fields(text)) < 10 {
			return ""
		}
		return "Thanks for adding that perspective. What’s an example you’ve seen in practice?"
	}
}

type signalMode int

const (
	localSignals  signalMode = iota // local proposals, including offline replies
	noticeSignals                   // leave replies out of the persisted board until written
	replySignals                    // select only reply targets on a temporary board
)

// addSignals creates proposals. Approval is separate. Only the dispatcher's independently
// reviewed kinds can ever become external actions.
func addSignals(b *Board, observations []Observation, account string, now time.Time) int {
	return addSignalsWithRoom(b, observations, account, now, 0, localSignals)
}
func addSignalsWithRoom(b *Board, observations []Observation, account string, now time.Time, xPosts int, mode signalMode) int {
	if !profileRE.MatchString(account) {
		return 0
	}
	if b.Last == nil {
		b.Last = map[string]int64{}
	}
	nowDay := day(now)
	nonposts, manual := 0, 0
	for _, c := range b.Cards {
		if c.Day != nowDay || c.pool() != generalPool {
			continue
		}
		if c.Kind != "post" {
			nonposts++
		}
		if c.Kind == "reply" || c.Kind == "message" {
			manual++
		}
	}
	budget := min(6-manual, 16-nonposts-xPosts)
	if budget <= 0 {
		return 0
	}
	owned := map[string]bool{}
	replied := map[string]time.Time{}
	for _, rows := range [][]Observation{b.Items, observations} {
		for _, o := range rows {
			if o.Profile != account {
				continue
			}
			if o.Kind == "own" && postRE.MatchString(o.URL) && strings.TrimSpace(o.Text) != "" {
				owned[o.URL] = true
			}
			if o.Kind == "comment" {
				parent := commentParent(o.URL)
				t, _ := time.Parse(time.RFC3339, o.Date)
				if t.IsZero() {
					t = now
				}
				if t.After(replied[parent]) {
					replied[parent] = t
				}
			}
		}
	}
	stars := map[string]bool{}
	for _, p := range b.People {
		if p.Star {
			stars[p.Profile] = true
		}
	}
	var candidates []suggestion
	for _, o := range observations {
		if mode == replySignals && o.Kind != "comment" || mode == noticeSignals && o.Kind == "comment" {
			continue
		}
		o.Author = strings.TrimSpace(o.Author)
		if b.isMuted(o.Profile, "") {
			continue
		}
		if o.ID == "" || strings.TrimSpace(o.Text) == "" || !signalName.MatchString(o.Author) ||
			!profileRE.MatchString(o.Profile) || strings.EqualFold(o.Profile, account) || strings.IndexFunc(o.Text, func(r rune) bool { return unicode.In(r, unicode.Cf) }) >= 0 {
			continue
		}
		var s suggestion
		switch o.Kind {
		case "notification", "profile":
			var ok bool
			s, ok = classifyNotice(o, now)
			if !ok {
				continue
			}
		case "comment":
			parent := commentParent(o.URL)
			at, err := time.Parse(time.RFC3339, o.Date)
			if !owned[parent] || err != nil || at.After(now) || now.Sub(at) > 7*24*time.Hour || !replied[parent].Before(at) {
				continue
			}
			body := ""
			if mode == localSignals {
				body = commentDraft(o.Text)
				if body == "" {
					continue
				}
			} else if len(strings.Fields(authorWords(o.Text))) < 2 {
				continue
			}
			s = suggestion{Card{Kind: "reply", Title: "Reply to " + o.Author, Body: body, Source: "LinkedIn comment",
				Reason: "A comment on your post."}, 3, at, linkedInReplyCooldown, ""}
		default:
			continue
		}
		if stars[o.Profile] {
			s.priority += 5
		}
		s.card.Profile, s.card.EvidenceID = o.Profile, o.ID
		s.card.Account, s.card.Name, s.card.URL, s.card.Target = account, o.Author, o.URL, clip(o.Text, 3000)
		if s.card.Kind == "reply" {
			s.key = s.card.replyKey()
		} else {
			s.key = "signal:" + digest([]byte(account+"|"+s.key))
		}
		candidates = append(candidates, s)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].priority != candidates[j].priority {
			return candidates[i].priority > candidates[j].priority
		}
		return candidates[i].when.After(candidates[j].when)
	})
	for key, ms := range b.Last {
		if strings.HasPrefix(key, "signal:") && now.Sub(time.UnixMilli(ms)) > 365*24*time.Hour {
			delete(b.Last, key)
		}
	}
	n := 0
	for _, s := range candidates {
		if n >= budget {
			break
		}
		if ms, exists := b.Last[s.key]; exists && now.Sub(time.UnixMilli(ms)) < s.cooldown {
			continue
		}
		if b.add(s.card, now) == nil {
			b.Last[s.key] = now.UnixMilli()
			n++
		}
	}
	return n
}
