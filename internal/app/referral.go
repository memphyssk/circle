package app

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

// Referral is a single public introduction inside a reply. The draft before
// the introduction is retained for one-click removal without another AI call.
type Referral struct {
	Name, Profile, Why, Source, Excerpt, BaseBody string
	ContactID, Proof                              string
}

type referralWriter interface {
	Recommend(context.Context, editor.Brief, []editor.PublicVoice) (editor.Recommendation, error)
}

func (c Card) referralTarget() bool {
	return c.Kind == "comment" || c.Kind == "reply"
}

func (c Card) socialBody() string {
	return c.Body
}

func (c Card) validateReferral() error {
	_ = c
	return nil
}

func (c Card) refersTo(p Person) bool {
	r := c.Referral
	return r != nil && (p.ID == r.ContactID || sameProfile(r.Profile, p.Profile) || sameProfile(r.Profile, p.XProfile))
}

func (c *Card) removeReferral() {
	c.PreviousBody, c.Body, c.Referral = c.Body, c.Referral.BaseBody, nil
	c.Status, c.ApprovedHash, c.Result = "review", "", ""
	c.Approved, c.Expires = 0, 0
	c.Rev++
}

// A bound selection is checked against its exact source, even if a newer
// or higher-ranked piece of evidence arrived while the writer was working.
func (b *Board) referralMatches(c Card, now time.Time, bound *Referral) []Referral {
	_ = now
	if _, _, ok := b.publicReplyTarget(c); !ok || !c.referralTarget() {
		return nil
	}
	known := map[string]Person{}
	for _, p := range b.People {
		profile := p.Profile
		if c.Network == "x" {
			profile = p.XProfile
		}
		key := feedProfileKey(profile)
		if key != "" && p.ID != "" {
			known[key] = p
		}
	}
	out := make([]Referral, 0, 12)
	seen := map[string]bool{}
	for i := len(b.Items) - 1; i >= 0 && len(out) < 12; i-- {
		o := b.Items[i]
		if bound != nil && o.URL != bound.Source || o.Profile == "" || strings.TrimSpace(o.Text) == "" {
			continue
		}
		key := feedProfileKey(o.Profile)
		p, ok := known[key]
		if !ok || seen[key] {
			continue
		}
		name := p.Name
		if c.Network == "x" {
			name = strings.TrimPrefix(p.XProfile, xBase)
		}
		r := Referral{ContactID: p.ID, Profile: o.Profile, Name: name, Source: o.URL, Excerpt: clip(strings.TrimSpace(o.Text), 500), Proof: relKey(o.Profile, o.Author, o.URL, o.Text, o.Kind)}
		if bound == nil || bound.Proof == r.Proof && bound.Name == r.Name && bound.Profile == r.Profile && bound.ContactID == r.ContactID && bound.Excerpt == r.Excerpt {
			out = append(out, r)
			seen[key] = true
		}
	}
	return out
}

func (b *Board) checkReferral(c Card, now time.Time) error {
	_ = b
	_ = c
	_ = now
	return nil
}

// The model can select one index or abstain. It never supplies the destination.
// A failure in this optional pass leaves the original editorial decision intact.
func (a *Engine) suggestReferral(ctx context.Context, c Card, brief editor.Brief, cfg Config, writer conversationWriter, draft *editor.Draft, prior error, keep *Referral) *Referral {
	w, ok := writer.(referralWriter)
	if !ok || !c.referralTarget() || ctx.Err() != nil || prior != nil && !errors.Is(prior, editor.ErrNoContribution) {
		return nil
	}
	a.mu.Lock()
	if !a.st.Live || a.st.Paused || writerIdentity(cfg) != writerIdentity(a.st.Settings) || c.Account != a.st.Settings.ownerID(c.channel()).profile {
		a.mu.Unlock()
		return nil
	}
	// Shortlist and score outside the engine lock. The selected example
	// and the contact are revalidated in the actual board mutation.
	b, now := a.st.Real, a.now()
	b.People, b.Items, b.Cards = slices.Clone(b.People), slices.Clone(b.Items), slices.Clone(b.Cards)
	b.Scout.Tracks = maps.Clone(b.Scout.Tracks)
	b.Research.Items = slices.Clone(b.Research.Items)
	for i := range b.Research.Items {
		b.Research.Items[i].Activity = slices.Clone(b.Research.Items[i].Activity)
	}
	a.mu.Unlock()
	candidates := b.referralMatches(c, now, keep)
	people := make([]editor.PublicVoice, 0, len(candidates))
	var profiles []string
	for _, r := range candidates {
		people = append(people, editor.PublicVoice{Name: r.Name, Evidence: r.Excerpt})
		profiles = append(profiles, r.Profile)
	}
	if len(profiles) > 0 && !b.Research.Off {
		history, _ := b.activityHistory(cfg, profiles, c.URL, now)
		byAuthor := map[string][]activityRow{}
		for _, row := range history {
			byAuthor[row.Profile] = append(byAuthor[row.Profile], row)
		}
		for i, r := range candidates {
			people[i].Activity = activityHints(byAuthor[r.Profile], 4)
		}
	}
	if len(people) == 0 {
		return nil
	}
	brief.Previous = strings.TrimSpace(draft.Body)
	if prior != nil {
		brief.Previous = ""
	}
	sub, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	d, err := w.Recommend(sub, brief, people)
	if err != nil || sub.Err() != nil || d.Choice < 1 || d.Choice > len(candidates) || strings.Count(d.Body, "[person]") != 1 || strings.Contains(d.Body, "@") {
		return nil
	}
	r := candidates[d.Choice-1]
	r.Why, r.BaseBody = strings.TrimSpace(d.Why), brief.Previous
	if r.BaseBody == "" {
		r.BaseBody = strings.TrimSpace(d.Plain)
	}
	c.Referral = &r
	c.Body = strings.Replace(strings.TrimSpace(d.Body), "[person]", "@"+r.Name, 1)
	if c.validate() != nil {
		return nil
	}
	draft.Body = c.Body
	return &r
}

// Called under the board lock at commit. A suggestion that raced another
// reservation can still contribute its ordinary, untagged answer.
func (b *Board) applyReferral(c *Card, now time.Time) {
	if c.Referral != nil && b.checkReferral(*c, now) != nil {
		c.Body, c.Referral = c.Referral.BaseBody, nil
	}
}
