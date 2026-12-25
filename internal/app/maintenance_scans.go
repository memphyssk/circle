package app

import (
	"time"

	"github.com/local/circle/internal/bridge"
)

type timelinePlan struct {
	due, deep bool
	// A nonempty map limits the scan to these lanes, each with its own depth.
	retry map[string]bool
}

// The last 128 scan records are already stored with the encrypted feed.
// Use those records as the retry budget, so a restart never zeros a streak
// or turns an old failure into immediate work. These are read jobs only.
func (a *Engine) timelinePlan(site string, now time.Time) timelinePlan {
	inHours := now.Hour() >= 7 && now.Hour() < 23
	if a.feed.blocked || a.Hello.Version != bridge.TabVersion || !a.sitePaired(site) {
		return timelinePlan{}
	}
	// A plan-level OpenAI block disables the navigation agent. Keep the
	// scheduler quiet until Accounts clears that block instead of recording a
	// new zero-progress "agent" failure every half hour.
	cfg := a.st.Settings
	if cfg.OpenAI.Mode == "plan" && cfg.OpenAI.Blocked != "" {
		return timelinePlan{}
	}
	last, deep := int64(0), int64(0)
	owner := a.st.Settings.ownerID(site).profile
	lanes := map[string][]feedScan{}
	suppress := false
	for _, s := range a.feed.scans {
		if s.Site != site || s.Owner != owner || s.When > now.UnixMilli() || s.Lane == "profile" || s.Lane == "home" || safeFeedLane(site, s.Lane) == "unknown" {
			continue
		}
		last = max(last, s.When)
		if s.Deep && !s.Failed && !(s.Partial && s.Seen == 0 && s.New == 0 && s.Batches == 0) {
			deep = max(deep, s.When)
		}
		if suppress {
			continue
		}
		if s.Failed || s.Partial {
			switch s.Code {
			case "decision":
				if !s.Failed {
					// Keep the evidence chain for a reader that returned
					// partial data before its progress decision failed.
					break
				}
				// No usable navigation answer, before any read. The new
				// attempt must observe the page again. A deliberate stop,
				// expired plan or account change never enters this path.
				if len(lanes) == 0 && s.Version == bridge.TabVersion && s.Scheduled && s.Failed && s.Seen == 0 && s.Batches == 0 &&
					s.Tab == "ready" && a.feedTabState(site) == "ready" && (cfg.OpenAI.Mode != "plan" || cfg.OpenAI.Blocked == "") {
					lanes[s.Lane] = []feedScan{s}
				}
				suppress = true
				continue
			case "route", "dialog":
				// Retry a ready, account-bound X navigation once. If a
				// subsequent lane stopped explicitly, wait for the next
				// normal scan and let it recheck the managed page.
				if site == "x" && len(lanes) == 0 && s.Version == bridge.TabVersion && s.Scheduled && s.Failed && s.Seen == 0 && s.Batches == 0 && s.Tab == "ready" {
					lanes[s.Lane] = []feedScan{s}
				}
				suppress = true
				continue
			case "identity":
				// Only the latest scheduled LinkedIn read can be retried.
				// sitePaired has already verified the live Bridge and actor.
				if site == "linkedin" && len(lanes) == 0 && s.Version == bridge.TabVersion && s.Scheduled && s.Failed && s.Batches == 0 && s.Tab == "ready" {
					lanes[s.Lane] = []feedScan{s}
				}
				suppress = true
				continue
			case "account", "takeover", "paused", "login", "unverified", "storage":
				// Do not resume an older failure on another lane after a
				// sign-out, manual interruption or account-verification issue.
				suppress = true
				continue
			}
		}
		rows := lanes[s.Lane]
		if len(rows) < 3 && (len(rows) == 0 || rows[len(rows)-1].When-s.When < (30*time.Minute).Milliseconds()) {
			lanes[s.Lane] = append(lanes[s.Lane], s)
		}
	}
	if inHours && now.Sub(time.UnixMilli(last)) >= 30*time.Minute {
		return timelinePlan{due: true, deep: now.Sub(time.UnixMilli(deep)) >= 4*time.Hour}
	}
	var plan timelinePlan
	for lane, rows := range lanes {
		s := rows[0]
		if now.Sub(time.UnixMilli(s.When)) >= 30*time.Minute {
			continue
		}
		// If the first scheduled continuation saved new links and itself
		// ended short, allow one last pass over the same archive window.
		// Reconstruct the chain from the two receipts, including on restart.
		second := len(rows) >= 2 && s.Scheduled && s.Resumed && s.Partial && s.New > 0 &&
			!rows[1].Resumed && rows[1].Partial && rows[1].Deep && !rows[1].Failed &&
			rows[1].Actual == lane && rows[1].Version == bridge.TabVersion &&
			rows[1].Eligible > 0 && rows[1].carriesProgress() && rows[1].When < s.When &&
			now.Sub(time.UnixMilli(rows[1].When)) < 30*time.Minute &&
			len(a.feed.priorWindow(site, owner, feedRequest{Lane: lane, Deep: true}, now)) > 0
		// A user-requested recovery check authorizes a continuation of
		// just its own incomplete reads. No recurring overnight scans.
		if !inHours && !(second && rows[1].RecoveryCheck) && (!s.RecoveryCheck || !s.Deep || s.Version != bridge.TabVersion || s.Scheduled) {
			continue
		}
		var delay time.Duration
		if s.Code == "identity" || s.Code == "route" || s.Code == "dialog" || s.Code == "decision" && s.Failed {
			repeated := false
			for _, prev := range a.feed.scans {
				if prev.Site == site && prev.Owner == owner && prev.When < s.When && s.When-prev.When < (30*time.Minute).Milliseconds() &&
					(prev.Failed || prev.Partial) {
					switch prev.Code {
					case "identity", "login", "takeover", "account", "paused", "unverified", "storage", "route", "dialog", "decision", "stopped":
						repeated = true
					}
				}
			}
			if !repeated && inHours {
				delay = 3 * time.Minute
			}
		} else if second {
			delay = 3 * time.Minute
		} else if transientFeed(s) {
			delay = 3 * time.Minute
			if len(rows) >= 2 && transientFeed(rows[1]) {
				if len(rows) >= 3 && transientFeed(rows[2]) {
					continue
				}
				delay = 10 * time.Minute
			}
		} else if !s.Failed && s.Deep && s.Partial && !s.Resumed && s.Seen > 0 && s.Actual == s.Lane &&
			s.Code != "no_new" && s.Code != "stopped" && (resumableFeed(s.Stop) || s.shortWithExcerpts() && s.Eligible > 0 && s.Version == bridge.TabVersion) && len(a.feed.posts) > 0 &&
			(len(rows) == 1 || !rows[1].Deep || !rows[1].Partial || rows[1].Failed) {
			// Give the first partial pass time to accumulate new posts.
			delay = 8 * time.Minute
		}
		if delay == 0 || now.Sub(time.UnixMilli(s.When)) < delay {
			continue
		}
		if plan.retry == nil {
			plan.retry = map[string]bool{}
		}
		plan.retry[lane] = s.Deep
		if site == "linkedin" && lane == "relevant" && s.Code == "decision" && s.Failed && s.Deep {
			plan.retry["recent"] = true
		}
		if site == "x" && lane == "following" && (s.Code == "route" || s.Code == "dialog" || s.Code == "decision" && s.Failed) {
			// A shared-page fault skipped For You in this run. Finish
			// both views without waiting for another half-hour cycle.
			plan.retry["forYou"] = s.Deep
		}
		plan.due = true
		plan.deep = plan.deep || s.Deep
	}
	return plan
}

func transientFeed(s feedScan) bool {
	if !s.Failed {
		return false
	}
	switch s.Code {
	case "timeout", "loading", "tab", "bridge", "busy", "reader", "script":
		return true
	}
	return false
}
