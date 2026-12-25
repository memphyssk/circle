package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/gmail"
)

// The writer only proposes combinations from a bounded set. All destinations,
// account identities, permalinks and approval authority stay with Circle.
type ideaBinding struct {
	PersonID, SourceID, Name, URL, Channel, Scenario, Fingerprint string
	Exchange                                                      string `json:",omitempty"`
}
type ideaLog struct {
	Goal, Info string
	Daily      bool
	Last       int64
	Seen       map[string]int64
}
type ideaSource struct {
	ID, Title, Text, Channel, URL string
	author                        string
	at                            int64
}
type ideaPerson struct {
	ID, Name, Context string
	Channels          []string
	contact           Person
	score             int
}

func (s ideaSource) fingerprint() string { return relKey(s.Channel, s.URL, s.Text, s.Title, s.author) }
func (b *Board) ideaSources(now time.Time) []ideaSource {
	var result []ideaSource
	muted := map[string]bool{}
	for _, p := range b.People {
		if p.Muted {
			muted[relIdentity(p.XProfile)] = true
			muted[relIdentity(p.Profile)] = true
		}
	}
	seen := map[string]bool{}
	for _, o := range b.Items {
		if len(o.ID) > 256 || o.ID == "" || !o.Public || o.Kind != "post" || o.Text == "" || o.Profile == "" || muted[relIdentity(o.Profile)] || seen[o.URL] {
			continue
		}
		x := xOwnedStatus(o.URL, o.Profile)
		if !x && (!postRE.MatchString(o.URL) || mentionKey(o.Profile) == "") {
			continue
		}
		t, err := time.Parse(time.RFC3339, o.Date)
		if err != nil || t.After(now) || now.Sub(t) > 14*24*time.Hour {
			continue
		}
		channel := "LinkedIn"
		if x {
			channel = "X"
		}
		result = append(result, ideaSource{ID: o.ID, Title: clip(o.Author, 100) + " · " + clip(strings.Join(strings.Fields(o.Text), " "), 80), Text: clip(o.Text, 880), Channel: channel, URL: o.URL, author: o.Profile, at: t.UnixMilli()})
		seen[o.URL] = true
	}
	for _, v := range b.News {
		if v.Title == "" || !editor.XSource(v.URL) || seen[v.URL] || v.Published.After(now) || now.Sub(v.Published) > 7*24*time.Hour {
			continue
		}
		result = append(result, ideaSource{ID: "news-" + digest([]byte(v.URL)), Title: clip(v.Title, 200), Text: clip(v.Summary, 800), Channel: clip(v.Source, 65), URL: v.URL, at: v.Published.UnixMilli()})
		seen[v.URL] = true
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].at > result[j].at })
	return result
}
func (b *Board) ideaPeople(cfg Config, live bool, now time.Time) []ideaPerson {
	var people []ideaPerson
	evidence := map[string]string{}
	for i := len(b.Items) - 1; i >= 0; i-- {
		o := b.Items[i]
		if o.Kind != "post" || !o.Public || o.Profile == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, o.Date)
		if err != nil || t.After(now) || now.Sub(t) > 90*24*time.Hour {
			continue
		}
		k := relIdentity(o.Profile)
		if len(evidence[k]) < 190 {
			evidence[k] = strings.TrimSpace(evidence[k] + " " + clip(authorWords(o.Text), 135))
		}
	}
	for _, p := range b.People {
		if p.Muted || p.ID == "" || p.Name == "" || sameProfile(p.Profile, cfg.Account) || sameProfile(p.XProfile, cfg.XAccount) || p.Email != "" && strings.EqualFold(p.Email, cfg.Email) {
			continue
		}
		ip := ideaPerson{ID: p.ID, Name: p.Name, contact: p}
		if p.Email != "" && (!live || cfg.Email != "" && cfg.Gmail.CanSend) {
			ip.Channels = append(ip.Channels, "email")
		}
		if mentionKey(p.Profile) != "" && (!live || cfg.Account != "" && cfg.Write) {
			ip.Channels = append(ip.Channels, "message")
		}
		if len(ip.Channels) == 0 {
			continue
		}
		if p.Star {
			ip.score += 4
		}
		ctx := ""
		if p.Export != nil {
			ctx = clip(p.Export.Position+" "+p.Export.Company, 110)
			ip.score++
		}
		if text := strings.TrimSpace(evidence[relIdentity(p.Profile)] + " " + evidence[relIdentity(p.XProfile)]); text != "" {
			ctx += " Recent public writing: " + clip(text, 235)
			ip.score += 3
		}
		if p.Note != "" {
			ctx += " Contact note: " + clip(p.Note, 135)
			ip.score++
		}
		if extra := b.memoryContext(p.ID); extra != "" {
			ctx = extra + " " + ctx
			ip.score += 3
		}
		ip.Context = clip(ctx, 490)
		people = append(people, ip)
	}
	sort.SliceStable(people, func(i, j int) bool { return people[i].score > people[j].score })
	return people
}
func (a *Engine) ideaView() Object {
	b, now := a.st.board(), a.now()
	cfg := a.st.Settings
	if !a.st.Live {
		cfg = Config{}
	}
	var cards []Object
	for _, c := range b.Cards {
		if c.Idea == nil || c.Day != day(now) {
			continue
		}
		cards = append(cards, Object{"ID": c.ID, "Title": c.Title, "Reason": c.Reason, "Channel": c.Kind, "Name": c.Idea.Name, "Scenario": c.Idea.Scenario, "Status": c.Status, "Source": c.Idea.Channel})
	}
	return Object{"Daily": b.Ideas.Daily, "Goal": b.Ideas.Goal, "Info": b.Ideas.Info, "Last": b.Ideas.Last, "Busy": a.busy["ideaPlan"] || a.busy["daily"], "Writer": cfg.hasWriter(), "People": b.ideaPeople(cfg, a.st.Live, now), "Sources": b.ideaSources(now), "Cards": cards}
}
func (a *Engine) ideaCommand(method string, p Params) (any, error) {
	if len([]rune(p.Text)) > 600 || p.Kind != "" && p.Kind != "email" && p.Kind != "message" {
		return nil, errors.New("Check the goal and channel.")
	}
	if a.busy["ideaPlan"] || a.busy["daily"] || a.busy["astra"] || a.busy["monitor"] {
		return nil, errors.New("Wait for the current check to finish.")
	}
	if method == "ideaOptions" {
		return true, a.mutate(func(s *State, b *Board) error {
			b.Ideas.Goal = clip(p.Text, 600)
			b.Ideas.Daily = p.Allow && s.Live
			return nil
		})
	}
	if method != "ideaPlan" || a.st.Paused {
		return nil, errors.New("Resume the agent before looking for opportunities.")
	}
	return a.startJob(method, p)
}

func (b *Board) allowedIdea(c Card, now time.Time) error {
	bind := c.Idea
	if bind == nil {
		return nil
	}
	i := b.contactIndex(bind.PersonID)
	if i < 0 || b.People[i].Muted || b.People[i].Name != bind.Name {
		return ErrStale
	}
	p := b.People[i]
	if bind.Exchange != "" && !b.exchangeCurrent(bind, now) {
		return errors.New("The conversation changed. This follow-up has expired.")
	}
	if c.Kind == "email" && (p.Email != c.Name || c.Mail != nil || c.URL != bind.URL) || c.Kind == "message" && (p.Profile != c.Profile || p.Name != c.Name || c.Profile != c.URL) {
		return ErrStale
	}
	if err := c.validateIdea(); err != nil {
		return err
	}
	for _, s := range b.ideaSources(now) {
		if s.ID == bind.SourceID && s.fingerprint() == bind.Fingerprint && bind.URL == s.URL {
			return nil
		}
	}
	return errors.New("That source changed, is no longer public or has expired. Prepare a fresh idea.")
}
func (c Card) validateIdea() error {
	if c.Idea == nil {
		return nil
	}
	url := c.Idea.URL
	if !validURL(url) || strings.Count(c.Body, url) != 1 || !strings.HasSuffix(c.Body, "\n\n"+url) || len(strings.TrimSpace(strings.TrimSuffix(c.Body, url))) == 0 || linkRE.MatchString(strings.TrimSuffix(c.Body, url)) {
		return errors.New("Keep the original source link on its own after a blank line at the end. Do not add other links.")
	}
	if c.Kind == "email" {
		return gmail.ValidateNew(c.Account, c.Name, c.Title, c.Body)
	}
	if c.Kind != "message" {
		return ErrStale
	}
	return nil
}
func personEligible(ip ideaPerson, src ideaSource, route string) bool {
	if sameProfile(src.author, ip.contact.XProfile) || sameProfile(src.author, ip.contact.Profile) {
		return false
	}
	for _, v := range ip.Channels {
		if route == v {
			return true
		}
	}
	return false
}

type ideaPlanner interface {
	Plan(context.Context, editor.IdeaBrief) ([]editor.Idea, error)
}

func (a *Engine) planIdeas(ctx context.Context, p Params, planner ideaPlanner) error {
	a.mu.Lock()
	s := &a.st
	if !s.Live {
		planner = nil
	}
	b := s.board()
	start := a.now()
	live, cfg := s.Live, s.Settings
	if !live {
		cfg = Config{}
	}
	if s.Paused || p.Live != live {
		a.mu.Unlock()
		return ErrStale
	}
	inputs := b.ideaSources(start)
	people := b.ideaPeople(cfg, live, start)
	log := b.Ideas
	goal := clip(p.Text, 600)
	if p.Allow {
		goal = log.Goal
	}
	samples := strings.Split(b.Samples, "\n\n")
	if len(samples) > 5 {
		samples = samples[:5]
	}
	brief := editor.IdeaBrief{Goal: goal, Style: clip(b.voiceStyle(cfg.Style), 1100), Samples: samples}
	srcMap := map[string]ideaSource{}
	personMap := map[string]ideaPerson{}
	topics := map[string]bool{}
	per := map[string]int{}
	for _, v := range inputs {
		if p.Allow && b.shareTaken(v, start) {
			continue
		}
		if p.ID != "" && p.ID != v.ID || per[v.Channel] >= 10 || len(brief.Sources) >= 26 {
			continue
		}
		srcMap[v.ID] = v
		per[v.Channel]++
		for t := range topicFeatures(v.Title + " " + v.Text) {
			topics[t] = true
		}
		brief.Sources = append(brief.Sources, editor.IdeaSource{ID: v.ID, Title: v.Title, Text: v.Text, Channel: v.Channel})
	}
	// Keep the user's confirmed views distinct from the contact's context.
	views, _ := b.Strategy.opinions(nil)
	var perspective []string
	for _, view := range views {
		if !strategyOpinionOK(view.Text) || !b.Strategy.supports(view) {
			continue
		}
		for topic := range topicFeatures(view.Text) {
			if topics[topic] {
				perspective = append(perspective, fmt.Sprintf("Author's confirmed view, use only where relevant: %q", clip(view.Text, 260)))
				break
			}
		}
		if len(perspective) == 2 {
			break
		}
	}
	if len(perspective) > 0 {
		brief.Style = clip(strings.Join(perspective, " ")+" "+brief.Style, 1150)
	}
	// Rank by interest evidence before sending a small shortlist to the writer.
	for i, x := range people {
		if p.OtherID != "" && x.ID != p.OtherID || x.Context == "" {
			continue
		}
		for t := range topicFeatures(x.Context) {
			if topics[t] {
				people[i].score += 6
			}
		}
	}
	sort.SliceStable(people, func(i, j int) bool { return people[i].score > people[j].score })
	for _, v := range people {
		if p.Allow && b.engagementTaken(v.contact, start) {
			continue
		}
		if p.OtherID != "" && v.ID != p.OtherID || len(brief.People) >= 36 || p.OtherID == "" && v.Context == "" || start.Sub(time.UnixMilli(log.Seen[v.ID])) < 14*24*time.Hour {
			continue
		}
		var choices []string
		for _, kind := range v.Channels {
			if p.Kind == "" || p.Kind == kind {
				choices = append(choices, kind)
			}
		}
		if len(choices) == 0 {
			continue
		}
		v.Channels = choices
		personMap[v.ID] = v
		brief.People = append(brief.People, editor.IdeaPerson{ID: v.ID, Name: clip(v.Name, 100), Context: v.Context, Channels: choices})
	}
	slots := b.countDay(day(start)).general
	if p.Allow && slots >= b.reviewLimit() {
		a.mu.Unlock()
		return nil
	}
	a.mu.Unlock()
	if slots >= generalDailyLimit {
		return errors.New("Today’s 20 regular cards are already reserved.")
	}
	var proposals []editor.Idea
	var err error
	if len(brief.Sources) > 0 && len(brief.People) > 0 {
		if planner != nil {
			proposals, err = planner.Plan(ctx, brief)
			if err != nil {
				return err
			}
		} else {
			proposals = localIdeas(brief, srcMap, personMap)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil || a.st.Paused || a.st.Live != live || day(a.now()) != day(start) || live && (a.st.Settings.Email != cfg.Email || a.st.Settings.Account != cfg.Account) {
		return ErrStale
	}
	return a.mutate(func(s *State, b *Board) error {
		count := 0
		for _, v := range proposals {
			if count >= 2 {
				break
			}
			src, ok := srcMap[v.SourceID]
			ip, valid := personMap[v.PersonID]
			if !ok || !valid || !personEligible(ip, src, v.Channel) || start.Sub(time.UnixMilli(b.Ideas.Seen[ip.ID])) < 14*24*time.Hour || b.Ideas.Seen[relKey(ip.ID, src.URL)] > 0 {
				continue
			}
			if p.Allow && (slots+count >= b.reviewLimit() || b.shareTaken(src, start) || b.engagementTaken(ip.contact, start)) {
				continue
			}
			if !b.addShare(s, ip, src, v, "", start) {
				continue
			}
			count++
		}
		b.Ideas.Last = start.UnixMilli()
		b.Ideas.Info = fmt.Sprintf("%d new cards from %d sources and %d contacts. Each needs approval.", count, len(brief.Sources), len(brief.People))
		if count == 0 {
			b.Ideas.Info = "No fresh match. Try another source or person. Recently suggested contacts rest for 14 days."
		}
		b.log(start, "Ideas checked", b.Ideas.Info, "")
		return nil
	})
}

// Keep channel binding, validation and cooldowns identical for explicit and
// automatic proposals. The model never supplies a recipient address or URL.
func (b *Board) addShare(s *State, ip ideaPerson, src ideaSource, v editor.Idea, exchange string, now time.Time) bool {
	cfg, live := s.Settings, s.Live
	bind := &ideaBinding{PersonID: ip.ID, Name: ip.Name, SourceID: src.ID, URL: src.URL, Fingerprint: src.fingerprint(), Channel: src.Channel, Scenario: clip(v.Scenario, 150), Exchange: exchange}
	c := Card{Kind: v.Channel, Idea: bind, Source: "Ideas · " + src.Channel, Title: strings.TrimSpace(v.Subject), Reason: clip(v.Reason, 350), Body: strings.TrimSpace(v.Body) + "\n\n" + src.URL, Target: clip(src.Title+"\n"+src.Text, 750)}
	if c.Kind == "email" {
		c.Account, c.Name, c.URL = cfg.Email, ip.contact.Email, src.URL
		if !live {
			c.Account = "demo@example.test"
		} else if !s.Settings.Gmail.CanSend {
			return false
		}
	} else if c.Kind == "message" {
		c.Account, c.Name, c.Profile, c.URL = cfg.Account, ip.Name, ip.contact.Profile, ip.contact.Profile
		c.Title = "Share with " + ip.Name
		if !live {
			c.Account = "Demo profile"
		} else if !s.Settings.Write {
			return false
		}
	} else {
		return false
	}
	if c.validate() != nil || b.allowedIdea(c, now) != nil || b.add(c, now) != nil {
		return false
	}

	if b.Ideas.Seen == nil {
		b.Ideas.Seen = map[string]int64{}
	}
	for k, stamp := range b.Ideas.Seen {
		if stamp < now.Add(-60*24*time.Hour).UnixMilli() {
			delete(b.Ideas.Seen, k)
		}
	}
	b.Ideas.Seen[ip.ID] = now.UnixMilli()
	b.Ideas.Seen[relKey(ip.ID, src.URL)] = now.UnixMilli()
	return true
}

func localIdeas(brief editor.IdeaBrief, sources map[string]ideaSource, people map[string]ideaPerson) []editor.Idea {
	var result []editor.Idea
	used := map[string]bool{}
	for _, src := range brief.Sources {
		terms := topicFeatures(src.Title + " " + src.Text)
		var keys []string
		for name, known := range terms {
			if known {
				keys = append(keys, name)
			}
		}
		sort.Strings(keys)
		for _, ip := range brief.People {
			if used[ip.ID] || len(ip.Channels) == 0 || !personEligible(people[ip.ID], sources[src.ID], ip.Channels[0]) {
				continue
			}
			interests := topicFeatures(ip.Context)
			var subject string
			for _, k := range keys {
				if _, ok := interests[k]; ok {
					subject = k
					break
				}
			}
			if subject == "" {
				continue
			}
			name := strings.Fields(ip.Name)
			if len(name) == 0 {
				continue
			}
			body := "Hi " + name[0] + ",\n\nThis caught my eye because of your work around " + strings.ToLower(subject) + ". My first question is what would change once someone tried it under real constraints. Where do you think the argument holds up, and what would you challenge?"
			result = append(result, editor.Idea{PersonID: ip.ID, SourceID: src.ID, Channel: ip.Channels[0], Subject: "Your take on " + subject + "?", Body: body, Reason: "Both this source and " + ip.Name + "’s saved context mention " + subject + ".", Scenario: "Ask for a second opinion"})
			used[ip.ID] = true
			break
		}
		if len(result) == 2 {
			break
		}
	}
	return result
}
func (a *Engine) findIdeas(ctx context.Context, p Params) error {
	a.mu.Lock()
	cfg := a.st.Settings
	var planner ideaPlanner
	if a.st.Live && cfg.hasWriter() {
		planner = a.writer(cfg)
	}
	a.mu.Unlock()
	return a.planIdeas(ctx, p, planner)
}
