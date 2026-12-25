package app

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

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
	if c.Account == "" || c.Profile == "" || sameProfile(c.Account, c.Profile) || c.EvidenceID == "" || strings.TrimSpace(c.Target) == "" ||
		c.Mail != nil || c.Publish != nil || c.Scout != nil || c.Idea != nil || c.Amplify != nil || c.Campaign != nil || c.Memory != nil || c.Trip != nil ||
		c.Manual || c.FormatID != "" || c.MentionURL != "" || c.MentionName != "" || c.MentionQuestion != "" || c.Comment != "" || c.Alt != "" || len(c.Image)+len(c.Thread) > 0 {
		return false
	}
	if c.Network == "x" {
		return c.Kind == "comment" && normalizeXProfile(c.Account) == c.Account && xOwnedStatus(c.URL, c.Profile)
	}
	return c.Network == "" && verifiedMemberURL(c.Account) && verifiedMemberURL(c.Profile) &&
		(c.Kind == "comment" && postRE.MatchString(c.URL) || c.Kind == "reply" && commentParent(c.URL) != "")
}

// Keep the length of the reviewed text when applying the existing checks
// for links, other handles, language and editor size.
func (c Card) socialBody() string {
	if c.Referral != nil && exactMention(c.Body, c.Referral.Name) {
		return strings.Replace(c.Body, "@", "x", 1)
	}
	return c.Body
}

func (c Card) validateReferral() error {
	r := c.Referral
	if r == nil {
		return nil
	}
	if !c.referralTarget() || !exactMention(c.Body, r.Name) ||
		!editor.ValidPublishReferral(c.channel(), c.Kind, c.Account, c.Profile, c.Body, r.Name, r.Profile) ||
		r.ContactID == "" || r.Proof == "" || strings.TrimSpace(r.Why) == "" || utf8.RuneCountInString(r.Why) > 240 ||
		r.Excerpt == "" || utf8.RuneCountInString(r.Excerpt) > 500 || r.Source == c.URL ||
		c.Network == "x" && !xOwnedStatus(r.Source, r.Profile) ||
		c.Network == "" && ((!postRE.MatchString(r.Source) && commentParent(r.Source) == "") || len(utf16.Encode([]rune(c.Body))) > 1250) ||
		strings.Contains(r.BaseBody, "@") || strings.Contains(c.Body+r.BaseBody, "[person]") {
		return errors.New("Review the recommended person and their public example, or remove the recommendation.")
	}
	c.Body, c.Referral = r.BaseBody, nil
	return c.validate()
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

func (c Card) reservesMention() bool {
	switch c.Status {
	case "review", "approved", "retrying", "sending", "linking", "unknown":
		return true
	case "partial":
		return c.Permalink == ""
	}
	return false
}

// A contact can have both identities. An active invitation on either site
// reserves that person, including a delivery whose outcome is still uncertain.
func (b *Board) tagReservations(c Card) map[string]bool {
	blocked := map[string]bool{}
	for _, other := range b.Cards {
		if c.ID != "" && other.ID == c.ID || !other.reservesMention() {
			continue
		}
		if r := other.Referral; r != nil {
			blocked[feedProfileKey(r.Profile)] = true
			blocked["contact/"+r.ContactID] = true
		}
		if other.MentionURL != "" {
			blocked[feedProfileKey(other.MentionURL)] = true
		}
	}
	return blocked
}

func tagReserved(blocked map[string]bool, p Person) bool {
	return blocked["contact/"+p.ID] || blocked[feedProfileKey(p.Profile)] || blocked[feedProfileKey(p.XProfile)]
}

// Rank authored evidence to fit the model's context. A related phrase or
// technology improves retrieval, but the writer judges the need and fit.
// No request keywords, title-only endorsements or private contact notes.
func referralFeatures(text string) map[string]bool {
	features := topicFeatures(text)
	for _, token := range topicWord.FindAllString(strings.ToLower(text), -1) {
		word := strings.TrimPrefix(token, "#")
		if termCandidate(word) {
			features[word] = false
		}
	}
	return features
}

type referralMatch struct {
	person Referral
	score  int
	when   time.Time
}

// A bound selection is checked against its exact source, even if a newer
// or higher-ranked piece of evidence arrived while the writer was working.
func (b *Board) referralMatches(c Card, now time.Time, bound *Referral) []Referral {
	if _, _, ok := b.publicReplyTarget(c); !ok || !c.referralTarget() {
		return nil
	}
	thread := func(url string) string {
		if parent := commentParent(url); parent != "" {
			return parent
		}
		return url
	}
	root := thread(c.URL)
	public := map[string]bool{}
	participating := map[string]bool{}
	for _, o := range b.Items {
		if o.Kind == "post" || o.Kind == "own" {
			public[o.URL] = o.Public
		}
		if o.Kind == "comment" && commentParent(o.URL) == root {
			participating[feedProfileKey(o.Profile)] = true
		}
	}
	// An approval checks one saved identity. Avoid rebuilding the full
	// relationship graph for every browser step.
	view := *b
	if bound != nil {
		view.People = nil
		for _, p := range b.People {
			if p.ID == bound.ContactID || sameProfile(bound.Profile, p.Profile) || sameProfile(bound.Profile, p.XProfile) {
				view.People = append(view.People, p)
			}
		}
	}
	links := view.feedRelationships()
	blocked := b.tagReservations(c)
	known := map[string]Person{}
	seen := map[string]bool{}
	request := strings.ToLower(c.Target)
	for _, p := range view.People {
		profile := p.Profile
		if c.Network == "x" {
			profile = p.XProfile
		}
		key := feedProfileKey(profile)
		if key == "" || bound != nil && key != feedProfileKey(bound.Profile) {
			continue
		}
		if seen[key] {
			delete(known, key)
			continue
		}
		seen[key] = true
		link := links[key]
		if link == nil || link.self || link.skip || link.muted || !link.connected && !link.star || p.ID == "" ||
			sameProfile(profile, c.Account) || sameProfile(profile, c.Profile) || participating[key] ||
			p.LastTag > now.Add(-tagInterval).UnixMilli() || tagReserved(blocked, p) {
			continue
		}
		if c.Network == "x" {
			if normalizeXProfile(profile) != profile || strings.Contains(request, "@"+strings.TrimPrefix(profile, xBase)) {
				continue
			}
		} else if !verifiedMemberURL(profile) || p.Name == "" || strings.TrimSpace(p.Name) != p.Name || strings.EqualFold(p.Name, "LinkedIn Member") ||
			strings.EqualFold(p.Name, "unknown") || strings.ContainsAny(p.Name, "@\r\n") || utf8.RuneCountInString(p.Name) > 160 {
			continue
		}
		known[key] = p
	}
	if len(known) == 0 {
		return nil
	}
	wanted := referralFeatures(authorWords(c.Target))
	best := map[string]referralMatch{}
	handled := map[string]bool{}
	consider := func(o Observation) {
		if bound != nil && o.URL != bound.Source {
			return
		}
		id := activityID(o.URL)
		if handled[id] {
			return
		}
		handled[id] = true
		if thread(o.URL) == root || o.Profile == "" {
			return
		}
		when := activityDate(o.Date)
		if when.IsZero() || when.After(now) || now.Sub(when) >= topicWindow {
			return
		}
		key := feedProfileKey(o.Profile)
		p, ok := known[key]
		if !ok {
			return
		}
		name := p.Name
		if c.Network == "x" {
			if !o.Public || p.XProfile != o.Profile || o.Kind != "post" && o.Kind != "notification" || !xOwnedStatus(o.URL, p.XProfile) {
				return
			}
			name = strings.TrimPrefix(p.XProfile, xBase)
		} else {
			parent := commentParent(o.URL)
			visible, exists := public[parent]
			isComment := o.Kind == "comment" && parent != "" && (visible || !exists && o.Public)
			if p.Profile != o.Profile || p.Name != o.Author || !(isComment || o.Kind == "post" && o.Public && postRE.MatchString(o.URL)) {
				return
			}
		}
		text := clip(strings.Join(strings.Fields(authorWords(o.Text)), " "), 500)
		if text == "" {
			return
		}
		r := Referral{ContactID: p.ID, Profile: o.Profile, Name: name, Source: o.URL, Excerpt: text, Proof: relKey(o.Profile, o.Author, o.URL, o.Text, o.Kind)}
		if bound != nil {
			if bound.Proof == r.Proof && bound.Name == r.Name && bound.Profile == r.Profile && bound.ContactID == r.ContactID && bound.Excerpt == text {
				best[key] = referralMatch{person: r}
			}
			return
		}
		score := 0
		for token := range referralFeatures(text) {
			if _, found := wanted[token]; found {
				score++
			}
		}
		if prev, ok := best[key]; !ok || score > prev.score || score == prev.score && when.After(prev.when) {
			best[key] = referralMatch{r, score, when}
		}
	}
	for i := len(b.Items) - 1; i >= 0; i-- {
		consider(b.Items[i])
	}
	if c.Network == "" {
		for _, o := range b.tagReplies(c.Account, now) {
			consider(o)
		}
	}
	rows := make([]referralMatch, 0, len(best))
	for _, v := range best {
		rows = append(rows, v)
	}
	sort.Slice(rows, func(i, j int) bool {
		a, z := rows[i], rows[j]
		if a.score != z.score {
			return a.score > z.score
		}
		if !a.when.Equal(z.when) {
			return a.when.After(z.when)
		}
		return a.person.Profile < z.person.Profile
	})
	out := make([]Referral, 0, min(12, len(rows)))
	for _, v := range rows[:cap(out)] {
		out = append(out, v.person)
	}
	return out
}

func (b *Board) checkReferral(c Card, now time.Time) error {
	if c.Referral == nil {
		return nil
	}
	if c.validateReferral() != nil || len(b.referralMatches(c, now, c.Referral)) != 1 {
		return errors.New("The recommended person or their public example changed. Remove the recommendation or prepare a fresh reply.")
	}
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
