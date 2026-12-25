package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/local/circle/internal/bridge"
)

type feedTrace struct {
	start             time.Time
	resumed, adaptive bool
	mode              feedRunMode
}

// The service, never a page or a reader result, identifies who started
// a check. Only the diagnostic's first round uses smaller result buffers.
type feedRunMode struct {
	scheduled, check bool
	xChecked, xClear bool
}
type feedRunKey struct{}

func feedMode(ctx context.Context) feedRunMode {
	mode, _ := ctx.Value(feedRunKey{}).(feedRunMode)
	return mode
}

type feedNetwork struct {
	RetryBatch                               int
	RetryKey                                 string
	Total, Today, Analyzed, Pending, LastNew int
	Retrying                                 int
	NextRetry                                int64
	LastScan                                 int64
	Status                                   string
	Partial                                  bool
}

func feedSiteName(site string) string {
	if site == "x" {
		return "X"
	}
	return "LinkedIn"
}
func (a *Engine) sitePaired(site string) bool {
	return site == "linkedin" && a.paired() || site == "x" && a.xPaired()
}
func (a *Engine) feedTabState(site string) string {
	if a.Link == nil || a.Hello.Installation == "" {
		return "offline"
	}
	tab := a.Hello.LinkedInState
	if site == "x" {
		tab = a.Hello.XState
	}
	if tab == "ready" && !a.sitePaired(site) {
		return "conflict"
	}
	return safeFeedTab(tab)
}
func safeFeedTab(s string) string {
	switch s {
	case "ready", "missing", "loading", "discovering", "sleeping", "unavailable", "noAccess", "noScript", "unidentified", "signedOut", "conflict", "offline":
		return s
	}
	return "unknown"
}
func safeFeedLane(site, s string) string {
	switch s {
	case "home", "profile":
		return s
	case "following", "forYou":
		if site == "x" {
			return s
		}
	case "relevant", "recent":
		if site == "linkedin" {
			return s
		}
	}
	return "unknown"
}
func resumableFeed(stop string) bool {
	stop = strings.TrimPrefix(stop, "Missing post links. ")
	switch stop {
	case "time limit", "item limit", "size limit", "batch limit", "scroll stalled", "no new entries", "agent stopped", "agent unavailable":
		return true
	}
	return false
}
func feedReasonCode(s string) string {
	if rest, ok := strings.CutPrefix(s, "Missing post links. "); ok {
		if !strings.HasPrefix(rest, "lane fallback, ") && !resumableFeed(rest) {
			return "layout_permalinks"
		}
		s = rest
	}
	switch strings.ToLower(s) {
	case "agent finished", "post window reached", "continued window reached":
		return "ok"
	case "agent stopped":
		return "stopped"
	case "agent unavailable":
		return "decision"
	case "end of feed":
		return "end"
	case "known or older posts":
		return "known"
	case "time limit":
		return "time_limit"
	case "item limit":
		return "item_limit"
	case "size limit":
		return "size_limit"
	case "batch limit":
		return "batch_limit"
	case "scroll stalled":
		return "stall"
	case "no new entries":
		return "no_new"
	case "lane changed":
		return "lane_changed"
	case "profile check":
		return "profile"
	}
	s = strings.ToLower(s)
	if strings.Contains(s, "lane fallback") || strings.Contains(s, "lane unavailable") {
		return "fallback"
	}
	if strings.Contains(s, "[feed.li.identity]") {
		return "identity"
	}
	if strings.Contains(s, "[feed.li.layout]") {
		var root, cards, bylines, links, posts int
		if _, tail, ok := strings.Cut(s, " root="); ok {
			if n, _ := fmt.Sscanf(tail, "%d cards=%d bylines=%d links=%d posts=%d", &root, &cards, &bylines, &links, &posts); n == 5 {
				switch {
				case root == 0:
					return "layout_root"
				case cards == 0:
					return "layout_cards"
				case bylines == 0:
					return "layout_bylines"
				case links == 0:
					return "layout_permalinks"
				case posts == 0:
					return "layout_posts"
				}
			}
		}
	}
	if strings.Contains(s, "[feed.li.layout]") || strings.Contains(s, "no verifiable feed") {
		return "layout"
	}
	for _, code := range []string{"agent", "decision", "stopped", "identity", "loading", "route", "dialog", "login", "script", "takeover", "changed", "tab", "reader", "timeout", "account", "layout", "bridge", "busy", "unverified", "storage", "paused", "empty"} {
		if strings.Contains(s, "[feed."+code+"]") {
			return code
		}
	}
	switch {
	case strings.Contains(s, "browser navigation stopped"):
		return "unverified"
	case strings.Contains(s, "agent page changed") || strings.Contains(s, "page changed"):
		return "changed"
	case strings.Contains(s, "taken over"):
		return "takeover"
	case strings.Contains(s, "requires sign-in"):
		return "login"
	case strings.Contains(s, "chrome is unavailable") || strings.Contains(s, "connection or acting"):
		return "bridge"
	case strings.Contains(s, "account changed"):
		return "account"
	case strings.Contains(s, "could not verify") || strings.Contains(s, "could not confirm") || strings.Contains(s, "identity"):
		return "identity"
	case strings.Contains(s, "paused") || strings.Contains(s, "interrupted"):
		return "paused"
	case strings.Contains(s, "no verifiable"):
		return "unverified"
	case strings.Contains(s, "busy"):
		return "busy"
	case strings.Contains(s, "did not return") || strings.Contains(s, "deadline"):
		return "timeout"
	case strings.Contains(s, "archive unavailable"):
		return "storage"
	}
	return "other"
}
func feedReasonText(code string) string {
	switch code {
	case "agent":
		return "Connect OpenAI in Accounts to let the agent navigate."
	case "decision":
		return "The navigation agent did not return a usable decision."
	case "stopped":
		return "The agent stopped this feed scan. See Agent → Log."
	case "login":
		return "Chrome showed a sign-in or verification page."
	case "account":
		return "The signed-in account did not match the saved pairing."
	case "unverified", "identity":
		return "The browser could not confirm the paired account."
	case "loading", "tab":
		return "The managed tab was still loading or unavailable."
	case "dialog":
		return "A dialog interrupted the timeline. Circle left it untouched."
	case "changed", "route":
		return "The page changed before the reader could finish."
	case "takeover", "paused":
		return "The scan was interrupted. Check the managed tab."
	case "script":
		return "The page reader did not respond."
	case "layout_root":
		return "The reader could not locate the feed area."
	case "layout_cards":
		return "The feed opened but no post cards were visible."
	case "layout_bylines":
		return "Post cards were visible but their authors could not be verified."
	case "layout_permalinks":
		return "Post authors were visible but post links could not be verified."
	case "layout_posts":
		return "Post links were found but the post content could not be verified."
	case "layout":
		return "No verified post cards were found on the page."
	case "timeout":
		return "The browser check timed out."
	case "bridge":
		return "The Chrome connection was unavailable."
	case "busy":
		return "The browser was busy with another task."
	case "storage":
		return "The feed archive could not be updated."
	case "empty":
		return "No posts were available in this view."
	case "fallback":
		return "The requested sort was unavailable."
	}
	return "The reader stopped. See Coverage for details."
}
func feedBound(n int) int { return max(0, min(1000000, n)) }
func (a *Engine) describeScan(s *feedScan, b *feedScan, trace feedTrace, now time.Time) {
	s.Version = bridge.TabVersion
	s.Tab = a.feedTabState(s.Site)
	s.Resumed = trace.resumed && b != nil && b.Lane == s.Lane
	s.Scheduled = trace.mode.scheduled
	s.RecoveryCheck = trace.mode.check
	s.Adaptive = trace.adaptive
	if !trace.start.IsZero() {
		s.ElapsedMs = feedBound(int(now.Sub(trace.start).Milliseconds()))
	}
	if b != nil {
		s.Actual = safeFeedLane(s.Site, b.Lane)
		s.ReadMs = feedBound(b.ElapsedMs)
		s.Skipped = feedBound(b.Skipped)
		s.Fresh = feedBound(b.Fresh)
		s.Batches = feedBound(b.Batches)
		s.Seen = feedBound(b.Seen)
		s.Known = min(feedBound(b.Known), s.Seen)
	}
	s.Code = feedReasonCode(s.Stop)
	if !s.Failed && s.Code == "other" && b != nil && !s.Partial {
		s.Code = "ok"
	}
	if !s.Failed && s.Lane != "profile" && s.Seen == 0 && s.Returned == 0 && s.Code == "end" {
		s.Code = "empty"
	}
}
func (a *Engine) recordFeedFailure(site string, cfg Config, req feedRequest, r Reply, trace feedTrace, cause error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.st.Live || a.st.Settings.ownerID(site) != cfg.ownerID(site) || a.feed.blocked {
		return
	}
	now := a.now()
	s := feedScan{Site: site, Lane: req.Lane, Owner: cfg.ownerID(site).profile, When: now.UnixMilli(), Deep: req.Deep, Partial: true, Failed: true, Stop: clip(cause.Error(), 210)}
	a.describeScan(&s, r.Scan, trace, now)
	if a.saveFeed(nil, &s) {
		a.emit("changed", nil)
	}
}

// A scan that fails before entering a timeline must not defer an entire
// network's next deep pass. Only the matching site affects its schedule.
func (a *Engine) siteFeedDue(site string, now time.Time) (bool, bool) {
	plan := a.timelinePlan(site, now)
	return plan.due, plan.deep
}
func (a *Engine) feedDue(now time.Time) (bool, bool) {
	l, ld := a.siteFeedDue("linkedin", now)
	x, xd := a.siteFeedDue("x", now)
	return l || x, l && ld || x && xd
}
func (a *Engine) scanFeeds(ctx context.Context, deep bool) error {
	return a.scanFeedsFor(ctx, deep, "", false)
}

// A network-specific retry can reuse a recent successful deep pass on
// the other view. A combined scan or a stale result still visits both.
func (a *Engine) unfinishedViews(site string, now time.Time) map[string]bool {
	lanes := []string{"relevant", "recent"}
	if site == "x" {
		lanes = []string{"following", "forYou"}
	}
	owner := a.st.Settings.ownerID(site).profile
	retry := map[string]bool{}
	for _, lane := range lanes {
		found := false
		for _, s := range a.feed.scans {
			if s.Site != site || s.Owner != owner || s.Lane != lane || s.When > now.UnixMilli() {
				continue
			}
			if !s.Deep || s.When < now.Add(-30*time.Minute).UnixMilli() {
				return nil
			}
			if s.Partial || s.Failed {
				retry[lane] = true
			} else if s.Actual != lane || s.Version != bridge.TabVersion {
				return nil
			}
			found = true
			break
		}
		if !found {
			return nil
		}
	}
	if len(retry) != 1 {
		return nil
	}
	return retry
}

// never infer authorization from a tab that was ready at the start of
// another browser task. A brief wait can absorb a Chrome loading greeting.
func (a *Engine) feedReady(ctx context.Context, site string, cfg Config) (bool, string) {
	end := time.Now().Add(5 * time.Second)
	for {
		a.mu.Lock()
		same := a.st.Live && !a.st.Paused && cfg.ownerID(site) == a.st.Settings.ownerID(site) && a.Hello.Version == bridge.TabVersion && !a.feed.blocked
		ready := same && a.sitePaired(site)
		state := a.feedTabState(site)
		a.mu.Unlock()
		if ready {
			return true, ""
		}
		if !same || ctx.Err() != nil {
			return false, "bridge"
		}
		switch state {
		case "loading", "discovering", "unidentified", "noScript":
			if time.Now().Before(end) {
				select {
				case <-ctx.Done():
					return false, "timeout"
				case <-time.After(200 * time.Millisecond):
					continue
				}
			}
			if state == "noScript" {
				return false, "script"
			}
			if state == "unidentified" {
				return false, "identity"
			}
			return false, "loading"
		case "conflict":
			return false, "account"
		case "signedOut":
			return false, "login"
		default:
			return false, "tab"
		}
	}
}
func (a *Engine) scanFeedsFor(ctx context.Context, deep bool, only string, auto bool) error {
	a.mu.Lock()
	mode := feedMode(ctx)
	mode.scheduled = auto
	// Both X views belong to the same scan. New items in Following must
	// not turn a clear queue into a prior backlog for For you.
	if only != "linkedin" && !mode.check {
		mode.xChecked = true
		mode.xClear = a.xQueueClear(a.st.Settings.XAccount)
	}
	ctx = context.WithValue(ctx, feedRunKey{}, mode)
	li := timelinePlan{due: a.paired() && only != "x", deep: deep}
	x := timelinePlan{due: a.xPaired() && only != "linkedin", deep: deep}
	if auto {
		now := a.now()
		if li.due {
			li = a.timelinePlan("linkedin", now)
		}
		if x.due {
			x = a.timelinePlan("x", now)
		}
	} else if deep && only == "linkedin" && li.due {
		li.retry = a.unfinishedViews(only, a.now())
	} else if deep && only == "x" && x.due {
		x.retry = a.unfinishedViews(only, a.now())
	}
	cfg := a.st.Settings
	a.mu.Unlock()
	if !li.due && !x.due {
		// Another read or a changed pairing made this job unnecessary.
		if auto {
			return nil
		}
		return errors.New("Waiting for Chrome to verify the selected network in Accounts.")
	}
	type lane struct {
		site, name string
		deep       bool
	}
	var queue []lane
	add := func(plan timelinePlan, site, name string) {
		if !plan.due {
			return
		}
		depth := plan.deep
		if plan.retry != nil {
			var ok bool
			if depth, ok = plan.retry[name]; !ok {
				return
			}
		}
		queue = append(queue, lane{site, name, depth})
	}
	add(li, "linkedin", "relevant")
	add(x, "x", "following")
	add(x, "x", "forYou")
	if li.deep {
		add(li, "linkedin", "recent")
	}
	failures := map[string]string{}
	halted := map[string]bool{}
	good := 0
	for _, l := range queue {
		if a.deferWeekly(ctx) {
			break
		}
		if halted[l.site] {
			continue
		}
		req := feedRequest{l.name, l.deep}
		ready, code := a.feedReady(ctx, l.site, cfg)
		if !ready {
			if a.checkInterrupted(ctx) {
				break
			}
			a.recordFeedFailure(l.site, cfg, req, Reply{}, feedTrace{mode: mode}, fmt.Errorf("[feed.%s] %s", code, feedReasonText(code)))
			failures[l.site] = code
			halted[l.site] = true
			continue
		}
		run := context.WithValue(ctx, feedCtxKey{}, req)
		var e error
		if l.site == "x" {
			e = a.readX(run, "feed", "")
		} else {
			e = a.read(run, "feed", "")
		}
		if e == nil {
			good++
			continue
		}
		code = feedReasonCode(e.Error())
		failures[l.site] = code
		switch code {
		case "route", "dialog":
			// The X lanes share a browser document. Starting the next
			// lane on the same blocked page obscures the original error.
			if l.site == "x" {
				halted[l.site] = true
			}
		case "agent", "decision", "stopped", "account", "login", "takeover", "paused", "identity", "bridge", "busy", "storage", "script":
			halted[l.site] = true
		}
	}
	if good > 0 && only == "" && (li.due && li.deep && li.retry == nil || x.due && x.deep && x.retry == nil) && !a.deferWeekly(ctx) {
		a.watchFeed(ctx)
	}
	// All timeline problems are recorded in Coverage. A scheduled
	// read does not need a popup every time Chrome is still loading.
	if len(failures) > 0 && !auto {
		var msg []string
		for _, site := range []string{"linkedin", "x"} {
			if code, ok := failures[site]; ok {
				msg = append(msg, feedSiteName(site)+" · "+feedReasonText(code))
			}
		}
		return errors.New(strings.Join(msg, " "))
	}
	return nil
}

// Reports are projections of a closed set of fields. Never serialize
// feedScan, an error, a provider response or the workspace into a report.
type scanHealth struct {
	Version   string `json:"version"`
	Site      string `json:"site"`
	Lane      string `json:"lane"`
	Actual    string `json:"actual"`
	Tab       string `json:"tab"`
	Code      string `json:"code"`
	Deep      bool   `json:"deep"`
	Partial   bool   `json:"partial"`
	Failed    bool   `json:"failed"`
	Resumed   bool   `json:"resumed"`
	ElapsedMs int    `json:"elapsedMs"`
	ReadMs    int    `json:"readMs"`
	Seen      int    `json:"seen"`
	Known     int    `json:"known"`
	Fresh     int    `json:"fresh"`
	Skipped   int    `json:"skipped"`
	Returned  int    `json:"returned"`
	Eligible  int    `json:"eligible"`
	New       int    `json:"new"`
	Batches   int    `json:"batches"`
}

func scanReport(s feedScan) (scanHealth, bool) {
	if s.Site != "x" && s.Site != "linkedin" || safeFeedLane(s.Site, s.Lane) == "unknown" {
		return scanHealth{}, false
	}
	v := s.Version
	if v != bridge.TabVersion {
		v = "0.14.0"
	}
	code := feedReasonCode(s.Stop)
	if (code == "other" && s.Code == "ok") || (code == "end" && s.Code == "empty") {
		code = s.Code
	}
	return scanHealth{v, s.Site, s.Lane, safeFeedLane(s.Site, s.Actual), safeFeedTab(s.Tab), code, s.Deep, s.Partial, s.Failed || s.Version == "" && s.Partial && s.Batches == 0, s.Resumed, feedBound(s.ElapsedMs), feedBound(s.ReadMs), feedBound(s.Seen), feedBound(s.Known), feedBound(s.Fresh), feedBound(s.Skipped), feedBound(s.Returned), feedBound(s.Eligible), feedBound(s.New), feedBound(s.Batches)}, true
}
func (a *Engine) feedDiagnostics(totals map[string]*feedNetwork) string {
	type dated struct {
		At string `json:"at"`
		scanHealth
	}
	var events []dated
	for _, s := range a.feed.scans {
		r, ok := scanReport(s)
		if !ok {
			continue
		}
		n := totals[r.Site]
		if n != nil && n.LastScan == 0 && s.Lane != "profile" {
			n.LastScan = s.When
			n.LastNew = feedBound(s.New)
			n.Partial = s.Partial
			n.Status = clip(s.Stop, 120)
			if s.Stop == "post window reached" && !s.Partial {
				n.Status = fmt.Sprintf("Sample reached · %d verified post links", s.Seen)
				if s.Unlinked > 0 {
					n.Status += fmt.Sprintf(" · %d without links", s.Unlinked)
				}
			}
			if s.Covered > 0 && !s.Partial {
				n.Status = fmt.Sprintf("Sample reached · %d distinct links across passes", s.Covered)
				if s.Unlinked > 0 {
					n.Status += fmt.Sprintf(" · %d without links", s.Unlinked)
				}
			}
			if r.Failed {
				n.Status = feedReasonText(s.Code)
			}
		}
		if len(events) < 24 {
			events = append(events, dated{time.UnixMilli(s.When).UTC().Format(time.RFC3339), r})
		}
	}
	current := map[string]Object{}
	for site, n := range totals {
		current[site] = Object{"tab": a.feedTabState(site), "total": n.Total, "pending": n.Pending, "analyzed": n.Analyzed}
	}
	version := a.Hello.Version
	if !bridge.HasTabs(version) {
		version = "offline"
	}
	data, _ := json.MarshalIndent(Object{"circle": bridge.TabVersion, "bridge": version, "paused": a.st.Paused, "scheduled": a.st.Settings.Auto, "storageBlocked": a.feed.blocked, "networks": current, "scans": events}, "", "  ")
	return string(data)
}
