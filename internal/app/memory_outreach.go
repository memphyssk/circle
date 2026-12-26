package app

import (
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
	// Style, tone and channel preference are agent decisions. Native code
	// exposes the saved facts as quoted context instead of interpreting them.
	_ = b
	_ = person
	return
}
func (b *Board) memoryContext(personID string) string {
	if len(b.Memory.Facts) == 0 {
		return ""
	}
	has := false
	for _, f := range b.Memory.Facts {
		if f.Person == personID && !f.Done {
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
	for _, f := range b.Memory.Facts {
		if f.Person != personID || f.Done {
			continue
		}
		fact := strings.TrimSpace(f.Kind + " " + f.Text)
		if f.Topic != "" {
			fact += " Topic " + f.Topic
		}
		if fact != "" {
			context = append(context, clip(fact, 360))
		}
		if len(context) == 6 {
			break
		}
	}
	return strings.Join(context, ". ")
}
func (b *Board) memoryDraft(f memoryFact, p Person, route string, s *State, now time.Time) (string, error) {
	_ = s
	m := &memoryBinding{PersonID: p.ID, EntryID: f.ID, Name: p.Name, Label: memoryLabel(f.Kind), Date: f.next(now), Rev: f.Rev}
	// The memory is quoted context. The connected writer creates the message
	// after this card enters the normal personalization pass.
	target := strings.TrimSpace(f.Kind + " " + f.Text)
	if f.Topic != "" {
		target += " Topic " + f.Topic
	}
	c := Card{Kind: route, Memory: m, Source: "Memory", Title: "Memory outreach", Reason: "Saved memory context for the relationship agent.", Target: clip(target, 900)}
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
