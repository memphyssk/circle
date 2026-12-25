package app

import (
	"context"
	"errors"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf16"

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
	if c.EvidenceID == "" || c.Profile == "" || c.Account == "" || c.Profile != c.URL || sameProfile(c.Profile, c.Account) ||
		c.Name == "" || c.Name != strings.TrimSpace(c.Name) || c.Target == "" || c.Target != strings.TrimSpace(c.Target) ||
		c.Comment != "" || c.Alt != "" || len(c.Image) > 0 || c.MentionURL != "" || c.MentionName != "" || c.MentionQuestion != "" ||
		c.Mail != nil || c.Publish != nil || len(c.Thread) > 0 {
		return ErrStale
	}
	if c.Kind == "follow" {
		if c.Network != "x" || c.Body != "Follow" || normalizeXProfile(c.Account) != c.Account || normalizeXProfile(c.Profile) != c.Profile {
			return ErrStale
		}
		return nil
	}
	if c.Network != "" || !verifiedMemberURL(c.Account) || !verifiedMemberURL(c.Profile) || c.Kind == "connect" && c.Body != "Connect" {
		return ErrStale
	}
	return validateSocialBody(c.Kind, c.Body)
}

func (b *Board) authorActionCheck(c Card) error {
	if c.validateAuthorAction() != nil || b.isMuted(c.Profile, "") {
		return ErrStale
	}
	for _, o := range b.Items {
		if o.ID != c.EvidenceID {
			continue
		}
		if o.Kind != "post" || !o.Public || o.Profile != c.Profile || o.Author != c.Name || strings.TrimSpace(o.Text) != c.Target ||
			c.Scout != nil && c.Scout.URL != o.URL {
			return ErrStale
		}
		if c.Network == "x" && xOwnedStatus(o.URL, c.Profile) || c.Network == "" && postRE.MatchString(o.URL) && o.Degree != 1 {
			return nil
		}
		return ErrStale
	}
	return ErrStale
}

func sameCommentURL(a, b string) bool {
	aa, e := url.QueryUnescape(a)
	bb, f := url.QueryUnescape(b)
	return e == nil && f == nil && aa == bb
}

// Match Chromium's editor length units before requesting approval.
func validateSocialBody(kind, body string) error {
	n := len(utf16.Encode([]rune(body)))
	switch kind {
	case "invitation":
		if n == 0 || n > 200 {
			return errors.New("Include an invitation note of at most 200 characters.")
		}
	case "message":
		if n == 0 || n > 3000 {
			return errors.New("Include a message of at most 3,000 characters.")
		}
	case "reaction":
		switch body {
		case "Like", "Celebrate", "Support", "Love", "Insightful", "Funny":
			return nil
		}
		return errors.New("Select one of the six supported reactions.")
	case "reply":
		if n == 0 || n > 1250 || strings.Contains(body, "@") {
			return errors.New("Use a plain reply of up to 1,250 characters without @mentions.")
		}
	}
	return nil
}

func (b *Board) socialCheck(c Card) error {
	if c.authorAction() {
		return b.authorActionCheck(c)
	}
	if err := validateSocialBody(c.Kind, c.socialBody()); err != nil {
		return err
	}
	return b.socialEvidence(c)
}

func (b *Board) socialEvidence(c Card) error {
	if c.Profile == "" || mentionKey(c.Profile) == "" || sameProfile(c.Profile, c.Account) || strings.TrimSpace(c.Name) == "" || c.Name != strings.TrimSpace(c.Name) || b.isMuted(c.Profile, "") {
		return errors.New("This action needs a verified, unmuted LinkedIn recipient.")
	}
	if c.Kind == "message" || c.Kind == "invitation" {
		if c.Kind == "invitation" && c.URL != c.Profile {
			return ErrStale
		}
		if c.EvidenceID == "" {
			for _, p := range b.People {
				if p.Profile == c.Profile && p.Name == c.Name && c.URL == p.Profile && !p.Muted {
					return nil
				}
			}
			return errors.New("The saved contact has changed. Prepare a new card.")
		}
	}
	if c.Kind == "reply" && commentParent(c.URL) == "" {
		return errors.New("This reply has no unique original comment.")
	}
	if c.Kind == "reaction" && !postRE.MatchString(c.URL) {
		return ErrStale
	}
	var found, owned bool
	for _, o := range b.Items {
		if c.Kind == "reply" && o.Kind == "own" && o.Profile == c.Account && o.URL == commentParent(c.URL) {
			owned = true
		}
		if c.EvidenceID == "" || o.ID != c.EvidenceID {
			continue
		}
		if o.Profile != c.Profile || o.Author != c.Name || o.URL != c.URL || strings.TrimSpace(o.Text) != c.Target {
			return ErrStale
		}
		found = (c.Kind == "reply" && o.Kind == "comment") || (c.Kind == "reaction" && o.Kind == "post") || (c.Kind == "message" && (o.Kind == "notification" || o.Kind == "profile"))
	}
	if !found || c.Kind == "reply" && !owned {
		return errors.New("Original evidence unavailable. Refresh the source before continuing.")
	}
	return nil
}

// The UI supplies a saved record ID and chosen wording. The Mac obtains
// the destination and the evidence itself from the current board.
func (b *Board) socialDraft(p Params, account string, live bool, now time.Time) error {
	if live && !profileRE.MatchString(account) {
		return errors.New("Pair LinkedIn first so the card uses the right account.")
	}
	if !live {
		account = "Demo profile"
	}
	c := Card{Kind: p.Kind, Body: strings.TrimSpace(p.Body), Source: "LinkedIn", Account: account}
	switch p.Kind {
	case "invitation", "message":
		i := b.contactIndex(p.ID)
		if i < 0 {
			return ErrStale
		}
		target := b.People[i]
		if p.Profile != target.Profile || p.Name != target.Name {
			return ErrStale
		}
		c.Name, c.Profile, c.URL = target.Name, target.Profile, target.Profile
		c.Target = target.Profile
		if p.Kind == "invitation" {
			c.Title = "Connect with " + c.Name
			c.Reason = "LinkedIn invitation with a personal note."
		} else {
			c.Title = "Message " + c.Name
			c.Reason = "Private LinkedIn conversation."
		}
	case "reaction", "reply":
		for _, o := range b.Items {
			if o.ID != p.ID || o.URL != p.URL || o.Profile != p.Profile || o.Text != p.Summary {
				continue
			}
			c.Name, c.Profile, c.URL, c.Target, c.EvidenceID = o.Author, o.Profile, o.URL, strings.TrimSpace(o.Text), o.ID
			break
		}
		if c.EvidenceID == "" {
			return ErrStale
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
		if o.Kind != "post" || seen[o.URL] || !postRE.MatchString(o.URL) {
			continue
		}
		seen[o.URL] = true
		if !o.Public || strings.TrimSpace(o.Text) == "" || mentionKey(o.Profile) == "" || taken[mentionKey(o.Profile)] || b.isMuted(o.Profile, "") || sameProfile(account, o.Profile) {
			continue
		}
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
	valid := func() bool {
		return a.st.Live && !a.st.Paused && a.paired() && cfg.ownerID("") == a.st.Settings.ownerID("") && writerIdentity(cfg) == writerIdentity(a.st.Settings) && day(started) == day(a.now())
	}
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
