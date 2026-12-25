package app

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/local/circle/internal/editor"
)

type conversationWriter interface {
	Write(context.Context, editor.Brief) (editor.Draft, error)
}

// Shortlist targets on a private copy. This exercises the same ordering,
// cooldowns, daily slots and outreach limits as local suggestions. None of the
// empty candidates enter the persistent ledger, review UI or phone approvals.
func (b *Board) replyTargets(cfg Config, now time.Time, li, x bool) []Card {
	scratch := *b
	scratch.preparing = true
	scratch.Cards = slices.Clip(b.Cards)
	scratch.Last = maps.Clone(b.Last)
	if li {
		reserveX := 0
		if cfg.XAccount != "" {
			reserveX = cfg.XPosts
		}
		addSignalsWithRoom(&scratch, b.Items, cfg.Account, now, reserveX, replySignals)
	}
	if x {
		scratch.selectXReplies(cfg.XAccount, now, false, true)
		scratch.selectXReplies(cfg.XAccount, now, true, true)
	}
	targets := scratch.Cards[len(b.Cards):]
	for i := range targets {
		// No identity or review slot is assigned until the writer succeeds.
		targets[i].ID = ""
	}
	return targets
}

const (
	linkedInReplyCooldown = 28 * 24 * time.Hour
	xReplyCooldown        = 7 * 24 * time.Hour
)

func (c Card) replyKey() string {
	if c.Network == "x" {
		return "x.reply." + digest([]byte(c.Account+"|"+c.URL))
	}
	return "signal:" + digest([]byte(c.Account+"|reply|"+c.URL))
}

func (a *Engine) personalize(ctx context.Context, started time.Time, cfg Config, writer conversationWriter) error {
	return a.personalizeNetworks(ctx, started, cfg, writer, true, true)
}

// A catchup or interrupted scan must not start work on the other network.
func (a *Engine) personalizeNetworks(ctx context.Context, started time.Time, cfg Config, writer conversationWriter, li, x bool) error {
	if !cfg.hasWriter() || writer == nil {
		return nil
	}
	a.mu.Lock()
	a.refreshTopics()
	work := a.st.Real.replyTargets(cfg, a.now(), li && a.paired(), x && a.xPaired())
	for _, c := range a.st.Real.Cards {
		if c.Status != "review" || c.Rev != 1 || c.Created < started.UnixMilli() || c.Day != day(started) {
			continue
		}
		// Notifications and timeline replies already went through this pass
		// before creation. Feed comments are written directly by suggest.
		if (li && c.Kind == "reply" && c.Source != "LinkedIn comment" && c.EvidenceID != "") || (c.Kind == "message" && c.EvidenceID != "") || (c.Kind == "email" && c.Mail != nil) {
			work = append(work, c)
		}
	}
	a.mu.Unlock()
	var failures []error
	for _, c := range work {
		if err := ctx.Err(); err != nil {
			return err
		}
		a.mu.Lock()
		if !a.canPersonalize(c, cfg) {
			a.mu.Unlock()
			continue
		}
		brief := editor.Brief{Network: c.Network, Kind: c.Kind, Source: c.Source, Title: c.Title, Summary: c.Target, Style: cfg.Style}
		a.st.Real.enrichReply(&brief, c, cfg)
		a.mu.Unlock()
		if _, research := writer.(investigationPlanner); research {
			if err := a.researchReply(ctx, cfg, c, &brief); err != nil {
				failures = append(failures, err)
				continue
			}
		}
		draft, err := writer.Write(ctx, brief)
		if r := a.suggestReferral(ctx, c, brief, cfg, writer, &draft, err, nil); r != nil {
			c.Referral, err = r, nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		skip := errors.Is(err, editor.ErrNoContribution)
		if err != nil && !skip {
			// Leave no placeholder or cooldown when this target can be retried.
			failures = append(failures, err)
			continue
		}
		if !skip && draft.Body == "" {
			failures = append(failures, errors.New("The writer returned an empty reply."))
			continue
		}
		a.mu.Lock()
		err = nil
		if a.canPersonalize(c, cfg) && (c.ID == "" || !skip) &&
			(c.Kind != "reply" && c.Kind != "comment" || a.st.Real.replyTier1(c) == brief.Tier1) {
			err = a.mutate(func(_ *State, b *Board) error {
				if c.ID == "" {
					now := a.now()
					if !skip {
						c.Body = draft.Body
						b.applyReferral(&c, now)
						c.ResearchKey, c.Findings = brief.ResearchKey, brief.Evidence
						if err := c.validate(); err != nil {
							return err
						}
						if err := b.add(c, now); err != nil {
							return err
						}
					}
					if c.Network == "x" {
						b.pruneXReplyCooldowns(now)
					}
					if b.Last == nil {
						b.Last = map[string]int64{}
					}
					b.Last[c.replyKey()] = now.UnixMilli()
					return nil
				}
				target := b.card(c.ID)
				target.Rev++
				target.Body, target.Referral = draft.Body, c.Referral
				b.applyReferral(target, a.now())
				target.ResearchKey, target.Findings = brief.ResearchKey, brief.Evidence
				return target.validate()
			})
		}
		a.mu.Unlock()
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (a *Engine) canPersonalize(c Card, cfg Config) bool {
	b := &a.st.Real
	now := a.now()
	if !a.st.Live || a.st.Paused || c.Day != day(now) || writerIdentity(a.st.Settings) != writerIdentity(cfg) ||
		a.st.Settings.XAccount != cfg.XAccount || a.st.Settings.Account != cfg.Account || a.st.Settings.Email != cfg.Email {
		return false
	}
	if c.ID != "" {
		fresh := b.card(c.ID)
		return fresh != nil && fresh.Status == "review" && fresh.Rev == 1 && fresh.hash() == c.hash()
	}
	if _, err := b.availableSlot(c, now, true); err != nil {
		return false
	}
	if c.Network == "x" {
		return a.xPaired() && cfg.XAccount == c.Account && b.xTargetMatches(c) &&
			now.Sub(time.UnixMilli(b.Last[c.replyKey()])) >= xReplyCooldown
	}
	return a.paired() && cfg.Account == c.Account && b.socialEvidence(c) == nil &&
		now.Sub(time.UnixMilli(b.Last[c.replyKey()])) >= linkedInReplyCooldown
}
