package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/editor"
)

// The live trace belongs to this process, never to State, feed history, a
// backup or a provider. All producers hold Engine.mu. Reading the tail does
// not reserialize the workspace, trigger a refresh or run the scheduler.
const liveLogLimit = 800

type liveRow struct {
	ID, When                                 int64
	Site, Tool, Page, Action, Status, Detail string
}
type liveSessionLog struct {
	checks  map[string]*draftCapture
	rows    []liveRow
	size    int
	last    int64
	jobs    map[string]time.Time
	waiting map[string]string
	browser bridgeLogWindow
	cdp     bridgeLogWindow
}
type bridgeLogWindow struct {
	window   time.Time
	received int
}
type liveTail struct {
	Live  bool
	Rows  []liveRow
	Last  int64
	Reset bool
}

func (l *liveSessionLog) clear() {
	l.checks = nil
	l.last++ // invalidate even a view that had caught up exactly
	l.size = 0
	l.rows = nil
}
func (l *liveSessionLog) tail(live bool, after int64) liveTail {
	out := liveTail{Live: live, Rows: []liveRow{}, Reset: true}
	if !live {
		return out
	}
	out.Last = l.last
	floor := l.last - int64(l.size)
	if after > 0 && after >= floor && after <= l.last {
		out.Reset = false
	} else {
		after = floor
	}
	// Return an immutable copy. The native pipe encodes it after releasing mu.
	for seq := after + 1; seq <= l.last; seq++ {
		out.Rows = append(out.Rows, l.rows[(seq-1)%liveLogLimit])
	}
	return out
}
func (a *Engine) trace(site, tool, page, action, status, detail string) {
	if !a.st.Live || a.now == nil {
		return
	}
	switch site {
	case "x", "linkedin", "reddit", "chrome", "openai", "gmail", "threads", "telegram", "news", "cloud", "circle":
	default:
		site = "circle"
	}
	l := &a.liveLog
	l.last++
	row := liveRow{l.last, a.now().UnixMilli(), site, tool, page, action, status, detail}
	if l.rows == nil {
		l.rows = make([]liveRow, liveLogLimit)
	}
	l.size = min(liveLogLimit, l.size+1)
	l.rows[(l.last-1)%liveLogLimit] = row
}

var logPage = map[string]string{
	"home": "Home", "feed": "Network feed", "continueFeed": "Feed progress", "own": "My posts", "profile": "Profile", "engagement": "Public activity", "owner": "My profile", "identity": "Account",
	"notifications": "Notifications", "following": "Following", "followers": "Followers", "post": "Post", "search": "Search",
	"discussion": "Discussion", "login": "Sign in", "composer": "Composer", "other": "Page", "recent": "Feed · Most recent", "relevant": "Feed · Top",
	"forYou": "For you", "message": "Messages", "invitation": "Invitation",
	"replies": "Replies", "connect": "Invitation", "follow": "Follow",
}
var logAction = map[string]string{
	"scroll": "Scroll to control", "scrollDown": "Scroll down", "scrollUp": "Scroll up", "scrollTo": "Scroll to control", "read": "Read page",
	"submit": "Click Post", "upload": "Upload media", "type": "Enter approved text", "focus": "Focus control",
	"deduplicate": "Remove second draft copy",
	"inspect":     "Inspect controls", "open": "Open control", "attach": "Attach approved media", "close": "Close control",
	"wait": "Wait for page", "visit": "Open page", "ready": "Page ready", "permit": "Grant one click",
	"execute": "Run approved action", "back": "Go back", "home": "Open home", "self": "Open my profile",
	"scan": "Read feed", "target": "Open destination", "done": "Verify page", "stop": "Stop",
	"navigate": "Open page", "connect": "Choose Connect",
}
var browserTools = map[string]string{"page": "Page", "navigate": "Navigation", "scroll": "Scroll", "read": "Reader", "batch": "Reader", "action": "Browser", "tool": "Tool", "tab": "Tab", "result": "Browser", "click": "Browser", "inspect": "Browser"}

// Do not accept URL strings, control labels, text, identities, or arbitrary
// descriptions from a browser. Translate fixed categories on the Mac.
type bridgeEvent struct {
	Type, Installation, Site, Event, Page, Action, Status string
	Issue                                                 string
	Count, Pixels, Step                                   *int
}

var profileIssue = map[string]string{
	"account":             "LinkedIn account changed or ambiguous",
	"identity":            "Signed-in member could not be verified",
	"login":               "LinkedIn requires sign-in or verification",
	"route":               "LinkedIn redirected away from the paired profile",
	"tab":                 "Circle window or tab unavailable",
	"takeover":            "Direct interaction interrupted the read",
	"changed":             "Page changed during the read",
	"script":              "LinkedIn reader did not respond",
	"loading":             "LinkedIn page did not finish loading",
	"navigation":          "Navigation stopped before the read",
	"reader":              "Invalid or incomplete reader response",
	"reader_response":     "Reader response envelope was invalid",
	"reader_evidence":     "Reader returned an invalid evidence item",
	"reader_preview":      "LinkedIn excerpt evidence was invalid",
	"reader_preview_size": "LinkedIn excerpt evidence was too large",
	"layout":              "LinkedIn feed card layout could not be verified",
	"empty":               "No verified profile sections or posts returned",
}

// Caller holds Engine.mu. Inspection samples cannot consume the allowance
// for normal browser progress, including the click and delivery timeline.
func (a *Engine) allowBridgeLog(installation, site string, l *bridgeLogWindow, limit int) bool {
	if !a.st.Live || a.Link == nil || installation == "" || a.Hello.Installation != installation || a.Hello.Version != bridge.TabVersion {
		return false
	}
	cfg := a.st.Settings
	if site == "x" && cfg.XInstallation != "" && cfg.XInstallation != installation ||
		site == "linkedin" && cfg.Installation != "" && cfg.Installation != installation {
		return false
	}
	now := a.now()
	if now.Sub(l.window) >= time.Second || now.Before(l.window) {
		l.window = now
		l.received = 0
	}
	if l.received >= limit {
		return false
	}
	l.received++
	return true
}

// Keep only aggregate counters from the inspector. A diagnostic packet has
// no delivery ID, authority to send, or place in persistent history.
func (a *Engine) logCDP(raw []byte) {
	var v struct {
		Type, Installation, Event, Site          string
		Errors, Failed, Requests, Editors, Nodes *int
	}
	if len(raw) > 1024 || json.Unmarshal(raw, &v) != nil || v.Type != "cdpLog" {
		return
	}
	valid := func(n *int, max int) bool { return n != nil && *n >= 0 && *n <= max }
	if !valid(v.Errors, 10000) || !valid(v.Failed, 10000) || !valid(v.Requests, 10000) ||
		!valid(v.Editors, 6) || !valid(v.Nodes, 10000000) {
		return
	}
	switch v.Site {
	case "web":
		v.Site = "chrome"
	case "x", "linkedin", "reddit":
	default:
		return
	}
	var action, status string
	switch v.Event {
	case "start":
		action, status = "Inspection started", "start"
	case "sample":
		action, status = "Tab snapshot", "info"
	case "end":
		action, status = "Inspection ended", "done"
	default:
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.allowBridgeLog(v.Installation, v.Site, &a.liveLog.cdp, 4) {
		return
	}
	detail := fmt.Sprintf("Requests %d · Failed %d · Errors %d · Editors %d · DOM nodes %d",
		*v.Requests, *v.Failed, *v.Errors, *v.Editors, *v.Nodes)
	a.trace(v.Site, "CDP", "Tab", action, status, detail)
}

func (a *Engine) logBrowser(raw []byte) {
	if len(raw) > 1024 {
		return
	}
	var v bridgeEvent
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&v) != nil || dec.Decode(new(any)) != io.EOF || v.Type != "liveLog" ||
		v.Installation == "" || browserTools[v.Event] == "" || logPage[v.Page] == "" || logAction[v.Action] == "" {
		return
	}
	switch v.Site {
	case "linkedin", "x", "chrome", "reddit":
	default:
		return
	}
	switch v.Status {
	case "start", "done", "info", "failed", "unknown", "blocked":
	default:
		return
	}
	if v.Pixels != nil && (*v.Pixels < -1000000 || *v.Pixels > 1000000) || v.Count != nil && (*v.Count < 0 || *v.Count > 1000000) ||
		v.Step != nil && (*v.Step < 1 || *v.Step > 1000000) {
		return
	}
	if v.Issue != "" {
		// Browser execution failures are short-lived diagnostics for the live
		// log. Feed issue codes retain their fixed vocabulary, while a failed
		// publishing result may carry the bounded bridge reason so the next
		// debugging pass can identify the failing agent branch.
		publishFailure := v.Site == "x" || v.Site == "linkedin"
		if len(v.Issue) > 220 || v.Event != "result" || v.Action != "execute" || !publishFailure ||
			(v.Status != "failed" && v.Status != "blocked" && v.Status != "unknown") {
			if profileIssue[v.Issue] == "" || v.Site != "linkedin" || v.Event != "result" ||
				v.Action != "read" || !slices.Contains([]string{"owner", "own", "feed", "recent", "relevant", "notifications", "profile"}, v.Page) || v.Count != nil || v.Pixels != nil || v.Step != nil ||
				(v.Status != "failed" && v.Status != "blocked" && v.Status != "info") {
				return
			}
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.allowBridgeLog(v.Installation, v.Site, &a.liveLog.browser, 80) {
		return
	}
	action, detail := logAction[v.Action], ""
	switch v.Event {
	case "page":
		action = "Page ready"
	case "tab":
		if v.Action == "inspect" {
			action = "Verify tab"
		} else if v.Action == "focus" {
			action = "Activate tab"
		}
	case "scroll":
		if v.Pixels != nil {
			px := *v.Pixels
			if px == 0 {
				detail = "No movement"
			} else {
				if px < 0 {
					px = -px
					action = "Scroll up"
				} else {
					action = "Scroll down"
				}
				detail = fmt.Sprintf("%d px", px)
			}
		}
	case "batch":
		action = "Read batch"
	case "click":
		if v.Action == "permit" {
			action = "Click refused"
			if v.Status == "done" {
				action = "Click authorized"
				detail = "Waiting for browser"
			}
		}
		if v.Action == "submit" {
			action = "Submit clicked"
			detail = "Waiting for confirmation"
		}
	case "result":
		if v.Action == "execute" {
			action = "Browser response"
			detail = v.Issue
		} else {
			action = "Read result"
			detail = profileIssue[v.Issue]
		}
	}
	if v.Count != nil {
		unit := "items"
		if *v.Count == 1 {
			unit = "item"
		}
		if v.Event == "batch" {
			unit = "new " + unit
		}
		detail = fmt.Sprintf("%d %s", *v.Count, unit)
	}
	if v.Step != nil {
		detail = stepDetail(*v.Step, detail)
	}
	a.trace(v.Site, browserTools[v.Event], logPage[v.Page], action, v.Status, detail)
}

func stepDetail(step int, more string) string {
	text := fmt.Sprintf("Step %d", step)
	if more != "" {
		text += " · " + more
	}
	return text
}

func (a *Engine) logDecision(site, tool, page string, step int, choice, reason string) {
	status := "info"
	action := logAction[choice]
	if tool == "Verification agent" {
		switch choice {
		case "confirm":
			action = "Confirm visible publication"
			if page == "Follow" || page == "Invitation" {
				action = "Confirm profile status"
			}
		case "proceed":
			action = "Continue approved retry"
		case "profile":
			action = "Look in my posts"
		case "parent":
			action = "Open original conversation"
		case "open":
			action = "Inspect publication"
		case "scroll":
			action = "Look for more evidence"
		}
	}
	if page == "Feed progress" {
		switch choice {
		case "done":
			action = "Finish scan"
		case "scan":
			action = "Read more posts"
		}
	}
	if choice == "inspect" && page == "Reply" {
		action = "Verify reply target"
	}
	if choice == "submit" {
		action = "Submit approved post"
		switch page {
		case "Reply":
			action = "Submit approved reply"
		case "Comment":
			action = "Submit approved comment"
		case "Invitation":
			action = "Finish connection request"
		case "Follow":
			action = "Follow profile"
		}
	}
	if action != "" {
		action = "Selected · " + action
	}
	if choice == "stop" || action == "" {
		// A stop is an explicit agent outcome. It is not a native rejection or
		// browser failure. The current surface remains available to the caller.
		status = "info"
		action = "Stopped"
	}
	if reason != "" {
		status = "failed"
		action = "Decision failed"
	}
	a.trace(site, tool, page, action, status, stepDetail(step, reason))
}

// A due delivery can wait across many scheduler ticks. Record a change of
// cause once, not the same line every ten seconds.
func (a *Engine) traceWaiting(c Card, why string) {
	l := &a.liveLog
	if l.waiting == nil {
		l.waiting = map[string]string{}
	}
	if why == "" || l.waiting[c.ID] == why {
		return
	}
	l.waiting[c.ID] = why
	a.trace(deliverySite(c), "Delivery", "", "Waiting to send", "blocked", why)
}
func (a *Engine) traceBusyDelivery() {
	if !a.st.Live {
		return
	}
	why := "Another task is running"
	if a.busy["send"] {
		why = "Another delivery is in progress"
	} else if a.busy["feedScan"] {
		why = "Reading feeds"
	} else if a.busy["captureOwner"] {
		why = "Reading profile history"
	}
	now := a.now().UnixMilli()
	for _, c := range a.st.Real.Cards {
		if c.queued() && c.At <= now {
			a.traceWaiting(c, why)
		}
	}
}

type jobLabel struct{ site, tool, action string }

var traceJobs = map[string]jobLabel{
	"daily": {"circle", "Agent", "Prepare daily review"}, "monitor": {"circle", "Agent", "Check conversations"},
	"feedScan": {"chrome", "Feed", "Scan feeds"}, "captureOwner": {"chrome", "Reader", "Read profile and posts"},
	"analyzeOwner": {"openai", "Agent", "Analyze profile"}, "read": {"linkedin", "Reader", "Read LinkedIn"}, "readX": {"x", "Reader", "Read X"},
	"generate": {"circle", "Writer", "Draft post"}, "revise": {"circle", "Writer", "Revise draft"}, "suggest": {"circle", "Writer", "Prepare suggestions"},
	"networkGrowth": {"circle", "Discover", "Find network matches"},
	"hubRun":        {"circle", "Agent", "Find opportunities"}, "ideaPlan": {"circle", "Agent", "Prepare ideas"},
	"news": {"news", "Reader", "Collect news"}, "connect": {"gmail", "Account", "Connect Gmail"}, "gmail": {"gmail", "Reader", "Check email"},
	"agentChallenge": {"openai", "Agent", "Review plan"}, "agentPlan": {"openai", "Agent", "Plan actions"},
	"archive": {"linkedin", "Import", "Read archive"}, "astra": {"openai", "Account", "Check OpenAI connection"},
	"calendar": {"circle", "Calendar", "Read calendar"}, "formats": {"circle", "Studio", "Prepare media"},
	"research": {"circle", "Research", "Research a topic"}, "roam": {"circle", "Discovery", "Find discussions"},
	"sourcesRefresh": {"news", "Reader", "Refresh sources"}, "sourcesResolve": {"news", "Reader", "Resolve source"},
	"studio": {"circle", "Studio", "Prepare post"}, "threadsConnect": {"threads", "Account", "Connect Threads"},
}

func elapsedText(elapsed time.Duration) string {
	if elapsed < time.Second {
		return fmt.Sprintf("%d ms", max(0, elapsed.Milliseconds()))
	}
	return elapsed.Round(time.Second).String()
}
func (a *Engine) traceJobsChanged() {
	if !a.st.Live {
		return
	}
	l := &a.liveLog
	if l.jobs == nil {
		l.jobs = map[string]time.Time{}
	}
	for key, busy := range a.busy {
		label, ok := traceJobs[key]
		if _, started := l.jobs[key]; !ok || !busy || started {
			continue
		}
		l.jobs[key] = a.now()
		a.trace(label.site, label.tool, "", label.action, "start", "")
	}
	for key := range l.jobs {
		if !a.busy[key] {
			a.finishLogJob(key, "info")
		}
	}
}
func (a *Engine) finishLogJob(key, status string) {
	l := &a.liveLog
	started, ok := l.jobs[key]
	if !ok {
		return
	}
	delete(l.jobs, key)
	label := traceJobs[key]
	detail := elapsedText(a.now().Sub(started))
	if status == "info" {
		detail = "Finished · " + detail
	}
	if status == "failed" {
		detail = "See Activity · " + detail
	}
	a.trace(label.site, label.tool, "", label.action, status, detail)
}

func (a *Engine) traceScan(s *feedScan) {
	status, detail := "done", fmt.Sprintf("%d seen · %d new · %d batches", feedBound(s.Seen), feedBound(s.New), feedBound(s.Batches))
	if s.Scheduled {
		detail = "Scheduled · " + detail
	} else if s.RecoveryCheck {
		detail = "Recovery check · " + detail
	}
	if s.Carried > 0 {
		detail += fmt.Sprintf(" · %d carried · %d distinct", feedBound(s.Carried), feedBound(s.Covered))
	}
	if s.Failed {
		status = "failed"
	} else if s.Partial {
		status = "info"
	}
	if s.Failed || s.Partial {
		if reason := feedReasonText(s.Code); reason != "" {
			detail += " · " + reason
		}
	}
	action := "Feed scan"
	if s.Deep {
		action = "Deep scan"
	}
	a.trace(s.Site, "Feed", logPage[s.Lane], action, status, detail)
}

func deliverySite(c Card) string {
	if c.Kind == "email" {
		return "gmail"
	}
	if c.Network == "x" || c.Network == "threads" {
		return c.Network
	}
	if c.Kind == "discussion" {
		return "circle"
	}
	return "linkedin"
}

// Translate recognisable failures into a local category. The raw result can
// include the approved text, a recipient or a URL and stays in Activity.
func deliveryIssue(raw string) string {
	if summary := editor.PublishStopSummary(raw); summary != "" {
		return summary
	}
	s := strings.ToLower(raw)
	for _, pair := range [][2]string{
		{"recipient", "Reply details need review"}, {"reply target", "Reply target not verified"},
		{"audience", "Audience verification failed"}, {"community", "Community selection indicated"},
		{"other tabs", "Other tabs in agent window"}, {"tab interrupted", "Tab interrupted"},
		{"account", "Account check failed"}, {"sign-in", "Sign-in required"}, {"session", "Session changed"},
		{"timed out", "Timed out"}, {"alt text", "Image description not verified"}, {"image description", "Image description not verified"},
		{"attachment", "Attachment check failed"}, {"receipt", "Receipt unavailable"}, {"permalink", "Permalink not verified"},
		{"editor", "Editor unavailable or changed"}, {"composer", "Composer unavailable or changed"},
		{"different draft", "Another draft is open"}, {"media", "Media check failed"}, {"permission", "Permission check failed"},
		{"openai", "Model unavailable"}, {"agent stopped", "Agent stopped"}, {"chrome", "Chrome connection unavailable"},
	} {
		if strings.Contains(s, pair[0]) {
			return pair[1]
		}
	}
	return "See Activity for details"
}
func (a *Engine) logCard(c Card, previous string) {
	site := deliverySite(c)
	kind := map[string]string{"post": "Post", "comment": "Comment", "reply": "Reply", "message": "Message", "email": "Email", "reaction": "Reaction", "invitation": "Invitation", "connect": "Invitation", "follow": "Follow", "discussion": "Discussion"}[c.Kind]
	if c.Network == "x" && c.Kind == "comment" {
		kind = "Reply"
	}
	if kind == "" {
		kind = "Action"
	}
	action, status, detail := "", "info", ""
	switch c.Status {
	case "review":
		if previous == "approved" {
			action = "Approval cleared"
		} else if previous == "" {
			action = "Draft ready"
		} else {
			action = "Returned to review"
		}
	case "retrying":
		action = "Retry approved"
		detail = "Queued for delivery"
	case "approved":
		action = "Approved"
		detail = "Queued for delivery"
		if c.At > 0 {
			detail = "Scheduled for " + time.UnixMilli(c.At).Format("15:04")
		}
	case "denied":
		action = "Denied"
	case "handoff":
		action = "Ready to copy"
	case "sending":
		action = "Dispatch started"
		status = "start"
	case "linking":
		if previous == "retrying" {
			action, status, detail = "Resuming follow-up", "start", "Original already confirmed"
			break
		}
		action = "Post confirmed"
		status = "done"
		detail = "Preparing follow-up"
	case "confirmed":
		action = "Delivery confirmed"
		status = "done"
	case "unknown":
		action = "Delivery unverified"
		status = "unknown"
		detail = "Check the destination before retrying"
	case "partial":
		action = "Partial delivery"
		status = "unknown"
		detail = "Check the published post and follow-up"
	case "failed":
		action = "Delivery failed"
		status = "failed"
		detail = deliveryIssue(c.Result)
	case "closed":
		action = "Closed"
	default:
		return
	}
	a.trace(site, "Delivery", kind, action, status, detail)
}
