package app

import (
	"context"
	"errors"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
)

type researchParams struct {
	Area, ID, Title, Query, URL string
	Paid, Daily                 bool
}
type researchItem struct {
	ActivityInsights                                              []editor.ActivityInsight `json:",omitempty"`
	ActivityOwner                                                 string                   `json:",omitempty"`
	Activity                                                      []activityRow            `json:",omitempty"`
	ActivityScope                                                 string                   `json:",omitempty"`
	Kind, Profile, URL                                            string
	Findings                                                      []editor.Finding
	Pages                                                         int
	Queries                                                       []string
	Key, Area, ID, Title, Query, Summary, Provider, Status, Issue string
	Sources                                                       []editor.ResearchSource
	At, Attempt                                                   int64
	Watch                                                         bool
}
type ResearchLog struct {
	Items     []researchItem
	Off, Paid bool
	Last      int64
}
type researchClient interface {
	Research(context.Context, string) (editor.ResearchResult, error)
}

func (b *Board) researchItem(k string) *researchItem {
	for i := range b.Research.Items {
		if b.Research.Items[i].Key == k {
			return &b.Research.Items[i]
		}
	}
	return nil
}
func (b *Board) recordResearch(now time.Time) {
	var out []researchItem
	for _, v := range b.Research.Items {
		if v.Watch || max(v.At, v.Attempt) > now.AddDate(0, 0, -90).UnixMilli() {
			out = append(out, v)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Attempt > out[j].Attempt })
	// Keep all watched items even if a later manual search fills the history.
	if len(out) > 60 {
		for j := len(out) - 1; len(out) > 60 && j >= 0; j-- {
			if !out[j].Watch {
				out = append(out[:j], out[j+1:]...)
			}
		}
	}
	b.Research.Items = out
}
func (b *Board) demoResearch(now time.Time) {
	if len(b.News) < 1 {
		return
	}
	n := b.News[0]
	b.Research.Items = []researchItem{{Key: "sample", Title: n.Title, Query: "Code review practices", Status: "ready", Area: "manual", At: now.Add(-time.Hour).UnixMilli(), Attempt: now.Add(-time.Hour).UnixMilli(), Summary: n.Summary + " [1]", Provider: "Example · no search sent", Sources: []editor.ResearchSource{{Title: n.Source, URL: n.URL, Excerpt: n.Title}}}}
}
func researchPaid(cfg Config) bool {
	return cfg.AIKey != "" && (cfg.OpenAI.Mode == "api" || cfg.OpenAI.Mode == "")
}
func (a *Engine) researchView() any {
	b := a.st.board()
	v := b.Research
	v.Items = append([]researchItem(nil), v.Items...)
	for j := range v.Items {
		it := &v.Items[j]
		// Indexed results contain verbatim headlines after the old preface.
		if it.Provider == "Public indexes" {
			it.Summary = strings.TrimPrefix(it.Summary, "Headline leads only. Check the original reporting before relying on these claims.\n")
		} else if it.Provider != "Example · no search sent" {
			it.Summary = editor.InsightText(it.Summary)
		}
	}
	return Object{"Items": v.Items, "Ready": b.ownerReady(), "Daily": !v.Off, "Paid": v.Paid, "Available": a.st.Live && researchPaid(a.st.Settings), "Last": v.Last, "Busy": a.busy["research"]}
}
func researchRequest(r researchParams) (researchItem, error) {
	var query, link string
	if raw := strings.TrimSpace(r.URL); raw != "" {
		link = sources.CleanResearchURL(raw)
		if link == "" {
			return researchItem{}, errors.New("Choose a public HTTPS page without credentials or private links.")
		}
	}
	if strings.TrimSpace(r.Query) != "" || link == "" {
		var err error
		query, err = editor.CleanResearchQuery(strings.TrimSpace(r.Query))
		if err != nil {
			return researchItem{}, err
		}
	}
	switch r.Area {
	case "":
		r.Area = "manual"
	case "manual", "scout", "radar", "agent", "mission", "daily":
	default:
		return researchItem{}, ErrStale
	}
	if len(r.ID) > 260 || len([]rune(r.Title)) > 320 {
		return researchItem{}, ErrStale
	}
	label := clip(strings.Join(strings.Fields(r.Title), " "), 180)
	if label == "" {
		label = query
	}
	key := relKey(r.Area, r.ID, strings.ToLower(query))
	if link != "" {
		key = relKey(key, link)
		if label == "" {
			u, _ := url.Parse(link)
			label = u.Hostname()
		}
	}
	return researchItem{Key: key, Kind: "topic", Area: r.Area, ID: r.ID, Title: label, Query: query, URL: link}, nil
}

func (b *Board) researchSubject(p researchParams) (researchItem, error) {
	if p.Area != "person" {
		return researchRequest(p)
	}
	if p.ID == "" || p.Title != "" || p.Query != "" || p.URL != "" {
		return researchItem{}, ErrStale
	}
	seed, err := b.personSeed(p.ID)
	if err != nil {
		return researchItem{}, err
	}
	return researchItem{Area: "person", Kind: "person", ID: p.ID, Profile: seed.Profile, Title: seed.Person, Key: relKey("person", p.ID, seed.Profile, seed.Person)}, nil
}

func (b *Board) lookupSeed(it researchItem) (editor.Investigation, error) {
	if it.Kind == "person" {
		seed, err := b.personSeed(it.ID)
		if err != nil || seed.Profile != it.Profile || seed.Person != it.Title {
			return editor.Investigation{}, ErrStale
		}
		return seed, nil
	}
	seed := editor.Investigation{Kind: "topic", Topic: it.Query}
	if it.URL != "" {
		seed.Links = []editor.ResearchSource{{URL: it.URL}}
	}
	return seed, nil
}
func (a *Engine) researchCommand(method string, p Params) (any, error) {
	b := a.st.board()
	if method == "researchRun" {
		if !a.st.Live || a.st.Paused || a.busy["daily"] || a.busy["research"] || a.busy["agentPlan"] {
			return nil, errors.New("Resume your personal workspace and wait for the current search or brief to finish.")
		}
		if p.Research.Area == "person" && !a.st.Settings.hasWriter() {
			return nil, errors.New("Connect a writer to research a person.")
		}
		it, err := b.researchSubject(p.Research)
		if err != nil {
			return nil, err
		}
		if b.Research.Paid && !researchPaid(a.st.Settings) {
			return nil, errors.New("Select a connected API project, or switch to public indexes.")
		}
		a.busy["research"] = true
		a.changed()
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			err := a.lookup(ctx, it, false, nil)
			a.mu.Lock()
			defer a.mu.Unlock()
			delete(a.busy, "research")
			if err != nil {
				a.emit("notice", err.Error())
			}
			a.changed()
		}()
		return it.Key, nil
	}
	return true, a.mutate(func(s *State, b *Board) error {
		h := &b.Research
		if method == "researchOptions" {
			if p.Research.Paid && (!s.Live || !researchPaid(s.Settings)) {
				return errors.New("A connected API project is required for paid web search.")
			}
			h.Paid = p.Research.Paid
			h.Off = !p.Research.Daily
			return nil
		}
		v := b.researchItem(p.ID)
		if v == nil {
			return ErrStale
		}
		switch method {
		case "researchWatch":
			if !v.Watch && (v.Kind == "person" || v.Area == "draft" || v.Query == "" || v.URL != "") {
				return ErrStale
			}
			n := 0
			for _, x := range h.Items {
				if x.Watch {
					n++
				}
			}
			if !v.Watch && n >= 12 {
				return errors.New("Unwatch a topic before adding more than 12.")
			}
			v.Watch = !v.Watch
		case "researchRemove":
			if a.busy["research"] || a.busy["daily"] {
				return errors.New("Wait for the current search to finish.")
			}
			for i, x := range h.Items {
				if x.Key == p.ID {
					h.Items = append(h.Items[:i], h.Items[i+1:]...)
					break
				}
			}
		default:
			return ErrStale
		}
		return nil
	})
}

// Preserve the last cited result if a refresh is unavailable. A profile
// request is resolved locally before and after the web investigation.
func (a *Engine) lookup(ctx context.Context, it researchItem, automatic bool, client researchClient) error {
	return a.lookupWith(ctx, it, automatic, client, a.walkPublic)
}
func (a *Engine) lookupWith(ctx context.Context, it researchItem, automatic bool, client researchClient, walk publicWalk) error {
	a.mu.Lock()
	b := a.st.board()
	cfg := a.st.Settings
	paid := b.Research.Paid
	if !a.st.Live || a.st.Paused || paid && !researchPaid(cfg) || automatic && (b.Research.Off || !b.ownerReady() || day(time.UnixMilli(b.Research.Last)) == day(a.now())) {
		a.mu.Unlock()
		return ErrStale
	}
	seed, err := b.lookupSeed(it)
	if err != nil || it.Kind == "person" && (!cfg.hasWriter() || automatic || client != nil) {
		a.mu.Unlock()
		return ErrStale
	}
	deep := client == nil && (cfg.hasWriter() || it.URL != "")
	if !deep && client == nil {
		client = editor.OpenAI{}
	}
	if automatic {
		if err := a.mutate(func(_ *State, b *Board) error { b.Research.Last = a.now().UnixMilli(); return nil }); err != nil {
			a.mu.Unlock()
			return err
		}
	}
	a.mu.Unlock()
	var result editor.ResearchResult
	if deep {
		request := seed
		if it.Kind == "person" {
			history, e := a.memberActivity(ctx, cfg, seed.Profile, "", true)
			if e != nil {
				return e
			}
			it.attachActivity(history, cfg)
			// Keep the original one-based row IDs for the private pattern review.
			for _, entry := range history {
				request.Activity = append(request.Activity, activityLine(entry))
			}
		}
		var r webReport
		r, err = walk(ctx, cfg, paid, request)
		err = it.withActivityFallback(r, paid, err)
		if err == nil && it.Kind == "person" {
			it.ActivityInsights = r.ActivityInsights
		}
		if err == nil {
			result = editor.ResearchResult{Summary: it.Summary, Provider: it.Provider, Sources: it.Sources}
		}
	} else {
		result, err = client.Research(ctx, it.Query)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	b = a.st.board()
	if !a.researchCurrent(cfg, paid, automatic) {
		return ErrStale
	}
	if it.Kind == "person" {
		latest, e := b.lookupSeed(it)
		if e != nil || !reflect.DeepEqual(latest, seed) {
			return ErrStale
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil && (len(result.Sources) > 40 || (len(result.Sources) == 0 || result.Summary == "") && len(it.Activity) == 0) {
		err = errors.New("No sourced result was returned.")
	}
	for _, src := range result.Sources {
		if !sources.SafeResearchURL(src.URL) {
			err = errors.New("The source link could not be verified.")
		}
	}
	now := a.now()
	persist := a.mutate(func(_ *State, b *Board) error {
		v := b.researchItem(it.Key)
		if v == nil {
			b.Research.Items = append([]researchItem{it}, b.Research.Items...)
			v = &b.Research.Items[0]
		}
		v.Attempt = now.UnixMilli()
		if err != nil {
			v.Status = "failed"
			if v.At > 0 {
				v.Status = "stale"
			}
			v.Issue = "Search unavailable or no usable sources. Try different public terms or check the provider."
			if v.Kind == "person" {
				v.Issue = "No public source could confirm this person’s professional identity or connections."
			}
			b.log(now, "Research paused", v.Issue, "")
			return nil
		}
		v.Kind, v.Profile, v.URL = it.Kind, it.Profile, it.URL
		v.Activity, v.ActivityScope, v.ActivityOwner = it.Activity, it.ActivityScope, it.ActivityOwner
		v.ActivityInsights = it.ActivityInsights
		v.Findings, v.Pages, v.Queries = nil, 0, nil
		if deep {
			v.Findings, v.Pages, v.Queries = it.Findings, it.Pages, it.Queries
		}
		v.Summary = result.Summary
		v.At = v.Attempt
		v.Status = "ready"
		v.Provider = result.Provider
		v.Issue = ""
		v.Sources = result.Sources
		if v.Kind == "person" {
			b.log(now, "Research ready", "Professional profile", "")
		} else {
			b.log(now, "Research ready", v.Title, "")
		}
		return nil
	})
	if persist != nil {
		return persist
	}
	if err != nil {
		return errors.New("No new cited research was saved. Check Research for details.")
	}
	return nil
}
func (b *Board) researchNext(now time.Time) (researchItem, bool) {
	// Rotate explicitly watched searches. Otherwise choose the theme of a
	// narrow public discussion without sending the underlying messages.
	var oldest *researchItem
	for i, x := range b.Research.Items {
		if x.Watch && (oldest == nil || x.Attempt < oldest.Attempt) {
			oldest = &b.Research.Items[i]
		}
	}
	if oldest != nil {
		if day(time.UnixMilli(oldest.Attempt)) == day(now) {
			return researchItem{}, false
		}
		return *oldest, true
	}
	for _, topic := range b.publicTopics(now) {
		v, e := researchRequest(researchParams{Area: "daily", Query: topic.Name, Title: topic.Name})
		if e != nil {
			continue
		}
		if prev := b.researchItem(v.Key); prev != nil && now.Sub(time.UnixMilli(prev.Attempt)) < 48*time.Hour {
			continue
		}
		return v, true
	}
	return researchItem{}, false
}
func (a *Engine) dailyResearch(ctx context.Context) error {
	a.mu.Lock()
	now := a.now()
	b := a.st.board()
	if !a.st.Live || a.st.Paused || b.Research.Off || !b.ownerReady() || a.busy["research"] || day(time.UnixMilli(b.Research.Last)) == day(now) {
		a.mu.Unlock()
		return nil
	}
	it, ok := b.researchNext(now)
	a.mu.Unlock()
	if !ok {
		return nil
	}
	search, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	return a.lookup(search, it, true, nil)
}
