package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
)

func (it researchItem) writingEvidence() []string {
	if it.Kind == "person" {
		return nil
	}
	var evidence []string
	for _, f := range it.Findings {
		switch f.Kind {
		case "detail", "opinion", "counterpoint", "precedent", "consequence":
			if text := walkText(f.Text, 500); text != "" && len(f.Sources) > 0 {
				evidence = append(evidence, f.Kind+" · "+text)
			}
		}
	}
	// When synthesis isn't available, only ordinary public stories can fall
	// back to read passages. Never put a person's search results in copy.
	if len(it.Findings) == 0 && it.Profile == "" {
		return postEvidence(it.Sources)
	}
	return evidence
}

func (it researchItem) personContext() []string {
	var out []string
	for _, f := range it.Findings {
		if (f.Kind == "persona" || f.Kind == "connection" || f.Kind == "engagement") && len(f.Sources) > 0 {
			out = append(out, walkText(f.Text, 500))
		}
	}
	return out
}

func (a *Engine) walkPublic(ctx context.Context, cfg Config, paid bool, seed editor.Investigation) (webReport, error) {
	var planner investigationPlanner
	if cfg.hasWriter() {
		planner = a.writer(cfg)
	}
	var index researchClient = editor.OpenAI{}
	if paid {
		if !researchPaid(cfg) {
			return webReport{}, ErrStale
		}
		index = a.writer(cfg)
	}
	var patterns []editor.ActivityInsight
	if seed.Kind == "person" && len(seed.Activity) >= 2 && cfg.hasWriter() {
		// An optional read of authored lines only. Never turn these notes
		// into a web lookup, search result, or source for the public draft.
		review, cancel := context.WithTimeout(ctx, 55*time.Second)
		patterns, _ = a.writer(cfg).ReviewActivity(review, seed.Activity)
		cancel()
		a.mu.Lock()
		current := a.researchCurrent(cfg, paid, false) && !a.st.Real.isMuted(seed.Profile, "")
		a.mu.Unlock()
		if !current {
			return webReport{}, ErrStale
		}
	}
	result, err := investigateWeb(ctx, seed, planner, index, sources.ReadPublicPages)
	if seed.Kind == "person" && len(seed.Activity) > 0 && ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
		// A timeout on the public web needn't discard successful tab reads.
		err = editor.ErrNoContribution
	}
	result.ActivityInsights = patterns
	return result, err
}

func webProvider(paid bool) string {
	if paid {
		return "OpenAI web search and public pages"
	}
	return "Public indexes and pages"
}

func (it *researchItem) applyReport(r webReport, paid bool) error {
	if len(r.Sources) == 0 || len(r.Sources) > 40 {
		return editor.ErrNoContribution
	}
	for _, s := range r.Sources {
		if !sources.SafeResearchURL(s.URL) || s.Excerpt == "" {
			return editor.ErrNoContribution
		}
	}
	var lines []string
	for _, f := range r.Findings {
		if f.Text == "" || len(f.Sources) == 0 {
			return editor.ErrNoContribution
		}
		line := f.Text
		for _, idx := range f.Sources {
			if idx < 1 || idx > len(r.Sources) {
				return editor.ErrNoContribution
			}
			line += fmt.Sprintf(" [%d]", idx)
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		if it.Kind == "person" {
			return editor.ErrNoContribution
		}
		for i, s := range r.Sources {
			lines = append(lines, fmt.Sprintf("%s [%d]", s.Title, i+1))
		}
	}
	it.Sources, it.Findings, it.Pages, it.Queries = r.Sources, r.Findings, r.Pages, r.Queries
	it.Summary, it.Provider = strings.Join(lines, "\n"), webProvider(paid)
	return nil
}

func (a *Engine) researchCurrent(cfg Config, paid, automatic bool) bool {
	c := a.st.Settings
	h := a.st.Real.Research
	return a.st.Live && !a.st.Paused && (!automatic || !h.Off) && h.Paid == paid &&
		writerIdentity(c) == writerIdentity(cfg) && c.ownerID("") == cfg.ownerID("") &&
		c.ownerID("x") == cfg.ownerID("x") && c.Threads == cfg.Threads
}

type publicWalk func(context.Context, Config, bool, editor.Investigation) (webReport, error)

func (a *Engine) deepPublic(ctx context.Context, cfg Config, seed editor.Investigation) (researchItem, error) {
	return a.deepPublicWith(ctx, cfg, seed, a.walkPublic)
}

// Draft checks have their own history and cache. They never consume the
// watched-search rotation. Network and model calls run outside the lock.
func (a *Engine) deepPublicWith(ctx context.Context, cfg Config, seed editor.Investigation, walk publicWalk) (researchItem, error) {
	return a.researchRecord(ctx, cfg, seed, nil, walk)
}

func (a *Engine) researchRecord(ctx context.Context, cfg Config, seed editor.Investigation, history []activityRow, walk publicWalk) (researchItem, error) {
	if err := ctx.Err(); err != nil {
		return researchItem{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	b := &a.st.Real
	if !a.st.Live || !cfg.hasWriter() || b.Research.Off {
		return researchItem{}, nil
	}
	paid := b.Research.Paid
	current := func() bool {
		return a.researchCurrent(cfg, paid, true) && (seed.Profile == "" || !a.st.Real.isMuted(seed.Profile, ""))
	}
	if !current() {
		return researchItem{}, ErrStale
	}
	if paid && !researchPaid(cfg) {
		return researchItem{}, errors.New("Reconnect your API project or choose public indexes in Research.")
	}
	data, err := json.Marshal(seed)
	if err != nil {
		return researchItem{}, err
	}
	title := walkText(seed.Topic, 180)
	if title == "" {
		title = walkText(seed.Person, 120)
	}
	if title == "" {
		title = "Public discussion"
	}
	if seed.Kind == "reply" && seed.Person != "" && title != seed.Person {
		title = clip(seed.Person+" · "+title, 180)
	}
	it := researchItem{Kind: seed.Kind, Area: "draft", Title: title, Profile: seed.Profile}
	it.attachActivity(history, cfg)
	it.Key = relKey("web", webProvider(paid), cfg.Account, cfg.Installation, cfg.XAccount, cfg.XInstallation, cfg.Threads.Profile.ID, string(data))
	now := a.now()
	if old := b.researchItem(it.Key); old != nil && old.Status == "ready" && old.At <= now.UnixMilli() && old.At > now.Add(-6*time.Hour).UnixMilli() {
		return *old, nil
	}
	a.trace("news", "Research", "Draft", "Investigating public sources", "start", seed.Kind)
	r, err := func() (webReport, error) {
		a.mu.Unlock()
		defer a.mu.Lock()
		bounded, cancel := context.WithTimeout(ctx, researchLimit(seed.Kind).timeout)
		defer cancel()
		return walk(bounded, cfg, paid, seed)
	}()
	if ctx.Err() != nil {
		return researchItem{}, ctx.Err()
	}
	if !current() {
		return researchItem{}, ErrStale
	}
	err = it.withActivityFallback(r, paid, err)
	if err != nil {
		a.trace("news", "Research", "Draft", "No usable new evidence", "info", "")
		return researchItem{}, err
	}
	at := a.now().UnixMilli()
	it.At, it.Attempt, it.Status = at, at, "ready"
	err = a.mutate(func(_ *State, b *Board) error {
		b.rememberActivity(it)
		return nil
	})
	if err != nil {
		return researchItem{}, err
	}
	a.trace("news", "Research", "Draft", "Public research ready", "done", fmt.Sprintf("%d sources, %d findings", len(it.Sources), len(it.Findings)))
	return it, nil
}

// Use the last verified professional context only for the matching contact.
// Recheck contact membership, muting and the public identity on reuse.
func (b *Board) recentPerson(c Card, now time.Time) []string {
	if c.Profile == "" || b.isMuted(c.Profile, "") {
		return nil
	}
	for _, it := range b.Research.Items {
		if it.Kind != "person" || it.Status != "ready" || it.At > now.UnixMilli() || it.At < now.AddDate(0, 0, -7).UnixMilli() {
			continue
		}
		i := b.contactIndex(it.ID)
		if i < 0 {
			continue
		}
		p := b.People[i]
		if !sameProfile(p.Profile, c.Profile) && !sameProfile(p.XProfile, c.Profile) {
			continue
		}
		if seed, err := b.personSeed(it.ID); err == nil && seed.Profile == it.Profile && seed.Person == it.Title {
			return it.personContext()
		}
	}
	return nil
}

func (a *Engine) researchReply(ctx context.Context, cfg Config, c Card, brief *editor.Brief) error {
	return a.researchReplyWith(ctx, cfg, c, brief, a.walkPublic)
}

func (a *Engine) researchReplyWith(ctx context.Context, cfg Config, c Card, brief *editor.Brief, walk publicWalk) error {
	if c.Kind != "reply" && c.Kind != "comment" {
		return nil
	}
	a.mu.Lock()
	seed, ok := a.st.Real.replySeed(c)
	if ok && !a.st.Real.Research.Off {
		brief.Background = a.st.Real.recentPerson(c, a.now())
	}
	a.mu.Unlock()
	if !ok {
		return nil
	}
	history, err := a.memberActivity(ctx, cfg, c.Profile, c.URL, false)
	if err != nil {
		return err
	}
	seed.Activity = activityHints(history, 16)
	brief.Activity = seed.Activity
	a.mu.Lock()
	updated, valid := a.st.Real.replySeed(c)
	a.mu.Unlock()
	if !valid || updated.Profile != seed.Profile {
		return ErrStale
	}
	it, err := a.researchRecord(ctx, cfg, seed, history, walk)
	// A reply can still address the original public statement when the web
	// yields nothing usable. Never supply uncited biographical guesses.
	if errors.Is(err, editor.ErrNoContribution) {
		return nil
	}
	if err != nil {
		return err
	}
	brief.ResearchKey, brief.Evidence = it.Key, it.writingEvidence()
	brief.Background = append(it.personContext(), brief.Background...)
	return nil
}
