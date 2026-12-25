package app

import (
	"context"
	"time"

	"github.com/local/circle/internal/bridge"
)

// Profile timelines sometimes omit views. A successful owner read can
// authorize a bounded look at its exact public status pages. The original
// observation supplies identity and publication time, never an inferred zero.
func (b *Board) missingViews(account string, now time.Time) []Observation {
	var out []Observation
	checked := b.Last["x.own"]
	if checked <= 0 || checked > now.UnixMilli() || now.Sub(time.UnixMilli(checked)) > 2*time.Minute {
		return nil
	}
	for _, o := range b.Items {
		if o.Seen != checked || o.Profile != account || o.Kind != "own" || !o.Public || !xOwnedStatus(o.URL, account) || o.Impressions != nil {
			continue
		}
		v, ok := b.Impact.X[impactID(o.URL)]
		published, err := time.Parse(time.RFC3339, o.Date)
		if !ok || err != nil || v.Published != published.UnixMilli() || published.After(now) || now.Sub(published) > 48*time.Hour {
			continue
		}
		if now.Sub(published) < 24*time.Hour {
			if v.LastViews != nil || v.DetailAttempt > 0 {
				continue
			}
		} else if v.Views != nil || v.DetailAttempt >= published.Add(24*time.Hour).UnixMilli() && now.Sub(time.UnixMilli(v.DetailAttempt)) < 4*time.Hour {
			continue
		}
		out = append(out, o)
		if len(out) == 4 {
			break
		}
	}
	return out
}

func (b *Board) saveViews(original, detail Observation, now time.Time) bool {
	row, ok := xEvidence(detail, "own", "", original.Profile, now)
	if !ok || row.Kind != "own" || !row.Public || detail.ID != original.URL || row.URL != original.URL || row.Date != original.Date ||
		row.Impressions == nil || *row.Impressions >= 1e12 || b.Last["x.own"] != original.Seen {
		return false
	}
	key := impactID(row.URL)
	v, ok := b.Impact.X[key]
	published, err := time.Parse(time.RFC3339, row.Date)
	age := now.Sub(published)
	if !ok || err != nil || v.Published != published.UnixMilli() || age < 0 || age > 48*time.Hour || v.LastViewAt >= row.Seen {
		return false
	}
	v.LastViews, v.LastViewAt = row.Impressions, row.Seen
	if age >= 24*time.Hour && v.Views == nil {
		if v.Sampled == 0 {
			v.Sampled = row.Seen
		}
		v.Views, v.ViewsSampled = row.Impressions, row.Seen
	}
	if v.Latest == nil {
		v.Latest = &xReading{At: row.Seen, Views: row.Impressions}
	}
	b.Impact.X[key] = v
	return true
}

func (a *Engine) measureXDetails(ctx context.Context) {
	for i := 0; i < 4; i++ {
		a.mu.Lock()
		now := a.now()
		cfg, session := a.st.Settings, a.bridgeSession
		eligible := func() bool {
			return ctx.Err() == nil && a.st.Live && !a.st.Paused && session == a.bridgeSession &&
				cfg.XAccount == a.st.Settings.XAccount && cfg.XInstallation == a.st.Settings.XInstallation &&
				a.Hello.Version == bridge.TabVersion && a.feedTabState("x") == "ready" && a.xPaired() && !a.deliveryNearLocked(a.now())
		}
		rows := a.st.Real.missingViews(cfg.XAccount, now)
		if len(rows) == 0 || !eligible() {
			a.mu.Unlock()
			return
		}
		original := rows[0]
		key := impactID(original.URL)
		err := a.mutate(func(_ *State, b *Board) error {
			v := b.Impact.X[key]
			v.DetailAttempt = now.UnixMilli()
			b.Impact.X[key] = v
			return nil
		})
		a.mu.Unlock()
		if err != nil {
			return
		}
		cmd := Object{"type": "read", "source": "metrics", "url": original.URL, "account": cfg.XAccount, "limit": 1, "since": 0}
		reply, err := a.exchange(ctx, cmd, nil, now.Add(25*time.Second).UnixMilli())
		a.mu.Lock()
		if !eligible() {
			a.mu.Unlock()
			return
		}
		stop := err != nil || reply.Status != "ok" || len(reply.Items) > 1
		saved := a.mutate(func(s *State, b *Board) error {
			at := a.now()
			result := "No view count was visible."
			if stop {
				result = "The status check was interrupted."
				if reply.Status == "paused" {
					s.Paused = true
				}
			} else if len(reply.Items) == 1 {
				if !b.saveViews(original, reply.Items[0], at) {
					stop = true
					result = "The profile and status page did not agree."
				} else {
					result = "Verified the public view count."
				}
			}
			b.log(at, "X · measurement", result, original.URL)
			return nil
		})
		a.mu.Unlock()
		if stop || saved != nil {
			return
		}
	}
}
