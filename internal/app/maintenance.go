package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/local/circle/internal/bridge"
)

// Recovery has no send path. It can ask Chrome for a fresh account check,
// retire obsolete drafts and schedule read-only timeline continuations.
// Tab repair is local to one running installation, never a portable setting.
type maintenanceRuntime struct {
	lastImpact time.Time
	tabs       [2]tabRepair
	lastExpiry time.Time
}
type tabRepair struct {
	owner            ownerPair
	session          uint64
	first, attempted time.Time
	attempts         int
	alert            bool
}

var managedSites = [2]string{"linkedin", "x"}

func (a *Engine) keepsTab(site string) bool {
	if site == "x" {
		return a.Hello.XKeep
	}
	return a.Hello.LinkedInKeep
}

// A kept tab normally repairs itself in the extension. Allow the worker
// time to do so first. Never focus a tab, redirect an SSO page, turn on
// keep-open, request new access or substitute a guessed account.
func (a *Engine) repairState(site string, now time.Time) string {
	cfg := a.st.Settings.ownerID(site)
	if !a.keepsTab(site) || cfg.profile == "" || cfg.installation == "" || cfg.installation != a.Hello.Installation ||
		a.Hello.Version != bridge.TabVersion || a.Link == nil {
		return ""
	}
	switch state := a.feedTabState(site); state {
	case "missing", "noScript", "sleeping":
		return state
	case "ready":
		if a.lastProbe > 0 && now.Sub(time.Unix(a.lastProbe, 0)) > 4*time.Minute {
			return "stale"
		}
	}
	return ""
}

// Called with mu held on the idle scheduler path after eligible deliveries.
// A persistent problem gets two checks, then waits for a new bridge state.
// Only one check can be sent in a tick, even if both tabs need repair.
func (a *Engine) maintain(now time.Time) bool {
	if !a.st.Live || a.st.Paused || !a.st.Settings.Auto || a.backup.restoring || a.active != "" || len(a.busy) != 0 {
		return false
	}
	m := &a.maintenance
	if m.lastExpiry.IsZero() || now.Before(m.lastExpiry) || now.Sub(m.lastExpiry) >= 5*time.Minute {
		m.lastExpiry = now
		a.expireStaleDrafts(now)
	}
	if a.deliveryNearLocked(now) {
		return false
	}
	if a.scheduleReceiptCheck(now) {
		return true
	}
	for i, site := range managedSites {
		r := &m.tabs[i]
		state := a.repairState(site, now)
		if state == "" {
			// Loading is part of an attempt, not a successful recovery.
			tab := a.feedTabState(site)
			if tab != "loading" && tab != "discovering" && tab != "unidentified" {
				alert := r.alert
				*r = tabRepair{}
				if alert {
					a.emit("changed", nil)
				}
			}
			continue
		}
		owner := a.st.Settings.ownerID(site)
		if r.owner != owner || r.session != a.bridgeSession || now.Before(r.first) {
			*r = tabRepair{owner: owner, session: a.bridgeSession, first: now}
		}
		if r.attempts >= 2 {
			if !r.alert && now.Sub(r.attempted) >= 90*time.Second {
				r.alert = true
				a.emit("changed", nil)
			}
			continue
		}
		if r.attempts == 0 && state != "stale" && now.Sub(r.first) < 90*time.Second ||
			r.attempts > 0 && now.Sub(r.attempted) < 5*time.Minute {
			continue
		}
		r.attempted, r.attempts = now, r.attempts+1
		_, err := a.browserTab(Params{Live: true, Site: site, Action: "check"})
		return err == nil
	}
	return false
}

// Only retire drafts bound to a specific, no longer valid source. An
// account outage, a missing writer and an unfinished media upload cannot
// retire a draft. Preserve closed cards and their slot in today's history.
func (a *Engine) expireStaleDrafts(now time.Time) {
	// Source freshness, calendar interpretation, relationship state and
	// campaign meaning are agent decisions. Native maintenance never closes a
	// review card because an observation changed underneath it.
	_ = a
	_ = now
}

func (c Card) needsDeliveryCheck() bool {
	return c.Status == "failed" || c.Status == "unknown" || c.Status == "partial"
}

// Derived from current state instead of accumulated error strings. No raw
// browser, provider or draft content enters this summary.
func (a *Engine) maintenanceView() []Object {
	items := []Object{}
	if !a.st.Live {
		return items
	}
	add := func(id, text, target string, count int) {
		items = append(items, Object{"ID": id, "Text": text, "Target": target, "Count": count})
	}
	incomplete := 0
	for _, c := range a.st.Real.Cards {
		if c.needsDeliveryCheck() {
			incomplete++
		}
	}
	if incomplete > 0 {
		text := "One delivery is back in Review."
		if incomplete > 1 {
			text = fmt.Sprintf("%d deliveries are back in Review.", incomplete)
		}
		add("delivery", text, "today", incomplete)
	}
	if a.st.Backup.Conflict {
		add("backup", "Choose which cloud backup to keep.", "cloud", 1)
	}
	if a.feed.blocked && !a.feed.loading {
		add("storage", "Check Mac storage and reopen Circle to resume feed history.", "feed", 1)
	}
	cfg := a.st.Settings
	if cfg.OpenAI.Mode == "plan" && cfg.OpenAI.Blocked != "" {
		add("writer", "Reconnect your OpenAI account to resume writing.", "accounts", 1)
	}
	if cfg.Account == "" && cfg.XAccount == "" {
		return items
	}
	if a.Link == nil || a.Hello.Installation == "" {
		add("chrome", "Open Chrome with Circle Bridge to resume account checks.", "accounts", 1)
		return items
	}
	if a.Hello.Version != bridge.TabVersion {
		add("bridge", "Update Circle Bridge in Chrome to resume feed scans.", "accounts", 1)
		return items
	}
	var login, verify, grant, check []string
	for i, site := range managedSites {
		owner := cfg.ownerID(site)
		if owner.profile == "" {
			continue
		}
		name := feedSiteName(site)
		if owner.installation != a.Hello.Installation {
			verify = append(verify, name)
			continue
		}
		state := a.feedTabState(site)
		// A scan can reach a verification wall before Chrome refreshes the
		// tab status. A newer probe or a successful read clears that signal.
		if state == "ready" {
			for _, scan := range a.feed.scans {
				if scan.Site != site || scan.Owner != owner.profile || scan.Lane == "profile" {
					continue
				}
				if scan.Failed && scan.When/1000 > a.lastProbe && a.now().Sub(time.UnixMilli(scan.When)) < 30*time.Minute {
					switch scan.Code {
					case "login":
						state = "signedOut"
					case "account":
						state = "conflict"
					}
				}
				break
			}
		}
		switch state {
		case "signedOut":
			login = append(login, name)
		case "conflict":
			verify = append(verify, name)
		case "noAccess":
			grant = append(grant, name)
		default:
			r := a.maintenance.tabs[i]
			if r.alert && r.owner == owner && r.session == a.bridgeSession && a.repairState(site, a.now()) != "" {
				check = append(check, name)
			}
		}
	}
	if len(login) > 0 {
		add("login", "Sign in to "+strings.Join(login, " and ")+" in Chrome.", "accounts", len(login))
	}
	if len(verify) > 0 {
		add("identity", "Check your "+strings.Join(verify, " and ")+" pairing in Accounts.", "accounts", len(verify))
	}
	if len(grant) > 0 {
		add("access", "Allow Circle Bridge to read "+strings.Join(grant, " and ")+" in Chrome.", "accounts", len(grant))
	}
	if len(check) > 0 {
		add("tabs", "Reconnect "+strings.Join(check, " and ")+" in Accounts.", "accounts", len(check))
	}
	return items
}

// A delayed permalink or a failed verification request may resolve on its
// own. Only single public posts qualify. The publisher binds every lookup
// to the same account and revision and forbids opening the composer.
func (a *Engine) scheduleReceiptCheck(now time.Time) bool {
	if a.Hello.Version != bridge.TabVersion || !a.st.Live || !a.st.Settings.Auto || a.st.Paused || a.backup.restoring || a.active != "" || len(a.busy) != 0 || a.deliveryNearLocked(now) {
		return false
	}
	for _, c := range a.st.Real.Cards {
		if !c.needsDeliveryCheck() || c.ReceiptChecks < 0 || c.ReceiptChecks >= 2 || c.Approved == 0 {
			continue
		}
		site := "linkedin"
		if c.Network == "x" {
			site = "x"
		}
		if a.feedTabState(site) != "ready" {
			continue
		}
		wait := []time.Duration{5 * time.Minute, 12 * time.Minute}[c.ReceiptChecks]
		if now.Sub(time.UnixMilli(max(c.Approved, c.At))) < wait {
			continue
		}
		next, err := a.retryCandidate(c, now)
		if err != nil || next.RetryFrom != "unknown" || next.Status != "retrying" {
			continue
		}
		next.ReceiptChecks++
		return a.mutate(func(s *State, b *Board) error {
			old := b.card(c.ID)
			if old == nil {
				return ErrStale
			}
			*old = next
			b.log(now, "Automatic receipt check queued", next.Title, "")
			return nil
		}) == nil
	}
	return false
}
