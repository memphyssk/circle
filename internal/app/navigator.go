package app

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/editor"
)

// Browser observations are single-use inputs. Only the engine (never State or
// Board) holds transient progress, request IDs and cancellation handles. The
// page and pixels live only on the request goroutine.
type navigatorState struct {
	offer    navigatorOffer
	sending  bool
	jobs     map[string]*navigationJob
	recent   []navRequest
	progress navProgress
}

type navigatorOffer struct {
	session                   uint64
	installation, linkedin, x string
	enabled                   bool
}

type navProgress struct {
	site, status string
	step         int
	vision       bool
	publishing   bool
	feedProgress bool
}

type navRequest struct {
	site, id string
	when     time.Time
}

type navigationJob struct {
	navProgress
	goal, observed, writer string
	pair                   ownerPair
	session                uint64
	cancel                 context.CancelFunc
}

func (a *Engine) navigatorOffer() navigatorOffer {
	h := a.Hello
	if a.Link == nil || h.Version != bridge.TabVersion || h.Installation == "" {
		return navigatorOffer{}
	}
	c := a.st.Settings
	o := navigatorOffer{session: a.bridgeSession, installation: h.Installation}
	o.enabled = a.st.Live && !a.st.Paused && !a.busy["astra"] && (c.hasWriter() || a.localBrowser()) &&
		(c.OpenAI.Mode != "plan" || c.OpenAI.Blocked == "")
	if o.enabled && c.Installation == h.Installation {
		o.linkedin = c.Account
	}
	if o.enabled && c.XInstallation == h.Installation {
		o.x = c.XAccount
	}
	return o
}

func (a *Engine) addNavigatorStatus(cfg Object) {
	p := a.navigator.progress
	cfg["DeviceBrowser"] = a.localBrowser()
	cfg["NavigatorEnabled"] = a.navigatorOffer().enabled
	cfg["NavigatorPublishing"] = p.publishing
	cfg["NavigatorFeedProgress"] = p.feedProgress
	cfg["NavigatorVerifying"] = p.publishing && a.publisher != nil && a.publisher.phase != ""
	cfg["NavigatorSite"], cfg["NavigatorStep"] = p.site, p.step
	cfg["NavigatorStatus"], cfg["NavigatorVision"] = p.status, p.vision
}

// Called under mu by changes to the bridge, workspace, account, pause switch
// or model. The relay sends welcome before delivering its initial hello here.
// Coalesce changes while a send is pending and never wait on Chrome under mu.
func (a *Engine) syncNavigator() {
	n := &a.navigator
	next := a.navigatorOffer()
	for site, job := range n.jobs {
		if !a.navigationCurrent(job) {
			job.cancel()
			delete(n.jobs, site)
			if n.progress.site == site {
				n.progress = navProgress{}
			}
		}
	}
	if next == n.offer {
		return
	}
	if !next.enabled || next.session != n.offer.session || next.linkedin != n.offer.linkedin && n.progress.site == "linkedin" ||
		next.x != n.offer.x && n.progress.site == "x" {
		n.progress = navProgress{}
	}
	n.offer = next
	if n.sending || next.installation == "" {
		return
	}
	n.sending = true
	go a.advertiseNavigation(a.Link, next)
}

func (a *Engine) advertiseNavigation(link Sender, o navigatorOffer) {
	for {
		_ = link.Send(Object{"type": "navigator", "installation": o.installation, "enabled": o.enabled, "linkedin": o.linkedin, "x": o.x})
		a.mu.Lock()
		n := &a.navigator
		if n.offer == o || n.offer.installation == "" {
			n.sending = false
			a.mu.Unlock()
			return
		}
		link, o = a.Link, n.offer
		a.mu.Unlock()
	}
}

func writerIdentity(cfg Config) string {
	return digest([]byte(cfg.OpenAI.Mode + "\x00" + cfg.OpenAI.Active + "\x00" + cfg.AIKey))
}

func (a *Engine) navIdentity(site string) (string, string) {
	if site == "x" {
		return a.Hello.XAccount, a.Hello.XState
	}
	return a.Hello.Account, a.Hello.LinkedInState
}

// Only the identity goal can run before pairing. A new profile URL discovered
// by the extension still needs independent verification and explicit pairing.
func (a *Engine) navigationCurrent(job *navigationJob) bool {
	cfg := a.st.Settings
	observed, state := a.navIdentity(job.site)
	if !a.navigatorOffer().enabled || a.bridgeSession != job.session || job.writer != writerIdentity(cfg) ||
		job.pair != cfg.ownerID(job.site) || observed != job.observed {
		return false
	}
	if job.goal == "identity" {
		return state != "signedOut" && state != "noAccess" && state != "conflict" &&
			(job.pair.profile == "" || observed == "" || job.pair.profile == observed)
	}
	return job.site == "linkedin" && a.paired() || job.site == "x" && a.xPaired()
}

func (n *navigatorState) admit(site, id string, now time.Time) bool {
	// Sliding windows per network, including failed attempts. A repeated
	// request must never trigger a second paid inference.
	kept := n.recent[:0]
	minute, hour := 0, 0
	duplicate := false
	for _, r := range n.recent {
		if now.Sub(r.when) >= time.Hour {
			continue
		}
		kept = append(kept, r)
		duplicate = duplicate || id == r.id
		if site == r.site {
			hour++
			if now.Sub(r.when) < time.Minute {
				minute++
			}
		}
	}
	n.recent = kept
	if duplicate || minute >= 18 || hour >= 120 {
		return false
	}
	n.recent = append(n.recent, navRequest{site, id, now})
	return true
}

var navigationID = regexp.MustCompile(`^[a-f0-9]{32}$`)

func navResponse(id, installation string, d editor.NavDecision, reason string) Object {
	packet := Object{"type": "pageDecision", "id": id, "installation": installation, "action": d.Action, "target": d.Target}
	if reason != "" {
		packet["action"], packet["target"], packet["error"] = "stop", 0, reason
	} else if d.Action == "navigate" {
		packet["path"] = d.Path
	}
	return packet
}

// Describe only the selected navigation operation. Page text, menu labels,
// links and model output are never copied into the desktop progress view.
func navigationStatus(p editor.NavPage, d editor.NavDecision) string {
	switch d.Action {
	case "navigate":
		return "Opening page"
	case "inspect":
		return "Inspecting control details"
	case "open":
		for _, c := range p.Controls {
			if c.ID != d.Target {
				continue
			}
			if c.Region == "account" {
				if c.Role == "link" {
					return "Opening profile"
				}
				return "Opening account menu"
			}
			if c.Region == "feed" {
				return "Selecting feed view"
			}
			if c.Role == "link" {
				return "Opening page"
			}
			return "Opening navigation menu"
		}
	case "scan":
		if p.Goal == "continueFeed" {
			return "Continuing feed scan"
		}
		return "Reading network feed"
	case "scrollDown":
		return "Looking further down"
	case "scrollUp":
		return "Looking further up"
	case "wait":
		return "Waiting for content"
	case "back":
		return "Returning to the previous page"
	case "home":
		return "Returning to the feed"
	case "self":
		return "Opening profile"
	case "target":
		return "Checking the destination"
	case "done":
		if p.Goal == "continueFeed" {
			return "Finishing feed scan"
		}
		return "Verifying the page"
	}
	return "Navigation stopped."
}

func (a *Engine) observePage(r Reply, raw json.RawMessage) {
	if !navigationID.MatchString(r.ID) || r.Installation == "" {
		return
	}
	var packet struct{ Page editor.NavPage }
	valid := len(raw) <= 2<<20 && json.Unmarshal(raw, &packet) == nil && packet.Page.Validate() == nil
	p := packet.Page
	a.mu.Lock()
	link, n := a.Link, &a.navigator
	if link == nil || a.Hello.Version != bridge.TabVersion || a.Hello.Installation != r.Installation {
		a.mu.Unlock()
		return
	}
	cfg := a.st.Settings
	observed, _ := a.navIdentity(p.Site)
	job := &navigationJob{goal: p.Goal, pair: cfg.ownerID(p.Site), observed: observed,
		writer: writerIdentity(cfg), session: a.bridgeSession,
		navProgress: navProgress{site: p.Site, step: p.Step, vision: p.Image != "", feedProgress: p.Goal == "continueFeed"}}
	reject := ""
	switch {
	case !valid:
		reject = "Unsupported page observation."
	case !a.navigationCurrent(job):
		reject = "Navigation is unavailable for this account."
	case n.jobs[p.Site] != nil:
		reject = "A navigation step is already running."
	case !n.admit(p.Site, r.ID, a.now()):
		reject = "Navigation request repeated or limit reached."
	}
	if reject != "" {
		a.mu.Unlock()
		_ = link.Send(navResponse(r.ID, r.Installation, editor.NavDecision{}, reject))
		return
	}
	if n.jobs == nil {
		n.jobs = make(map[string]*navigationJob)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 21*time.Second)
	job.cancel = cancel
	title := "Finding page"
	switch p.Goal {
	case "identity", "owner", "profile":
		title = "Finding profile"
	case "own":
		title = "Finding original posts"
	case "feed":
		title = "Finding network feed"
		if p.OnTimeline() {
			title = "Choosing feed view"
		}
	case "continueFeed":
		title = "Reviewing feed progress"
	}
	model := a.browserModel()
	local := a.localBrowser()
	job.status = fmt.Sprintf("%s · step %d", title, p.Step)
	n.jobs[p.Site] = job
	n.progress = job.navProgress
	input := "Page controls"
	if p.Goal == "continueFeed" {
		input = "Feed progress"
	} else if p.Image != "" {
		input = "Controls and screenshot"
		if local {
			input = "On-device text · screenshot captured"
		}
	}
	a.trace(p.Site, "Navigation agent", logPage[p.Goal], "Choosing an action", "start", stepDetail(p.Step, input))
	a.changed()
	a.mu.Unlock()

	go func() {
		defer cancel()
		d, err := model.Navigate(ctx, p)
		a.mu.Lock()
		if a.Hello.Installation != r.Installation || job.session != a.bridgeSession {
			a.mu.Unlock()
			return
		}
		reason := ""
		switch {
		case n.jobs[p.Site] != job || !a.navigationCurrent(job):
			reason = "The navigation session changed."
		case ctx.Err() != nil:
			reason = "Navigation timed out."
		case err != nil || d.Validate(p) != nil:
			reason = editor.NavigationIssue(err)
			if a.st.Settings.OpenAI.Mode == "plan" && a.st.Settings.OpenAI.Blocked != "" {
				reason = "ChatGPT requires attention in Accounts."
			}
			if local {
				reason = "The Mac could not choose a navigation step."
			}
		}
		if n.jobs[p.Site] == job {
			a.logDecision(p.Site, "Navigation agent", logPage[p.Goal], p.Step, d.Action, reason)
			delete(n.jobs, p.Site)
			n.progress = job.navProgress
			n.progress.status = navigationStatus(p, d)
			if reason != "" {
				n.progress.status = reason
			}
			for _, other := range n.jobs {
				n.progress = other.navProgress
			}
			a.changed()
		}
		a.mu.Unlock()
		_ = link.Send(navResponse(r.ID, r.Installation, d, reason))
	}()
}
