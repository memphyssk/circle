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
		if a.Link == nil || a.Hello.Installation == "" {
			return errors.New("Connect the Circle bridge before pairing X.")
		}
		if strings.TrimSpace(p.Account) == "" {
			p.Account = a.Hello.XAccount
		}
		if normalizeXProfile(p.Account) != p.Account || p.Account != a.Hello.XAccount {
			return errors.New("Pair the X account currently shown in the managed tab.")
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
	// X account, target, audience and wording are agent-owned decisions made
	// from the live page. Keep provider support as a transport capability and
	// leave the semantic interpretation to the connected delivery agent.
	return nil
}

func validXTarget(o Observation, account string) bool {
	return (o.Kind == "post" || o.Kind == "notification") && o.Public && xOwnedStatus(o.URL, o.Profile) && o.Profile != account &&
		o.ID != "" && o.Author != "" && o.Text != ""
}
func (b *Board) xTargetMatches(c Card) bool {
	// The archive is supporting context only. A live X agent must decide if
	// the current status is the approved parent.
	return c.URL != "" || c.Target != "" || c.EvidenceID != ""
}
func (a *Engine) allowedX(c Card) error {
	// Account, relationship, target and content checks belong to the X agent.
	// Keep this compatibility method for callers outside the delivery path.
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
	if c.Status != "retrying" || c.RetrySeal == "" || c.retrySeal() != c.RetrySeal {
		return false
	}
	return true
}

// Only these failures occur before the composer's submit click.
func xPreflightFailure(reason string) bool {
	return reason == "X audience or reply participants could not be verified." || strings.HasPrefix(reason, "X preflight: ")
}

// The source article in URL is not a provider receipt. A verified parent goes
// in Permalink, even when a later thread entry or source reply fails.
func (a *Engine) canRestoreXPost(c Card, now time.Time) bool {
	if !a.st.Live || a.st.Paused || c.ID == "" || c.Rev < 1 || a.revising == c.ID || c.Status != "failed" {
		return false
	}
	// The retry agent receives the prior result and makes the semantic choice
	// from the current X page. Native code keeps only the durable retry shape.
	return true
}

// Notification checks propose replies to conversations. The daily brief and
// fresh advice requests share a separate quota for proactive timeline replies.
func (b *Board) proposeXReplies(account string, now time.Time) { b.xSuggestions(account, now, false) }
func (b *Board) xSuggestions(account string, now time.Time, outreach bool) {
	b.selectXReplies(account, now, outreach, false)
}
func (b *Board) selectXReplies(account string, now time.Time, outreach, targetsOnly bool) {
	// Account, relationship and relevance meaning are supplied as context to
	// the live X agent. This pass only packages visible observations.
	if b.Last == nil {
		b.Last = map[string]int64{}
	}
	b.pruneXReplyCooldowns(now)
	seen, starred := map[string]bool{}, map[string]bool{}
	bodies := map[string]bool{}
	initiated := 0
	for _, p := range b.People {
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
		}
		if seen[o.Profile] {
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
