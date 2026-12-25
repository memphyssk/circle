package app

import (
	"errors"
	"slices"
	"strings"
	"time"
)

func (r *scoutRow) prepare(b *Board, z *scoutIndex, now time.Time) {
	r.Fingerprint = relKey(r.ID, r.source.ID, r.bridge.ID, r.other.ID, r.Name, r.Stage, r.Topic, r.target.ID, r.mutual.ID)
	for _, c := range b.Cards {
		unresolved := c.Status == "unknown" || c.Status == "partial" || c.Status == "sending" || c.Status == "linking"
		if c.Scout != nil && c.Scout.ID == r.ID && (unresolved || c.Day == day(now)) {
			r.CardID, r.Status = c.ID, c.Status
		}
		if (unresolved || c.Day == day(now)) && (c.Profile == r.Profile || c.MentionURL == r.Profile || c.Scout != nil && c.Scout.ID == r.ID) {
			r.Block = "Already in Today or Activity."
		}
	}
	switch {
	case r.Skip:
		r.Block = "Skipped. Restore to consider this person again."
	case r.Held > now.UnixMilli():
		r.Block = "On hold."
	case !r.Active:
		r.Block = "Waiting for fresh public evidence."
	case r.Block != "":
	case r.Stage == "followed":
		r.Block = "Already following on X."
	case r.Stage == "invited":
		r.Block = "Waiting for an accepted invitation."
	case r.Stage == "introduced":
		r.Block = "Introduction pending."
	case r.Stage == "welcomed":
		r.Block = "Follow this relationship in People."
	case r.Stage == "connected":
		if r.Network == "" && r.target.ID != "" {
			r.Choices = []string{"welcome"}
		} else {
			r.Block = "Continue the conversation from People."
		}
	default:
		if r.Topic == "" {
			r.Block = "Watch for a post with a specific discussion topic."
			return
		}
		if r.Second && r.target.ID != "" && r.Network == "" && (r.Stage == "discussed" || r.Stage == "met") && b.Last["invited:"+digest([]byte(mentionKey(r.Profile)))] == 0 {
			r.Choices = append(r.Choices, "connect")
		}
		if r.BridgeName != "" {
			r.Choices = append(r.Choices, "introduce")
		}
		if r.source.ID != r.LastSource && (r.source.Kind == "post" || r.source.URL == r.comment.URL && z.owned[commentParent(r.source.URL)]) {
			r.Choices = append(r.Choices, "discuss")
		}
		if len(r.Choices) == 0 {
			r.Block = "Watch for a new public post or a verified introduction path."
		}
	}
}
func (b *Board) scoutPage(cfg Config, live bool, now time.Time) scoutPage {
	z := b.scoutIndex(now, cfg, live)
	view := scoutPage{Growth: b.growthView(now), Mode: b.scoutMode(), Ready: b.ownerReady(), Live: live, Auto: cfg.Auto && live, LastRun: b.Scout.LastRun}
	seen := map[string]bool{}
	for profile, raw := range z.byAuthor {
		owner := scoutOwner(cfg, live, raw[0].Network)
		if owner == "" {
			continue
		}
		key := scoutID(owner, profile)
		row, ok := z.assess(owner, raw, b.Scout.Tracks[key], now)
		if !ok {
			continue
		}
		row.prepare(b, &z, now)
		seen[key] = true
		view.Rows = append(view.Rows, row)
	}
	for key, item := range b.Scout.Tracks {
		if seen[key] {
			continue
		}
		net := ""
		if strings.HasPrefix(item.Profile, xBase) {
			net = "x"
		}
		if item.Owner != scoutOwner(cfg, live, net) {
			continue
		}
		row := scoutRow{scoutTrack: item, Network: net}
		row.prepare(b, &z, now)
		view.Rows = append(view.Rows, row)
	}
	view.Rows = scoutBalanced(view.Rows)
	return view
}
func (a *Engine) scoutView() any { return a.st.board().scoutPage(a.st.Settings, a.st.Live, a.now()) }
func (a *Engine) scoutOffers(view any) []offer {
	v, ok := view.(scoutPage)
	if !ok {
		return nil
	}
	var out []offer
	for _, r := range v.Rows {
		if !r.Active || r.Skip || r.Held > a.now().UnixMilli() || r.CardID != "" || len(r.Choices) == 0 {
			continue
		}
		out = append(out, offer{ID: r.ID, Title: r.Name + " · " + r.Topic, Why: r.Reason + " " + r.Match, Score: r.Score, At: r.At, Label: "Explore", URL: r.source.URL})
		if len(out) == 6 {
			break
		}
	}
	return out
}
func (b *Board) saveScout(t scoutTrack, now time.Time, event scoutEvent) {
	if b.Scout.Tracks == nil {
		b.Scout.Tracks = map[string]scoutTrack{}
	}
	t.Rev++
	t.Updated = now.UnixMilli()
	event.At = t.Updated
	t.Events = append([]scoutEvent{event}, t.Events[:min(23, len(t.Events))]...)
	b.Scout.Tracks[t.ID] = t
}

// Keep history lightweight. Neither raw posts nor private messages are copied
// into this log, and only a verified receipt advances the relationship stage.
func (b *Board) recordScout(now time.Time) {
	for _, c := range b.Cards {
		m := c.Scout
		if m == nil {
			continue
		}
		if m.Growth && c.Status == "review" {
			m.Automatic = false
		}
		t := b.Scout.Tracks[m.ID]
		if t.ID == "" {
			t = scoutTrack{ID: m.ID, Name: m.Name, Profile: m.Profile, Owner: m.Owner, Stage: "new", Watch: true}
		}
		changed := true
		for _, e := range t.Events {
			if e.CardID == c.ID {
				changed = e.Status != c.Status
				break
			}
		}
		if !changed {
			continue
		}
		if c.Status == "confirmed" || c.Status == "simulated" {
			t.LastContact = now.UnixMilli()
			t.LastSource = m.Source
			if c.Status == "confirmed" && m.Growth {
				if m.Action == "follow" {
					if person := b.xPerson(c.Name, c.Profile); person != nil {
						person.Following = true
					}
				}
				if m.Action == "connect" {
					if b.Last == nil {
						b.Last = map[string]int64{}
					}
					b.Last["invited:"+digest([]byte(mentionKey(c.Profile)))] = now.UnixMilli()
				}
			}
			t.Stage = map[string]string{"discuss": "discussed", "introduce": "introduced", "connect": "invited", "follow": "followed", "welcome": "welcomed"}[m.Action]
		}
		b.saveScout(t, now, scoutEvent{Action: m.Action, CardID: c.ID, Status: c.Status})
	}
}
func (b *Board) allowedScout(c Card, now time.Time) error {
	v := c.Scout
	if v == nil {
		return nil
	}
	t := b.Scout.Tracks[v.ID]
	if c.Account != v.Owner || v.ID != scoutID(c.Account, v.Profile) || t.Skip || t.Held > now.UnixMilli() || b.isMuted(v.Profile, "") {
		return ErrStale
	}
	var source, bridge, peer amplifySource
	for _, s := range b.amplifySources(now) {
		if s.ID == v.Source {
			source = s
		}
		if s.ID == v.Bridge {
			bridge = s
		}
		if s.ID == v.Other {
			peer = s
		}
	}
	if source.ID == "" || source.Profile != v.Profile || source.Name != v.Name || source.Network != c.Network || source.URL != v.URL || scoutContains(b.scoutExcluded(), source.Text) {
		return errors.New("The public evidence changed or expired. Open Discover for a fresh suggestion.")
	}
	if v.Growth {
		return b.allowedGrowth(c, source, now)
	}
	var target Person
	for _, p := range b.People {
		if p.Profile == v.Profile || p.XProfile == v.Profile {
			target = p
			break
		}
	}
	switch v.Action {
	case "introduce":
		if c.Kind != "message" || bridge.ID == "" || peer.ID == "" || bridge.Profile != v.Profile || peer.Profile != c.Profile || peer.Name != c.Name || bridge.Profile == peer.Profile {
			return ErrStale
		}
		if commentParent(bridge.URL) != peer.URL && commentParent(peer.URL) != bridge.URL {
			return ErrStale
		}
		known := false
		for _, p := range b.People {
			if p.Profile == peer.Profile && p.Export != nil && !p.Muted {
				known = true
				break
			}
		}
		if !known {
			for _, o := range b.Items {
				if o.URL == peer.URL && o.Profile == peer.Profile && o.Degree == 1 {
					known = true
				}
			}
		}
		if !known {
			return ErrStale
		}
	case "connect", "welcome":
		if c.Profile != v.Profile || c.Name != v.Name || target.ID == "" || target.Name != c.Name || c.Network != "" {
			return ErrStale
		}
		if v.Action == "welcome" {
			if c.Kind != "message" || t.Stage != "connected" && target.Export == nil {
				return ErrStale
			}
		} else {
			if c.Kind != "invitation" || target.Export != nil || t.Stage != "met" && t.Stage != "discussed" || b.Last["invited:"+digest([]byte(mentionKey(v.Profile)))] != 0 {
				return ErrStale
			}
			second := false
			for _, o := range b.Items {
				if o.Public && o.Kind == "post" && o.Profile == v.Profile && o.URL == source.URL && o.Degree == 2 {
					second = true
				}
			}
			if !second {
				return ErrStale
			}
		}
	case "discuss":
		if c.Profile != v.Profile || c.Name != v.Name || c.URL != source.URL || c.EvidenceID == "" || source.Kind == "post" && c.Kind != "comment" || source.Kind == "comment" && c.Kind != "reply" {
			return ErrStale
		}
		for _, o := range b.Items {
			if o.ID == c.EvidenceID && o.Profile == c.Profile && o.URL == c.URL && strings.TrimSpace(o.Text) == strings.TrimSpace(c.Target) {
				return nil
			}
		}
		return ErrStale
	default:
		return ErrStale
	}
	return nil
}
func scoutQuestion(topic string) string {
	questions := map[string]string{
		"Code review & testing": "Which failure would you deliberately introduce to see if the review process catches it?",
		"Cloud infrastructure":  "How do you separate savings from lower usage when you compare cloud bills?",
		"AI & machine learning": "What’s the first real-world example you’d use to test whether the model generalizes?",
		"Product design":        "Which part of the experience surprised you most when you watched someone try it unaided?",
		"Accessibility":         "If you could test one complete workflow with a screen reader first, which would you choose?",
		"Pricing & growth":      "Which early behavior has been the best predictor that a customer will stay?",
		"Funding & investment":  "Which piece of evidence would make you change your view of the opportunity?",
		"Hiring & careers":      "What would a great first month in that role look like?",
		"Open source":           "What’s a useful first contribution that would make life easier for maintainers?",
		"Community events":      "What’s one conversation you hope people will continue after the event?",
	}
	if v := questions[topic]; v != "" {
		return v
	}
	return "Which assumption about " + topic + " would you test first, and what result would change your mind?"
}
func (b *Board) scoutQueue(r scoutRow, action string, now time.Time) (string, error) {
	if !slices.Contains(r.Choices, action) || r.Block != "" || r.Owner == "" {
		return "", ErrStale
	}
	bind := &scoutBinding{ID: r.ID, Owner: r.Owner, Name: r.Name, Profile: r.Profile, Source: r.source.ID, URL: r.source.URL, Action: action}
	c := Card{Scout: bind, Account: r.Owner, Network: r.Network, Name: r.Name, Profile: r.Profile, Source: "Discover", Reason: r.Reason + " " + r.Match, URL: r.Profile, Target: r.Profile}
	switch action {
	case "connect":
		c.Kind, c.Title = "invitation", "Connect with "+r.Name
		c.Body = "I enjoyed the discussion around " + r.Topic + ". Would you be open to staying in touch here?"
		c.Reason = "You’ve had a conversation."
	case "introduce":
		bind.Bridge, bind.Other = r.bridge.ID, r.other.ID
		c.Kind, c.Title = "message", "Ask "+r.BridgeName+" about an introduction"
		c.Name, c.Profile, c.URL, c.Target = r.mutual.Name, r.mutual.Profile, r.mutual.Profile, r.BridgeWhy
		c.Body = "If you know " + r.Name + ", would you ask if they’d be open to an introduction about " + r.Topic + "?"
		c.Reason = "A public interaction suggests a possible path."
	case "welcome":
		c.Kind, c.Title = "message", "Follow up with "+r.Name
		c.Body = "Thanks for connecting! What’s the most interesting question you’re exploring around " + r.Topic + " right now?"
		if r.Topic == "" {
			c.Body = "Thanks for connecting! What’s taking most of your attention these days?"
		}
		c.Reason = "A new connection is recorded."
	case "discuss":
		c.Kind, c.Title = "comment", "Join "+r.Name+"’s discussion"
		if r.source.Kind == "comment" {
			c.Kind = "reply"
			c.Title = "Reply to " + r.Name
		}
		for _, o := range b.Items {
			if o.URL == r.source.URL && o.Profile == r.Profile && o.Author == r.Name && relKey(o.ID, o.Profile, o.Author, o.URL, o.Kind, o.Text) == r.source.ID {
				c.EvidenceID, c.URL, c.Target = o.ID, o.URL, o.Text
				if c.Kind == "reply" {
					c.Target = strings.TrimSpace(o.Text)
				}
			}
		}
		if c.EvidenceID == "" {
			return "", ErrStale
		}
		c.Body = scoutQuestion(r.Topic)
	default:
		return "", ErrStale
	}
	if err := c.validate(); err != nil {
		return "", err
	}
	if isSocial(c.Kind) {
		if err := b.socialCheck(c); err != nil {
			return "", err
		}
	}
	if err := b.allowedScout(c, now); err != nil {
		return "", err
	}
	if err := b.add(c, now); err != nil {
		return "", err
	}
	b.log(now, "Discover · Ready for review", c.Title, r.source.URL)
	return b.Cards[len(b.Cards)-1].ID, nil
}
func (a *Engine) scoutCommand(method string, p Params) (any, error) {
	q, now := p.Scout, a.now()
	result := ""
	err := a.mutate(func(s *State, b *Board) error {
		if method == "scoutGrowth" {
			if !s.Live {
				return ErrStale
			}
			return b.setGrowth(q, now)
		}
		if method == "scoutOptions" {
			if q.Mode != "monitor" && q.Mode != "daily" {
				return ErrStale
			}
			b.Scout.Mode = q.Mode
			return nil
		}
		for _, r := range b.scoutPage(s.Settings, s.Live, now).Rows {
			if r.ID != q.ID {
				continue
			}
			if r.Rev != q.Rev || r.Fingerprint != q.Fingerprint {
				return ErrStale
			}
			if method == "scoutDraft" {
				if s.Paused {
					return errors.New("Resume Circle before preparing outreach.")
				}
				var err error
				result, err = b.scoutQueue(r, q.Action, now)
				return err
			}
			if method != "scoutUpdate" {
				return ErrStale
			}
			t := r.scoutTrack
			switch q.Action {
			case "watch":
				t.Watch = true
			case "unwatch":
				t.Watch = false
			case "hold", "skip", "met", "connected":
				for i := range b.Cards {
					c := &b.Cards[i]
					if c.Scout == nil || c.Scout.ID != r.ID {
						continue
					}
					switch c.Status {
					case "sending", "linking", "unknown", "partial":
						return errors.New("Check the current delivery in Activity first.")
					case "review", "approved":
						c.Status, c.Result, c.ApprovedHash = "closed", "Discover status changed.", ""
						c.Rev++
						c.At, c.Approved, c.Expires = 0, 0, 0
					}
				}
				switch q.Action {
				case "hold":
					t.Held = now.AddDate(0, 0, 14).UnixMilli()
				case "skip":
					t.Skip = true
				case "met", "connected":
					if !r.Active || t.Skip || t.Held > now.UnixMilli() || r.Network != "" || !p.Allow {
						return ErrStale
					}
					if q.Action == "met" && t.Stage != "new" && t.Stage != "introduced" || q.Action == "connected" && (t.Stage == "connected" || t.Stage == "welcomed") {
						return ErrStale
					}
					t.Stage = q.Action
					t.Watch = true
				}
			case "restore":
				t.Skip = false
				t.Held = 0
			default:
				return ErrStale
			}
			b.saveScout(t, now, scoutEvent{Action: q.Action})
			return nil
		}
		return ErrStale
	})
	return result, err
}

// Rotate lanes and reserve one slot per day. A hold, skip or denied card
// never triggers a replacement on the same day.
func (b *Board) scoutDaily(cfg Config, now time.Time) {
	if b.scoutMode() != "daily" || day(time.UnixMilli(b.Scout.LastRun)) == day(now) {
		return
	}
	slots := 0
	for _, c := range b.Cards {
		if c.Day == day(now) && c.pool() == generalPool {
			slots++
			if c.Scout != nil && !c.Scout.Growth {
				return
			}
		}
	}
	inviteRoom := b.growthView(now).room("") > 0
	if slots >= 16 && !inviteRoom {
		return
	}
	next := (slices.Index(scoutLanes, b.Scout.LastLane) + 1) % len(scoutLanes)
	rows := b.scoutPage(cfg, true, now).Rows
	for i := 0; i < len(scoutLanes); i++ {
		lane := scoutLanes[(next+i)%len(scoutLanes)]
		for _, r := range rows {
			if r.Lane != lane || !r.Eligible || len(r.Choices) == 0 || r.Network == "x" && !cfg.XWrite || r.Network == "" && !cfg.Write {
				continue
			}
			if r.Updated > 0 && now.Sub(time.UnixMilli(r.Updated)) < 72*time.Hour {
				continue
			}
			action := ""
			switch {
			case slices.Contains(r.Choices, "welcome") && r.Stage == "connected":
				action = "welcome"
			case inviteRoom && slices.Contains(r.Choices, "connect") && (r.responded || r.Stage == "met"):
				action = "connect"
			case slices.Contains(r.Choices, "discuss"):
				action = "discuss"
			case r.Watch && slices.Contains(r.Choices, "introduce") && r.Stage == "new":
				action = "introduce"
			}
			if action == "" || action != "connect" && slots >= 16 {
				continue
			}
			duplicate := false
			for _, c := range b.Cards {
				if c.Body == scoutQuestion(r.Topic) && action == "discuss" || action == "introduce" && c.Profile == r.mutual.Profile {
					duplicate = true
					break
				}
			}
			if duplicate {
				continue
			}
			if _, err := b.scoutQueue(r, action, now); err == nil {
				b.Scout.LastRun = now.UnixMilli()
				b.Scout.LastLane = r.Lane
				return
			}
		}
	}
}
