package app

import (
	"regexp"
	"sort"
	"strings"
	"time"
)

// A candidate is a question for the user. It never becomes a reminder,
// writer input or message without an explicit save.
type memoryRule struct {
	kind, label string
	clue        *regexp.Regexp
}

func rememberRule(kind, label, pattern string) memoryRule {
	return memoryRule{kind, label, regexp.MustCompile("(?i)\\b(?:" + pattern + ")\\b")}
}

var memoryRules = []memoryRule{
	rememberRule("birthday", "Birthday", `my birthday|today is my birthday|it's my birthday`),
	rememberRule("anniversary", "Anniversary", `my work anniversary|my anniversary|our anniversary|today marks (?:my|our) [a-z0-9]+ years?`),
	rememberRule("launch", "Launch", `(?:we|i|our team)(?:'re|'m| are| am| will| plan to| just| have| recently| finally)* (?:launching|launch|launched|shipping|shipped|releasing|released|opening early access)|our launch (?:is|will)`),
	rememberRule("win", "Quiet win", `(?:i|we|our team)(?: just| finally| recently| have| successfully)* (?:got promoted|got accepted|finished|completed|passed|won|graduated|hit|reached|published|shipped|solved|signed|landed|closed|fixed|succeeded)|my first (?:customer|sale|user|client)`),
	rememberRule("style", "Communication style", `i (?:prefer|like) (?:email|e-mail|a call|calls|text|linkedin|brief|short|concise|formal|direct|detailed)|please (?:email me|keep (?:it|this|messages) (?:brief|short)|message me on linkedin)`),
	rememberRule("challenge", "Challenge", `(?:we|i)(?:'re|'m| are| am| have been| keep) (?:struggling|stuck|having trouble|trying to fix|blocked|dealing with)|(?:my|our) (?:biggest |main |current )?(?:problem|challenge|blocker)|i need help with`),
	rememberRule("ambition", "Ambition", `(?:my|our) (?:next |long.term )?(?:goal|dream|ambition)|i (?:hope|aim|want|plan|would like|intend) to|i'm hoping to`),
	rememberRule("interest", "Interest", `i(?:'m| am) (?:interested in|curious about|fascinated by|excited about|learning|exploring)|i (?:care about|love working on|specialize in)`),
	rememberRule("advice", "Ask for advice", `(?:i|we) (?:would love|need|want|could use) (?:some |your )?(?:feedback|advice|guidance)|can i (?:ask|pick your brain)|i'd love your (?:opinion|take|advice)`),
	rememberRule("thanks", "Say thank you", `i (?:sent|shared|forwarded|introduced you|made the introduction)|i've (?:sent|shared|introduced you)|here (?:is|are) (?:the|my) (?:intro|slides|checklist|notes|resources)`),
	rememberRule("history", "Shared history", `(?:we|you and i) (?:first |last )?(?:met|spoke|worked together|talked|caught up)|great (?:meeting|seeing) you`),
	rememberRule("reconnect", "Reconnect", `let's (?:catch up|reconnect|meet|stay in touch)|we should (?:meet|catch up|reconnect)`),
	rememberRule("commitment", "Commitment", `i'll get back|as promised`),
}

func memoryLabel(kind string) string {
	for _, r := range memoryRules {
		if r.kind == kind {
			return r.label
		}
	}
	return ""
}

var memoryMonth = regexp.MustCompile(`(?i)\b(january|february|march|april|may|june|july|august|september|october|november|december) ([0-9]{1,2})(?:st|nd|rd|th)?(?:,? (20[0-9]{2}))?\b`)
var memoryOrdinal = regexp.MustCompile(`(?i)\b([0-9]{1,2})(?:st|nd|rd|th)? (january|february|march|april|may|june|july|august|september|october|november|december)(?:,? (20[0-9]{2}))?\b`)

func memoryDate(text string, at time.Time) string {
	if d := relationDue(text, at); d != "" {
		return d
	}
	m := memoryMonth.FindStringSubmatch(text)
	if m == nil {
		m = memoryOrdinal.FindStringSubmatch(text)
		if m == nil {
			return ""
		}
		m[1], m[2] = m[2], m[1]
	}
	raw := m[1] + " " + m[2] + " "
	year := m[3]
	if year == "" {
		year = at.Format("2006")
	}
	d, err := time.ParseInLocation("January 2 2006", raw+year, at.Location())
	if err != nil {
		return ""
	}
	if m[3] == "" && day(d) < day(at) {
		d = d.AddDate(1, 0, 0)
	}
	return day(d)
}
func memoryKind(text, dir string) string {
	if dir == "promise" {
		return "commitment"
	}
	if dir == "in" || dir == "out" {
		if relationPromise.MatchString(text) {
			return "commitment"
		}
	}
	if dir == "out" {
		return ""
	}
	for _, r := range memoryRules {
		if r.clue.MatchString(text) {
			return r.kind
		}
	}
	return ""
}
func (b *Board) memoryCandidates(now time.Time, saved map[string]bool) []memoryFact {
	var result []memoryFact
	events := b.relationEvents(now)
	seen := map[string]bool{}
	for _, p := range b.People {
		if p.Muted {
			continue
		}
		latest := p.LastTouch
		history := events[p.ID]
		sort.SliceStable(history, func(i, j int) bool { return history[i].At > history[j].At })
		count := 0
		offer := func(kind, body, source, url, due, token string, at int64) {
			key := relKey("candidate", p.ID, token, kind, body)
			if saved[key] || b.Memory.Dismissed[key] != 0 || seen[key] {
				return
			}
			seen[key] = true
			result = append(result, memoryFact{ID: key, Person: p.ID, Kind: kind, Text: body, Source: source, URL: url, At: at, Date: due, Annual: kind == "birthday" || kind == "anniversary"})
			count++
		}
		for _, e := range history {
			if e.Approx {
				continue
			}
			source := e.Source
			switch e.Direction {
			case "post":
				if !((e.Source == "X" && xOwnedStatus(e.URL, p.XProfile)) || (e.Source == "LinkedIn" && postRE.MatchString(e.URL) && mentionKey(p.Profile) != "")) {
					continue
				}
				source += " · Public post"
			case "in":
				latest = max(latest, e.At)
				source += " · They wrote"
			case "out":
				latest = max(latest, e.At)
				source += " · You wrote"
			case "promise":
				source += " · Reminder"
			default:
				continue
			}
			if count >= 8 {
				continue
			}
			raw := strings.TrimSpace(relationQuote.Split(e.Text, 2)[0])
			if raw == "" || relNegative.MatchString(raw) {
				continue
			}
			plain := strings.ReplaceAll(raw, "’", "'")
			kind := memoryKind(plain, e.Direction)
			if kind == "" {
				continue
			}
			due := ""
			if kind == "birthday" || kind == "anniversary" || kind == "launch" || kind == "commitment" || kind == "reconnect" || kind == "ambition" || kind == "advice" {
				due = memoryDate(plain, time.UnixMilli(e.At).In(now.Location()))
			}
			offer(kind, clip(raw, 480), source, e.URL, due, e.ID, e.At)
		}
		cadence := p.Cadence
		if cadence == 0 {
			cadence = 60
		}
		if latest > 0 && latest <= now.AddDate(0, 0, -cadence).UnixMilli() {
			from := time.UnixMilli(latest).In(now.Location())
			offer("reconnect", "Last observed exchange on "+day(from)+". Check in if the timing feels right.", "Conversation history", "", day(from.AddDate(0, 0, cadence)), "quiet", latest)
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].At == result[j].At {
			return result[i].ID < result[j].ID
		}
		return result[i].At > result[j].At
	})
	return result
}
