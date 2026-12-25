package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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
		if !profileRE.MatchString(r.Account) {
			r.Account = ""
		}
		if normalizeXProfile(r.XAccount) != r.XAccount {
			r.XAccount = ""
		}
		changed := a.observeTabs(&r)
		if changed || a.Hello.RedditReader != r.RedditReader || a.Hello.Account != r.Account || a.Hello.XAccount != r.XAccount || a.Hello.Installation != r.Installation || a.Hello.Version != r.Version {
			r.Previews = nil
			r.Items = nil
			r.Reddit = nil
			a.Hello = r
			cfg := a.st.Settings
			// Closing the X tab just suspends dispatch. A positive identity
			// change invalidates prior approvals, even after switching back.
			if a.st.Live && cfg.XAccount != "" && (r.XAccount != "" && r.XAccount != cfg.XAccount ||
				r.Installation != "" && r.Installation != cfg.XInstallation) {
				for _, c := range a.st.Real.Cards {
					if c.Network == "x" && c.queued() {
						err := a.mutate(func(_ *State, b *Board) error {
							expireApprovals(b, a.now(), "x")
							return nil
						})
						if err != nil {
							a.st.Paused = true
							expireApprovals(&a.st.Real, a.now(), "x")
							a.emit("notice", "X account changed. Saving approvals failed. Delivery paused.")
							a.changed()
						}
						return
					}
				}
			}
			a.changed()
		}
	case "result":
		if ch := a.awaiting[r.ID]; ch != nil {
			if job := a.publisher; job != nil && job.id == r.ID {
				if r.Status == "confirmed" && (job.verifiedURL == "" || r.URL != job.verifiedURL || r.Receipt != job.verifiedReceipt || !a.publishCurrent(job)) {
					r.Status, r.Reason, r.URL, r.Receipt = "unknown", "The verification agent could not establish a matching published result.", "", ""
				} else if r.Status == "confirmed" && a.Hello.Version == bridge.TabVersion && job.site == "linkedin" && job.format == "comment" && commentParent(r.Receipt) != job.brief.Destination {
					// The parent URL alone cannot establish that a new comment exists.
					r.Status, r.Reason, r.URL, r.Receipt = "unknown", "LinkedIn did not return a verified new comment on the approved post.", "", ""
				}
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

// LinkedIn and X share one transport but never borrow the other's observed
// identity, paired installation or permission to send. The caller holds mu.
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
	if c == nil || c.ID == "" || c.ApprovedHash == "" || c.Approved <= 0 || !a.st.Live || a.st.Paused {
		return false
	}
	now := a.now()
	v := a.st.Real.card(c.ID)
	if v == nil || v.Expires <= now.UnixMilli() || v.Day != day(now) || v.ApprovedHash != c.ApprovedHash || v.hash() != c.ApprovedHash {
		return false
	}
	if link {
		// The parent already consumed its mention cooldown. Rechecking the
		// mention as a new post would reject its own approved follow-up.
		cfg := a.st.Settings
		paired := c.Network == "" && a.paired() && cfg.Write && cfg.Account == c.Account ||
			c.Network == "x" && a.xPaired() && cfg.XWrite && cfg.XAccount == c.Account
		return paired && a.publisherReady() == nil && v.Status == "linking" && v.Kind == "post" &&
			v.Permalink != "" && c.Permalink == v.Permalink && slices.Equal(c.ThreadReceipts, v.ThreadReceipts) && a.st.Real.guardPackage(*v, now) == nil
	}
	return v.Status == "sending" && a.allowed(*v) == nil
}

func (a *Engine) exchange(ctx context.Context, cmd Object, pic []byte, expires int64) (Reply, error) {
	return a.exchangeCard(ctx, cmd, pic, expires, nil, false)
}

// Agentic publication keeps the browser exchange open while the independent
// receipt verifier searches the signed-in account. The legacy transport path
// retains its shorter bound. Semantic acceptance belongs to the publishing
// agent and its second pass over fresh evidence.
func exchangeDeadline(now time.Time, expires int64, cmd Object) int64 {
	window := 2 * time.Minute
	// exchangeDeadline is called before exchangeCard annotates an execute
	// command with agentic=true. Recognize the publication command at the
	// boundary so receipt verification receives the longer agent window.
	kind, _ := cmd["kind"].(string)
	if agentic, _ := cmd["agentic"].(bool); agentic || cmd["type"] == "execute" && publishKind(kind) {
		window = 5 * time.Minute
	}
	return min(expires, now.Add(window).UnixMilli())
}

func (a *Engine) exchangeCard(ctx context.Context, cmd Object, pic []byte, expires int64, c *Card, link bool) (Reply, error) {
	if cmd["type"] == "execute" && (c == nil || c.hash() != c.ApprovedHash || c.Account != cmd["account"]) {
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
	agentic := cmd["type"] == "execute" && publishKind(kind)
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
	if agentic {
		cmd["agentic"], cmd["approved"], cmd["judgment"] = true, c.Approved, true
		if writer != writerIdentity(a.st.Settings) || !a.startPublisher(ctx, key, *c, cmd, link, expires) {
			a.mu.Unlock()
			return Reply{}, errBrowserApproval
		}
		if c.ReceiptChecks > 0 && c.Status == "retrying" && c.RetryFrom == "unknown" && (link || a.publisher.phase != "reconcile" || !a.publisher.receiptOnly(a.localBrowser())) {
			a.mu.Unlock()
			return Reply{}, errBrowserApproval
		}
		if a.publisher.phase == "reconcile" {
			cmd["reconcile"] = true
			if a.publisher.receiptOnly(a.localBrowser()) {
				cmd["verifyOnly"] = true
			}
		}
		// Only the specific X reply that previously stopped may reuse its
		// exact editor draft. Later entries have a different receipt chain.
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
		if r.Account != account || r.ID != key {
			return Reply{}, errors.New("The connection or acting identity changed.")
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
		if profile != "" {
			return errors.New("The owner read always uses the paired LinkedIn account.")
		}
		return a.captureOwner(ctx)
	}
	return a.readLinkedIn(ctx, source, profile, nil)
}

func (a *Engine) readLinkedIn(ctx context.Context, source, profile string, pin *ownerPair) (resultErr error) {
	a.mu.Lock()
	if pin != nil && !a.sameOwner(*pin) {
		a.mu.Unlock()
		return ErrStale
	}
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
		ok := watch
		if watch {
			last = now.Add(-6 * 24 * time.Hour).UnixMilli()
		}
		for _, p := range b.People {
			if p.Star && !p.Muted && p.Profile == profile && profileRE.MatchString(profile) {
				ok = true
				last = p.Checked
			}
		}
		if !ok {
			a.mu.Unlock()
			return errors.New("Star a verified profile first.")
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
		return fmt.Errorf("LinkedIn check stopped. %s", clip(r.Reason, 170))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if source == "profile" {
		ok := a.allowFeedWatch(ctx, "linkedin", profile)
		for _, p := range a.st.Real.People {
			if p.Profile == profile && p.Star && !p.Muted {
				ok = true
			}
		}
		if !ok {
			return ErrStale
		}
	}
	if cfg.Account != a.st.Settings.Account || cfg.Installation != a.st.Settings.Installation || !a.st.Live || pin != nil && !a.sameOwner(*pin) {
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
			if o.Kind == "post" && o.Public && o.Profile == profile {
				public = append(public, o)
			}
		}
		r.Items = public
	}
	err = a.mutate(func(s *State, b *Board) error {
		if len(r.Previews) > 0 {
			continuation := r.Scan != nil && trace.resumed && r.Scan.Lane == req.Lane && r.Scan.Stop == "continued window reached"
			window := (r.Scan.reachedWindow(req, "linkedin") || continuation) && r.Scan.Unlinked <= 1000000 && min(40, r.Scan.Unlinked) == len(r.Previews)
			if req.Lane == "" || source != "feed" || r.Status != "ok" || s.Paused || r.Scan == nil || (!r.Scan.Partial && !window) || !a.paired() {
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
			// Chrome reports first-degree relationships in feed metadata.
			// Keep that signal when dropping the media and page details.
			if o.Kind == "post" && o.Public && o.Degree == 0 && o.Details != nil && o.Details.Connected && verifiedMemberURL(o.Profile) && postRE.MatchString(o.URL) {
				o.Degree = 1
			}
			o.Details = nil
			if o.ID == "" || strings.HasPrefix(o.ID, "x:") || o.Author == "" || o.Text == "" || !strings.HasPrefix(o.URL, li) || len(o.Text) > 20000 {
				continue
			}
			if o.Kind == "owner" || o.Kind == "own" && (o.Profile != cfg.Account || !postRE.MatchString(o.URL)) {
				continue
			}
			if source == "own" {
				switch o.Kind {
				case "own", "reshare":
					if o.Profile != cfg.Account || !postRE.MatchString(o.URL) {
						continue
					}
				case "comment":
					if commentParent(o.URL) == "" {
						continue
					}
				default:
					continue
				}
				if i, ok := known[o.ID]; ok && b.Items[i].URL != o.URL {
					continue
				}
				// The feed can have observed this post first. Collect a writing
				// sample even when the observation itself is already up to date.
				if o.Kind == "own" && !strings.Contains(b.Samples, o.Text) && strings.TrimSpace(o.Text) != "" {
					b.Samples = clip(o.Text+"\n\n"+b.Samples, 48000)
				}
			}
			// A post edit or change in visibility supersedes the older evidence.
			if i, ok := known[o.ID]; ok {
				old := b.Items[i]
				o.Seen = old.Seen
				if old.Text == o.Text && old.Profile == o.Profile && old.Author == o.Author && old.Public == o.Public && old.Kind == o.Kind {
					if o.Date == "" {
						o.Date = old.Date
					}
					if o.Degree == 0 && o.URL == old.URL && o.Kind == "post" && old.Degree == 1 {
						o.Degree = 1
					}
					if o.Kind == "own" {
						o.Seen = now.UnixMilli()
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
			if o.Profile != "" && profileRE.MatchString(o.Profile) && o.Profile != cfg.Account {
				p := b.person(clip(o.Author, 140), "", o.Profile)
				if p.Note == "" && o.Kind != "notification" {
					p.Note = clip(o.Text, 140)
				}
			}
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
		if source == "own" {
			for _, o := range b.Items {
				if o.Kind == "comment" && o.Profile != cfg.Account {
					fresh = append(fresh, o)
				}
			}
		}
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
				for _, item := range r.Items {
					if item.Kind == "own" && item.Profile == cfg.Account && postRE.MatchString(item.URL) && strings.TrimSpace(authorWords(item.Text)) != "" {
						b.LinkedInRun.FreshPosts = true
						break
					}
				}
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
	cmd := Object{"type": "execute", "account": c.Account, "kind": kind, "url": u, "body": body, "author": author, "targetText": target}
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
	if r.Status == "confirmed" && isSocial(kind) {
		if r.URL != u || kind == "connect" && r.Receipt != "" {
			return "unknown", "The receipt pointed to a different destination. Inspect the original before acting.", ""
		}
		if kind == "reply" {
			if commentParent(r.Receipt) != u || sameCommentURL(r.Receipt, c.URL) {
				return "unknown", "The new reply could not be verified.", ""
			}
			return "confirmed", "Verified reply on the approved comment.", r.Receipt
		}
		if kind == "connect" {
			return "confirmed", "Verified a pending invitation on the LinkedIn profile.", u
		}
		return "confirmed", "Verified on the approved LinkedIn target.", u
	}
	if r.Status == "confirmed" && postRE.MatchString(r.URL) && (kind == "post" || r.URL == u) {
		if kind == "comment" && r.Receipt != "" {
			if commentParent(r.Receipt) != u {
				return "unknown", "The new comment points to a different LinkedIn post. Check the original conversation.", ""
			}
			return "confirmed", "Verified comment on the approved LinkedIn post.", r.Receipt
		}
		return "confirmed", "Verified on LinkedIn", r.URL
	}
	if r.Status == "error" {
		return "failed", clip(r.Reason, 240), ""
	}
	return "unknown", deliveryUnconfirmed(r.Reason), ""
}
