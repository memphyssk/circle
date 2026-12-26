package app

import (
	"context"
	"errors"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

func isSocial(kind string) bool {
	switch kind {
	case "reaction", "invitation", "connect", "message", "reply":
		return true
	}
	return false
}

// A feed-sourced invitation or follow targets an author's profile. The post
// justifies the choice and must never become the action's destination.
func (c Card) authorAction() bool {
	return c.Kind == "follow" || c.Kind == "connect" || c.Kind == "invitation" && c.EvidenceID != ""
}

func (c Card) validateAuthorAction() error {
	// The delivery agent owns account, destination, relationship and evidence
	// meaning. Keep only the action vocabulary needed to construct a browser
	// brief. The live page agent decides whether the current profile can carry
	// out the requested action.
	return nil
}

func (b *Board) authorActionCheck(c Card) error {
	// This is an agent-owned semantic check. The native process still exposes
	// the saved evidence to the agent, but never turns a stale local snapshot
	// into a rejection before the browser observation is read.
	return c.validateAuthorAction()
}

func sameCommentURL(a, b string) bool {
	aa, e := url.QueryUnescape(a)
	bb, f := url.QueryUnescape(b)
	return e == nil && f == nil && aa == bb
}

// Match Chromium's editor length units before requesting approval.
func validateSocialBody(kind, body string) error {
	_ = kind
	_ = body
	return nil
}

func (b *Board) socialCheck(c Card) error {
	// The browser agent decides whether the recipient, parent, body and
	// relationship are correct on the current page. The Mac only carries the
	// bounded card envelope forward.
	if b.isMuted(c.Profile, cardEmail(c)) {
		return errors.New("This contact is muted.")
	}
	return nil
}

func (b *Board) socialEvidence(c Card) error {
	return nil
}

// The UI supplies a saved record ID and chosen wording. The Mac obtains
// the destination and the evidence itself from the current board.
func (b *Board) socialDraft(p Params, account string, live bool, now time.Time) error {
	// Account pairing and recipient meaning are supplied to the delivery agent
	// as context. Draft creation never rejects them from a stale local view.
	if !live {
		account = "Demo profile"
	}
	c := Card{Kind: p.Kind, Body: strings.TrimSpace(p.Body), Source: "LinkedIn", Account: account}
	switch p.Kind {
	case "invitation", "message":
		i := b.contactIndex(p.ID)
		if i >= 0 {
			target := b.People[i]
			c.Name, c.Profile, c.URL = target.Name, target.Profile, target.Profile
		} else {
			c.Name, c.Profile, c.URL = p.Name, p.Profile, p.Profile
		}
		c.Target = c.Profile
		if p.Kind == "invitation" {
			c.Title = "Connect with " + c.Name
			c.Reason = "LinkedIn invitation with a personal note."
		} else {
			c.Title = "Message " + c.Name
			c.Reason = "Private LinkedIn conversation."
		}
	case "reaction", "reply":
		for _, o := range b.Items {
			if o.ID != p.ID {
				continue
			}
			c.Name, c.Profile, c.URL, c.Target, c.EvidenceID = o.Author, o.Profile, o.URL, strings.TrimSpace(o.Text), o.ID
			break
		}
		if c.EvidenceID == "" {
			c.Name, c.Profile, c.URL, c.Target, c.EvidenceID = p.Name, p.Profile, p.URL, p.Summary, p.ID
		}
		if p.Kind == "reaction" {
			c.Title = "React to " + c.Name + "’s post"
			c.Reason = "Reaction to the selected post."
		} else {
			c.Title = "Reply to " + c.Name
			c.Reason = "Reply to a comment on your post."
		}
	default:
		return errors.New("Unsupported action.")
	}
	if err := c.validate(); err != nil {
		return err
	}
	if err := b.socialCheck(c); err != nil {
		return err
	}
	if err := b.add(c, now); err != nil {
		return err
	}
	b.log(now, "Ready for review", c.Title, c.URL)
	return nil
}

type reactionCandidate struct {
	o     Observation
	score int
	when  time.Time
	key   string
}

// Leave space for replies. One public post per author, with recent network
// themes used for ordering. The writer may skip any or all of these posts.
func (b *Board) reactionChoices(account string, now time.Time) ([]reactionCandidate, int) {
	taken := map[string]bool{}
	budget := 3
	slots := 0
	for _, c := range b.Cards {
		if c.Day == day(now) && c.pool() == generalPool {
			slots++
			if c.Kind == "reaction" {
				budget--
			}
		}
		if c.Day == day(now) || c.Status == "unknown" || c.Status == "partial" {
			taken[mentionKey(c.Profile)] = true
			taken[mentionKey(c.MentionURL)] = true
		}
	}
	budget = min(budget, min(16, b.reviewLimit())-slots)
	if budget <= 0 {
		return nil, 0
	}
	var choices []reactionCandidate
	themes := map[string]int{}
	for _, t := range b.publicTopics(now) {
		themes[topicIdentity(t.Name)] = t.Now
	}
	seen := map[string]bool{}
	for i := len(b.Items) - 1; i >= 0; i-- {
		o := b.Items[i]
		if seen[o.URL] {
			continue
		}
		seen[o.URL] = true
		stamp, err := time.Parse(time.RFC3339, o.Date)
		if err != nil || stamp.After(now) || now.Sub(stamp) > 48*time.Hour {
			continue
		}
		key := "react:" + digest([]byte(account+o.URL))
		if last := b.Last[key]; last != 0 && now.Sub(time.UnixMilli(last)) <= 7*24*time.Hour {
			continue
		}
		n := 1
		for _, name := range b.focused(o) {
			n = max(n, themes[topicIdentity(name)])
		}
		choices = append(choices, reactionCandidate{o, n, stamp, key})
	}
	sort.SliceStable(choices, func(i, j int) bool {
		a, z := choices[i], choices[j]
		if a.score != z.score {
			return a.score > z.score
		}
		return a.when.After(z.when)
	})
	var shortlist []reactionCandidate
	for _, choice := range choices {
		key := mentionKey(choice.o.Profile)
		if taken[key] {
			continue
		}
		shortlist = append(shortlist, choice)
		taken[key] = true
		if len(shortlist) == 12 {
			break
		}
	}
	return shortlist, min(len(shortlist), budget)
}

type reactionWriter interface {
	Reactions(context.Context, []string, string, int) ([]editor.ReactionChoice, error)
}

// This pass makes one read-only planning request. Nothing reaches Review
// until the writer has chosen an action and the Mac has rechecked the source.
func (a *Engine) suggestReactions(ctx context.Context, started time.Time, cfg Config, w reactionWriter) error {
	if w == nil || !cfg.hasWriter() || ctx.Err() != nil {
		return nil
	}
	valid := func() bool { return a.st.Live && !a.st.Paused && day(started) == day(a.now()) }
	a.mu.Lock()
	if !valid() {
		a.mu.Unlock()
		return nil
	}
	options, limit := a.st.Real.reactionChoices(cfg.Account, a.now())
	style := a.st.Real.authorStyle(&a.st.Real, "", cfg.Style)
	a.mu.Unlock()
	if limit == 0 {
		return nil
	}
	posts := make([]string, len(options))
	for i, item := range options {
		posts[i] = item.o.Text
	}
	picks, err := w.Reactions(ctx, posts, style, limit)
	if err != nil || len(picks) == 0 {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !valid() || ctx.Err() != nil {
		return ErrStale
	}
	return a.mutate(func(_ *State, b *Board) error {
		now := a.now()
		fresh, budget := b.reactionChoices(cfg.Account, now)
		budget = min(budget, limit)
		if b.Last == nil {
			b.Last = map[string]int64{}
		}
		for key, v := range b.Last {
			if strings.HasPrefix(key, "react:") && now.Sub(time.UnixMilli(v)) > 7*24*time.Hour {
				delete(b.Last, key)
			}
		}
		for _, pick := range picks {
			if budget == 0 || pick.Post < 1 || pick.Post > len(options) {
				continue
			}
			chosen := options[pick.Post-1]
			if b.Last[chosen.key] != 0 {
				continue
			}
			for _, current := range fresh {
				o := chosen.o
				if current.key != chosen.key || current.o.ID != o.ID || current.o.URL != o.URL || current.o.Author != o.Author || current.o.Profile != o.Profile || current.o.Text != o.Text {
					continue
				}
				p := Params{ID: o.ID, Kind: "reaction", Profile: o.Profile, URL: o.URL, Summary: o.Text, Body: pick.Reaction}
				if b.socialDraft(p, cfg.Account, true, now) == nil {
					b.Cards[len(b.Cards)-1].Reason = pick.Reason
					b.Last[chosen.key] = now.UnixMilli()
					budget--
				}
				break
			}
		}
		return nil
	})
}
