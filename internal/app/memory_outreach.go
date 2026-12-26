package app

import (
	"sort"
	"strings"
	"time"
)

type memoryBinding struct {
	PersonID, EntryID, Name, Label, Date string
	Rev                                  int
}

func memoryRoutes(p Person, cfg Config, live bool) []string {
	_ = cfg
	_ = live
	var routes []string
	if p.Email != "" {
		routes = append(routes, "email")
	}
	if p.Profile != "" || p.XProfile != "" {
		routes = append(routes, "message")
	}
	if len(routes) == 0 {
		routes = append(routes, "message")
	}
	return routes
}
func (c Card) validateMemory() error {
	_ = c
	return nil
}
func (b *Board) allowedMemory(c Card, now time.Time) error {
	_ = b
	_ = c
	_ = now
	return nil
}

// Deliberately reduce free-form style notes to a small vocabulary. The
// private wording is not copied into outreach or the Ideas input.
func (b *Board) memoryStyle(person string) (short, formal bool, channel string) {
	var latest memoryFact
	for _, f := range b.Memory.Facts {
		if f.Person == person && f.Kind == "style" && !f.Done && (f.Updated > latest.Updated || f.Updated == latest.Updated && f.ID > latest.ID) {
			latest = f
		}
	}
	text := strings.ToLower(latest.Text)
	short = strings.Contains(text, "short") || strings.Contains(text, "brief") || strings.Contains(text, "concise")
	formal = strings.Contains(text, "formal") && !strings.Contains(text, "informal")
	if strings.Contains(text, "linkedin") {
		channel = "message"
	} else if strings.Contains(text, "email") || strings.Contains(text, "e-mail") {
		channel = "email"
	}
	return
}
func (b *Board) memoryContext(personID string) string {
	if len(b.Memory.Facts) == 0 {
		return ""
	}
	has := false
	for _, f := range b.Memory.Facts {
		if f.Person == personID && (f.Kind == "interest" || f.Kind == "style") {
			has = true
			break
		}
	}
	if !has {
		return ""
	}
	if i := b.contactIndex(personID); i < 0 {
		return ""
	}
	var context []string
	short, formal, route := b.memoryStyle(personID)
	if short {
		context = append(context, "Short messages")
	}
	if formal {
		context = append(context, "Formal tone")
	}
	if route == "email" {
		context = append(context, "Prefers email")
	} else if route == "message" {
		context = append(context, "Prefers LinkedIn")
	}
	var interests []string
	for _, f := range b.Memory.Facts {
		if f.Person == personID && f.Kind == "interest" && !f.Done && f.Topic != "" {
			interests = append(interests, f.Topic)
		}
	}
	sort.Strings(interests)
	for _, topic := range interests[:min(3, len(interests))] {
		context = append(context, "Interest: "+topic)
	}
	return strings.Join(context, ". ")
}
func (b *Board) memoryDraft(f memoryFact, p Person, route string, s *State, now time.Time) (string, error) {
	_ = s
	short, formal, _ := b.memoryStyle(p.ID)
	name := strings.Fields(p.Name)
	if len(name) == 0 {
		name = []string{"there"}
	}
	greeting := "Hi " + name[0] + ","
	if formal {
		greeting = "Hello " + p.Name + ","
	}
	topic := func(fallback string) string {
		if f.Topic != "" {
			return f.Topic
		}
		return fallback
	}
	title := "Checking in"
	body := "How have things been going for you lately?"
	extra := "I’d love to hear what you’re working on now."
	switch f.Kind {
	case "thanks":
		title = "Thank you"
		body = "Thank you for " + topic("your help") + "."
		extra = "I appreciate the time you took to help me think it through."
	case "win":
		title = "Congratulations"
		body = "Congratulations on " + topic("the recent milestone") + "!"
		extra = "What part of getting there are you proudest of?"
	case "birthday":
		title = "Happy birthday"
		body = "Happy birthday! I hope you have a wonderful day."
		if f.next(now) > day(now) {
			body = "Your birthday is coming up. I hope you have a lovely celebration."
		}
		if f.next(now) != "" && f.next(now) < day(now) {
			body = "Happy belated birthday! I hope you had a lovely day."
		}
		extra = "I hope the year ahead brings you plenty of time for " + topic("the things you enjoy") + "."
	case "anniversary":
		title = "A milestone worth celebrating"
		body = "I’ve been thinking about " + topic("this milestone") + " and wanted to wish you well."
		extra = "What’s changed most for you over the past year?"
	case "challenge":
		body = "Would it help to talk through " + topic("the challenge you mentioned") + " together?"
		extra = "I’d be glad to listen or offer a second opinion."
	case "interest", "advice":
		title = "Can I get your perspective?"
		body = "What would you want someone getting started with " + topic("your area of work") + " to understand first?"
		extra = "I’d value your perspective."
	case "launch":
		title = "How is the launch going?"
		body = "How are things going with " + topic("the launch") + "?"
		extra = "I’d be happy to try it out and share feedback if that would be useful."
	case "ambition":
		body = "How are you getting on with " + topic("the goal you mentioned") + "?"
		extra = "If there’s a way I can help with the next step, I’d like to hear about it."
	case "commitment":
		title = "A quick follow-up"
		body = "Could we pick up where we left off on " + topic("our next steps") + "?"
		extra = "I want to make sure I’m following up in the most useful way."
	case "style":
		body = "Is this still the easiest way for us to stay in touch?"
		extra = "I’m happy to use another channel if that works better."
	case "history", "reconnect":
		title = "Catching up"
		body = "I was thinking about " + topic("our last conversation") + ". How have you been?"
		extra = "Would you have time for a quick catch-up soon?"
	}
	if !short {
		body += " " + extra
	}
	m := &memoryBinding{PersonID: p.ID, EntryID: f.ID, Name: p.Name, Label: memoryLabel(f.Kind), Date: f.next(now), Rev: f.Rev}
	c := Card{Kind: route, Memory: m, Source: "Memory", Body: greeting + "\n\n" + body, Title: title, Reason: "You saved a memory for " + p.Name + ".", Target: "Private check-in · " + p.Name}
	if route == "email" {
		c.Account, c.Name = s.Settings.Email, p.Email
		if !s.Live {
			c.Account = "demo@example.test"
		}
	} else {
		c.Name, c.Profile, c.URL, c.Account = p.Name, p.Profile, p.Profile, s.Settings.Account
		c.Title = "Message " + p.Name
		if !s.Live {
			c.Account = "Demo profile"
		}
		if err := b.socialCheck(c); err != nil {
			return "", err
		}
	}
	if err := c.validate(); err != nil {
		return "", err
	}
	if err := b.allowedMemory(c, now); err != nil {
		return "", err
	}
	if err := b.add(c, now); err != nil {
		return "", err
	}
	return b.Cards[len(b.Cards)-1].ID, nil
}
