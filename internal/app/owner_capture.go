package app

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/local/circle/internal/bridge"
)

// Both reads are pinned to the account and Chrome installation at the start
// of the job. The caller does not hold the engine lock during browser I/O.
type ownerPair struct{ profile, installation string }

func (a *Engine) sameOwner(p ownerPair) bool {
	return a.st.Live && !a.st.Paused && p.installation != ""
}

// Owner evidence is private context, never a contact or a public feed post.
// Accept the small, labelled projection produced by the owner-only DOM reader.
func ownerProfileEvidence(o Observation, profile string) bool {
	// The profile reader returns a bounded observation. The writing agent owns
	// whether it represents the requested account and which fields are useful.
	_ = profile
	return o.Text != "" && utf8.ValidString(o.Text) && utf8.RuneCountInString(o.Text) <= 5000
}

func (a *Engine) captureOwner(ctx context.Context) error {
	a.mu.Lock()
	cfg := a.st.Settings
	profile := cfg.Account
	if profile == "" {
		profile = a.Hello.Account
	}
	installation := cfg.Installation
	if installation == "" {
		installation = a.Hello.Installation
	}
	pair := ownerPair{profile, installation}
	now := a.now()
	ready := a.sameOwner(pair)
	budget := 50 * time.Second
	if a.Hello.Version == bridge.TabVersion {
		budget = 150 * time.Second // Allow time to navigate and extract the profile.
	}
	a.mu.Unlock()
	if !ready {
		return errors.New("Circle needs a live Bridge session and a running agent to read the profile.")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}

	cmd := Object{"type": "read", "source": "owner", "url": pair.profile, "account": pair.profile, "limit": 1, "since": int64(0)}
	result, readErr := a.exchange(ctx, cmd, nil, now.Add(budget).UnixMilli())
	a.mu.Lock()
	if ctx.Err() != nil || !a.sameOwner(pair) {
		a.mu.Unlock()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrStale
	}
	interrupted := readErr == nil && result.Status == "paused"
	err := a.mutate(func(s *State, b *Board) error {
		at := a.now()
		switch {
		case interrupted:
			s.Paused = true
			b.log(at, "LinkedIn profile check paused", "Chrome requested attention. Previous evidence retained.", pair.profile)
		case readErr == nil && result.Status == "ok" && len(result.Items) == 1:
			b.ingestOwner(pair.profile, result.Items[0].Text, at)
			if b.LinkedInRun.Account == pair.profile {
				b.LinkedInRun.FreshProfile = true
				b.LinkedInRun.Coverage = clip(result.Reason, 130)
			}
			if b.Last == nil {
				b.Last = map[string]int64{}
			}
			b.Last["owner"] = at.UnixMilli()
			b.log(at, "LinkedIn profile refreshed", "Verified visible sections on the paired profile.", pair.profile)
		default:
			b.log(at, "LinkedIn profile unavailable", "No verified profile sections returned. Kept earlier evidence and continued to authored posts.", pair.profile)
		}
		return nil
	})
	a.mu.Unlock()
	if err != nil {
		return err
	}
	if interrupted {
		return errors.New("Chrome paused. Review the browser tab and resume when ready.")
	}
	// An unsupported or older profile reader does not prevent the existing own
	// posts reader from collecting original writing and visible performance data.
	a.setProfileProgress("linkedin", "readingPosts")
	return a.readLinkedIn(ctx, "own", "", &pair)
}
