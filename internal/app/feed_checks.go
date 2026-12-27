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
	_ = site
	// Pairing and account identity are live observations for the reader agent.
	// The native layer only reports whether a usable bridge session exists.
	return a.st.Live && a.Hello.Installation != ""
}
func (a *Engine) feedTabState(site string) string {
	if a.Link == nil || a.Hello.Installation == "" {
		return "offline"
	}
	tab := a.Hello.LinkedInState
	if site == "x" {
		tab = a.Hello.XState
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
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 80 {
		return "unknown"
	}
	// Feed lanes are agent-owned observations. Keep the public health
	// projection closed so arbitrary page text or account data cannot cross
	// into diagnostics while the reader remains free to choose its route.
	switch s {
	case "agent", "profile":
		return s
	case "relevant", "recent":
		if site == "linkedin" {
			return s
		}
	case "following", "forYou", "home":
		if site == "x" || site == "linkedin" && s == "home" {
			return s
		}
	}
	return "unknown"
}

func safeFeedCode(s string) string {
	s = strings.TrimSpace(s)
	switch s {
	case "agent", "other", "decision", "stopped", "bridge", "busy", "loading", "tab", "script", "takeover", "paused", "storage", "login", "account", "changed", "route", "dialog", "reader", "timeout", "identity", "unverified", "layout_bylines", "time_limit", "item_limit", "size_limit", "batch_limit", "scroll_stalled", "no_new_entries":
		return s
	default:
		return "other"
	}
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
	s = strings.TrimSpace(s)
	// Only explicit transport markers are classified by the service. Feed
	// meaning, completion and coverage remain the agent's observation.
	for _, code := range []string{"bridge", "busy", "loading", "tab", "script", "takeover", "paused", "storage", "login", "account", "changed", "route", "dialog", "reader", "timeout"} {
		if strings.Contains(strings.ToLower(s), "[feed."+code+"]") {
			return code
		}
	}
	lower := strings.ToLower(s)
	if strings.Contains(lower, "account verification") || strings.Contains(lower, "unverified") {
		return "unverified"
	}
	if strings.Contains(lower, "page changed") {
		return "changed"
	}
	return "agent"
}

func feedReasonText(code string) string {
	switch code {
	case "agent", "decision":
		return "The feed agent reported an unresolved observation."
	case "stopped":
		return "The feed agent stopped this scan."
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
	case "timeout":
		return "The browser check timed out."
	case "bridge":
		return "The Chrome connection was unavailable."
	case "busy":
		return "The browser was busy with another task."
	case "storage":
		return "The feed archive could not be updated."
	}
	return "The feed agent reported an unresolved observation."
}

// Agent and page timing failures are retried inside the same unattended scan.
// The retry changes no route or semantic choice. It simply gives the connected
// reader another observation while the job still has its bounded deadline.
func retryableFeedRead(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	for _, stop := range []string{"browser navigation stopped", "agent stopped", "sign-in", "verification", "account", "storage", "paused", "takeover"} {
		if strings.Contains(s, stop) {
			return false
		}
	}
	for _, marker := range []string{"navigation agent", "openai", "did not complete", "did not reach", "timed out", "unavailable", "loading", "page changed", "did not respond", "could not choose", "partial feed observation"} {
		if strings.Contains(s, marker) {
			return true
		}
	}
	return false
}

// A feed response can contain useful observations while the continuation
// agent is temporarily unavailable. Keep that transport-level condition
// retryable without turning a partial browser response into a durable scan.
type retryableFeedObservation struct{ cause error }

func (e retryableFeedObservation) Error() string {
	if e.cause == nil {
		return "partial feed observation"
	}
	return "partial feed observation: " + e.cause.Error()
}

func (e retryableFeedObservation) Unwrap() error { return e.cause }

func isRetryableFeedObservation(err error) bool {
	var observation retryableFeedObservation
	return errors.As(err, &observation)
}

func retryableFeedScan(r Reply, req feedRequest) error {
	if req.Lane == "" || r.Status != "ok" || r.Scan == nil || !r.Scan.Partial {
		return nil
	}
	stop := strings.TrimSpace(r.Scan.Stop)
	if stop != "agent unavailable" && stop != "agent action unavailable" {
		return nil
	}
	return retryableFeedObservation{cause: errors.New(stop)}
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
		s.ReadMs = feedBound(b.ReadMs)
		if s.ReadMs == 0 {
			s.ReadMs = feedBound(b.ElapsedMs)
		}
		s.Skipped = feedBound(b.Skipped)
		s.Fresh = feedBound(b.Fresh)
		s.Batches = feedBound(b.Batches)
		s.Seen = feedBound(b.Seen)
		s.Known = min(feedBound(b.Known), s.Seen)
	}
	s.Code = "agent"
	if b != nil && b.Code != "" {
		s.Code = clip(b.Code, 40)
	}
}
func (a *Engine) recordFeedFailure(site string, cfg Config, req feedRequest, r Reply, trace feedTrace, cause error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.st.Live || a.feed.blocked {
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
	_ = site
	_ = now
	// Lane coverage is an agent decision. Keep this compatibility method
	// neutral so no native scheduler can infer a missing view or force a retry.
	return nil
}

// never infer authorization from a tab that was ready at the start of
// another browser task. A brief wait can absorb a Chrome loading greeting.
func (a *Engine) feedReady(ctx context.Context, site string, cfg Config) (bool, string) {
	end := time.Now().Add(5 * time.Second)
	for {
		a.mu.Lock()
		same := a.st.Live && a.Hello.Version == bridge.TabVersion && !a.feed.blocked
		// Account identity and lane meaning are observations for the reader
		// agent. The Mac only requires a live bridge and a usable tab session.
		ready := same && a.Hello.Installation != ""
		state := a.feedTabState(site)
		a.mu.Unlock()
		if ready {
			return true, ""
		}
		if ctx.Err() != nil {
			return false, "bridge"
		}
		if !same {
			// Chrome can restart the unpacked bridge a few seconds after the
			// desktop scheduler has started a scan. Keep the task alive through
			// that transport reconnect instead of recording a false feed failure.
			if time.Now().Before(end) {
				select {
				case <-ctx.Done():
					return false, "bridge"
				case <-time.After(200 * time.Millisecond):
					continue
				}
			}
			return false, "bridge"
		}
		switch state {
		case "loading", "discovering", "noScript":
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
			return false, "loading"
		case "conflict", "unidentified", "signedOut", "missing", "unavailable", "noAccess", "offline":
			// Identity, sign-in state and account pairing are page evidence. Let
			// the reader agent inspect the current tab and choose its response.
			return true, ""
		default:
			return false, "tab"
		}
	}
}
func (a *Engine) scanFeedsFor(ctx context.Context, deep bool, only string, auto bool) error {
	a.mu.Lock()
	mode := feedMode(ctx)
	mode.scheduled = auto
	// The reader agent chooses the live timeline, ordering and continuation.
	// Native code starts one managed read per network and carries no lane policy.
	if only != "linkedin" && !mode.check {
		mode.xChecked = true
		mode.xClear = a.xQueueClear(a.st.Settings.XAccount)
	}
	ctx = context.WithValue(ctx, feedRunKey{}, mode)
	// The reader agent decides whether the current signed-in page belongs to
	// the requested account. Do not suppress a lane before it gets that
	// observation merely because the desktop pairing marker is stale.
	li := timelinePlan{due: only != "x", deep: deep}
	x := timelinePlan{due: only != "linkedin", deep: deep}
	if auto {
		now := a.now()
		if li.due {
			li = a.timelinePlan("linkedin", now)
		}
		if x.due {
			x = a.timelinePlan("x", now)
		}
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
		queue = append(queue, lane{site, name, plan.deep})
	}
	add(li, "linkedin", "agent")
	add(x, "x", "agent")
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
		var e error
		const maxAttempts = 3
		for attempt := 0; attempt < maxAttempts; attempt++ {
			run := context.WithValue(ctx, feedCtxKey{}, req)
			run = context.WithValue(run, feedAttemptKey{}, attempt)
			run = context.WithValue(run, feedAttemptLimitKey{}, maxAttempts)
			if l.site == "x" {
				e = a.readX(run, "feed", "")
			} else {
				e = a.read(run, "feed", "")
			}
			if e == nil || !retryableFeedRead(e) || attempt == maxAttempts-1 {
				break
			}
			select {
			case <-ctx.Done():
				e = ctx.Err()
			case <-time.After(time.Duration(attempt+1) * 2 * time.Second):
			}
		}
		// A partial observation is evidence for the reader agent. It decides
		// whether to continue, change surface or finish on its next turn.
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
	if good > 0 && only == "" && (li.due && li.deep || x.due && x.deep) && !a.deferWeekly(ctx) {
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
	code := safeFeedCode(s.Code)
	if s.Code == "" || code == "other" {
		if inferred := safeFeedCode(feedReasonCode(s.Stop)); inferred != "agent" && inferred != "other" {
			code = inferred
		}
	}
	if code == "" {
		code = "agent"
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
			if r.Failed {
				n.Status = feedReasonText(s.Code)
			}
		}
		if len(events) < 24 {
			events = append(events, dated{time.UnixMilli(s.When).UTC().Format(time.RFC3339), r})
		}
	}
	for _, n := range totals {
		// A historical agent stop is resolved once every collected row has an
		// analysis and no retry remains. Keep the diagnostics aligned with the
		// live queue so the UI does not report an outage after recovery.
		if n.Pending == 0 && n.Retrying == 0 {
			n.Status = ""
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
