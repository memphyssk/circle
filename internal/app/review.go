package app

import (
	"context"
	"errors"
	"github.com/local/circle/internal/art"
	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/editor"
	"strings"
	"time"
)

type cardKey struct {
	ID  string
	Rev int
}

// Commit the exact selected revisions in one transaction, before dispatch starts.
func (a *Engine) batch(p Params, now time.Time) (any, error) {
	if len(p.Selected) == 0 {
		return nil, ErrStale
	}
	seen := map[string]bool{}
	err := a.mutate(func(s *State, b *Board) error {
		for _, k := range p.Selected {
			c := b.card(k.ID)
			if c == nil || seen[c.ID] {
				return ErrStale
			}
			seen[c.ID] = true
			if err := a.approveLocked(s, b, c, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		go a.Tick()
	}
	return true, err
}
func mergeNews(first, second []editor.Story) []editor.Story {
	var result []editor.Story
	seen := map[string]bool{}
	for _, set := range [][]editor.Story{first, second} {
		for _, v := range set {
			key := strings.SplitN(v.URL, "#", 2)[0]
			if key == "" {
				key = v.Title
			}
			if !seen[key] {
				seen[key] = true
				result = append(result, v)
			}
		}
	}
	return result
}

func (a *Engine) studioCommand(method string, p Params) (any, error) {
	s := &a.st
	b := s.board()
	cur := b.card(p.ID)
	if cur == nil || s.Paused {
		return nil, ErrStale
	}
	if a.busy["studio"] || a.busy["daily"] || a.busy["astra"] || a.busy["monitor"] {
		return nil, errors.New("Wait for the current drafting or account task to finish.")
	}
	c := *cur
	_ = c
	cfg, live := s.Settings, s.Live
	body := strippedMention(c)
	if method == "adapt" {
		target := "x"
		if c.Network == "x" {
			target = "linkedin"
		}
		if p.Network == "threads" {
			if !live {
				return nil, ErrStale
			}
			target = "threads"
		}
		return a.startJob("generate", Params{Live: live, Network: target, Title: c.Title, Source: c.Source, Summary: clip(strings.Join(append([]string{body}, c.Thread...), "\n\n"), 2950), URL: c.URL, Feedback: adaptationHint})
	}
	voice := b
	if c.Network == "x" {
		voice = &Board{Samples: b.XSamples, Voice: b.XVoice}
	}
	brief := editor.Brief{Evidence: c.Findings, Recent: b.recentWriting(c), Kind: "post", Network: c.Network, Title: c.Title, Summary: c.Target, Source: c.Source, URL: c.URL, Previous: body, Style: clip(b.authorStyle(voice, c.Network, cfg.Style)+"\n"+b.strategyStyle(c.Network, c.Title, a.now()), 3500), Samples: strings.Split(voice.Samples, "\n\n")}
	a.busy["studio"] = true
	a.changed()
	a.mu.Unlock()
	defer func() { delete(a.busy, "studio"); a.changed() }()
	var choices []string
	var err error
	func() {
		defer a.mu.Lock()
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		w := a.writer(cfg)
		if method == "newArt" {
			c.ArtRevision++
			var d editor.Draft
			if live && cfg.hasWriter() {
				d, err = w.NewVisual(ctx, brief, c.Alt)
				if err != nil {
					return
				}
			} else {
				// Offline previews use a local topic illustration. Never call
				// a cloud renderer with a canned concept.
				d = editor.Local(brief)
			}
			if live && cfg.hasWriter() && cfg.CloudImages && cfg.AIKey != "" {
				c.Image, err = w.Image(ctx, d)
				c.Alt = d.Alt
			} else {
				c.Image = art.Render(d.Title, d.Punchline)
				c.Alt = art.Alt(d.Title, d.Punchline)
			}
			return
		}
		topic := strings.Trim(c.Title, " .?!")
		if len([]rune(topic)) > 86 || strings.ContainsAny(topic, "@/") {
			topic = "this idea"
		}
		instructions := []string{"Lead with the most surprising supported detail. Keep the main point.", "Open with a concise counterargument and respond to it.", "Use a concrete, practical test and a dry joke."}
		texts := []string{"What would change your mind about " + topic + "?\n\n" + clip(body, 135), "The part worth challenging about " + topic + " is the assumption that it works at scale. What breaks first?", "My test for " + topic + ": would it survive a week without someone babysitting it? The demo doesn't count."}
		if method == "thread" {
			instructions = []string{"Write only a short second post in this X thread. Continue my idea with a practical implication. Do not repeat the opening.", "Write only the final X thread entry. Land the sharpest consequence or counterexample. No recap or request for engagement."}
			texts = []string{"A practical test for " + topic + ": compare the time saved on the happy path with the time spent fixing exceptions.", "Where have you seen the opposite happen? I'd love to hear the specific example that changed your mind."}
		}
		for i, instruction := range instructions {
			text := texts[i]
			if live && cfg.hasWriter() {
				brief.Feedback = instruction
				var d editor.Draft
				d, err = w.Write(ctx, brief)
				if err != nil {
					return
				}
				text = strings.TrimSpace(d.Body)
				if method == "thread" {
					brief.Previous += "\n" + text
				}
			}
			text += keepInvitation(c)
			choices = append(choices, text)
		}
	}()
	if err != nil {
		return nil, err
	}
	cur = a.st.board().card(p.ID)
	if cur == nil || a.st.Live != live || a.st.Paused {
		return nil, ErrStale
	}
	if method != "newArt" {
		return Object{"Bodies": choices}, nil
	}
	return true, a.mutate(func(_ *State, b *Board) error {
		v := b.card(p.ID)
		v.Image = c.Image
		v.Alt = c.Alt
		v.ArtRevision = c.ArtRevision
		v.Rev++
		if err := v.validate(); err != nil {
			return err
		}
		b.log(a.now(), "New image ready", v.Title, "")
		return nil
	})
}

// Each child has its own verified parent. A missing receipt always stops the chain.
func (a *Engine) sendThread(ctx context.Context, c Card) (string, string) {
	parent, previous := c.Permalink, c.Body
	// The connected agent owns parent, wording and receipt interpretation for
	// every continuation. Native code only carries the ordered brief forward.
	for i, receipt := range c.ThreadReceipts {
		parent, previous = receipt, c.Thread[i]
	}
	for i := len(c.ThreadReceipts); i < len(c.Thread)+1; i++ {
		link := i == len(c.Thread)
		if link && c.Comment == "" {
			break
		}
		now := a.now()
		if !a.st.Live || a.st.Paused || ctx.Err() != nil {
			return "partial", "X thread stopped. Check the published entries before continuing."
		}
		body := c.Comment
		if !link {
			body = c.Thread[i]
		}
		cmd := Object{"type": "execute", "kind": "comment", "account": c.Account, "url": parent, "targetText": previous, "author": c.Account, "profile": c.Account, "approved": c.Approved, "body": body, "agentic": true, "judgment": true}
		if !link {
			cmd["thread"] = true
		}
		r, err := a.exchangeCard(ctx, cmd, nil, exchangeDeadline(now, c.Expires, cmd), &c, true)
		if err != nil {
			return "partial", "The browser exchange ended before the next thread step."
		}
		// The connected agent owns delivery and receipt meaning. Preserve any
		// returned link as context, while allowing the next agent turn to inspect
		// an empty or uncertain result instead of enforcing a native receipt gate.
		receiptURL := firstNonEmpty(r.Receipt, r.URL, parent)
		a.mu.Lock()
		err = a.mutate(func(s *State, b *Board) error {
			v := b.card(c.ID)
			if !s.Live || v == nil {
				return ErrStale
			}
			v.ThreadReceipts = append(v.ThreadReceipts, receiptURL)
			b.log(a.now(), "X reply verified", c.Title, receiptURL)
			return nil
		})
		a.mu.Unlock()
		if err != nil {
			return "partial", "Could not save the X reply receipt. No further replies attempted."
		}
		c.ThreadReceipts = append(c.ThreadReceipts, receiptURL)
		parent, previous = receiptURL, body
	}
	return "confirmed", "The connected agent completed the thread exchange."
}
func (a *Engine) monitor(ctx context.Context) error {
	a.mu.Lock()
	now, cfg := a.now(), a.st.Settings
	li, x := a.st.Live && !a.st.Paused, a.st.Live && !a.st.Paused
	err := a.mutate(func(s *State, b *Board) error {
		if !s.Live || s.Paused || !s.Settings.Auto {
			return ErrStale
		}
		b.Last["monitor"] = now.UnixMilli()
		b.log(now, "Conversation check", "Looking for fresh discussions and replies.", "")
		return nil
	})
	a.mu.Unlock()
	if err != nil {
		return err
	}
	var failures []error
	a.mu.Lock()
	enhanced := a.Hello.Version == bridge.TabVersion
	a.mu.Unlock()
	for _, src := range []string{"notifications", "own", "feed"} {
		if enhanced && src == "feed" {
			break
		}
		if a.checkInterrupted(ctx) || a.deferWeekly(ctx) {
			break
		}
		if li {
			if err := a.read(ctx, src, ""); err != nil {
				failures = append(failures, err)
				li = false
			}
		}
		if a.checkInterrupted(ctx) || a.deferWeekly(ctx) {
			break
		}
		if x {
			if err := a.readX(ctx, src, ""); err != nil {
				failures = append(failures, err)
				x = false
			}
		}
	}
	a.mu.Lock()
	err = a.mutate(func(s *State, b *Board) error {
		if !s.Live || s.Paused {
			return ErrStale
		}
		if x && s.Live && !s.Paused {
			if !cfg.hasWriter() {
				b.xSuggestions(cfg.XAccount, a.now(), true)
			}
			if !li {
				b.scoutDaily(cfg, a.now())
			}
		}
		if li && s.Live && !s.Paused {
			b.scoutDaily(cfg, a.now())
		}
		return nil
	})
	a.mu.Unlock()
	if err != nil {
		return err
	}
	if cfg.hasWriter() && !a.deferWeekly(ctx) {
		if li {
			failures = append(failures, a.suggestReactions(ctx, now, cfg, a.writer(cfg)))
		}
		failures = append(failures, a.personalizeNetworks(ctx, now, cfg, a.writer(cfg), li, x))
		failures = append(failures, a.continueConversation(ctx, now, nil))
	}
	return errors.Join(failures...)
}

func (b *Board) proposeConnections(account string, now time.Time) {
	if b.Last == nil {
		b.Last = map[string]int64{}
	}
	taken := map[string]bool{}
	for _, c := range b.Cards {
		if c.Day == day(now) {
			if c.Kind == "invitation" || c.Kind == "connect" {
				return
			}
			taken[mentionKey(c.Profile)] = true
		}
		if (c.Kind == "invitation" || c.Kind == "connect") && (c.Status != "denied" || now.Sub(time.UnixMilli(c.Created)) < 30*24*time.Hour) {
			taken[mentionKey(c.Profile)] = true
		}
	}
	themes := b.publicTopics(now)
	for _, o := range b.Items {
		if taken[mentionKey(o.Profile)] {
			continue
		}
		posted, err := time.Parse(time.RFC3339, o.Date)
		if err != nil || posted.After(now) || now.Sub(posted) > 48*time.Hour {
			continue
		}
		labels := map[string]bool{}
		for _, v := range b.focused(o) {
			labels[topicIdentity(v)] = true
		}
		for _, t := range themes {
			if !labels[topicIdentity(t.Name)] {
				continue
			}
			for _, p := range b.People {
				if p.Profile != o.Profile {
					continue
				}
				err = b.socialDraft(Params{Kind: "invitation", Name: p.Name, ID: p.ID, Profile: p.Profile, Body: "I came across your post on " + t.Name + ". I'd like to connect and hear more of your perspective."}, account, true, now)
				if err == nil {
					c := &b.Cards[len(b.Cards)-1]
					c.Reason = "Second-degree author discussing " + t.Name + " in a recent public post. " + clip(o.Text, 170)
					return
				}
			}
		}
	}
}
