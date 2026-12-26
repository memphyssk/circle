package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/local/circle/internal/editor"
)

// A daily request only grants room to propose review cards. A late model
// response must not cross a change of workspace, account, budget or day.
type dailyDestination struct {
	network string
	count   int
}
type editorialScope struct {
	day, writer                     string
	linkedin, x                     ownerPair
	threads                         threadsConfig
	posts, xPosts, answers, mission int
}
type editorialKey struct{}

func (s editorialScope) current(a *Engine) bool {
	c, b := a.st.Settings, &a.st.Real
	return a.st.Live && !a.st.Paused && !b.Agent.Off && !b.Mission.FixedMix &&
		s.day == day(a.now()) && c.hasWriter() && writerIdentity(c) == s.writer &&
		c.ownerID("") == s.linkedin && c.ownerID("x") == s.x && c.Threads == s.threads &&
		c.Posts == s.posts && c.XPosts == s.xPosts && b.Interview.Rev == s.answers && b.Mission.Rev == s.mission
}

func (b *Board) editorialRoom(today, network string, count int) (int, int) {
	budget := b.reviewLimit()
	for _, c := range b.Cards {
		if c.Day == today && c.pool() == generalPool {
			budget--
			if c.Kind == "post" && c.Network == network {
				count--
			}
		}
	}
	return max(0, budget), max(0, count)
}

// Called under the engine lock at the start of writing and at commit.
func (a *Engine) checkEditorialDraft(ctx context.Context, p Params) error {
	s, ok := ctx.Value(editorialKey{}).(editorialScope)
	if !ok {
		return nil
	}
	if ctx.Err() != nil || !s.current(a) {
		return ErrStale
	}
	n := s.posts
	switch p.Network {
	case "x":
		n = s.xPosts
	case "threads":
		n = 1
	case "":
	default:
		return ErrStale
	}
	if slots, room := a.st.Real.editorialRoom(s.day, p.Network, n); slots == 0 || room == 0 {
		return errReviewBudget
	}
	return nil
}

func dailyDestinations(cfg Config, catchup, paired, xpaired bool) []dailyDestination {
	var jobs []dailyDestination
	if cfg.Posts > 0 && (cfg.Account != "" || cfg.XAccount == "" && !cfg.Threads.connected()) && (!catchup || paired) {
		jobs = append(jobs, dailyDestination{"", cfg.Posts})
	}
	if cfg.XPosts > 0 && cfg.XAccount != "" && (!catchup || xpaired) {
		jobs = append(jobs, dailyDestination{"x", cfg.XPosts})
	}
	if cfg.Threads.connected() && cfg.Threads.Daily && !catchup {
		jobs = append(jobs, dailyDestination{"threads", 1})
	}
	return jobs
}

func (a *Engine) prepareDailyPosts(ctx context.Context, start time.Time, cfg Config, catchup, paired, xpaired bool) error {
	jobs := dailyDestinations(cfg, catchup, paired, xpaired)
	if len(jobs) == 0 {
		return nil
	}
	a.mu.Lock()
	enabled := cfg.hasWriter() && !a.st.Real.Agent.Off && !a.st.Real.Mission.FixedMix
	a.mu.Unlock()
	if enabled {
		return a.executiveDrafts(ctx, start, cfg, jobs, a.writer(cfg), a.write)
	}
	// Preserve the local and fixed-mix workflows only when selected in advance.
	var problems []error
	for _, job := range jobs {
		if err := a.prepareNetwork(ctx, start, cfg, job.network, job.count); err != nil && !errors.Is(err, errReviewBudget) {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

func editorialPlatform(net string) string {
	if net == "" {
		return "linkedin"
	}
	return net
}

// The day's choices, including rejected proposals, help the model spot a
// repeated angle even under a different headline. No messages or notes.
func (b *Board) editorialMemory(now time.Time, cfg Config) []string {
	recent := []string{}
	for i := len(b.Cards) - 1; i >= 0 && len(recent) < 16; i-- {
		c := b.Cards[i]
		if c.Kind != "post" || c.Day != day(now) {
			continue
		}
		account := cfg.ownerID(c.Network).profile
		if c.Network == "threads" {
			account = cfg.Threads.Profile.ID
		}
		if c.Account != account {
			continue
		}
		recent = append(recent, fmt.Sprintf("Today, %s, %s. %s", editorialPlatform(c.Network), c.Status, clip(c.Title, 180)))
	}
	var public []strategyPost
	for _, v := range b.Strategy.Posts {
		if v.Public && v.Published >= now.AddDate(0, 0, -28).UnixMilli() && v.Published <= now.UnixMilli() {
			public = append(public, v)
		}
	}
	sort.Slice(public, func(i, j int) bool {
		if public[i].Published == public[j].Published {
			return public[i].ID < public[j].ID
		}
		return public[i].Published > public[j].Published
	})
	for _, p := range public[:min(12, len(public))] {
		metric := ""
		if p.Rate != nil {
			metric = fmt.Sprintf(", engagement rate %.2f", *p.Rate)
		}
		recent = append(recent, fmt.Sprintf("Public %s%s. %s", editorialPlatform(p.Network), metric, clip(p.Body, 240)))
	}
	return recent
}

type executivePlan struct {
	scope        editorialScope
	input        editor.EditorialInput
	sources      []editor.Story
	destinations map[string]dailyDestination
}

// Add independent network developments alongside the regular industry
// headlines. A title recurring across news outlets remains visible so the
// editor can weigh discrepancies, new evidence and syndication itself.
func (a *Engine) executiveSnapshot(now time.Time, cfg Config, jobs []dailyDestination) executivePlan {
	b := &a.st.Real
	plan := executivePlan{
		scope: editorialScope{
			day: day(now), writer: writerIdentity(cfg),
			linkedin: cfg.ownerID(""), x: cfg.ownerID("x"), threads: cfg.Threads,
			posts: cfg.Posts, xPosts: cfg.XPosts,
			answers: b.Interview.Rev, mission: b.Mission.Rev,
		},
		destinations: map[string]dailyDestination{},
	}
	if !plan.scope.current(a) {
		return plan
	}
	v := &plan.input
	slots := 0
	for _, job := range jobs {
		budget, room := b.editorialRoom(day(now), job.network, job.count)
		if room == 0 || budget == 0 {
			continue
		}
		platform := editorialPlatform(job.network)
		plan.destinations[platform] = job
		v.Slots = append(v.Slots, editor.EditorialSlot{Platform: platform, Remaining: room, StrongTopic: b.strategyBest(job.network, now), Focus: b.missionStyle(job.network, now)})
		slots += room
		v.Budget = min(slots, budget)
	}
	if v.Budget == 0 {
		return plan
	}
	v.Preferences = b.ownerContext(true)
	v.Recent = b.editorialMemory(now, cfg)
	add := func(s editor.Story, recency, only string) {
		if len(v.Stories) >= 36 || s.Title == "" || (s.URL != "" && !validURL(s.URL)) {
			return
		}
		var platforms []string
		for _, slot := range v.Slots {
			if only != "" && slot.Platform != only || slot.Platform == "x" && s.URL != "" && !editor.XSource(s.URL) {
				continue
			}
			platforms = append(platforms, slot.Platform)
		}
		if len(platforms) == 0 {
			return
		}
		if !s.Published.IsZero() {
			if s.Published.After(now) || now.Sub(s.Published) > 48*time.Hour {
				return
			}
			recency = fmt.Sprintf("Posted %d hours ago", int(now.Sub(s.Published).Hours()))
		}
		plan.sources = append(plan.sources, s)
		v.Stories = append(v.Stories, editor.EditorialStory{ID: len(plan.sources), Source: s.Source, Title: s.Title, Summary: s.Summary, Published: recency, Platforms: platforms})
	}
	for _, s := range a.feedStories(now) {
		add(s, "Active in the past 24 hours", "")
	}
	a.refreshTopics()
	topics := b.publicTopics(now)
	for _, t := range topics[:min(len(topics), 8)] {
		add(editor.Story{Title: t.Name, Source: "Public network discussion", Summary: discussionContext(t.Name)}, fmt.Sprintf("Distinct authors over the past 24 hours %d, previous 24 hours %d", t.Now, t.Before), "")
	}
	for _, slot := range v.Slots {
		net := plan.destinations[slot.Platform].network
		if rows := b.missionStories(b.News, net, now); len(rows) > len(b.News) {
			add(rows[0], "Continuation of a public opinion", slot.Platform)
		}
	}
	for _, s := range orderNews(b.News, topics, now) {
		add(s, "", "")
	}
	return plan
}

type executiveWriter interface {
	SelectStories(context.Context, editor.EditorialInput) ([]editor.EditorialPick, error)
}

func (a *Engine) executiveDrafts(ctx context.Context, start time.Time, cfg Config, jobs []dailyDestination, writer executiveWriter, draft func(context.Context, string, Params) error) error {
	a.mu.Lock()
	now := a.now()
	if ctx.Err() != nil || day(start) != day(now) {
		a.mu.Unlock()
		return ErrStale
	}
	plan := a.executiveSnapshot(now, cfg, jobs)
	if !plan.scope.current(a) {
		a.mu.Unlock()
		return ErrStale
	}
	if len(plan.sources) == 0 {
		a.mu.Unlock()
		return nil
	}
	a.trace("openai", "Executive editor", "Daily brief", "Choosing stories and platforms", "start", fmt.Sprintf("%d stories · %d slots", len(plan.sources), plan.input.Budget))
	a.mu.Unlock()
	call, cancel := context.WithTimeout(ctx, 60*time.Second)
	picks, err := writer.SelectStories(call, plan.input)
	if err == nil {
		err = call.Err()
	}
	cancel()
	if err == nil {
		err = plan.input.Check(picks)
	}
	a.mu.Lock()
	if ctx.Err() != nil || !plan.scope.current(a) {
		a.mu.Unlock()
		return ErrStale
	}
	if err != nil {
		a.trace("openai", "Executive editor", "Daily brief", "Plan unavailable", "failed", "")
		a.mu.Unlock()
		return fmt.Errorf("Daily story selection failed. %w", err)
	}
	a.trace("openai", "Executive editor", "Daily brief", "Stories selected", "done", fmt.Sprintf("%d proposals", len(picks)))
	a.mu.Unlock()
	ctx = context.WithValue(ctx, editorialKey{}, plan.scope)
	var problems []error
	for _, pick := range picks {
		s := plan.sources[pick.ID-1]
		job := plan.destinations[pick.Platform]
		p := Params{
			Network: job.network, Title: s.Title, Source: s.Source, Summary: s.Summary, URL: s.URL,
			Feedback: "Test this angle against the supplied material and research. Use a stronger supported take if warranted. " + pick.Angle,
		}
		a.mu.Lock()
		err = a.checkEditorialDraft(ctx, p)
		if err == nil {
			p.At = a.st.Real.suggestedNetworkTime(a.now(), cfg, job.network, job.count)
			a.trace(pick.Platform, "Executive editor", "Daily brief", "Preparing a draft", "start", "")
		}
		a.mu.Unlock()
		if errors.Is(err, errReviewBudget) {
			continue
		}
		if err != nil {
			return err
		}
		if err = draft(ctx, "generate", p); err != nil {
			if errors.Is(err, ErrStale) || ctx.Err() != nil {
				return err
			}
			if errors.Is(err, editor.ErrNoContribution) {
				a.mu.Lock()
				a.trace(pick.Platform, "Executive editor", "Daily brief", "Skipped a weak draft", "done", "")
				a.mu.Unlock()
			} else if !errors.Is(err, errReviewBudget) {
				problems = append(problems, err)
			}
		}
	}
	return errors.Join(problems...)
}
