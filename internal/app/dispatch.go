package app

import (
	"context"
	"errors"
	"fmt"
	"github.com/local/circle/internal/editor"
	"strings"
	"time"
)

func (a *Engine) Tick() {
	a.mu.Lock()
	defer a.mu.Unlock()
	// In a hosted workspace the scheduler may run for days before the
	// first desktop state request. Either path can start the same restore.
	a.restoreLargeFeed()
	a.prune()
	a.kickGiphy()
	a.scheduleBackup()
	a.tickOvernight()
	a.syncTelegram()
	a.kickFeed()
	if !a.st.Live || a.st.Paused || a.busy["networkGrowth"] || a.busy["feedScan"] || a.busy["captureOwner"] || a.busy["monitor"] || a.busy["send"] || a.busy["read"] || a.busy["readX"] || a.busy["gmail"] || a.busy["connect"] {
		a.traceBusyDelivery()
		return
	}
	now := a.now()
	for _, c := range a.st.Real.Cards {
		if !c.queued() || c.At > now.UnixMilli() {
			continue
		}
		// Approval text, target identity and receipt meaning belong to the
		// delivery agent. The scheduler only expires a reservation by time or
		// by an explicit day boundary. It never re-verifies the card locally.
		if day(now) != c.Day || c.Expires <= now.UnixMilli() {
			_ = a.mutate(func(s *State, b *Board) error {
				x := b.card(c.ID)
				if x.Status == "retrying" {
					x.cancelRetry()
					b.log(now, "Retry expired", x.Title, x.Permalink)
					return nil
				}
				x.Status = "review"
				if x.Scout != nil && x.Scout.Growth {
					x.Scout.Automatic = false
				}
				x.At = 0
				x.Rev++
				x.ApprovedHash = ""
				b.log(now, "Approval expired", x.Title, "")
				return nil
			})
			return
		}
		if a.busy["daily"] || a.active != "" {
			why := "Browser in use"
			if a.busy["daily"] {
				why = "Preparing daily review"
			}
			a.traceWaiting(c, why)
			continue
		}
		var permission error
		if c.Status == "retrying" {
			permission = a.retryAllowed(c, now)
		} else {
			permission = a.allowed(c)
		}
		if permission != nil {
			a.traceWaiting(c, deliveryIssue(permission.Error()))
			continue
		}
		// The intent must be durable before contacting a provider.
		if err := a.mutate(func(s *State, b *Board) error {
			if c.Status == "retrying" && c.followup() {
				b.card(c.ID).Status = "linking"
				b.log(now, "Continuing verified post", c.Title, c.Permalink)
				return nil
			}
			b.card(c.ID).Status = "sending"
			if c.Status == "retrying" && c.RetryFrom == "unknown" && c.Kind == "post" && !c.followup() {
				b.log(now, "Checking post receipt", c.Title, "")
			} else {
				b.log(now, "Dispatch started", c.Title, "")
			}
			return nil
		}); err != nil {
			a.traceWaiting(c, "Storage unavailable")
			a.emit("notice", "Storage unavailable. Nothing was sent.")
			return
		}
		a.busy["send"] = true
		go a.deliver(c)
		return
	}
	if a.maintain(now) {
		return
	}
	cfg := a.st.Settings
	if a.scheduleProfile(now) {
		return
	}
	if cfg.Auto && now.Hour() >= 8 && len(a.busy) == 0 && day(time.UnixMilli(a.st.Real.Last["daily"])) != day(now) {
		_, _ = a.startJob("daily", Params{Live: true})
	} else if cfg.Auto && len(a.busy) == 0 && a.catchupDue(now) {
		_, _ = a.startJob("daily", Params{Live: true, Allow: true})
	} else if cfg.Auto && len(a.busy) == 0 && !a.deliveryNearLocked(now) && a.planningStageLocked(now) != "" {
		// Reuse the daily interlock without repeating reads, drafts or sends.
		a.busy["daily"] = true
		a.changed()
		go a.resumePlanning(now)
	} else if cfg.Auto && cfg.MonitorMinutes > 0 && now.Hour() >= 8 && now.Hour() < 21 && len(a.busy) == 0 && a.st.Live && !a.st.Paused && now.Sub(time.UnixMilli(max(a.st.Real.Last["daily"], a.st.Real.Last["monitor"], a.st.Real.Last["catchup"], a.st.Real.Last["x.catchup"]))) >= time.Duration(cfg.MonitorMinutes)*time.Minute {
		_, _ = a.startJob("monitor", Params{Live: true})
	} else if cfg.Auto && cfg.MonitorMinutes > 0 && len(a.busy) == 0 && !a.deliveryNearLocked(now) && a.dueXMeasurement(now) {
		if _, err := a.startJob("readX", Params{Live: true, Source: "own"}); err == nil {
			a.maintenance.lastImpact = now
		}
	} else if len(a.busy) == 0 && a.growthDue(now) {
		_, _ = a.startJob("networkGrowth", Params{Live: true, Auto: true})
	} else if cfg.Auto && len(a.busy) == 0 && !a.deliveryNearLocked(now) {
		if due, deep := a.feedDue(now); due {
			_, _ = a.startJob("feedScan", Params{Live: true, Allow: deep, Auto: true})
		} else {
			a.scheduleDiscussions(false)
		}
	}
}
func (a *Engine) deliver(c Card) {
	defer func() { a.mu.Lock(); defer a.mu.Unlock(); delete(a.busy, "send"); a.changed() }()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	status, msg, ref, sourceReceipt := "", "", "", ""
	send := a.sendLinkedIn
	if c.Network == "x" {
		send = a.sendX
	}
	resuming := c.Status == "retrying" && c.followup()
	if resuming {
		// The parent receipt was persisted in a previous attempt. Never
		// reopen its composer or record another mention for this action.
		ref = c.Permalink
	} else if c.Kind == "email" {
		status, msg, ref = a.sendEmail(ctx, c)
	} else if c.Network == "threads" {
		status, msg, ref = a.sendThreads(ctx, c)
	} else {
		status, msg, ref = send(ctx, c, false)
	}
	if status == "confirmed" && c.Kind == "post" && (c.Comment != "" || len(c.Thread) > 0) {
		a.mu.Lock()
		err := a.mutate(func(s *State, b *Board) error {
			v := b.card(c.ID)
			if v == nil || v.Status != "sending" {
				return ErrStale
			}
			markMention(b, c, a.now())
			v.Status = "linking"
			v.Permalink = ref
			b.log(a.now(), "Post published", v.Title, ref)
			return nil
		})
		ok := err == nil && !a.st.Paused && a.st.Live && a.publisherReady() == nil && a.now().UnixMilli() < c.Expires
		a.mu.Unlock()
		c.Permalink = ref
		if !ok {
			status = "partial"
			msg = "Post published. Follow-up held."
		} else {
			// A recovered original has never reached its first follow-up.
			// Keep its read-only retry separate from the new approved reply.
			if c.Status == "retrying" && c.RetryFrom == "unknown" {
				c.Status = "linking"
			}
			resuming = true
		}
	}
	if resuming {
		if len(c.Thread) > 0 {
			status, msg = a.sendThread(ctx, c)
		} else {
			status, msg, sourceReceipt = send(ctx, c, true)
			if status != "confirmed" {
				if status != "unknown" {
					status = "partial"
				}
				msg = "Post published. Check the link comment. " + msg
			}
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.mutate(func(s *State, b *Board) error {
		v := b.card(c.ID)
		if v == nil {
			return ErrStale
		}
		if status == "confirmed" && (c.Referral != nil || c.Kind == "post" && c.Comment == "" && len(c.Thread) == 0) {
			markMention(b, c, a.now())
		}
		// An unsuccessful inspection must not grant send authority to a later retry.
		if (c.Kind == "message" || c.Network == "x" || c.Network == "" && c.Kind == "post") && c.RetryFrom == "unknown" && status != "confirmed" && c.Status != "linking" {
			status = "unknown"
		}
		v.Status = status
		v.Permalink = ref
		if status == "confirmed" && sourceReceipt != "" && sourceReceipt != ref {
			v.SourceReceipt = sourceReceipt
			b.log(a.now(), "Source verified", v.Title, sourceReceipt)
		}
		v.Result = msg
		v.rememberDelivery()
		b.log(a.now(), v.Title+" · "+status, msg, ref)
		return nil
	}); err != nil {
		a.trace(deliverySite(c), "Delivery", "", "Result could not be saved", "unknown", "Check the destination before retrying")
		a.emit("notice", "Could not log the result. Check the provider. Circle will not retry.")
	}
}
func (a *Engine) fetch(ctx context.Context) error {
	news, notes := editor.FetchNews(ctx, a.now())
	a.mu.Lock()
	news = mergeNews(news, a.st.Real.sourceStories(a.now()))
	news = mergeNews(news, a.overnightStories())
	a.mu.Unlock()
	if len(news) == 0 {
		return fmt.Errorf("No fresh stories found. %s", strings.Join(notes, " "))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mutate(func(s *State, b *Board) error {
		if !s.Live {
			return ErrStale
		}
		b.News = orderNews(news, b.publicTopics(a.now()), a.now())
		b.Last["news"] = a.now().UnixMilli()
		b.log(a.now(), "News refreshed", fmt.Sprintf("%d stories. %s", len(news), strings.Join(notes, " ")), "")
		return nil
	})
}
func (a *Engine) daily(ctx context.Context, catchup bool) error {
	a.mu.Lock()
	start := a.now()
	// Account and network suitability are decided by the connected agent from
	// the live browser observation. The scheduler only tracks availability.
	paired, xpaired := a.st.Live && !a.st.Paused, a.st.Live && !a.st.Paused
	if catchup {
		paired, xpaired = a.missedChecks(start)
	}
	if err := a.mutate(func(s *State, b *Board) error {
		if catchup {
			if paired {
				b.Last["catchup"] = start.UnixMilli()
				b.log(start, "Chrome reconnected", "Catching up on LinkedIn.", "")
			}
			if xpaired {
				b.Last["x.catchup"] = start.UnixMilli()
				b.log(start, "Chrome reconnected", "Catching up on X.", "")
			}
		} else {
			b.Last["daily"] = start.UnixMilli()
			if !xpaired && s.Settings.XAccount != "" {
				b.Last["x.waiting"] = start.UnixMilli()
			} else {
				delete(b.Last, "x.waiting")
			}
			if !paired && s.Settings.Account != "" {
				b.Last["waitingLinkedIn"] = start.UnixMilli()
			}
			if paired {
				delete(b.Last, "waitingLinkedIn")
			}
		}
		return nil
	}); err != nil {
		a.mu.Unlock()
		return err
	}
	cfg := a.st.Settings
	due, xdue := []string{}, []string{}
	xsources := []string{"feed", "notifications", "own"}
	for _, source := range []string{"following", "followers"} {
		if start.Sub(time.UnixMilli(a.st.Real.Last["x."+source])) >= 7*24*time.Hour {
			xsources = append(xsources, source)
		}
	}
	for _, p := range a.st.Real.People {
		if p.Star && !p.Muted && p.XProfile != "" && p.XProfile != cfg.XAccount && day(time.UnixMilli(p.XChecked).In(start.Location())) != day(start) {
			xdue = append(xdue, p.XProfile)
		}
		if p.Star && !p.Muted && p.Profile != "" && day(time.UnixMilli(p.Checked).In(start.Location())) != day(start) {
			due = append(due, p.Profile)
		}
	}
	a.mu.Unlock()
	var problems []string
	warn := func(err error) {
		if err != nil && !errors.Is(err, errReviewBudget) {
			problems = append(problems, err.Error())
		}
	}
	if !catchup {
		warn(a.refreshSources(ctx))
		warn(a.fetch(ctx))
		warn(a.refreshAgenda(ctx))
	}
	// Read both timelines before doing the longer daily profile checks.
	if xpaired {
		for _, src := range xsources[:3] {
			if a.checkInterrupted(ctx) {
				break
			}
			warn(a.readX(ctx, src, ""))
		}
	} else if cfg.XAccount != "" && !catchup {
		problems = append(problems, "X is offline. Circle will catch up once the paired account is verified.")
	}
	if cfg.Email != "" && !catchup && !a.checkInterrupted(ctx) {
		warn(a.mail(ctx, Params{}, false))
	}
	if paired {
		a.mu.Lock()
		capture := a.Hello.supportsFormats() && !a.st.Real.Interview.Automatic && (!a.st.Real.ownerReady() || start.Sub(time.UnixMilli(a.st.Real.Last["owner"])) >= 7*24*time.Hour)
		a.mu.Unlock()
		sources := []string{"feed", "notifications", "own"}
		if capture {
			warn(a.captureOwner(ctx))
			sources = sources[:2]
		}
		for _, src := range sources {
			if e := a.read(ctx, src, ""); e != nil {
				warn(e)
				break
			}
		}

	} else if cfg.Account != "" && !catchup {
		problems = append(problems, "LinkedIn is offline. Circle will catch up once the paired account is verified.")
	}
	if a.checkInterrupted(ctx) {
		return errors.New("Brief interrupted. Check Activity before resuming.")
	}
	a.mu.Lock()
	discoverSources := a.st.Real.reviewPlan().Mode != "focused"
	a.mu.Unlock()
	if discoverSources {
		warn(a.discoverSubscriptions(ctx))
	}
	if !catchup {
		warn(a.dailyInterview(ctx))
		a.mu.Lock()
		if a.st.Live && !a.st.Paused {
			warn(a.mutate(func(_ *State, b *Board) error { b.planMission(a.now()); return nil }))
		}
		a.mu.Unlock()
		warn(a.dailyFormat(ctx, start))
		warn(a.promoteCampaign(ctx, start))
	}
	warn(a.prepareDailyPosts(ctx, start, cfg, catchup, paired, xpaired))
	if xpaired {
		for _, src := range xsources[3:] {
			if a.deferWeekly(ctx) {
				break
			}
			warn(a.readX(ctx, src, ""))
		}
		for _, profile := range xdue {
			if a.deferWeekly(ctx) {
				break
			}
			warn(a.readX(ctx, "profile", profile))
		}
	}
	if paired {
		for _, profile := range due {
			if a.deferWeekly(ctx) {
				break
			}
			warn(a.read(ctx, "profile", profile))
		}
	}
	if xpaired && !a.checkInterrupted(ctx) {
		a.mu.Lock()
		if a.st.Live && !a.st.Paused {
			warn(a.mutate(func(_ *State, b *Board) error {
				if !cfg.hasWriter() {
					b.xSuggestions(cfg.XAccount, a.now(), true)
				}
				if !paired {
					b.scoutDaily(cfg, a.now())
				}
				return nil
			}))
		}
		a.mu.Unlock()
	}
	if paired && ctx.Err() == nil {
		a.mu.Lock()
		if a.st.Live && !a.st.Paused {
			warn(a.mutate(func(s *State, b *Board) error {
				b.reconnectDue(cfg.Account, a.now())
				b.scoutDaily(cfg, a.now())
				return nil
			}))
		}
		a.mu.Unlock()
		if !a.deferWeekly(ctx) {
			warn(a.suggestReactions(ctx, start, cfg, a.writer(cfg)))
		}
	}
	warn(a.continueConversation(ctx, start, nil))
	a.mu.Lock()
	plan := a.st.Real.Ideas.Daily && day(time.UnixMilli(a.st.Real.Ideas.Last)) != day(start)
	a.mu.Unlock()
	if plan && !a.deferWeekly(ctx) {
		warn(a.findIdeas(ctx, Params{Live: true, Allow: true}))
	}
	if cfg.hasWriter() && ctx.Err() == nil {
		warn(a.personalizeNetworks(ctx, start, cfg, a.writer(cfg), paired, xpaired))
	}
	warn(a.runPlanning(ctx, start, catchup || cfg.Auto))
	warn(a.followThrough(ctx, start))
	if len(problems) > 0 {
		return errors.New(clip(strings.Join(problems, " "), 400))
	}
	return nil
}

// A missing profile can become ready after Chrome reconnects. Never claim
// an owner-dependent stage until then. A failed external call still counts
// as an attempt, including across restarts. Manual commands remain separate.
func (a *Engine) planningStageLocked(now time.Time) string {
	b, cfg := &a.st.Real, a.st.Settings
	today := func(ms int64) bool { return ms > 0 && day(time.UnixMilli(ms).In(now.Location())) == day(now) }
	if !a.st.Live || a.st.Paused || !today(b.Last["daily"]) {
		return ""
	}
	if b.Mission.enabled() && b.Mission.Planned != day(now) && b.missionReady() && !today(b.Last["planning.mission"]) {
		return "mission"
	}
	if cfg.hasWriter() && !b.Agent.Off && b.Hub.Daily && !today(b.Hub.Last) && !today(b.Last["planning.hub"]) {
		return "hub"
	}
	if !b.canPlanForOwner() {
		return ""
	}
	if b.ownerReady() && !b.Research.Off && !today(b.Research.Last) && !today(b.Last["planning.research"]) {
		return "research"
	}
	// A manually requested plan may have finished before the daily draft.
	// dailyAgent checks the plan and critique timestamps independently.
	critique := cfg.hasWriter() && !b.Agent.Quiet && !today(b.Last["critic"])
	if !b.Agent.Off && (!today(b.Agent.Last) || critique) && !today(b.Last["planning.agent"]) {
		return "agent"
	}
	return ""
}

func (a *Engine) runPlanning(ctx context.Context, start time.Time, automatic bool) error {
	var problems []error
	for i := 0; i < 4; i++ {
		a.mu.Lock()
		now := a.now()
		if ctx.Err() != nil || day(start) != day(now) || automatic && !a.st.Settings.Auto || a.deliveryNearLocked(now) {
			a.mu.Unlock()
			break
		}
		stage := a.planningStageLocked(now)
		if stage == "" {
			a.mu.Unlock()
			break
		}
		err := a.mutate(func(_ *State, b *Board) error {
			b.Last["planning."+stage] = now.UnixMilli()
			if stage == "mission" {
				b.planMission(now)
			}
			return nil
		})
		a.mu.Unlock()
		if err != nil {
			return err
		}
		switch stage {
		case "hub":
			err = a.discover(ctx, Params{Live: true, Allow: true})
		case "research":
			err = a.dailyResearch(ctx)
		case "agent":
			err = a.dailyAgent(ctx)
		}
		if err != nil {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

func (a *Engine) resumePlanning(start time.Time) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	err := a.runPlanning(ctx, start, true)
	err = errors.Join(err, a.followThrough(ctx, start))
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.busy, "daily")
	if err != nil {
		_ = a.mutate(func(_ *State, b *Board) error {
			b.log(a.now(), "Planning interrupted", clip(err.Error(), 400), "")
			return nil
		})
		a.emit("notice", err.Error())
	}
	a.changed()
}

func (a *Engine) checkInterrupted(ctx context.Context) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return ctx.Err() != nil || a.st.Paused || !a.st.Live
}

// Let the daily job finish promptly when an approved delivery is due. Missed
// weekly checks have no new timestamp and are eligible next time.
func (a *Engine) deferWeekly(ctx context.Context) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil || a.st.Paused || !a.st.Live {
		return true
	}
	return a.deliveryNearLocked(a.now())
}

func (a *Engine) deliveryNearLocked(now time.Time) bool {
	for _, c := range a.st.Real.Cards {
		if c.queued() && c.At <= now.Add(2*time.Minute).UnixMilli() {
			return true
		}
	}
	return false
}

func (a *Engine) prepareNetwork(ctx context.Context, start time.Time, cfg Config, network string, count int) error {
	if count == 0 {
		return nil
	}
	a.mu.Lock()
	b := &a.st.Real
	n := 0
	for _, c := range b.Cards {
		if c.Day == day(start) && c.Kind == "post" && c.Network == network {
			n++
		}
	}
	if n >= count {
		a.mu.Unlock()
		return nil
	}
	a.refreshTopics()
	themes := b.publicTopics(start)
	news := orderNews(b.News, themes, start)
	news = b.missionStories(news, network, start)
	if story, ok := a.feedStory(start); ok {
		news = append([]editor.Story{story}, news...)
	}
	a.mu.Unlock()
	for _, topic := range themes {
		if topic.Now >= 2 {
			angle := editor.Story{Title: topic.Name, Source: "Recurring public topic", Summary: discussionContext(topic.Name)}
			// Keep a network idea near the top even on busy news days.
			index := min(len(news), 1)
			news = append(news, editor.Story{})
			copy(news[index+1:], news[index:])
			news[index] = angle
			break
		}
	}
	a.mu.Lock()
	news = a.st.Real.adaptiveStories(news, network, cfg, start)
	a.mu.Unlock()
	var problem error
	for i, story := range news {
		if n >= count || i >= count+4 || ctx.Err() != nil {
			break
		}
		if !story.Published.IsZero() && (start.Sub(story.Published) > 48*time.Hour || story.Published.After(a.now())) {
			continue
		}
		a.mu.Lock()
		at := a.st.Real.suggestedNetworkTime(a.now(), cfg, network, count)
		limit := a.st.Real.reviewLimit()
		usedSlots := 0
		seen := a.st.Real.storyTaken(story.URL, start)
		for _, c := range a.st.Real.Cards {
			if c.Day == day(start) && c.pool() == generalPool {
				usedSlots++
				if c.Kind == "post" && (c.Title == clip(story.Title, 160) || c.URL != "" && c.URL == story.URL) {
					seen = true
				}
			}
		}
		a.mu.Unlock()
		if usedSlots >= limit && limit < generalDailyLimit {
			break
		}
		if usedSlots >= generalDailyLimit {
			return errors.New("All 20 regular review slots have been used today.")
		}
		if seen {
			continue
		}
		err := a.write(ctx, "generate", Params{Network: network, Title: story.Title, Source: story.Source, Summary: story.Summary, URL: story.URL, At: at})
		if errors.Is(err, editor.ErrNoContribution) {
			continue
		}
		if err != nil {
			problem = err
			if cfg.hasWriter() {
				break
			}
		} else {
			n++
		}
	}
	if n < count && problem != nil {
		return problem
	}
	return nil
}
