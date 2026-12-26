package app

import (
	"context"
	"strings"
	"time"

	"github.com/local/circle/internal/bridge"
)

// Discovery watches get a single read-only profile target. Only watchFeed
// issues a permit. It never grants the user-facing unstarred profile command.
type feedWatchKey struct{}
type feedWatchPermit struct {
	site, profile, key string
	owner              ownerPair
	when               int64
}

const feedWatchPrefix = "feed.watch."
const dailyFeedWatches = 3

func (a *Engine) feedWatchReady(ctx context.Context, now time.Time) bool {
	return ctx.Err() == nil && a.st.Live && !a.st.Paused && !a.st.Settings.FeedDisabled &&
		!a.feed.blocked && a.feed.owners == feedOwners(a.st.Settings) &&
		a.Hello.Version == bridge.TabVersion && a.active == "" && !a.deliveryNearLocked(now)
}

// Re-evaluate the discovery entry against current relationships. Discovery
// can be cached across a change to a contact, pairing, or skip preference.
func (a *Engine) feedWatchTarget(row Object, links feedRelationships) (p feedWatchPermit, ok bool) {
	p.site, _ = row["Site"].(string)
	p.profile, _ = row["Profile"].(string)
	count, _ := row["Count"].(int)
	if count < 2 {
		return p, false
	}
	if p.site != "linkedin" && p.site != "x" {
		return p, false
	}
	if p.site == "linkedin" && !verifiedMemberURL(p.profile) || p.site == "x" && normalizeXProfile(p.profile) != p.profile {
		return p, false
	}
	p.owner = a.st.Settings.ownerID(p.site)
	key := feedProfileKey(p.profile)
	if key == "" || key == feedProfileKey(p.owner.profile) {
		return p, false
	}
	person := links.person(key)
	if person.star || person.self || person.connected || person.muted || person.skip {
		return p, false
	}
	p.key = feedWatchPrefix + digest([]byte(person.alias))
	return p, true
}

func feedWatchToday(at int64, now time.Time) bool {
	return at > 0 && day(time.UnixMilli(at).In(now.Location())) == day(now)
}

// The view can briefly coalesce updates. A profile visit must already
// reflect any change in visibility or recurrence in the feed archive.
func (a *Engine) refreshFeedWatch() {
	if a.feed.dirty {
		a.feed.computed = 0
	}
	a.feedAnalyticsLocked()
}

// Called with mu held before starting a profile read and before importing it.
func (a *Engine) allowFeedWatch(ctx context.Context, site, profile string) bool {
	p, ok := ctx.Value(feedWatchKey{}).(feedWatchPermit)
	if !ok || p.site != site || p.profile != profile {
		return false
	}
	now := a.now()
	expected := a.st.Settings.Installation
	if p.site == "x" {
		expected = a.st.Settings.XInstallation
	}
	if expected == "" || a.Hello.Installation != expected || !a.feedWatchReady(ctx, now) || !feedWatchToday(p.when, now) || a.st.Real.Last[p.key] != p.when {
		return false
	}
	a.refreshFeedWatch()
	for _, row := range a.feed.discover {
		if row["Site"] == site && row["Profile"] == profile {
			current, eligible := a.feedWatchTarget(row, a.st.Real.feedRelationships())
			return eligible && current.key == p.key && current.owner == p.owner
		}
	}
	return false
}

func (a *Engine) reserveFeedWatch(ctx context.Context) (p feedWatchPermit, ok bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	if !a.feedWatchReady(ctx, now) {
		return p, false
	}
	b := &a.st.Real
	used := 0
	for k, at := range b.Last {
		if strings.HasPrefix(k, feedWatchPrefix) && feedWatchToday(at, now) {
			used++
		}
	}
	if used >= dailyFeedWatches {
		return p, false
	}
	a.refreshFeedWatch()
	links := b.feedRelationships()
	// Unvisited profiles first, then least recently visited. The discovery
	// ranking is the tie breaker, including on the very first scan.
	for _, row := range a.feed.discover {
		cand, eligible := a.feedWatchTarget(row, links)
		if !eligible {
			continue
		}
		at := b.Last[cand.key]
		if feedWatchToday(at, now) || ok && at >= b.Last[p.key] {
			continue
		}
		p, ok = cand, true
	}
	if !ok {
		return p, false
	}
	// Reserve before browser I/O. Failed attempts and interrupted scans
	// consume a slot too, so reconnecting cannot trigger a retry loop.
	p.when = now.UnixMilli()
	err := a.mutate(func(_ *State, b *Board) error {
		if b.Last == nil {
			b.Last = map[string]int64{}
		}
		for k, at := range b.Last {
			if strings.HasPrefix(k, feedWatchPrefix) && now.Sub(time.UnixMilli(at)) > 90*24*time.Hour {
				delete(b.Last, k)
			}
		}
		b.Last[p.key] = p.when
		return nil
	})
	return p, err == nil
}

func (a *Engine) watchFeed(ctx context.Context) {
	for range dailyFeedWatches {
		p, ok := a.reserveFeedWatch(ctx)
		if !ok {
			return
		}
		job, cancel := context.WithTimeout(context.WithValue(ctx, feedWatchKey{}, p), 90*time.Second)
		if p.site == "x" {
			_ = a.readX(job, "profile", p.profile)
		} else {
			_ = a.read(job, "profile", p.profile)
		}
		cancel()
	}
}
