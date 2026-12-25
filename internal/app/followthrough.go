package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

// Automatic preparation only. A declined card consumes the same space as an
// accepted one, and neither its person nor its story goes back into rotation.
func (b *Board) hasFollowThroughRoom(now time.Time) bool {
	return !b.Agent.Off && b.countDay(day(now)).general < b.reviewLimit()
}

func (b *Board) engagementTaken(p Person, now time.Time) bool {
	return slices.ContainsFunc(b.Cards, func(c Card) bool {
		return cardMatches(c, p) && (c.Day == day(now) || c.Status == "unknown" || c.Status == "partial" || c.Status == "sending" || c.Status == "linking")
	})
}

// Shares and multi-source campaigns can carry their links outside Card.URL.
// Compare the underlying public link even if two different channels found it.
func (b *Board) storyTaken(url string, now time.Time) bool {
	if url == "" {
		return false
	}
	key := adaptiveLink(url)
	matches := func(s string) bool { return key == adaptiveLink(s) }
	for _, c := range b.Cards {
		if c.Day != day(now) && c.Status != "unknown" && c.Status != "partial" {
			continue
		}
		if matches(c.URL) || c.Idea != nil && matches(c.Idea.URL) || slices.ContainsFunc(strings.Fields(c.Comment), matches) {
			return true
		}
	}
	return false
}

func (b *Board) shareTaken(src ideaSource, now time.Time) bool {
	key := relKey("ideas", src.ID, src.Title, "Find someone who would value this "+src.Channel+" discussion and draft a personal question.")
	mark := b.Hub.Marks[key]
	if mark.Hidden || mark.Until > now.UnixMilli() {
		return true
	}
	// X only publishes one of the two campaign links. The other still
	// contributed to today's post, so do not pitch it again privately.
	for _, c := range b.Cards {
		if c.Campaign != nil && c.Day == day(now) && slices.Contains(c.Campaign.Sources[:], src.fingerprint()) {
			return true
		}
	}
	return b.storyTaken(src.URL, now)
}

// A campaign competes for the same network slot as the routine's other
// originals. Reuse the ranked, unhidden previews and their evidence checks.
func (a *Engine) promoteCampaign(ctx context.Context, start time.Time) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, cfg, now := &a.st.Real, a.st.Settings, a.now()
	if ctx.Err() != nil || !a.st.Live || a.st.Paused || a.backup.restoring || day(start) != day(now) || a.deliveryNearLocked(now) || len(b.Hub.Campaigns) == 0 || !b.hasFollowThroughRoom(now) {
		return nil
	}
	used := map[string]int{}
	for _, c := range b.Cards {
		if c.Day == day(now) && c.Kind == "post" {
			if c.Campaign != nil {
				return nil
			}
			used[c.Network]++
		}
	}
	for _, item := range a.view()["Hub"].(hubState).Items {
		if item.Campaign == nil {
			continue
		}
		p := item.Campaign
		net, count, enabled := "", cfg.Posts, cfg.Write
		if p.Network == "X" {
			net, count, enabled = "x", cfg.XPosts, cfg.XWrite
		}
		if !enabled || used[net] >= min(4, count) || b.storyTaken(p.Sources[0].URL, now) || b.storyTaken(p.Sources[1].URL, now) {
			continue
		}
		at := b.suggestedNetworkTime(now, cfg, net, count)
		return a.mutate(func(s *State, b *Board) error {
			if err := b.queueCampaign(s, item.ID, now); err != nil {
				return err
			}
			b.Cards[len(b.Cards)-1].At = at
			return nil
		})
	}
	return nil
}

type followMatch struct {
	person ideaPerson
	source ideaSource
	event  relationEvent
	topic  string
}

// Use only the most recent direct interaction. If newer inbound mail or a
// comment arrives, the follow-up goes stale. A reply is then more useful.
func lastExchange(history []relationEvent) relationEvent {
	var latest relationEvent
	for _, e := range history {
		if e.Direction != "in" && e.Direction != "out" {
			continue
		}
		if e.At > latest.At || (e.At == latest.At && e.Direction == "in") {
			latest = e
		}
	}
	return latest
}

// A short answer can omit the topic. Use the original only if our verified
// reply points to a confirmed, observed public post on the same account.
func (b *Board) exchangeText(e relationEvent) string {
	parent := commentParent(e.URL)
	if parent == "" || e.Source != "LinkedIn" {
		return e.Text
	}
	post := impactID(parent)
	published := b.Impact.Posts[post]
	if published.Owner == "" || published.Published > e.At {
		return e.Text
	}
	for _, d := range b.Impact.Cards {
		if d.Status != "confirmed" || d.Kind != "post" || d.Network != "" || d.Post != post {
			continue
		}
		for _, o := range b.Items {
			if o.Kind == "own" && o.Public && o.URL == parent && impactID(o.Profile) == published.Owner {
				return e.Text + "\n" + clip(o.Text, 900)
			}
		}
		break
	}
	return e.Text
}

func (b *Board) exchangeCurrent(bind *ideaBinding, now time.Time) bool {
	e := lastExchange(b.relationEvents(now)[bind.PersonID])
	return e.ID != "" && e.Direction == "out" && relKey(e.ID, b.exchangeText(e)) == bind.Exchange && e.At >= now.Add(-7*24*time.Hour).UnixMilli()
}

// Resolve specific names, versions and events as well as a few-word technical
// phrase. The broad interest categories alone are never sufficient.
func conversationTopics(text string) []string {
	text = authorWords(text)
	topics := textTopics(text)
	for _, part := range breakClause.Split(strings.ToLower(text), -1) {
		terms := focusTokens(part)
		for i := 1; i < len(terms) && len(topics) < 30; i++ {
			if !termCandidate(terms[i-1]) || !termCandidate(terms[i]) {
				continue
			}
			phrase := terms[i-1] + " " + terms[i]
			if specificLabel(phrase) {
				topics = append(topics, phrase)
			}
		}
	}
	return topics
}

func (b *Board) conversationMatches(cfg Config, now time.Time) []followMatch {
	// These local entries are written only after confirmed delivery. Imports,
	// user notes and pending approvals alone cannot start a follow-up.
	confirmed := map[string]bool{}
	for _, e := range b.Relations.Entries {
		if e.Direction == "out" && (e.Source == "LinkedIn" || e.Source == "X" || e.Source == "Gmail") && e.At >= now.Add(-7*24*time.Hour).UnixMilli() && e.At <= now.Add(-18*time.Hour).UnixMilli() {
			confirmed[e.ID] = true
		}
	}
	if len(confirmed) == 0 {
		return nil
	}
	history := b.relationEvents(now)
	type anchor struct {
		person ideaPerson
		event  relationEvent
	}
	byTopic := map[string][]anchor{}
	for _, ip := range b.ideaPeople(cfg, true, now) {
		e := lastExchange(history[ip.ID])
		if !confirmed[e.ID] || e.Approx || ip.contact.LastTouch > e.At || b.engagementTaken(ip.contact, now) || b.Ideas.Seen[ip.ID] > now.Add(-14*24*time.Hour).UnixMilli() {
			continue
		}
		e.Text = b.exchangeText(e)
		for _, topic := range conversationTopics(e.Text) {
			k := topicIdentity(topic)
			byTopic[k] = append(byTopic[k], anchor{ip, e})
		}
	}
	if len(byTopic) == 0 {
		return nil
	}
	// Offer each person a first option before filling remaining space with
	// additional stories. Different phrases in one post still form one pair.
	var rounds [3][]followMatch
	counts := map[string]int{}
	seen := map[[2]string]bool{}
	sources := b.ideaSources(now)
	for _, src := range sources[:min(len(sources), 150)] {
		if src.at < now.Add(-48*time.Hour).UnixMilli() || b.shareTaken(src, now) || sameProfile(src.author, cfg.Account) || sameProfile(src.author, cfg.XAccount) {
			continue
		}
		text := src.Text
		if src.author == "" {
			text = src.Title + "\n" + text
		}
		for _, topic := range conversationTopics(text) {
			for _, a := range byTopic[topicIdentity(topic)] {
				if src.at <= a.event.At || src.URL == a.event.URL || strings.Contains(a.event.Text, src.URL) || !personEligible(a.person, src, a.person.Channels[0]) {
					continue
				}
				pair := [2]string{a.person.ID, src.ID}
				slot := counts[a.person.ID]
				if seen[pair] || slot >= len(rounds) || len(rounds[slot]) >= 24 || b.Ideas.Seen[relKey(a.person.ID, src.URL)] > 0 {
					continue
				}
				seen[pair] = true
				counts[a.person.ID]++
				rounds[slot] = append(rounds[slot], followMatch{a.person, src, a.event, topic})
			}
		}
		if len(rounds[0]) >= 24 {
			break
		}
	}
	out := slices.Concat(rounds[:]...)
	return out[:min(len(out), 24)]
}

type followupSelector interface {
	SelectFollowup(context.Context, []editor.FollowupOption) (int, error)
}

func followupOptions(matches []followMatch, now time.Time) []editor.FollowupOption {
	labels := map[string]int{}
	rows := make([]editor.FollowupOption, 0, len(matches))
	for _, m := range matches {
		id := m.person.ID
		if labels[id] == 0 {
			labels[id] = len(labels) + 1
		}
		// The topic is extracted from the public item. Do not forward the
		// earlier message, contact context, address, name or local ID.
		excerpt := m.source.Text
		if m.source.author == "" {
			excerpt = m.source.Title + " " + excerpt
		}
		rows = append(rows, editor.FollowupOption{
			Contact: labels[id], Starred: m.person.contact.Star, Topic: m.topic,
			Conversation: m.event.Source, HoursSinceConversation: int(now.Sub(time.UnixMilli(m.event.At)).Hours()),
			Source: m.source.Channel, PublicExcerpt: excerpt, HoursSinceSource: int(now.Sub(time.UnixMilli(m.source.at)).Hours()),
			Channels: slices.Clone(m.person.Channels),
		})
	}
	return rows
}

func (b *Board) followupCurrent(m followMatch, cfg Config, now time.Time) bool {
	for _, row := range b.conversationMatches(cfg, now) {
		old, p := m.person, row.person
		if row.source == m.source && row.event == m.event && row.topic == m.topic &&
			old.ID == p.ID && old.Name == p.Name && old.contact.Email == p.contact.Email &&
			old.contact.Profile == p.contact.Profile && old.contact.XProfile == p.contact.XProfile &&
			slices.Equal(old.Channels, p.Channels) {
			return true
		}
	}
	return false
}

func (a *Engine) followThrough(ctx context.Context, start time.Time) error {
	return errors.Join(a.continueConversation(ctx, start, nil), a.promoteCampaign(ctx, start))
}

func (a *Engine) continueConversation(ctx context.Context, start time.Time, writer ideaPlanner) error {
	a.mu.Lock()
	b, cfg, now := &a.st.Real, a.st.Settings, a.now()
	const key = "followThrough.attempt"
	ready := func(t time.Time) bool {
		return ctx.Err() == nil && a.st.Live && !a.st.Paused && !a.backup.restoring && day(start) == day(t) && !a.deliveryNearLocked(t) && b.hasFollowThroughRoom(t) && b.canPlanForOwner() && b.Mission.active("relationships")
	}
	if !ready(now) || day(time.UnixMilli(b.Last[key]).In(now.Location())) == day(now) || writer == nil && !cfg.hasWriter() {
		a.mu.Unlock()
		return nil
	}
	matches := b.conversationMatches(cfg, now)
	if len(matches) == 0 {
		a.mu.Unlock()
		return nil
	}
	if writer == nil {
		writer = a.writer(cfg)
	}
	// Persist the attempt before either model call. No automatic replay.
	if err := a.mutate(func(_ *State, b *Board) error { b.Last[key] = now.UnixMilli(); return nil }); err != nil {
		a.mu.Unlock()
		return err
	}
	mission, answers := b.Mission.Rev, b.Interview.Rev
	current := func(m followMatch, at time.Time) bool {
		c := a.st.Settings
		return ready(at) && writerIdentity(c) == writerIdentity(cfg) && c.Email == cfg.Email &&
			c.ownerID("") == cfg.ownerID("") && c.ownerID("x") == cfg.ownerID("x") &&
			b.Mission.Rev == mission && b.Interview.Rev == answers && b.Last[key] == now.UnixMilli() &&
			b.followupCurrent(m, c, at)
	}
	m := matches[0]
	if len(matches) > 1 {
		selector, ok := writer.(followupSelector)
		if !ok {
			a.mu.Unlock()
			return errors.New("The connected writer cannot compare follow-up options.")
		}
		a.trace("openai", "Relationship agent", "Daily brief", "Choosing a conversation and source", "start", fmt.Sprintf("%d options", len(matches)))
		a.mu.Unlock()
		call, cancel := context.WithTimeout(ctx, 45*time.Second)
		n, err := selector.SelectFollowup(call, followupOptions(matches, now))
		if err == nil {
			err = call.Err()
		}
		cancel()
		a.mu.Lock()
		if err != nil || n < 0 || n > len(matches) {
			a.trace("openai", "Relationship agent", "Daily brief", "Selection unavailable", "failed", "")
			a.mu.Unlock()
			if err == nil {
				err = ErrStale
			}
			return err
		}
		if n == 0 {
			a.trace("openai", "Relationship agent", "Daily brief", "No timely follow-up", "done", "")
			a.mu.Unlock()
			return nil
		}
		m = matches[n-1]
		if !current(m, a.now()) {
			a.mu.Unlock()
			return nil
		}
	}
	src, ip := m.source, m.person
	a.trace("openai", "Relationship agent", "Daily brief", "Choosing a private channel and angle", "start", "")
	// The model receives one candidate, one public source and only the matched
	// subject from the prior exchange. No mailbox, other people or notes.
	brief := editor.IdeaBrief{
		Goal:    "Choose the most natural available private channel for this specific follow-up. Find one genuinely new angle on the shared topic in the public item and a short question worth answering. Never quote a prior message, imply a private fact, or invent a position or promise. Return no idea if it would repeat the conversation or feel forced.",
		Style:   b.authorStyle(b, "", cfg.Style),
		Samples: strings.Split(b.Samples, "\n\n"),
		People:  []editor.IdeaPerson{{ID: ip.ID, Name: ip.Name, Context: "Recent conversation on " + m.event.Source + " about " + m.topic, Channels: slices.Clone(ip.Channels)}},
		Sources: []editor.IdeaSource{{ID: src.ID, Title: src.Title, Text: src.Text, Channel: src.Channel}},
	}
	a.mu.Unlock()
	proposals, err := writer.Plan(ctx, brief)
	if err != nil || len(proposals) == 0 {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	at := a.now()
	if !current(m, at) {
		return nil
	}
	proposal := proposals[0]
	if proposal.SourceID != src.ID || proposal.PersonID != ip.ID || !personEligible(ip, src, proposal.Channel) {
		return nil
	}
	proposal.Reason = "Your " + m.event.Source + " conversation touched on " + m.topic + ". " + proposal.Reason
	return a.mutate(func(s *State, b *Board) error {
		if b.addShare(s, ip, src, proposal, relKey(m.event.ID, m.event.Text), at) {
			b.log(at, "Follow-up ready", ip.Name+" · "+m.topic, "")
		}
		return nil
	})
}
