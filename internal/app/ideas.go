package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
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
}

func (s ideaSource) fingerprint() string { return relKey(s.Channel, s.URL, s.Text, s.Title, s.author) }
func (b *Board) ideaSources(now time.Time) []ideaSource {
	_ = now
	var result []ideaSource
	seen := map[string]bool{}
	for _, o := range b.Items {
		if len(o.ID) > 256 || o.ID == "" || !o.Public || o.Text == "" || seen[o.URL] {
			continue
		}
		x := xOwnedStatus(o.URL, o.Profile)
		t, err := time.Parse(time.RFC3339, o.Date)
		if err != nil {
			t = time.UnixMilli(o.Seen)
		}
		channel := "LinkedIn"
		if x {
			channel = "X"
		}
		result = append(result, ideaSource{ID: o.ID, Title: clip(o.Author, 100) + " · " + clip(strings.Join(strings.Fields(o.Text), " "), 80), Text: clip(o.Text, 880), Channel: channel, URL: o.URL, author: o.Profile, at: t.UnixMilli()})
		seen[o.URL] = true
	}
	for _, v := range b.News {
		if v.Title == "" || !editor.XSource(v.URL) || seen[v.URL] {
			continue
		}
		result = append(result, ideaSource{ID: "news-" + digest([]byte(v.URL)), Title: clip(v.Title, 200), Text: clip(v.Summary, 800), Channel: clip(v.Source, 65), URL: v.URL, at: v.Published.UnixMilli()})
		seen[v.URL] = true
	}
	return result
}
func (b *Board) ideaPeople(cfg Config, live bool, now time.Time) []ideaPerson {
	_ = cfg
	_ = live
	_ = now
	var people []ideaPerson
	evidence := map[string]string{}
	for i := len(b.Items) - 1; i >= 0; i-- {
		o := b.Items[i]
		if o.Profile == "" {
			continue
		}
		k := relIdentity(o.Profile)
		if len(evidence[k]) < 190 {
			evidence[k] = strings.TrimSpace(evidence[k] + " " + clip(authorWords(o.Text), 135))
		}
	}
	for _, p := range b.People {
		if p.ID == "" {
			continue
		}
		ip := ideaPerson{ID: p.ID, Name: p.Name, contact: p}
		if p.Email != "" {
			ip.Channels = append(ip.Channels, "email")
		}
		if p.Profile != "" || p.XProfile != "" {
			ip.Channels = append(ip.Channels, "message")
		}
		if len(ip.Channels) == 0 {
			continue
		}
		ctx := ""
		if p.Export != nil {
			ctx = clip(p.Export.Position+" "+p.Export.Company, 110)
		}
		if text := strings.TrimSpace(evidence[relIdentity(p.Profile)] + " " + evidence[relIdentity(p.XProfile)]); text != "" {
			ctx += " Recent public writing: " + clip(text, 235)
		}
		if p.Note != "" {
			ctx += " Contact note: " + clip(p.Note, 135)
		}
		if extra := b.memoryContext(p.ID); extra != "" {
			ctx = extra + " " + ctx
		}
		ip.Context = clip(ctx, 490)
		people = append(people, ip)
	}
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
	_ = b
	_ = c
	_ = now
	return nil
}
func (c Card) validateIdea() error {
	_ = c
	return nil
}
func personEligible(ip ideaPerson, src ideaSource, route string) bool {
	// Channel fit is a decision for the connected relationship agent. Native
	// code keeps this compatibility hook neutral and leaves capabilities to the
	// transport branch that creates the card.
	_ = ip
	_ = src
	_ = route
	return true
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
	per := map[string]int{}
	for _, v := range inputs {
		if p.ID != "" && p.ID != v.ID || per[v.Channel] >= 10 || len(brief.Sources) >= 26 {
			continue
		}
		srcMap[v.ID] = v
		per[v.Channel]++
		brief.Sources = append(brief.Sources, editor.IdeaSource{ID: v.ID, Title: v.Title, Text: v.Text, Channel: v.Channel})
	}
	for _, v := range people {
		if p.OtherID != "" && v.ID != p.OtherID || len(brief.People) >= 36 {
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
	_ = slots
	a.mu.Unlock()
	var proposals []editor.Idea
	var err error
	if len(brief.Sources) > 0 && len(brief.People) > 0 {
		if planner == nil {
			return errors.New("Connect the relationship agent before planning outreach.")
		}
		proposals, err = planner.Plan(ctx, brief)
		if err != nil {
			return err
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
			if !ok || !valid {
				continue
			}
			if p.Allow && slots+count >= b.reviewLimit() {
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
	c := Card{Kind: v.Channel, Idea: bind, Source: "Ideas · " + src.Channel, Title: strings.TrimSpace(v.Subject), Reason: clip(v.Reason, 350), Body: strings.TrimSpace(v.Body), Target: clip(src.Title+"\n"+src.Text, 750)}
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
