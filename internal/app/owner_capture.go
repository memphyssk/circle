package app

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/local/circle/internal/bridge"
)

// Both reads are pinned to the account and Chrome installation at the start
// of the job. The caller does not hold the engine lock during browser I/O.
type ownerPair struct{ profile, installation string }

func (a *Engine) sameOwner(p ownerPair) bool {
	cfg := a.st.Settings
	return a.st.Live && !a.st.Paused && a.paired() && cfg.Account == p.profile && cfg.Installation == p.installation
}

// Owner evidence is private context, never a contact or a public feed post.
// Accept the small, labelled projection produced by the owner-only DOM reader.
func ownerProfileEvidence(o Observation, profile string) bool {
	if !profileRE.MatchString(profile) || o.Kind != "owner" || o.Profile != profile || o.URL != profile || o.ID != "owner:"+profile ||
		o.Public || o.Date != "" || o.Degree != 0 || o.Impressions != nil || o.Comments != nil || o.Reactions != nil ||
		strings.TrimSpace(o.Author) == "" || utf8.RuneCountInString(o.Author) > 240 || !utf8.ValidString(o.Text) || utf8.RuneCountInString(o.Text) > 5000 ||
		strings.IndexFunc(o.Text, func(r rune) bool { return r != '\n' && unicode.IsControl(r) }) >= 0 {
		return false
	}
	fields := strings.Split(o.Text, "\n")
	if len(fields) < 2 || len(fields) > 6 || fields[0] != "Name: "+o.Author {
		return false
	}
	seen := map[string]bool{}
	for _, line := range fields[1:] {
		key, value, ok := strings.Cut(line, ": ")
		if !ok || strings.TrimSpace(value) == "" || seen[key] {
			return false
		}
		switch key {
		case "Headline", "About", "Experience", "Education", "Skills":
		default:
			return false
		}
		seen[key] = true
	}
	return ownerProfileValid(profile, o.Text)
}

func (a *Engine) captureOwner(ctx context.Context) error {
	a.mu.Lock()
	cfg := a.st.Settings
	pair := ownerPair{cfg.Account, cfg.Installation}
	now := a.now()
	ready := a.sameOwner(pair) && profileRE.MatchString(pair.profile)
	budget := 50 * time.Second
	if a.Hello.Version == bridge.TabVersion {
		budget = 150 * time.Second // Allow time to navigate and extract the profile.
	}
	a.mu.Unlock()
	if !ready {
		return errors.New("Circle needs a verified LinkedIn account and a running agent to read your profile.")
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
		case readErr == nil && result.Status == "ok" && len(result.Items) == 1 && ownerProfileEvidence(result.Items[0], pair.profile):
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
