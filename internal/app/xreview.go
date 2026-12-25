package app

import (
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

// The empty network value preserves the signed review hashes of 0.2 cards.
func (c Card) channel() string {
	if c.Network == "x" || c.Network == "threads" {
		return c.Network
	}
	if c.Kind == "email" {
		return "gmail"
	}
	return "linkedin"
}

func (b *Board) dropObservations(network string) {
	keep := b.Items[:0]
	for _, o := range b.Items {
		if strings.HasPrefix(o.URL, xBase) != (network == "x") {
			keep = append(keep, o)
		}
	}
	clear(b.Items[len(keep):])
	b.Items = keep
}

func (a *Engine) configureX(method string, p Params, now time.Time) error {
	if len(a.busy) > 0 && (method != "pairX" || a.pairingBlocked("x")) {
		return errors.New("Wait for the current task to finish before changing the X account.")
	}
	cfg, b := &a.st.Settings, &a.st.Real
	if method == "pairX" {
		if a.Link == nil || a.Hello.Installation == "" || p.Account == "" || p.Account != a.Hello.XAccount || normalizeXProfile(p.Account) != p.Account {
			return errors.New("Circle hasn’t verified this X account yet. Check Accounts for its status.")
		}
		if cfg.XAccount != "" && cfg.XAccount != p.Account {
			return errors.New("Unpair the previous X profile first.")
		}
		expireApprovals(b, now, "x")
		if cfg.XAccount == "" && cfg.XPosts == 0 {
			cfg.XPosts = 1
		}
		cfg.XAccount, cfg.XInstallation, cfg.XWrite, cfg.Auto = p.Account, a.Hello.Installation, p.Write, p.Auto
		for i := range b.Cards {
			c := &b.Cards[i]
			if c.Network == "x" && c.Kind == "post" && c.Account == "" && c.Status == "review" {
				b.bindPostAuthor(c, p.Account)
			}
		}
		b.log(now, "X paired", p.Account, p.Account)
		return nil
	}
	expireApprovals(b, now, "x")
	cfg.XAccount, cfg.XInstallation, cfg.XWrite = "", "", false
	if cfg.Account == "" && cfg.Email == "" && !cfg.Threads.connected() {
		cfg.Auto = false
		delete(b.Last, "daily")
	}
	b.dropObservations("x")
	for key := range b.Last {
		if strings.HasPrefix(key, "x.") {
			delete(b.Last, key)
		}
	}
	b.XRun = ProfileRun{}
	b.XSamples = ""
	b.XVoice = VoiceLog{}
	for i := range b.Cards {
		c := &b.Cards[i]
		if c.Network == "x" && c.Status == "review" && c.Account != "" {
			c.Status = "closed"
			c.Result = "X unpaired. Prepare a fresh draft after pairing."
			c.Rev++
		}
	}
	for i := range b.People {
		contact := &b.People[i]
		contact.XChecked = 0
		contact.Following, contact.Follower = false, false
	}
	b.clearXImpact()
	b.clearStrategy("x")
	b.forgetRelations("X")
	b.log(now, "X unpaired", "The X account, writing samples and observations were removed. Saved people remain in the workspace.", "")
	return nil
}

func (c Card) validateX() error {
	if c.Kind == "follow" {
		return c.validateAuthorAction()
	}
	if !editor.XValid(c.socialBody()) {
		return errors.New("Use English text up to 280 weighted characters on X. Remove links and @mentions from the body.")
	}
	if c.MentionName != "" || c.MentionURL != "" || c.Mail != nil || (c.Account != "" && normalizeXProfile(c.Account) != c.Account) {
		return errors.New("Check the account and destination for this X draft.")
	}
	switch c.Kind {
	case "post":
		if c.Profile != "" || c.EvidenceID != "" || len(c.Image) > 5<<20 {
			return errors.New("An X post needs a single image of up to 5 MB and no reply target.")
		}
		if c.Comment != "" && !editor.XSource(c.Comment) {
			return errors.New("Use a single public HTTPS URL for the source reply.")
		}
	case "comment":
		if c.EvidenceID == "" || c.Target == "" || c.Name == "" || c.Profile == c.Account || !xOwnedStatus(c.URL, c.Profile) ||
			c.Comment != "" || c.Alt != "" || len(c.Image) != 0 {
			return errors.New("Choose a verified X post and write a plain text reply.")
		}
	default:
		return errors.New("Only posts, replies and follows are supported for X.")
	}
	return nil
}

func validXTarget(o Observation, account string) bool {
	return (o.Kind == "post" || o.Kind == "notification") && o.Public && xOwnedStatus(o.URL, o.Profile) && o.Profile != account &&
		o.ID != "" && o.Author != "" && o.Text != ""
}
func (b *Board) xTargetMatches(c Card) bool {
	if b.isMuted(c.Profile, "") {
		return false
	}
	for _, o := range b.Items {
		if o.ID == c.EvidenceID && validXTarget(o, c.Account) && o.URL == c.URL && o.Profile == c.Profile && o.Text == c.Target && o.Author == c.Name {
			return true
		}
	}
	return false
}
func (a *Engine) allowedX(c Card) error {
	cfg := a.st.Settings
	if !cfg.XWrite || !a.xPaired() || c.Account != cfg.XAccount {
		return errors.New("Pair the correct X account and enable approved X actions in Settings.")
	}
	if err := c.validate(); err != nil {
		return err
	}
	if c.Kind == "follow" {
		return a.st.Real.authorActionCheck(c)
	}
	if c.Kind == "comment" && !a.st.Real.xTargetMatches(c) && !a.canReinspectXReply(c) {
		return errors.New("The original X post changed. Review it again before replying.")
	}
	return nil
}

// A busy feed can rotate an older failed reply out of Items. Its signed
// public snapshot still names one exact status. Let the publishing agent
// recheck that snapshot against the live page unless a later observation
// contradicts it. Normal first-time approvals still require local evidence.
func (a *Engine) canReinspectXReply(c Card) bool {
	if c.Status == "sending" && c.RetryFrom != "" {
		c.Status = "retrying"
	}
	if c.Status != "retrying" || c.RetrySeal == "" || c.retrySeal() != c.RetrySeal || a.st.Real.isMuted(c.Profile, "") {
		return false
	}
	for _, o := range a.st.Real.Items {
		if o.ID == c.EvidenceID || o.URL == c.URL {
			return false
		}
	}
	p := a.feed.posts[feedKey("x", c.Account, c.URL)]
	return p == nil || p.Public && p.Profile == c.Profile && p.Author == c.Name && (p.compact || p.Text == c.Target)
}

// Only these failures occur before the composer's submit click.
func xPreflightFailure(reason string) bool {
	return reason == "X audience or reply participants could not be verified." || strings.HasPrefix(reason, "X preflight: ")
}

// The source article in URL is not a provider receipt. A verified parent goes
// in Permalink, even when a later thread entry or source reply fails.
func (a *Engine) canRestoreXPost(c Card, now time.Time) bool {
	if !a.st.Live || a.st.Paused || c.ID == "" || c.Rev < 1 || c.Day != day(now) || a.revising == c.ID ||
		c.Status != "failed" || c.Network != "x" || c.Kind != "post" || c.Permalink != "" || len(c.ThreadReceipts) != 0 {
		return false
	}
	if !xPreflightFailure(c.Result) {
		return false
	}
	// The old authorization may have timed out. Its contents must still match
	// the failed attempt. Recheck the currently paired account and permissions.
	return c.Approved > 0 && c.ApprovedHash != "" && c.hash() == c.ApprovedHash && a.allowed(c) == nil
}

// Notification checks propose replies to conversations. The daily brief and
// fresh advice requests share a separate quota for proactive timeline replies.
func (b *Board) proposeXReplies(account string, now time.Time) { b.xSuggestions(account, now, false) }
func (b *Board) xSuggestions(account string, now time.Time, outreach bool) {
	b.selectXReplies(account, now, outreach, false)
}
func (b *Board) selectXReplies(account string, now time.Time, outreach, targetsOnly bool) {
	if account == "" || normalizeXProfile(account) != account {
		return
	}
	if b.Last == nil {
		b.Last = map[string]int64{}
	}
	b.pruneXReplyCooldowns(now)
	seen, starred := map[string]bool{}, map[string]bool{}
	connected, bodies := map[string]bool{}, map[string]bool{}
	initiated := 0
	for _, p := range b.People {
		if p.Following || p.Follower {
			connected[p.XProfile] = true
		}
		if p.Star {
			starred[p.XProfile] = true
		}
	}
	n, nonposts := 0, 0
	for _, c := range b.Cards {
		if c.Day != day(now) || c.pool() != generalPool {
			continue
		}
		if c.Kind != "post" {
			nonposts++
		}
		if c.Network == "x" && c.Kind == "comment" {
			seen[c.Profile] = true
			bodies[c.Body] = true
			if c.Source == "X timeline" {
				initiated++
			}
			n++
		}
	}
	remaining := min(4-n, 12-nonposts)
	if outreach {
		remaining = min(remaining, 2-initiated)
	}
	if remaining <= 0 {
		return
	}
	type reply struct {
		o      Observation
		at     time.Time
		advice bool
	}
	var list []reply
	for _, o := range b.Items {
		advice := false
		if outreach {
			if o.Kind != "post" || (!starred[o.Profile] && !connected[o.Profile]) {
				continue
			}
			v := b.topicIndex[o.URL]
			advice = v.adviceRequest && v.owner == account && v.matches(o)
			relevant := advice
			if !advice && strings.Contains(o.Text, "?") {
				for _, named := range topicFeatures(authorWords(o.Text)) {
					if named {
						relevant = true
						break
					}
				}
			}
			if !relevant {
				continue
			}
		} else if o.Kind != "notification" {
			continue
		}
		if !validXTarget(o, account) || b.isMuted(o.Profile, "") || seen[o.Profile] || len(strings.Fields(o.Text)) < 3 {
			continue
		}
		at, err := time.Parse(time.RFC3339, o.Date)
		if err != nil || at.After(now) || now.Sub(at) > 48*time.Hour {
			continue
		}
		list = append(list, reply{o, at, advice})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if starred[list[i].o.Profile] != starred[list[j].o.Profile] {
			return starred[list[i].o.Profile]
		}
		if list[i].advice != list[j].advice {
			return list[i].advice
		}
		return list[i].at.After(list[j].at)
	})
	for _, r := range list {
		o := r.o
		c := Card{Network: "x", Kind: "comment", Account: account, Profile: o.Profile, Name: o.Author, Title: "Reply to " + o.Author + " on X", Source: "X notification", Target: o.Text, URL: o.URL, EvidenceID: o.ID, Reason: "This person replied to you on X in the past 48 hours."}
		key := c.replyKey()
		if seen[o.Profile] || b.Last[key] != 0 {
			continue
		}
		if outreach {
			c.Source = "X timeline"
			c.Reason = "A connection asked a public question on X in the past 48 hours."
			if r.advice {
				c.Reason = "A connection is looking for advice or a recommendation on X."
			}
		}
		if !targetsOnly {
			c.Body = editor.Local(editor.Brief{Network: "x", Kind: "comment", Source: "X", Title: "Reply on X", Summary: o.Text}).Body
			if bodies[c.Body] || c.validate() != nil {
				continue
			}
		}
		if b.add(c, now) != nil {
			continue
		}
		seen[o.Profile] = true
		bodies[c.Body] = true
		b.Last[key] = now.UnixMilli()
		remaining--
		if remaining <= 0 {
			break
		}
	}
}

func (b *Board) pruneXReplyCooldowns(now time.Time) {
	for key, ts := range b.Last {
		if strings.HasPrefix(key, "x.reply.") && now.Sub(time.UnixMilli(ts)) >= xReplyCooldown {
			delete(b.Last, key)
		}
	}
}
