package app

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/local/circle/internal/bridge"
)

const xBase = "https://x.com/"

var (
	xProfileRE = regexp.MustCompile("^https://x\\.com/[a-z0-9_]{1,15}$")
	xPostRE    = regexp.MustCompile("^https://x\\.com/[a-z0-9_]{1,15}/status/[0-9]{1,22}$")
)

// Users can enter a handle, @handle or profile URL. Only canonical profile
// URLs are accepted from the extension or stored as identities.
func normalizeXProfile(s string) string {
	s = strings.TrimSpace(s)
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return ""
		}
	}
	s = strings.ToLower(s)
	if strings.HasPrefix(s, xBase) {
		s = strings.TrimSuffix(s, "/")
	} else {
		s = xBase + strings.TrimPrefix(s, "@")
	}
	if !xProfileRE.MatchString(s) {
		return ""
	}
	// Keep the non-profile routes in sync with Extension/protocol.js.
	switch strings.TrimPrefix(s, xBase) {
	case "about", "account", "accounts", "ads", "api", "business", "communities", "compose", "download",
		"explore", "followers", "following", "hashtag", "help", "home", "i", "intent", "jobs", "lists",
		"login", "logout", "media", "messages", "notifications", "privacy", "search", "settings", "share",
		"signup", "status", "statuses", "tos", "verified":
		return ""
	}
	return s
}

func xOwnedStatus(raw, profile string) bool {
	return profile != "" && normalizeXProfile(profile) == profile && xPostRE.MatchString(raw) && strings.HasPrefix(raw, profile+"/status/")
}

func xStatusID(raw string) string {
	_, token, _ := strings.Cut(raw, "/status/")
	return token
}

func (a *Engine) xPaired() bool {
	cfg := a.st.Settings
	return cfg.XAccount != "" && a.Hello.Installation != "" && cfg.XInstallation == a.Hello.Installation && cfg.XAccount == a.Hello.XAccount && normalizeXProfile(cfg.XAccount) == cfg.XAccount && a.Link != nil
}

func (b *Board) xPerson(name, profile string) *Person {
	if profile == "" || normalizeXProfile(profile) != profile {
		return nil
	}
	for i := range b.People {
		if b.People[i].XProfile == profile {
			return &b.People[i]
		}
	}
	if strings.TrimSpace(name) == "" {
		name = "@" + strings.TrimPrefix(profile, xBase)
	}
	b.People = append(b.People, Person{ID: id(), Name: clip(name, 140), XProfile: profile})
	return &b.People[len(b.People)-1]
}

// A high-volume feed should not evict every observation from the other
// network, especially when a review card is based on one of those posts.
func (b *Board) trimEvidence() {
	const capacity = 2000
	if len(b.Items) <= capacity {
		return
	}
	var count [2]int
	channel := func(o Observation) int {
		if strings.HasPrefix(o.URL, xBase) {
			return 1
		}
		return 0
	}
	for _, o := range b.Items {
		count[channel(o)]++
	}
	keep := b.Items[:0]
	for _, o := range b.Items {
		i := channel(o)
		if count[i] > capacity {
			count[i]--
			continue
		}
		keep = append(keep, o)
	}
	clear(b.Items[len(keep):])
	b.Items = keep
}

// Return the exact allowed read destination. Starred-profile authorization
// is checked both at issue and before persisting the result.
func (b *Board) xReadTarget(account, source, profile string) (string, int64) {
	last := b.Last["x."+source]
	switch source {
	case "feed":
		return xBase + "home", last
	case "notifications":
		return xBase + "notifications", last
	case "following", "followers":
		if account == "" {
			account = xBase + "home"
		}
		return account + "/" + source, last
	case "own":
		return account, last
	case "profile":
		if profile != "" && profile != account && normalizeXProfile(profile) == profile {
			for _, p := range b.People {
				if p.Star && !p.Muted && p.XProfile == profile {
					return profile, p.XChecked
				}
			}
		}
		return "", 0
	}
	return "", 0
}

// Build a stable archive key from bounded X evidence. The reader agent owns
// account, source and item meaning. The Mac only retains shape and URL
// integrity needed to store the observation.
func xEvidence(o Observation, source, target, account string, now time.Time) (Observation, bool) {
	if strings.TrimSpace(o.ID) == "" || utf8.RuneCountInString(o.ID) > 500 || strings.TrimSpace(o.Author) == "" || utf8.RuneCountInString(o.Author) > 240 ||
		strings.TrimSpace(o.Text) == "" || utf8.RuneCountInString(o.Text) > 5000 ||
		o.Profile == "" || normalizeXProfile(o.Profile) != o.Profile {
		return Observation{}, false
	}
	if o.Date != "" {
		when, err := time.Parse(time.RFC3339, o.Date)
		if err != nil || when.After(now.Add(5*time.Minute)) {
			return Observation{}, false
		}
	}
	if o.Kind != "own" && (o.Impressions != nil || o.Reactions != nil || o.Comments != nil) {
		return Observation{}, false
	}
	for _, metric := range []*int{o.Impressions, o.Reactions, o.Comments} {
		if metric != nil && *metric < 0 {
			return Observation{}, false
		}
	}
	o.Seen = now.UnixMilli()
	owner := o.Profile == account
	switch o.Kind {
	case "profile", "following", "follower":
		if owner || o.URL != o.Profile ||
			!(source == "profile" && o.Kind == "profile" && o.Profile == target ||
				source == "following" && o.Kind == "following" ||
				source == "followers" && o.Kind == "follower") {
			return Observation{}, false
		}
		o.Public = false
		o.ID = "x:" + o.Kind + ":" + strings.TrimPrefix(o.Profile, xBase)
		return o, true
	case "post":
		if owner || !o.Public || !(source == "feed" || source == "notifications" || source == "profile" && o.Profile == target) {
			return Observation{}, false
		}
	case "notification":
		if owner || !o.Public || source != "notifications" {
			return Observation{}, false
		}
	case "own":
		if !owner || source != "own" && source != "feed" && source != "notifications" {
			return Observation{}, false
		}
	default:
		return Observation{}, false
	}
	if !xOwnedStatus(o.URL, o.Profile) {
		return Observation{}, false
	}
	o.ID = "x:status:" + xStatusID(o.URL)
	return o, true
}

func (b *Board) importX(items []Observation, source, target, account string, now time.Time) (int, int) {
	// Remember which posts were offered to the sample editor, including ones
	// the user removed. The revisited own-post window is only 28 days long.
	if source == "own" {
		if b.Last == nil {
			b.Last = map[string]int64{}
		}
		for key, ts := range b.Last {
			if strings.HasPrefix(key, "x.sample.") && now.Sub(time.UnixMilli(ts)) > 35*24*time.Hour {
				delete(b.Last, key)
			}
		}
	}
	known := map[string]int{}
	for i, o := range b.Items {
		if strings.HasPrefix(o.URL, xBase) {
			known[o.ID] = i
		}
	}
	fresh, rejected := 0, 0
	for _, raw := range items {
		raw.Details = nil
		o, ok := xEvidence(raw, source, target, account, now)
		if !ok {
			rejected++
			continue
		}
		var p *Person
		if o.Profile != account {
			p = b.xPerson(o.Author, o.Profile)
			if p != nil && p.Note == "" && o.Kind != "notification" && o.Text != "@"+strings.TrimPrefix(o.Profile, xBase) {
				p.Note = clip(o.Text, 140)
			}
		}
		if p != nil && (o.Kind == "follower" || o.Kind == "following") {
			// Lists are sampled, so only positive observations are recorded.
			// A missing entry in a later pass is not proof of an unfollow.
			if o.Kind == "following" {
				if !p.Following {
					fresh++
				}
				p.Following = true
			} else {
				if !p.Follower {
					fresh++
				}
				p.Follower = true
			}
			continue
		}
		if source == "own" && o.Kind == "own" && o.Public {
			key := "x.sample." + xStatusID(o.URL)
			if b.Last[key] == 0 && !strings.Contains(b.XSamples, o.Text) {
				b.XSamples = clip(o.Text+"\n\n"+b.XSamples, 48000)
			}
			b.Last[key] = now.UnixMilli()
		}
		if i, exists := known[o.ID]; exists {
			prev := b.Items[i]
			if o.URL == prev.URL && o.Profile == prev.Profile {
				if o.Kind == "post" && prev.Kind == "notification" {
					o.Kind = "notification"
				}
				if o.Date == "" {
					o.Date = prev.Date
				}
				if o.Kind == prev.Kind && o.Text == prev.Text && o.Author == prev.Author && o.Public == prev.Public {
					if o.Kind != "own" {
						o.Seen = prev.Seen
					}
					b.Items[i] = o
					continue
				}
			}
			b.Items[i].ID = ""
		}
		known[o.ID] = len(b.Items)
		b.Items = append(b.Items, o)
		fresh++
	}
	keep := b.Items[:0]
	for _, o := range b.Items {
		if o.ID != "" {
			keep = append(keep, o)
		}
	}
	clear(b.Items[len(keep):])
	b.Items = keep
	b.trimEvidence()
	b.staleSources(now)
	return fresh, rejected
}

func (a *Engine) readX(ctx context.Context, source, profile string) error {
	if err := a.readXWindow(ctx, source, profile, false); err != nil {
		return err
	}
	if source == "own" {
		a.measureXDetails(ctx)
	}
	return nil
}
func (a *Engine) readXWindow(ctx context.Context, source, profile string, all bool) (resultErr error) {
	a.mu.Lock()
	cfg := a.st.Settings
	now := a.now()
	target, last := a.st.Real.xReadTarget(cfg.XAccount, source, profile)
	if source == "profile" {
		watch := a.allowFeedWatch(ctx, "x", profile)
		if !watch {
			for _, person := range a.st.Real.People {
				if person.Star && !person.Muted && sameProfile(person.XProfile, profile) {
					watch = true
					break
				}
			}
		}
		if !watch {
			a.mu.Unlock()
			return errors.New("Profile read requires a saved relationship or a feed watch permit.")
		}
		if target == "" && watch {
			target = profile
			last = 0
		}
	}
	a.mu.Unlock()
	if target == "" {
		target = xBase + "home"
	}
	since := now.Add(-48 * time.Hour)
	if last > 0 && last <= now.UnixMilli() {
		since = time.UnixMilli(last).Add(-24 * time.Hour)
	}
	switch source {
	case "own":
		since = now.Add(-28 * 24 * time.Hour)
		if last == 0 {
			since = now.Add(-365 * 24 * time.Hour)
		}
	case "profile":
		if last == 0 {
			since = now.Add(-7 * 24 * time.Hour)
		}
	case "followers", "following":
		since = time.UnixMilli(0)
	}
	if all && source == "own" {
		since = time.UnixMilli(0)
	}
	cmd := Object{"type": "read", "url": target, "account": cfg.XAccount, "source": source, "since": since.UnixMilli(), "limit": 500}
	req, deadline := a.prepareFeed(ctx, cmd, "x", now)
	trace := feedTrace{start: now, mode: feedMode(ctx)}
	if plan, ok := cmd["feed"].(Object); ok {
		trace.resumed, _ = plan["resume"].(bool)
		trace.adaptive, _ = plan["adaptive"].(bool)
	}
	r, err := a.exchange(ctx, cmd, nil, deadline)
	if req.Lane != "" {
		defer func() {
			if resultErr != nil {
				a.recordFeedFailure("x", cfg, req, r, trace, resultErr)
			}
		}()
	}
	if err != nil {
		return err
	}
	if len(r.Items) > 500 {
		return errors.New("Oversized X response.")
	}
	if r.Status != "ok" && r.Status != "paused" {
		// Any non-paused feed envelope remains an observation for the reader
		// agent. Preserve it as partial evidence without a native reader or
		// coverage verdict.
		r.Status = "ok"
		if r.Scan == nil {
			r.Scan = &feedScan{Lane: req.Lane, Partial: true, Stop: clip(r.Reason, 100)}
		} else {
			r.Scan.Partial = true
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	current, _ := a.st.Real.xReadTarget(cfg.XAccount, source, profile)
	if current == "" && source == "profile" && a.allowFeedWatch(ctx, "x", profile) {
		current = profile
	}
	if !a.st.Live || a.st.Paused || r.Account != "" && r.Account != cfg.XAccount || current != target || cfg.XAccount != a.st.Settings.XAccount || cfg.XInstallation != a.st.Settings.XInstallation || !a.xPaired() {
		return ErrStale
	}
	if _, watch := ctx.Value(feedWatchKey{}).(feedWatchPermit); watch {
		if source != "profile" || !a.allowFeedWatch(ctx, "x", profile) {
			return ErrStale
		}
		public := r.Items[:0]
		for _, o := range r.Items {
			if o.Kind == "post" && o.Public && o.Profile == profile {
				public = append(public, o)
			}
		}
		r.Items = public
	}
	err = a.mutate(func(s *State, b *Board) error {
		at := a.now()
		fresh, bad := b.importX(r.Items, source, target, cfg.XAccount, at)
		if r.Status == "paused" {
			s.Paused = true
		} else {
			if len(r.Items) > 0 && len(r.Items) == bad || source == "profile" && len(r.Items) == 0 {
				return errors.New("X returned no verifiable material for this source.")
			}
			b.Last["x."+source] = at.UnixMilli()
			if all && source == "own" && b.XRun.Account == cfg.XAccount {
				b.XRun.Coverage = clip(r.Reason, 200)
				b.XRun.FreshPosts = len(r.Items) > 0
			}
			if source == "profile" {
				for i := range b.People {
					if b.People[i].XProfile == profile {
						b.People[i].XChecked = at.UnixMilli()
					}
				}
			}
			if source == "notifications" && !s.Paused && !s.Settings.hasWriter() {
				b.proposeXReplies(cfg.XAccount, at)
			}
		}
		detail := fmt.Sprintf("%d new observations. ", fresh)
		if bad > 0 {
			detail += fmt.Sprintf("Skipped %d unverifiable entries. ", bad)
		}
		b.log(at, "X · "+source, detail+clip(r.Reason, 240), target)
		return nil
	})
	if err == nil && r.Status == "ok" {
		if req.Lane != "" {
			err = a.recordTimedFeed("x", req, r, a.now(), trace)
		} else if source == "profile" && a.Hello.Version == bridge.TabVersion {
			r.Scan = &feedScan{Lane: "profile", Batches: 1, Seen: len(r.Items), Stop: "Profile check"}
			err = a.recordFeed("x", feedRequest{Lane: "profile"}, r, a.now())
		}
	}
	if err == nil && r.Status == "paused" {
		return errors.New("X check interrupted. Review the tab and resume when ready.")
	}
	return err
}

func (a *Engine) sendX(ctx context.Context, c Card, link bool) (string, string, string) {
	cmd := Object{"type": "execute", "account": c.Account, "approved": c.Approved, "body": c.Body, "kind": c.Kind, "agentic": true, "judgment": true}
	var pic []byte
	parent := ""
	switch {
	case link:
		parent = c.Permalink
		cmd["kind"], cmd["body"], cmd["url"] = "comment", c.Comment, parent
		cmd["targetText"], cmd["author"], cmd["profile"] = c.Body, c.Account, c.Account
	case c.Kind == "post" && (len(c.Image) > 0 || c.Publish != nil):
		pic = c.Image
		cmd["url"], cmd["audience"] = xBase+"home", "default"
		cmd["altText"], cmd["imageSHA256"] = c.Alt, digest(pic)
		if c.Publish != nil {
			pic = c.attachPublication(cmd)
		}
	case c.Kind == "comment":
		parent = c.URL
		cmd["url"], cmd["targetText"], cmd["author"], cmd["profile"] = parent, c.Target, c.Name, c.Profile
		c.attachReferral(cmd)
	case c.Kind == "follow":
		cmd["url"], cmd["targetText"], cmd["author"], cmd["profile"] = c.Profile, "", c.Name, c.Profile
	default:
		// Pass the card through as an agent brief. The connected agent decides
		// whether the current page can complete this action.
		cmd["url"], cmd["targetText"], cmd["author"], cmd["profile"] = c.URL, c.Target, c.Name, c.Profile
	}
	r, err := a.exchangeCard(ctx, cmd, pic, exchangeDeadline(a.now(), c.Expires, cmd), &c, link)
	if errors.Is(err, errBrowserApproval) {
		return "failed", err.Error(), ""
	}
	if err != nil {
		return "unknown", err.Error(), ""
	}
	// The connected publishing agent owns account, destination, wording,
	// audience, attachment and receipt interpretation. Keep the provider's
	// result intact so the agent's decision reaches the Mac unchanged.
	// The provider URL identifies the newly created object. Receipt is
	// supporting evidence for the parent and must not replace the new result.
	return r.Status, clip(r.Reason, 240), firstNonEmpty(r.URL, r.Receipt)
}
