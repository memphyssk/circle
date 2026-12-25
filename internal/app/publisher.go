package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/editor"
)

// A writer can make one choice about one view during a specific, already
// approved transport exchange. Only the last pre-submit evidence survives into verification.
type publishJob struct {
	id, installation, site, format, writer string
	session                                uint64
	card                                   Card
	brief                                  editor.PublishBrief
	link                                   bool
	expires                                int64
	ctx                                    context.Context
	cancel                                 context.CancelFunc
	seen                                   map[string]bool
	step                                   int
	pending                                string
	connectChosen                          bool
	secondLookUsed                         bool
	draftReadUsed                          bool

	phase, baseline, verifiedURL, verifiedReceipt string
}

// Plan-backed publishing can include an image-aware browser observation and
// a streamed decision from the user's ChatGPT plan. Keep the model window
// longer than the Bridge's request window so a slow but healthy plan response
// is returned to the browser instead of being reported as a transport timeout.
const publishDecisionTimeout = 180 * time.Second

func (a *Engine) publisherReady() error {
	// In-process senders may not negotiate a protocol. The native relay
	// requires a non-empty version in the initial hello and all later updates.
	if a.Hello.Version == "" {
		return nil
	}
	if a.Hello.Version != bridge.TabVersion {
		return errors.New("Update Circle Bridge to " + bridge.TabVersion + " in Chrome to use the publishing agent.")
	}
	if !a.navigatorOffer().enabled {
		return errors.New("Connect an OpenAI writer in Settings → Accounts before approving a browser action.")
	}
	return nil
}

// Called with mu held after attachments were handed off, immediately before
// sending a single execute envelope. Each response in a chain gets a fresh
// job, a verified target and a separate single-use submit decision.
func (a *Engine) startPublisher(ctx context.Context, key string, c Card, cmd Object, link bool, expires int64) bool {
	format, brief, ok := approvedPublishBrief(c, cmd, link)
	if !ok {
		return false
	}
	// The connected publishing agent owns semantic validation. The engine
	// still seals the approved brief and transport session before dispatch.
	brief.AgentGuard = true
	site := "linkedin"
	if c.Network == "x" {
		site = "x"
	}
	phase := ""
	if c.Status == "retrying" {
		phase = "reconcile"
		brief.CreatedAt = c.Created
		// The receipt of the head never authorizes replaying it. Only a
		// held or definitely unsubmitted continuation may be resumed.
		brief.ResumeMissing = link && c.Network == "x" && c.RetryFrom == "partial" && (strings.HasPrefix(c.Result, "Post published. Follow-up held.") ||
			strings.HasPrefix(c.Result, "X thread stopped.") ||
			strings.HasPrefix(c.Result, "X stopped before submitting a thread reply.") ||
			len(c.Thread) == 0 && strings.HasPrefix(c.Result, "Post published. Check the link comment. "))
	}
	// Give the model context about past actions on this same public account.
	// The model, not an equality test, distinguishes them from this assignment.
	var prior []string
	for i := len(a.st.Real.Cards) - 1; i >= 0 && len(prior) < 6; i-- {
		old := a.st.Real.Cards[i]
		if old.ID == c.ID || old.Account != c.Account || old.Network != c.Network || !publishKind(old.Kind) ||
			old.Status != "confirmed" && old.Status != "unknown" && old.Status != "partial" {
			continue
		}
		if outreachKind(old.Kind) || outreachKind(format) {
			// A pending invitation has the same effect with or without a note.
			invites := (old.Kind == "connect" || old.Kind == "invitation") && (format == "connect" || format == "invitation")
			if old.Kind != format && !invites || old.Profile != c.Profile || format == "reaction" && old.URL != c.URL {
				continue
			}
		} else if format == "comment" || format == "reply" || format == "thread" {
			if old.URL != c.URL && old.Permalink != brief.Destination && old.URL != brief.Destination {
				continue
			}
		} else if old.Kind != "post" {
			continue
		}
		prior = append(prior, fmt.Sprintf("%s %s %s %s %s %s", old.Day, old.Status, old.Kind, old.Permalink, old.URL, clip(old.Body, 600)))
	}
	brief.Prior = strings.Join(prior, "\n")
	jobCtx, cancel := context.WithTimeout(ctx, time.Duration(expires-a.now().UnixMilli())*time.Millisecond)
	delete(a.liveLog.checks, c.ID) // Each part of a thread has its own approved text.
	a.publisher = &publishJob{
		id: key, installation: a.Hello.Installation, site: site, format: format, writer: writerIdentity(a.st.Settings), session: a.bridgeSession,
		card: c, brief: brief, phase: phase, link: link, expires: expires, ctx: jobCtx, cancel: cancel, seen: map[string]bool{},
	}
	return true
}

func (j *publishJob) receiptOnly(local bool) bool {
	// Both model paths must stop at a receipt search when a previous
	// submit may have reached the site. A negative search cannot disprove it.
	return j.brief.Retry != "" && j.brief.Retry != "failed" &&
		(j.format == "message" || j.card.Kind == "post" && j.brief.Retry == "unknown" ||
			j.site == "x" &&
				(j.format == "follow" && j.brief.Retry == "unknown" ||
					j.format != "follow" && (j.brief.Retry == "unknown" || local && !j.brief.ResumeMissing)))
}

func (a *Engine) publishCurrent(job *publishJob) bool {
	return a.publishCurrentReason(job) == ""
}

// Keep the rejection reason observable while a browser publishing session is
// being debugged. A stale session must still be rejected, but the live log
// should identify which binding changed instead of collapsing every case into
// the same generic message.
func (a *Engine) publishCurrentReason(job *publishJob) string {
	if job == nil {
		return "publisher missing"
	}
	if a.publisher != job {
		return "publisher replaced"
	}
	if job.ctx.Err() != nil {
		return "publisher context ended"
	}
	if a.active != job.id {
		return "active request changed"
	}
	if a.awaiting[job.id] == nil {
		return "request waiter missing"
	}
	if a.Hello.Installation != job.installation {
		return "Bridge installation changed"
	}
	if a.bridgeSession != job.session {
		return "Bridge session changed"
	}
	if a.now().UnixMilli() >= job.expires {
		return "approval expired"
	}
	if job.writer != writerIdentity(a.st.Settings) {
		return "OpenAI writer changed"
	}
	if !a.browserApproved(&job.card, job.link) {
		return "approved browser package changed"
	}
	return ""
}

func (a *Engine) syncPublisher() {
	if job := a.publisher; job != nil && !a.publishCurrent(job) {
		job.cancel()
	}
}

func publishResponse(id, installation, job string, d editor.PublishDecision, reason string) Object {
	packet := Object{"type": "publishDecision", "id": id, "installation": installation, "job": job, "action": d.Action, "target": d.Target}
	if reason != "" {
		packet["action"], packet["target"], packet["error"] = "stop", 0, reason
	} else if d.Action == "navigate" {
		packet["path"] = d.Path
	}
	return packet
}

func publishStatus(action string) string {
	switch action {
	case "confirm":
		return "Publication located"
	case "proceed":
		return "Preparing the retry"
	case "profile", "parent", "navigate", "back", "scrollUp":
		return "Looking for the publication"
	case "open", "focus":
		return "Opening composer"
	case "connect":
		return "Requesting a LinkedIn connection"
	case "inspect":
		return "Checking the audience"
	case "close":
		return "Returning to the composer"
	case "type":
		return "Entering approved text"
	case "deduplicate":
		return "Removing the extra copy of the reply"
	case "attach":
		return "Adding approved media or poll"
	case "wait":
		return "Waiting for the composer"
	case "scroll":
		return "Locating composer controls"
	case "submit":
		return "Checking publication"
	}
	return "Publishing stopped"
}

func (j *publishJob) nextPublishStep(p editor.PublishPage) bool {
	// A direct Connect can replace the document before Chrome sees a
	// confirmation dialog or the agent gets a final submit observation.
	if j.phase == "" && j.format == "connect" && j.connectChosen && p.Phase == "verify" {
		return p.Step == 1 && len(p.History) == 0
	}
	return p.Phase == j.phase && p.Step == j.step+1 && len(p.History) == min(j.step, 15)
}

// Only log validated action names. Browser labels and the observation may
// contain account details, untrusted text and unsent drafts.
func publishOptions(p editor.PublishPage) string {
	names := make([]string, 0, len(p.Options))
	for _, o := range p.Options {
		names = append(names, o.Action)
	}
	return stepDetail(p.Step, strings.Join(names, ", "))
}

func (a *Engine) observePublish(r Reply, raw json.RawMessage) {
	if !navigationID.MatchString(r.ID) || r.Installation == "" {
		return
	}
	var req struct {
		Job  string
		Page editor.PublishPage
	}
	valid := len(raw) <= 160<<10 && json.Unmarshal(raw, &req) == nil
	req.Page.Brief = nil // Never trust a brief supplied by the page.
	if !navigationID.MatchString(req.Job) {
		return
	}
	p := req.Page
	p.Baseline = ""
	a.mu.Lock()
	link, job := a.Link, a.publisher
	if link == nil || a.Hello.Version != bridge.TabVersion || a.Hello.Installation != r.Installation {
		a.mu.Unlock()
		return
	}
	reason := ""
	switch {
	case job == nil || job.id != req.Job || job.verifiedURL != "" || !a.publishCurrent(job):
		reason = "The publishing session is no longer active."
		if job != nil && job.id == req.Job {
			a.trace("linkedin", "Verification agent", job.surface(), "Session check failed", "blocked", a.publishCurrentReason(job))
		}
	case !valid || p.Site != job.site || p.Format != job.format || p.Validate() != nil || !job.validEvidence(p):
		reason = "This composer does not match the approved post."
	case job.pending != "" || job.seen[r.ID] || !job.nextPublishStep(p):
		reason = "The publishing step is stale or already running."
	}
	if reason != "" {
		a.mu.Unlock()
		_ = link.Send(publishResponse(r.ID, r.Installation, req.Job, editor.PublishDecision{}, reason))
		return
	}
	p.Brief = &job.brief
	p.Rechecking = job.draftReadUsed && p.Phase == ""
	tool, choosing := "Publishing agent", "Choosing an action"
	if p.Phase != "" {
		tool, choosing = "Verification agent", "Looking for publication"
		if job.format == "follow" || job.format == "connect" {
			choosing = "Checking profile status"
		}
		if p.Phase == "verify" {
			p.Baseline = job.baseline
		} else {
			choosing = "Checking previous attempt"
		}
	}
	job.phase, job.pending, job.step, job.seen[r.ID] = p.Phase, r.ID, p.Step, true
	a.captureDraft(job, p)
	if p.Rechecking {
		choosing = "Comparing the fresh draft with your approval"
	}
	a.trace(job.site, tool, job.surface(), choosing, "start", publishOptions(p))
	ctx, cancel := context.WithTimeout(job.ctx, publishDecisionTimeout)
	writer := a.browserModel()
	local := a.localBrowser()
	a.navigator.progress = navProgress{publishing: true, site: p.Site, step: p.Step, status: fmt.Sprintf("Inspecting %s · step %d", strings.ToLower(job.surface()), p.Step)}
	if p.Phase != "" {
		a.navigator.progress.status = choosing
	}
	a.changed()
	a.mu.Unlock()
	go func() {
		defer cancel()
		// Check ownership before and after each provider call. Both decisions
		// share one step, approval, pending request and original timeout.
		ownsRequest := func() bool {
			return a.publisher == job && a.bridgeSession == job.session &&
				a.Hello.Installation == r.Installation && job.pending == r.ID
		}
		d, err := writer.PlanPublish(ctx, p)
		// Confirmation is an agent decision. For live receipts, require a
		// second independent agent pass over the same read-only evidence before
		// accepting it. No browser-side equality check decides the result.
		if err == nil && p.DoubleCheck && p.Phase != "" && d.Action == "confirm" {
			second, secondErr := writer.PlanPublish(ctx, p)
			if secondErr != nil || second.Action != "confirm" || second.Target != d.Target {
				d = editor.PublishDecision{Action: "stop", Target: 0}
				if secondErr != nil {
					err = secondErr
				}
			}
		}
		a.mu.Lock()
		if !ownsRequest() {
			a.mu.Unlock()
			return
		}
		// A wording concern gets a real re-read on the next browser step,
		// separate from the optional X context inspection. Only the next
		// agent decision on that new observation can authorize submission.
		var draftConcern string
		if read, ok := d.FreshDraftRead(p); ok && err == nil && ctx.Err() == nil && a.publishCurrent(job) {
			draftConcern = d.StopDetail()
			job.draftReadUsed = true
			a.trace(job.site, tool, job.surface(), "Reading the draft again", "info", stepDetail(p.Step, d.StopDetail()))
			d = read
		} else if view, ok := d.SecondLook(p); ok && err == nil && !job.secondLookUsed && !p.Rechecking &&
			ctx.Err() == nil && a.publishCurrent(job) {
			job.secondLookUsed = true
			detail := d.StopDetail()
			if detail == "" {
				detail = "No stop reason supplied"
			}
			a.trace(job.site, tool, job.surface(), "Looking for more context", "info", stepDetail(p.Step, detail))
			a.navigator.progress.status = "Checking available read-only actions"
			a.changed()
			a.mu.Unlock()
			next, nextErr := writer.PlanPublish(ctx, view)
			a.mu.Lock()
			if !ownsRequest() {
				a.mu.Unlock()
				return
			}
			// A failed second look keeps the original explanation. A new
			// choice must bind to the smaller set AND the original observation.
			if nextErr == nil && next.Validate(view) == nil && (next.Action != "stop" || next.StopDetail() != "") {
				d = next
			}
		}
		job.pending = ""
		reason := ""
		switch {
		case !a.publishCurrent(job):
			// Keep the durable guard in place, but surface the exact binding that
			// invalidated the step. This makes a live failure actionable and avoids
			// sending a second browser action under a stale approval.
			reason = "The approved action or publishing session changed. " + a.publishCurrentReason(job)
			a.trace(job.site, tool, job.surface(), "Session check failed", "blocked", a.publishCurrentReason(job))
		case job.receiptOnly(local) && d.Action == "proceed":
			reason = "Only receipt verification is available for this delivery."
		case ctx.Err() != nil:
			reason = "The agent timed out."
		case err != nil || d.Validate(p) != nil:
			reason = "The OpenAI writer could not decide the next step."
			if local {
				reason = "The on-device model could not decide the next step."
			}
		}
		a.finishDraftCheck(job, p, d, reason, draftConcern)
		if reason != "" || d.Action == "stop" {
			if job.phase == "" && job.connectChosen && a.publishCurrent(job) {
				// No more composer actions. The first click might have sent.
				job.phase, job.step = "verify", 0
			} else {
				job.cancel()
			}
		} else {
			switch d.Action {
			case "connect":
				// This control can send immediately or open a confirmation.
				// Never choose it a second time in the same delivery.
				job.connectChosen, job.baseline = true, p.Evidence
			case "submit":
				job.phase, job.step, job.baseline = "verify", 0, p.Evidence
			case "proceed":
				job.phase, job.step = "", 0
			case "confirm":
				result, ok := job.candidate(p, d.Target)
				if !ok {
					reason = "The published reference changed."
					job.cancel()
				} else {
					job.verifiedURL, job.verifiedReceipt = result.URL, result.Receipt
				}
			}
		}
		if detail := d.StopDetail(); reason == "" && detail != "" {
			a.trace(job.site, tool, job.surface(), "Stopped before submission", "blocked", stepDetail(p.Step, detail))
			reason = fmt.Sprintf("Stopped before submission at step %d. %s", p.Step, detail)
		} else {
			a.logDecision(job.site, tool, job.surface(), p.Step, d.Action, reason)
		}
		a.navigator.progress = navProgress{publishing: true, site: p.Site, step: p.Step, status: publishStatus(d.Action)}
		if d.Action == "inspect" && job.surface() != "Composer" {
			a.navigator.progress.status = "Checking the reply target"
		}
		if job.format == "connect" || job.format == "follow" {
			switch d.Action {
			case "submit", "inspect":
				a.navigator.progress.status = "Checking profile status"
			case "open", "wait", "scroll":
				a.navigator.progress.status = "Inspecting profile controls"
			case "confirm":
				a.navigator.progress.status = "Profile status confirmed"
			}
		}
		if p.Phase != "" {
			switch d.Action {
			case "wait":
				a.navigator.progress.status = "Waiting for evidence"
			case "open", "scroll":
				a.navigator.progress.status = "Looking for the publication"
			case "stop":
				a.navigator.progress.status = "Delivery unconfirmed"
			}
		}
		if reason != "" {
			a.navigator.progress.status = reason
		}
		a.changed()
		a.mu.Unlock()
		_ = link.Send(publishResponse(r.ID, r.Installation, req.Job, d, reason))
	}()
}
