package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

// Automatic is specific to a new, model-selected relationship action. It is
// never inherited by manual requests, conversation drafts or retry attempts.
type growthSettings struct {
	LinkedIn, X           string
	LinkedInLimit, XLimit int
	Note                  bool
}
type growthView struct {
	growthSettings
	LinkedInToday, XToday int
	LastRun               int64
	Status                string
}

func (b *Board) growthPolicy() growthSettings {
	g := b.Scout.Growth
	if g == (growthSettings{}) {
		g.LinkedIn, g.X = "auto", "auto"
	}
	// Pre-split workspaces and backups keep modes and note preferences. Their
	// shared-budget limits are replaced once, until new choices are saved.
	if !b.Scout.SeparateLimits {
		g.LinkedInLimit, g.XLimit = linkedInInviteLimit, xFollowLimit
	}

	return g
}
func (g growthSettings) mode(net string) string {
	if net == "x" {
		return g.X
	}
	return g.LinkedIn
}
func (v growthView) room(net string) int {
	if v.mode(net) == "off" {
		return 0
	}
	if net == "x" {
		return v.XLimit - v.XToday
	}
	return v.LinkedInLimit - v.LinkedInToday
}
func (b *Board) growthView(now time.Time) growthView {
	n := b.countDay(day(now))
	return growthView{growthSettings: b.growthPolicy(), LinkedInToday: n.invitations, XToday: n.follows, LastRun: b.Scout.GrowthLastRun, Status: b.Scout.GrowthStatus}
}
func (b *Board) setGrowth(q scoutParams, now time.Time) error {
	valid := func(m string) bool { return m == "auto" || m == "review" || m == "off" }
	if !valid(q.LinkedIn) || !valid(q.X) || q.LinkedInLimit < 1 || q.LinkedInLimit > linkedInInviteLimit || q.XLimit < 1 || q.XLimit > xFollowLimit {
		return errors.New("Choose a mode and a daily limit of 1–20 LinkedIn invitations and 1–5 X follows.")
	}
	old := b.growthPolicy()
	next := growthSettings{q.LinkedIn, q.X, q.LinkedInLimit, q.XLimit, q.Note}
	b.Scout.Growth = next
	b.Scout.SeparateLimits = true
	if old == next {
		return nil
	}
	// Revoke only unstarted automatic approvals on affected channels. A switch
	// back to auto never promotes an existing card or bypasses a previous denial.
	for i := range b.Cards {
		c := &b.Cards[i]
		if c.Scout == nil || !c.Scout.Growth || !c.Scout.Automatic || c.Status != "approved" {
			continue
		}
		changed := old.mode(c.Network) != next.mode(c.Network)
		if c.Network == "x" {
			changed = changed || next.XLimit < old.XLimit
		} else {
			changed = changed || next.LinkedInLimit < old.LinkedInLimit || old.Note != next.Note
		}
		if !changed {
			continue
		}
		c.Status = "review"
		c.Scout.Automatic = false
		c.Rev++
		c.ApprovedHash = ""
		c.At = 0
		c.Approved = 0
		c.Expires = 0
		b.log(now, "Discover · Returned to review", c.Title, c.URL)
	}
	b.Scout.GrowthStatus = "Preferences updated."
	return nil
}

var errGrowthUnavailable = errors.New("Enable a network in Discover, pair it with writing enabled and connect OpenAI. Check the daily limits if already paired.")

func (a *Engine) growthConnected(net string) bool {
	if !a.navigatorOffer().enabled {
		return false
	}
	if net == "x" {
		return a.xPaired() && a.st.Settings.XWrite
	}
	return a.paired() && a.st.Settings.Write
}
func (a *Engine) growthAvailable(now time.Time) bool {
	b := &a.st.Real
	if !a.st.Live || a.st.Paused {
		return false
	}
	v := b.growthView(now)
	return v.room("") > 0 && a.growthConnected("") || v.room("x") > 0 && a.growthConnected("x")
}
func (a *Engine) growthDue(now time.Time) bool {
	b := &a.st.Real
	return now.Hour() >= 8 && now.Hour() < 21 && len(b.Items) > 0 && a.active == "" &&
		now.Sub(time.UnixMilli(b.Scout.GrowthLastRun)) >= 2*time.Hour && !a.deliveryNearLocked(now) &&
		a.growthAvailable(now) && b.growthInterests(a.st.Settings) != ""
}

// Use only the paired owner's material, never other people's popularity in
// the feed or private correspondence, to establish what is a good match.
func (b *Board) growthInterests(cfg Config) string {
	var lines []string
	if cfg.Account != "" && sameProfile(cfg.Account, b.Interview.Profile) {
		for _, key := range []string{"criteria", "topics", "relationships", "goals", "audience"} {
			if answer := strings.TrimSpace(b.ownerAnswer(key)); answer != "" {
				lines = append(lines, key+" — "+clip(answer, 220))
			}
		}
	}
	for _, net := range []string{"linkedin", "x"} {
		run := b.profileRun(net)
		if run.Built > 0 && sameProfile(run.Account, cfg.ownerID(net).profile) {
			for _, v := range []string{run.Reading.Topics, run.Reading.Summary} {
				if strings.TrimSpace(v) != "" {
					lines = append(lines, clip(v, 280))
				}
			}
		}
	}
	count := 0
	for i := len(b.Items) - 1; i >= 0 && count < 6; i-- {
		o := b.Items[i]
		if o.Kind == "own" && o.Public && strings.TrimSpace(o.Text) != "" && (sameProfile(o.Profile, cfg.Account) || sameProfile(o.Profile, cfg.XAccount)) {
			lines = append(lines, "Owner post — "+clip(o.Text, 280))
			count++
		}
	}
	if len(lines) == 0 {
		return ""
	}
	if avoid := b.ownerAnswer("avoid"); avoid != "" {
		lines = append([]string{"Exclude — " + clip(avoid, 300)}, lines...)
	}
	return clip(strings.Join(lines, "\n"), 2400)
}

type growthProspect struct {
	source     amplifySource
	post       Observation
	profile    editor.NetworkCandidate
	owner, key string
	priority   int
}
type growthIndex struct {
	unavailable map[string]bool
	titles      map[string]Observation
}

// Keep relationship status per platform. A follower is not necessarily
// someone we already follow. An email address is not a LinkedIn connection.
func (b *Board) growthIndex(now time.Time, except string) growthIndex {
	z := growthIndex{map[string]bool{}, map[string]Observation{}}
	block := func(raw string) {
		if raw != "" {
			z.unavailable[feedProfileKey(raw)] = true
		}
	}
	for _, p := range b.People {
		if p.Muted || p.Export != nil {
			block(p.Profile)
		}
		if p.Muted || p.Following {
			block(p.XProfile)
		}
	}
	for _, o := range b.Items {
		if o.Kind == "own" || o.Kind == "following" || o.Degree == 1 || o.Details != nil && o.Details.Connected {
			block(o.Profile)
		}
		if o.Kind == "profile" && o.Profile == o.URL && o.Seen > now.Add(-7*24*time.Hour).UnixMilli() && o.Seen <= now.UnixMilli() && o.Seen >= z.titles[o.Profile].Seen {
			z.titles[o.Profile] = o
		}
	}
	for _, c := range b.Cards {
		if except != "" && c.ID == except {
			continue
		}
		if c.Kind == "connect" || c.Kind == "invitation" || c.Kind == "follow" {
			if c.Status != "denied" || now.Sub(time.UnixMilli(c.Created)) < 30*24*time.Hour {
				block(c.Profile)
			}
		}
	}
	return z
}
func (b *Board) growthEligible(z growthIndex, s amplifySource, owner, except string, now time.Time) bool {
	if owner == "" || s.Kind != "post" || s.At < now.Add(-14*24*time.Hour).UnixMilli() || sameProfile(s.Profile, owner) || z.unavailable[feedProfileKey(s.Profile)] {
		return false
	}
	if s.Network == "" && (!verifiedMemberURL(s.Profile) || b.Last["invited:"+digest([]byte(mentionKey(s.Profile)))] != 0) {
		return false
	}
	if s.Network == "x" && normalizeXProfile(s.Profile) != s.Profile {
		return false
	}
	t := b.Scout.Tracks[scoutID(owner, s.Profile)]
	if t.Skip || t.Held > now.UnixMilli() || t.Stage == "invited" || t.Stage == "followed" || t.Stage == "connected" || t.Stage == "welcomed" || t.ID != "" && (t.Name != s.Name || t.Profile != s.Profile) {
		return false
	}
	for _, e := range t.Events {
		if (e.Action == "connect" || e.Action == "follow") && e.CardID != except && e.CardID != "" && (e.Status == "confirmed" || e.Status == "unknown" || e.Status == "sending" || now.Sub(time.UnixMilli(e.At)) < 30*24*time.Hour) {
			return false
		}
	}
	return true
}

func (b *Board) allowedGrowth(c Card, s amplifySource, now time.Time) error {
	v := c.Scout
	if !c.authorAction() || v.Headline == "" || v.Topic == "" || v.Profile != c.Profile || v.Name != c.Name ||
		(c.Network == "x" && v.Action != "follow") || (c.Network == "" && v.Action != "connect") ||
		!b.growthEligible(b.growthIndex(now, c.ID), s, c.Account, c.ID, now) {
		return ErrStale
	}
	if v.Automatic && c.RetryFrom == "" && b.growthPolicy().mode(c.Network) != "auto" && (c.Status == "approved" || c.Status == "sending" || c.Status == "review") {
		return ErrStale
	}
	return b.authorActionCheck(c)
}
func growthHeadline(o Observation, src amplifySource) string {
	text := strings.TrimSpace(o.Text)
	if o.ID == "" || o.Kind != "profile" || o.Profile != src.Profile || o.URL != src.Profile || !strings.EqualFold(strings.TrimSpace(o.Author), src.Name) ||
		text == "" || strings.EqualFold(text, src.Name) || strings.EqualFold(text, "@"+strings.TrimPrefix(src.Profile, xBase)) {
		return ""
	}
	return clip(text, 500)
}

func (a *Engine) growthProspects(now time.Time, interests string) []growthProspect {
	b := &a.st.Real
	cfg := a.st.Settings
	idx := b.scoutIndex(now, cfg, true)
	z := b.growthIndex(now, "")
	// The rolling evidence store omits rich feed metadata. Also honor explicit
	// connection markers from the corresponding signed-in account's archive.
	for _, row := range a.feed.posts {
		if row != nil && row.Extra != nil && row.Extra.Connected && row.Owner == cfg.ownerID(row.Site).profile {
			z.unavailable[feedProfileKey(row.Profile)] = true
		}
	}
	view := b.growthView(now)
	terms := map[string]bool{}
	for _, term := range scoutLabels(interests) {
		terms[term] = true
	}
	var pool []growthProspect
	for profile, posts := range idx.byAuthor {
		var p growthProspect
		for _, src := range posts {
			if src.Kind != "post" || src.At < now.Add(-14*24*time.Hour).UnixMilli() {
				continue
			}
			if p.source.ID == "" {
				p.owner = scoutOwner(cfg, true, src.Network)
				if view.room(src.Network) <= 0 || !a.growthConnected(src.Network) || !b.growthEligible(z, src, p.owner, "", now) {
					break
				}
				p.source = src
				p.post = idx.observations[src.URL]
				p.key = relKey(p.owner, src.ID, interests)
				if b.Scout.GrowthRecheck[p.key] > now.UnixMilli() {
					break
				}
				site := "linkedin"
				if src.Network == "x" {
					site = "x"
				}
				p.profile = editor.NetworkCandidate{Site: site, Name: src.Name, Title: growthHeadline(z.titles[profile], src)}
			}
			if src.Name != p.source.Name {
				p.profile.Posts = nil
				break
			}
			p.profile.Posts = append(p.profile.Posts, src.Text)
			for _, term := range scoutLabels(src.Text) {
				if terms[term] {
					p.priority++
				}
			}
			if len(p.profile.Posts) == 5 {
				break
			}
		}
		if len(p.profile.Posts) > 0 {
			pool = append(pool, p)
		}
	}
	// Rank only to allocate profile reads. No keyword, score or title can
	// select the person for delivery. Only the evaluator can do that.
	sort.Slice(pool, func(i, j int) bool {
		a, b := pool[i], pool[j]
		if a.priority != b.priority {
			return a.priority > b.priority
		}
		if a.source.At != b.source.At {
			return a.source.At > b.source.At
		}
		return a.source.ID < b.source.ID
	})
	visits := map[string]int{}
	const batchSize = linkedInInviteLimit + xFollowLimit
	out := make([]growthProspect, 0, batchSize)
	for _, p := range pool {
		if p.profile.Title == "" {
			if visits[p.source.Network] >= 4 {
				continue
			}
			visits[p.source.Network]++
		}
		out = append(out, p)
		if len(out) == batchSize {
			break
		}
	}
	return out
}

type growthEvaluator interface {
	NetworkFit(context.Context, editor.NetworkFitRequest) ([]editor.NetworkMatch, error)
}

// Capture authority before any browser or model I/O and compare it again
// before queuing. The model returns only indices into this batch.
type growthBatch struct {
	cfg     Config
	opts    growthSettings
	owner   string
	session uint64
	day     string
}

func (g growthBatch) current(a *Engine) bool {
	cfg := a.st.Settings
	return a.st.Live && !a.st.Paused && a.bridgeSession == g.session && g.day == day(a.now()) &&
		g.opts == a.st.Real.growthPolicy() && g.cfg.ownerID("linkedin") == cfg.ownerID("linkedin") && g.cfg.ownerID("x") == cfg.ownerID("x") &&
		g.cfg.Write == cfg.Write && g.cfg.XWrite == cfg.XWrite && writerIdentity(g.cfg) == writerIdentity(cfg)
}
func (a *Engine) growthProfile(ctx context.Context, p growthProspect, now time.Time) string {
	// The URL comes from this author's public post. No free-form model output
	// or UI input can supply a profile to this read.
	cmd := Object{"type": "read", "source": "profile", "account": p.owner, "url": p.source.Profile, "since": int64(0), "limit": 1}
	r, err := a.exchange(ctx, cmd, nil, now.Add(65*time.Second).UnixMilli())
	if err != nil || r.Status != "ok" || len(r.Items) != 1 {
		return ""
	}
	return growthHeadline(r.Items[0], p.source)
}
func (a *Engine) runGrowth(ctx context.Context, w growthEvaluator) error {
	a.mu.Lock()
	now := a.now()
	if !a.growthAvailable(now) {
		a.mu.Unlock()
		return errGrowthUnavailable
	}
	b := &a.st.Real
	g := growthBatch{a.st.Settings, b.growthPolicy(), b.growthInterests(a.st.Settings), a.bridgeSession, day(now)}
	excluded := b.scoutExcluded()
	var pool []growthProspect
	if g.owner != "" {
		pool = a.growthProspects(now, g.owner)
	}
	err := a.mutate(func(s *State, b *Board) error {
		b.Scout.GrowthLastRun = now.UnixMilli()
		switch {
		case g.owner == "":
			b.Scout.GrowthStatus = "Waiting for your profile analysis or public posts."
		case len(pool) == 0:
			b.Scout.GrowthStatus = "Waiting for new public posts from people outside your network."
		default:
			b.Scout.GrowthStatus = ""
		}
		return nil
	})
	a.mu.Unlock()
	if err != nil || len(pool) == 0 {
		return err
	}
	if w == nil {
		w = a.writer(g.cfg)
	}
	req := editor.NetworkFitRequest{Owner: g.owner}
	var ready []growthProspect
	seen := map[string]int64{}
	for _, p := range pool {
		a.mu.Lock()
		now = a.now()
		ok := ctx.Err() == nil && g.current(a) && a.growthConnected(p.source.Network) && !a.deliveryNearLocked(now)
		if ok && p.profile.Title == "" {
			a.trace(p.profile.Site, "Discover", "", "Reading profile", "info", p.source.Name)
		}
		a.mu.Unlock()
		if !ok {
			break
		}
		if p.profile.Title == "" {
			p.profile.Title = a.growthProfile(ctx, p, now)
		}
		if p.profile.Title == "" {
			// Missing or incomplete profiles can be checked again tomorrow.
			seen[p.key] = now.Add(24 * time.Hour).UnixMilli()
			continue
		}
		if scoutContains(excluded, p.profile.Title) {
			seen[p.key] = now.Add(7 * 24 * time.Hour).UnixMilli()
			continue
		}
		ready = append(ready, p)
		req.Candidates = append(req.Candidates, p.profile)
	}
	var matches []editor.NetworkMatch
	if len(ready) > 0 && ctx.Err() == nil {
		a.mu.Lock()
		ok := g.current(a) && a.navigatorOffer().enabled
		if ok {
			a.trace("circle", "Discover", "", "Comparing roles and recent posts", "info", fmt.Sprintf("%d people", len(ready)))
		}
		a.mu.Unlock()
		if !ok {
			return ErrStale
		}
		matches, err = w.NetworkFit(ctx, req)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now = a.now()
	if !g.current(a) || ctx.Err() != nil || g.owner != a.st.Real.growthInterests(a.st.Settings) {
		return ErrStale
	}
	if err != nil {
		return a.mutate(func(_ *State, b *Board) error {
			b.Scout.GrowthStatus = "OpenAI could not evaluate these profiles. Try Find matches again."
			b.log(now, "Discover · Matching unavailable", b.Scout.GrowthStatus, "")
			return nil
		})
	}
	return a.mutate(func(s *State, b *Board) error {
		if b.Scout.GrowthRecheck == nil {
			b.Scout.GrowthRecheck = map[string]int64{}
		}
		for k, at := range b.Scout.GrowthRecheck {
			if at <= now.UnixMilli() {
				delete(b.Scout.GrowthRecheck, k)
			}
		}
		for k, at := range seen {
			b.Scout.GrowthRecheck[k] = at
		}
		for _, p := range ready {
			b.Scout.GrowthRecheck[p.key] = now.Add(7 * 24 * time.Hour).UnixMilli()
		}
		selected := map[int]bool{}
		auto, review := 0, 0
		for _, m := range matches {
			if m.Index < 0 || m.Index >= len(ready) || selected[m.Index] || m.Topic == "" || m.Reason == "" {
				continue
			}
			selected[m.Index] = true
			p := ready[m.Index]
			v := b.growthView(now)
			if v.room(p.source.Network) <= 0 || !a.growthConnected(p.source.Network) {
				delete(b.Scout.GrowthRecheck, p.key)
				continue
			}
			card := p.card(m, g.opts)
			if card.validate() != nil || b.allowedScout(card, now) != nil || b.add(card, now) != nil {
				continue
			}
			c := &b.Cards[len(b.Cards)-1]
			if c.Scout.Automatic {
				if e := a.approveLocked(s, b, c, now); e != nil {
					b.Cards = b.Cards[:len(b.Cards)-1]
					b.log(now, "Discover · Could not queue", clip(e.Error(), 180), p.source.URL)
					continue
				}
				auto++
			} else {
				b.log(now, "Discover · Ready for review", c.Title, p.source.URL)
				review++
			}
		}
		msg := fmt.Sprintf("Evaluated %d people. %d queued automatically, %d for review.", len(ready), auto, review)
		if len(ready) == 0 {
			msg = "No readable matching headlines or bios yet. Waiting for new profiles."
		} else if len(matches) == 0 {
			msg = fmt.Sprintf("Evaluated %d people. No strong matches this time.", len(ready))
		}
		b.Scout.GrowthStatus = msg
		b.log(now, "Discover · Network growth", msg, "")
		return nil
	})
}
func (p growthProspect) card(m editor.NetworkMatch, g growthSettings) Card {
	src := p.source
	sc := &scoutBinding{ID: scoutID(p.owner, src.Profile), Owner: p.owner, Profile: src.Profile, Name: src.Name, Action: "connect", Source: src.ID, URL: src.URL,
		Growth: true, Automatic: g.mode(src.Network) == "auto", Headline: p.profile.Title, Topic: m.Topic}
	c := Card{Scout: sc, Account: p.owner, Profile: src.Profile, URL: src.Profile, Name: src.Name, Network: src.Network, Kind: "connect", Body: "Connect",
		EvidenceID: p.post.ID, Target: strings.TrimSpace(p.post.Text), Title: "Connect with " + src.Name, Source: src.URL,
		Reason: clip(p.profile.Title, 120) + " · " + m.Topic + " — " + m.Reason}
	if src.Network == "x" {
		sc.Action = "follow"
		c.Kind = "follow"
		c.Body = "Follow"
		c.Title = "Follow " + src.Name + " on X"
	} else if g.Note && m.Note != "" {
		c.Kind = "invitation"
		c.Body = m.Note
	}
	return c
}
