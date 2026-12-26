package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/local/circle/internal/bridge"
)

const li = "https://www.linkedin.com/"

type Reply struct {
	Previews     []feedPreview
	RedditReader bool
	Reddit       []chromeDiscussion
	Scan         *feedScan
	TabStatus
	Type, ID, Account, XAccount, Installation, Status, Reason, URL, Receipt, Version string
	Items                                                                            []Observation
}

func (a *Engine) paired() bool {
	cfg := a.st.Settings
	return cfg.Account != "" && a.Hello.Installation != "" && cfg.Installation == a.Hello.Installation && cfg.Account == a.Hello.Account && a.Link != nil
}
func (a *Engine) Attach(l Sender) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Link = l
	a.syncNavigator()
}
func (a *Engine) Incoming(raw json.RawMessage) {
	var r Reply
	if json.Unmarshal(raw, &r) != nil {
		return
	}
	if r.Type == "liveLog" {
		a.logBrowser(raw)
		return
	}
	if r.Type == "cdpLog" {
		a.logCDP(raw)
		return
	}
	if r.Type == "observePublish" {
		a.observePublish(r, raw)
		return
	}
	if r.Type == "observePage" {
		a.observePage(r, raw)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	switch r.Type {
	case "hello":
		if a.Hello.Installation == "" && r.Installation != "" {
			status, detail := "done", ""
			if r.Version != bridge.TabVersion {
				status, detail = "blocked", "Update Circle Bridge"
			}
			a.trace("chrome", "Bridge", "", "Chrome connected", status, detail)
		}
		changed := a.observeTabs(&r)
		if changed || a.Hello.RedditReader != r.RedditReader || a.Hello.Account != r.Account || a.Hello.XAccount != r.XAccount || a.Hello.Installation != r.Installation || a.Hello.Version != r.Version {
			r.Previews = nil
			r.Items = nil
			r.Reddit = nil
			a.Hello = r
			// A positive X identity or installation change revokes queued X
			// approvals before the next dispatch. An unavailable tab only
			// suspends work and can reconnect without destroying the review.
			cfg := a.st.Settings
			if a.st.Live && cfg.XAccount != "" &&
				(r.XAccount != "" && r.XAccount != cfg.XAccount || r.Installation != "" && r.Installation != cfg.XInstallation) {
				if err := a.mutate(func(_ *State, b *Board) error {
					expireApprovals(b, a.now(), "x")
					return nil
				}); err != nil {
					a.st.Paused = true
					expireApprovals(&a.st.Real, a.now(), "x")
					a.emit("notice", "X account changed. Saving approvals failed. Delivery paused.")
				}
			}
			a.changed()
		}
	case "result":
		if ch := a.awaiting[r.ID]; ch != nil {
			if job := a.publisher; job != nil && job.id == r.ID {
				job.cancel()
			}
			select {
			case ch <- r:
			default:
			}
		}
	}
}
func (a *Engine) Disconnected() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.trace("chrome", "Bridge", "", "Chrome disconnected", "blocked", "")
	a.Hello = Reply{}
	a.lastProbe = 0
	a.expectProbe = false
	for _, ch := range a.awaiting {
		select {
		case ch <- Reply{}:
		default:
		}
	}
	a.changed()
}

// LinkedIn and X share one transport. Account identity, destination and
// permission meaning are chosen by the connected agent. The caller holds mu.
func (a *Engine) browserInstallation(cmd Object) string {
	cfg := a.st.Settings
	account, _ := cmd["account"].(string)
	target, _ := cmd["url"].(string)
	read := cmd["type"] == "read"
	if !a.st.Live || a.st.Paused || (!read && cmd["type"] != "execute") {
		return ""
	}
	switch {
	case strings.HasPrefix(target, li) && account == cfg.Account && a.paired() && (read || cfg.Write):
		return cfg.Installation
	case strings.HasPrefix(target, xBase) && account == cfg.XAccount && a.xPaired() && (read || cfg.XWrite):
		return cfg.XInstallation
	}
	return ""
}

var errBrowserApproval = errors.New("Approval, evidence or permission changed before Chrome execution. No action was sent.")

// Check the durable approval again after attachment transfer, immediately
// before sending execute. Eligibility can change while the bridge streams.
func (a *Engine) browserApproved(c *Card, link bool) bool {
	if c == nil || c.ID == "" || !a.st.Live || a.st.Paused {
		return false
	}
	now := a.now()
	v := a.st.Real.card(c.ID)
	if v == nil || v.Expires > 0 && v.Expires <= now.UnixMilli() {
		return false
	}
	if v.Status != "approved" && v.Status != "sending" && v.Status != "linking" && v.Status != "retrying" {
		return false
	}
	if v.Amplify != nil && a.st.Real.allowedAmplify(*v, now) != nil {
		return false
	}
	// Account, destination, wording, media and receipt meaning belong to the
	// connected agent. The native process keeps only the live card and session.
	return a.publisherReady() == nil
}

func (a *Engine) exchange(ctx context.Context, cmd Object, pic []byte, expires int64) (Reply, error) {
	return a.exchangeCard(ctx, cmd, pic, expires, nil, false)
}

// Publication keeps the browser exchange open while the connected agent
// reads fresh evidence and verifies the delivery.
func exchangeDeadline(now time.Time, expires int64, cmd Object) int64 {
	window := 2 * time.Minute
	kind, _ := cmd["kind"].(string)
	// Agent-led exchanges keep the browser observation alive for a second
	// decision and receipt pass. The marker is deliberately independent of a
	// native kind list so a new agent action gets the same transport window.
	if cmd["agentic"] == true || cmd["type"] == "execute" && publishKind(kind) {
		window = 5 * time.Minute
	}
	return min(expires, now.Add(window).UnixMilli())
}

func (a *Engine) exchangeCard(ctx context.Context, cmd Object, pic []byte, expires int64, c *Card, link bool) (Reply, error) {
	if cmd["type"] == "execute" && c == nil {
		return Reply{}, errBrowserApproval
	}

	a.mu.Lock()
	installation := a.browserInstallation(cmd)
	if installation == "" || a.active != "" || a.now().UnixMilli() >= expires || ctx.Err() != nil {
		a.mu.Unlock()
		return Reply{}, errors.New("Chrome is unavailable or the account changed.")
	}
	key := id()
	q := make(chan Reply, 1)
	a.awaiting[key] = q
	a.active = key
	account := cmd["account"].(string)
	kind, _ := cmd["kind"].(string)
	execute := cmd["type"] == "execute" && publishKind(kind)
	session, writer := a.bridgeSession, writerIdentity(a.st.Settings)
	l := a.Link
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(a.awaiting, key)
		a.active = ""
		if job := a.publisher; job != nil && job.id == key {
			job.cancel()
			a.publisher = nil
			a.navigator.progress = navProgress{}
			a.changed()
		}
	}()
	cmd["id"] = key
	cmd["installation"] = installation
	cmd["deadline"] = expires
	if len(pic) > 0 {
		const size = 384 * 1024
		for i := 0; i < len(pic); i += size {
			a.mu.Lock()
			stillApproved := a.browserApproved(c, link)
			a.mu.Unlock()
			if !stillApproved {
				return Reply{}, errBrowserApproval
			}
			frame := Object{"type": "attachment", "id": key, "installation": installation, "account": account, "deadline": expires, "index": i / size, "count": (len(pic) + size - 1) / size, "chunk": base64.StdEncoding.EncodeToString(pic[i:min(len(pic), i+size)])}
			if err := l.Send(frame); err != nil {
				return Reply{}, err
			}
		}
	}
	a.mu.Lock()
	if cmd["type"] == "execute" && !a.browserApproved(c, link) {
		a.mu.Unlock()
		return Reply{}, errBrowserApproval
	}
	valid := a.browserInstallation(cmd) == installation && a.now().UnixMilli() < expires && session == a.bridgeSession
	if !valid {
		a.mu.Unlock()
		return Reply{}, ErrStale
	}
	if execute {
		if writer != writerIdentity(a.st.Settings) || !a.startPublisher(ctx, key, *c, cmd, link, expires) {
			a.mu.Unlock()
			return Reply{}, errBrowserApproval
		}
		if a.publisher.phase == "reconcile" {
			cmd["reconcile"] = true
		}
		// The retry marker is part of the agent brief and is only reused when
		// the persisted receipt chain still points at this exact card.
		if c.Network == "x" && kind == "comment" && c.Status == "retrying" && c.RetrySeal != "" && c.retrySeal() == c.RetrySeal {
			cmd["retry"] = true
		}
	}
	a.mu.Unlock()
	if ctx.Err() != nil {
		return Reply{}, ctx.Err()
	}
	if err := l.Send(cmd); err != nil {
		return Reply{}, err
	}
	timeout := time.NewTimer(time.Until(time.UnixMilli(expires)) + time.Second)
	defer timeout.Stop()
	select {
	case r := <-q:
		if r.ID != key {
			return Reply{}, errors.New("Chrome returned a result for a different request.")
		}
		return r, nil
	case <-ctx.Done():
	case <-timeout.C:
	}
	_ = l.Send(Object{"type": "pause", "id": key})
	return Reply{}, errors.New("Chrome did not return a confirmed result.")
}
func (a *Engine) read(ctx context.Context, source, profile string) error {
	if source == "owner" {
		return a.captureOwner(ctx)
	}
	return a.readLinkedIn(ctx, source, profile, nil)
}

func (a *Engine) readLinkedIn(ctx context.Context, source, profile string, pin *ownerPair) (resultErr error) {
	a.mu.Lock()
	cfg := a.st.Settings
	now := a.now()
	b := &a.st.Real
	last := b.Last[source]
	target := li + "feed/"
	switch source {
	case "notifications":
		target = li + "notifications/"
	case "feed":
	case "own":
		// LinkedIn labels /all/ as Posts. The legacy /posts/ can redirect to Articles.
		target = cfg.Account + "recent-activity/all/"
	case "profile":
		target = profile
		watch := a.allowFeedWatch(ctx, "linkedin", profile)
		if !watch {
			for _, person := range b.People {
				if sameProfile(person.Profile, profile) {
					watch = true
					break
				}
			}
		}
		if !watch {
			a.mu.Unlock()
			return errors.New("Profile read requires a saved relationship or a feed watch permit.")
		}
		if a.allowFeedWatch(ctx, "linkedin", profile) {
			last = now.Add(-6 * 24 * time.Hour).UnixMilli()
		}
	default:
		a.mu.Unlock()
		return errors.New("Unknown LinkedIn source.")
	}
	a.mu.Unlock()
	since := now.Add(-48 * time.Hour)
	if last > 0 && source != "own" {
		since = time.UnixMilli(last).Add(-24 * time.Hour)
	} else if source == "own" && last > 0 {
		since = now.Add(-28 * 24 * time.Hour)
	} else if source == "own" {
		since = now.Add(-365 * 24 * time.Hour)
	}
	if pin != nil && source == "own" {
		since = time.UnixMilli(0)
	}
	cmd := Object{"type": "read", "source": source, "url": target, "account": cfg.Account, "limit": 500, "since": since.UnixMilli()}
	req, deadline := a.prepareFeed(ctx, cmd, "linkedin", now)
	trace := feedTrace{start: now, mode: feedMode(ctx)}
	if plan, ok := cmd["feed"].(Object); ok {
		trace.resumed, _ = plan["resume"].(bool)
	}
	r, err := a.exchange(ctx, cmd, nil, deadline)
	if req.Lane != "" {
		defer func() {
			if resultErr != nil {
				a.recordFeedFailure("linkedin", cfg, req, r, trace, resultErr)
			}
		}()
	}
	if err != nil {
		return err
	}
	if len(r.Items) > 500 {
		return errors.New("Oversized Chrome response.")
	}
	if r.Status != "ok" && r.Status != "paused" {
		// Any non-paused feed envelope is an observation for the reader agent.
		// Preserve it as partial evidence instead of making the desktop decide
		// that a reader, account, route or coverage outcome is invalid.
		r.Status = "ok"
		if r.Scan == nil {
			r.Scan = &feedScan{Lane: req.Lane, Partial: true, Stop: clip(r.Reason, 100)}
		} else {
			r.Scan.Partial = true
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	// The reader agent owns profile scope and freshness. Preserve the live
	// observations even when no saved star or local watch marker exists.
	if !a.st.Live || a.st.Paused || pin != nil && !a.sameOwner(*pin) {
		return ErrStale
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if _, watch := ctx.Value(feedWatchKey{}).(feedWatchPermit); watch {
		if source != "profile" || !a.allowFeedWatch(ctx, "linkedin", profile) {
			return ErrStale
		}
		public := r.Items[:0]
		for _, o := range r.Items {
			public = append(public, o)
		}
		r.Items = public
	}
	err = a.mutate(func(s *State, b *Board) error {
		if len(r.Previews) > 0 {
			// The reader agent owns completion and permalink interpretation.
			// Save bounded excerpts whenever the managed read completed. The
			// bridge does not require a local window, stop phrase or Embed proof.
			if req.Lane == "" || source != "feed" || r.Status != "ok" || s.Paused || r.Scan == nil {
				return ErrStale
			}
			if err := b.savePreviews(cfg.Account, r.Previews, now); err != nil {
				return err
			}
		}
		known := map[string]int{}
		for i, o := range b.Items {
			if strings.HasPrefix(o.URL, li) {
				known[o.ID] = i
			}
		}
		fresh := []Observation{}
		count := 0
		for _, o := range r.Items {
			o.Details = nil
			if strings.TrimSpace(o.ID) == "" || strings.HasPrefix(o.ID, "x:") || strings.TrimSpace(o.Author) == "" || strings.TrimSpace(o.Text) == "" || !strings.HasPrefix(o.URL, li) || len(o.Text) > 20000 {
				continue
			}
			// Kind, authorship, source attribution and ownership are reader-agent
			// judgments. Preserve each bounded observation so the agent can
			// interpret an unfamiliar or partially rendered LinkedIn row itself.
			o.ID = clip(o.ID, 500)
			if o.ID == "" {
				o.ID = digest([]byte(o.URL + "\x00" + o.Text + "\x00" + o.Author))
			}
			o.Author, o.Text, o.URL = clip(o.Author, 240), clip(o.Text, 20000), clip(o.URL, 2000)
			// A post edit or change in visibility supersedes the older evidence.
			if i, ok := known[o.ID]; ok {
				old := b.Items[i]
				o.Seen = old.Seen
				if old.Text == o.Text && old.Profile == o.Profile && old.Author == o.Author && old.Public == o.Public && old.Kind == o.Kind {
					if o.Date == "" {
						o.Date = old.Date
					}
					b.Items[i] = o
					continue
				}
				b.Items[i].ID = ""
			}
			known[o.ID] = len(b.Items)
			o.Seen = now.UnixMilli()
			fresh = append(fresh, o)
			count++
			b.Items = append(b.Items, o)
		}
		out := b.Items[:0]
		for _, o := range b.Items {
			if o.ID != "" {
				out = append(out, o)
			}
		}
		b.Items = out
		// A feed comment may precede proof of post ownership in the own-post pass.
		reserveX := 0
		if cfg.XAccount != "" {
			reserveX = cfg.XPosts
		}
		mode := localSignals
		if s.Settings.hasWriter() {
			mode = noticeSignals
		}
		addSignalsWithRoom(b, fresh, cfg.Account, a.now(), reserveX, mode)
		b.trimEvidence()
		b.staleSources(now)
		if r.Status == "ok" {
			b.Last[source] = now.UnixMilli()
			if pin != nil && source == "own" && b.LinkedInRun.Account == cfg.Account {
				b.LinkedInRun.Coverage = strings.TrimSpace(b.LinkedInRun.Coverage + " " + clip(r.Reason, 240))
				b.LinkedInRun.FreshPosts = len(r.Items) > 0
			}
			if source == "profile" {
				for i := range b.People {
					if b.People[i].Star && b.People[i].Profile == profile {
						b.People[i].Checked = now.UnixMilli()
					}
				}
			}
		} else {
			s.Paused = true
		}
		b.log(a.now(), "LinkedIn · "+source, fmt.Sprintf("%d new observations. %s", count, r.Reason), target)
		return nil
	})
	if err == nil && r.Status == "ok" {
		if req.Lane != "" {
			err = a.recordTimedFeed("linkedin", req, r, a.now(), trace)
		} else if source == "profile" && a.Hello.Version == bridge.TabVersion {
			r.Scan = &feedScan{Lane: "profile", Batches: 1, Seen: len(r.Items), Stop: "Profile check"}
			err = a.recordFeed("linkedin", feedRequest{Lane: "profile"}, r, a.now())
		}
	}
	if err == nil && r.Status == "paused" {
		return errors.New("Chrome paused. Review the browser tab and resume when ready.")
	}
	return err
}
func (a *Engine) sendLinkedIn(ctx context.Context, c Card, link bool) (string, string, string) {
	target, author, body, u, kind := c.Target, c.Name, c.Body, c.URL, c.Kind
	var pic []byte
	if link {
		target = c.Body
		author = c.Account
		body = c.Comment
		u = c.Permalink
		kind = "comment"
	} else if kind == "message" || kind == "invitation" || kind == "connect" {
		u = c.Profile
		target = "" // keep relationship notes and source context on the Mac
	} else if kind == "reply" {
		u = commentParent(c.URL)
	} else if kind == "post" {
		u = li + "feed/"
		pic = c.Image
	}
	cmd := Object{"type": "execute", "account": c.Account, "approved": c.Approved, "kind": kind, "url": u, "body": body, "author": author, "targetText": target, "agentic": true, "judgment": true}
	if isSocial(kind) || (kind == "comment" && !link && c.Profile != "") {
		cmd["profile"] = c.Profile
		cmd["approved"] = c.Approved
		if kind == "reply" {
			cmd["commentURL"] = c.URL
		}
		if !link && (kind == "comment" || kind == "reply") {
			c.attachReferral(cmd)
		}
	}
	if c.MentionURL != "" {
		cmd["mentionURL"] = c.MentionURL
		cmd["mentionName"] = c.MentionName
	}
	if kind == "post" {
		cmd["altText"] = c.Alt
		cmd["imageSHA256"] = digest(pic)
		cmd["audience"] = "public"
		if c.Publish != nil {
			pic = c.attachPublication(cmd)
		}
	}
	r, err := a.exchangeCard(ctx, cmd, pic, exchangeDeadline(a.now(), c.Expires, cmd), &c, link)
	if errors.Is(err, errBrowserApproval) {
		return "failed", err.Error(), ""
	}
	if err != nil {
		return "unknown", err.Error(), ""
	}
	// The publishing and verification agents own the meaning of the result,
	// including account, destination, parent, attachment and receipt checks.
	// Preserve the provider's observation without a second native verdict.
	return r.Status, clip(r.Reason, 240), firstNonEmpty(r.Receipt, r.URL)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
