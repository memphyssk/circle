package app

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// A retry is a new, explicit approval of the remaining work on the same card.
// Keep a distinct queue state so an expired or canceled follow-up can never
// become a new editable original, even across a restart.
func (c Card) queued() bool   { return c.Status == "approved" || c.Status == "retrying" }
func (c Card) followup() bool { return c.Kind == "post" && c.Permalink != "" }

func (c Card) retryNeedsCheck() bool {
	// Public browser deliveries always reconcile the earlier attempt with
	// the verification agent before offering any composer operation.
	if (c.Network == "" || c.Network == "x") && publishKind(c.Kind) {
		return false
	}
	// Older builds recorded ambiguous thread outcomes as partial. Only a
	// positive pre-submit rejection or a held send rules out a prior click.
	return c.Status == "unknown" || c.Status == "partial" && len(c.Thread) > 0 &&
		!strings.HasPrefix(c.Result, "X stopped before submitting a thread reply.") &&
		!strings.HasPrefix(c.Result, "Post published. Follow-up held.") &&
		!strings.HasPrefix(c.Result, "X thread stopped.")
}

// Unlike hash(), this fingerprint includes the immutable receipt chain and
// excludes scheduling/approval metadata. It grants no authority to send.
func (c Card) retrySeal() string {
	c.Rev, c.Slot, c.Day = 0, 0, ""
	c.At, c.Approved, c.Expires = 0, 0, 0
	if c.Status == "retrying" {
		c.Status = c.RetryFrom
	}
	c.ApprovedHash, c.RetryFrom, c.RetrySeal = "", "", ""
	data, _ := json.Marshal(c)
	return digest(data)
}

func (c *Card) cancelRetry() {
	c.Status, c.RetryFrom = c.RetryFrom, ""
	c.At, c.Approved, c.Expires = 0, 0, 0
	c.ApprovedHash = ""
	c.Rev++
}

// First test the saved evidence, then calculate a fresh reservation. A failed
// attempt already used today's slot. Yesterday's card must fit today's limits.
func (a *Engine) retryCandidate(c Card, now time.Time) (Card, error) {
	if !a.st.Live || c.SourceReceipt != "" || !c.needsDeliveryCheck() || c.ID == "" || c.Rev < 1 || c.ID == a.revising || c.Manual || c.Kind == "discussion" {
		return Card{}, ErrStale
	}
	if a.st.Paused {
		return Card{}, errors.New("Resume the agent to try again.")
	}
	seal := c.retrySeal()
	if c.RetrySeal != "" {
		if seal != c.RetrySeal {
			return Card{}, ErrStale
		}
	} else if c.Approved <= 0 || c.ApprovedHash == "" || c.hash() != c.ApprovedHash {
		return Card{}, errors.New("The original approval no longer matches this action.")
	}
	if c.followup() {
		if c.Status == "failed" {
			return Card{}, ErrStale
		}
		if _, _, _, _, ok := approvedFollowup(c); !ok {
			return Card{}, errors.New("The original is already published. No verified follow-up target remains.")
		}
	} else if c.Status == "partial" || len(c.ThreadReceipts) > 0 || c.Permalink != "" && c.Kind != "email" {
		return Card{}, errors.New("The previous delivery has an inconsistent receipt.")
	}
	b := &a.st.Real
	if c.Day != day(now) {
		slot, err := b.availableSlot(c, now, false)
		if err != nil {
			return Card{}, err
		}
		c.Day, c.Slot = day(now), slot
	}
	if err := c.validate(); err != nil {
		return Card{}, err
	}
	c.RetrySeal = seal
	c.RetryFrom, c.Status = c.Status, "retrying"
	c.Rev++
	c.At, c.Approved, c.Expires = 0, now.UnixMilli(), now.Add(10*time.Minute).UnixMilli()
	if err := a.retryAllowed(c, now); err != nil {
		return Card{}, err
	}
	return c, nil
}

func (a *Engine) retryAllowed(c Card, now time.Time) error {
	if c.Status != "retrying" || c.RetrySeal == "" {
		return ErrStale
	}
	if !c.followup() {
		return a.allowed(c)
	}
	// The parent already used its tag cooldown and may carry media. Only
	// the next response will be sent under its existing verified receipt.
	if _, _, _, _, ok := approvedFollowup(c); !ok {
		return ErrStale
	}
	if err := a.publisherReady(); err != nil {
		return err
	}
	cfg := a.st.Settings
	if !(c.Network == "" && a.paired() && cfg.Write && cfg.Account == c.Account || c.Network == "x" && a.xPaired() && cfg.XWrite && cfg.XAccount == c.Account) {
		return errors.New("Pair the original account and enable approved actions in Settings.")
	}
	return a.st.Real.guardPackage(c, now)
}

func (a *Engine) queueRetry(b *Board, c *Card, p Params, now time.Time) error {
	if p.phone != nil || p.telegram != nil || !p.Live || !c.needsDeliveryCheck() {
		return ErrStale
	}
	if c.retryNeedsCheck() && !p.Allow {
		return errors.New("The previous attempt may have succeeded. Confirm it is missing before retrying.")
	}
	next, err := a.retryCandidate(*c, now)
	if err != nil {
		return err
	}
	next.ApprovedHash = next.hash()
	*c = next
	title := "Retry approved"
	if c.followup() {
		title = "Remaining follow-up approved"
	}
	b.log(now, title, c.Title, c.Permalink)
	return nil
}

// A canceled retry or restored backup loses all send authority. Preserve the
// fingerprint of the original attempt so it can still be approved afresh.
func (c *Card) rememberDelivery() {
	if c.needsDeliveryCheck() && c.Approved > 0 && c.ApprovedHash != "" && c.hash() == c.ApprovedHash {
		c.RetrySeal = c.retrySeal()
	}
}

// A final X thread receipt is saved before the card's final status. A crash
// in that gap must not offer to repeat the verified last entry.
func (c *Card) interruptedDelivery(reason string) {
	if c.Status == "linking" && c.Network == "x" && c.Kind == "post" && len(c.Thread) > 0 && c.Approved > 0 && c.ApprovedHash != "" && c.hash() == c.ApprovedHash && c.validate() == nil && xOwnedStatus(c.Permalink, c.Account) {
		expected := len(c.Thread)
		if c.Comment != "" {
			expected++
		}
		verified := len(c.ThreadReceipts) == expected
		seen := map[string]bool{xStatusID(c.Permalink): true}
		for _, receipt := range c.ThreadReceipts {
			if !xOwnedStatus(receipt, c.Account) || seen[xStatusID(receipt)] {
				verified = false
				break
			}
			seen[xStatusID(receipt)] = true
		}
		if verified {
			c.Status, c.Result = "confirmed", "Verified the complete thread on X."
			return
		}
	}
	c.Status, c.Result = "unknown", reason
	c.rememberDelivery()
}
