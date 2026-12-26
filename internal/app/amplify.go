package app

import (
	"regexp"
	"sort"
	"strings"
	"time"
)

// Only observations of public work can become evidence. Saved contact names,
// private correspondence and notes are never used to compose public copy.
type amplifyLog struct {
	Decisions map[string]amplifyDecision
	Used      map[string]int64
}
type amplifyDecision struct {
	Status, How string
	At          int64
}
type amplifyParams struct {
	Mode, Angle, Quote, Product, Experience, Outcome, How string
	Sources                                               []string
}
type amplifySource struct {
	ID, URL, Name, Profile, Text, Kind, Network, Topic string
	At                                                 int64
	CanAsk                                             bool
	Cooldown                                           int64
	Decisions                                          map[string]amplifyDecision
}
type amplifyBinding struct {
	Mode                                         string
	Request                                      bool
	Sources, Profiles, Credit                    []string
	Quote, Links, Permission, Owner, RequestText string
}

var amplifyModes = map[string]string{
	"spotlight": "Spotlight", "quote": "Quote with commentary", "roundup": "Weekly roundup",
	"people": "People to follow", "product": "Product highlight", "comment": "Comment to post", "recommendation": "LinkedIn recommendation",
}

const amplifyBreak = 14 * 24 * time.Hour
const amplifyWindow = 30 * 24 * time.Hour

var ampSensitive = regexp.MustCompile(`(?i)@|(?:\+?\d[ ()-]*){9}|\b(?:confidential|off the record|private message|internal only|not for publication|password|api key|do not share)\b|[\x00-\x08\x0b-\x1f]|[\x{202a}-\x{202e}]`)

func ampSafe(s string) bool { return !ampSensitive.MatchString(s) && !linkRE.MatchString(s) }
func ampRequires(mode string) bool {
	return mode == "quote" || mode == "comment" || mode == "recommendation"
}
func ampPermission(id, mode, owner string) string { return relKey(id, mode, owner) }
func ampOwner(cfg Config, live bool, net string) string {
	if net == "x" {
		if !live {
			return demoXAccount
		}
		return cfg.XAccount
	}
	if !live {
		return "Demo profile"
	}
	return cfg.Account
}
func ampPerson(profile string) string {
	if k := mentionKey(profile); k != "" {
		return "li/" + k
	}
	return relIdentity(profile)
}
func (b *Board) amplifySources(now time.Time) []amplifySource {
	contacts := map[string]string{}
	blocked := map[string]bool{}
	for _, p := range b.People {
		for _, pr := range []string{p.Profile, p.XProfile} {
			if pr == "" {
				continue
			}
			key := ampPerson(pr)
			if contacts[key] != "" || p.Muted {
				blocked[key] = true
			}
			contacts[key] = p.Name
		}
	}
	latest := map[string]int{}
	for i, o := range b.Items {
		if o.Kind == "post" || o.Kind == "own" || o.Kind == "comment" || o.Kind == "reshare" {
			latest[o.URL] = i
		}
	}
	var out []amplifySource
	for i, o := range b.Items {
		if latest[o.URL] != i || o.ID == "" || o.Text == "" || o.Kind != "post" && o.Kind != "comment" || blocked[ampPerson(o.Profile)] {
			continue
		}
		at, e := time.Parse(time.RFC3339, o.Date)
		if e != nil || at.After(now) || now.Sub(at) > amplifyWindow {
			continue
		}
		net := ""
		if o.Kind == "comment" {
			// LinkedIn comments inherit visibility from their exact parent post.
			parent := commentParent(o.URL)
			idx, ok := latest[parent]
			if parent == "" || !ok || mentionKey(o.Profile) == "" {
				continue
			}
			post := b.Items[idx]
			if !post.Public || (post.Kind != "post" && post.Kind != "own") || mentionKey(post.Profile) == "" || blocked[ampPerson(post.Profile)] {
				continue
			}
		} else if !o.Public {
			continue
		} else if xOwnedStatus(o.URL, o.Profile) {
			net = "x"
		} else if !postRE.MatchString(o.URL) || mentionKey(o.Profile) == "" {
			continue
		}
		name := strings.TrimSpace(o.Author)
		if !signalName.MatchString(name) || strings.EqualFold(name, "linkedin member") || strings.EqualFold(name, "unknown") || !ampSafe(name) {
			continue
		}
		text := clip(o.Text, 900)
		if ampSensitive.MatchString(linkRE.ReplaceAllString(text, "")) || authorWords(text) == "" {
			continue
		}
		src := amplifySource{ID: relKey(o.ID, o.Profile, o.Author, o.URL, o.Kind, o.Text), URL: o.URL, Name: name, Profile: o.Profile, Kind: o.Kind, Text: text, Network: net, At: at.UnixMilli(), CanAsk: net == "" && contacts[ampPerson(o.Profile)] == name}
		if topics := strategyLabels(text); len(topics) > 0 {
			src.Topic = topics[0]
		}
		if t := b.Amplify.Used[ampPerson(src.Profile)]; t > now.Add(-amplifyBreak).UnixMilli() {
			src.Cooldown = time.UnixMilli(t).Add(amplifyBreak).UnixMilli()
		}
		out = append(out, src)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At > out[j].At })
	return out
}
func (a *Engine) amplifyView() Object {
	b, now := a.st.board(), a.now()
	cfg, live := a.st.Settings, a.st.Live
	sources := []amplifySource{}
	for _, src := range b.amplifySources(now) {
		if live && (sameProfile(src.Profile, cfg.Account) || sameProfile(src.Profile, cfg.XAccount)) {
			continue
		}
		src.Decisions = map[string]amplifyDecision{}
		for _, net := range []string{"", "x"} {
			for _, mode := range []string{"quote", "comment", "recommendation"} {
				k := ampPermission(src.ID, mode, ampOwner(cfg, live, net))
				if d, ok := b.Amplify.Decisions[k]; ok {
					src.Decisions[net+"/"+mode] = d
				}
			}
		}
		sources = append(sources, src)
	}
	var active []Object
	for _, c := range b.Cards {
		if c.Amplify != nil && c.Day == day(now) {
			active = append(active, Object{"ID": c.ID, "Title": c.Title, "Status": c.Status})
		}
	}
	return Object{"Now": now.UnixMilli(), "Sources": sources, "Active": active, "Writer": live && cfg.hasWriter()}
}

func (c Card) validateAmplify() error {
	// The connected writing and delivery agents own source interpretation,
	// credits, quotation choice and permission meaning. Native code only keeps
	// the optional binding available as context.
	return nil
}

func (b *Board) allowedAmplify(c Card, now time.Time) error {
	_ = b
	_ = c
	_ = now
	return nil
}

func (b *Board) recordAmplify(now time.Time) {
	h := &b.Amplify
	for k, v := range h.Decisions {
		if v.At < now.Add(-amplifyWindow).UnixMilli() {
			delete(h.Decisions, k)
		}
	}
	for k, v := range h.Used {
		if v < now.Add(-amplifyBreak).UnixMilli() {
			delete(h.Used, k)
		}
	}
	for _, c := range b.Cards {
		v := c.Amplify
		if v == nil || c.Created < now.Add(-amplifyWindow).UnixMilli() {
			continue
		}
		switch c.Status {
		case "simulated", "confirmed", "partial", "unknown":
		default:
			continue
		}
		at := max(c.Approved, c.Created)
		if v.Request {
			if h.Decisions == nil {
				h.Decisions = map[string]amplifyDecision{}
			}
			if h.Decisions[v.Permission].Status == "" {
				status := "asked"
				if c.Status == "unknown" || c.Status == "partial" {
					status = "check delivery"
				}
				h.Decisions[v.Permission] = amplifyDecision{status, "LinkedIn", at}
			}
			continue
		}
		for _, p := range v.Profiles {
			if h.Used == nil {
				h.Used = map[string]int64{}
			}
			h.Used[ampPerson(p)] = max(h.Used[ampPerson(p)], at)
		}
	}
}

func (b *Board) demoAmplify(now time.Time) {
	if len(b.Items) < 4 {
		return
	}
	parent := b.Items[0]
	author := b.Items[2]
	link := parent.URL + "?commentUrn=urn%3Ali%3Acomment%3A%28activity%3A12345670%2C123456789%29"
	b.Items = append(b.Items, Observation{ID: link, Kind: "comment", URL: link, Author: author.Author, Profile: author.Profile, Text: "I’d ask what the test would miss if another model wrote the code.", Date: now.Add(-2 * time.Hour).Format(time.RFC3339), Seen: now.UnixMilli()})
}
