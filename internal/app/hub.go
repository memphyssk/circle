package app

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

const defaultGoal = "Grow reach across my network and start thoughtful conversations. Prioritize timely opportunities to be useful."

type hubMark struct {
	Useful, Hidden bool
	Until, At      int64
}
type hubGap struct {
	Key, Title, Why, SourceID string
	Saved                     bool
}
type hubLog struct {
	Campaigns       []campaignPlan            `json:",omitempty"`
	CampaignHistory map[string]campaignRecord `json:",omitempty"`
	Goal            string
	Daily           bool
	Last            int64
	Marks           map[string]hubMark
	Areas           map[string]string
	Picks           []editor.OpportunityPick
	Gaps            []hubGap
}
type hubMatch struct {
	Campaign *campaignPreview `json:",omitempty"`
	offer
	Key, Area, Reason, Step string
	Boost, Learned          int
	Useful                  bool
}
type hubState struct {
	Goal   string
	Daily  bool
	Last   int64
	Items  []hubMatch
	Gaps   []hubGap
	Hidden int
}

func hubArea(c Card) string {
	switch {
	case c.Campaign != nil:
		return "campaigns"
	case c.Scout != nil:
		return "scout"
	case c.Idea != nil:
		return "ideas"
	case c.Memory != nil:
		return "memory"
	case c.Amplify != nil:
		return "amplify"
	case c.Trip != nil:
		return "trips"
	case c.FormatID != "":
		return "formats"
	}
	return "today"
}
func (b *Board) recordHub(now time.Time) {
	h := &b.Hub
	h.Campaigns = slices.DeleteFunc(h.Campaigns, func(p campaignPlan) bool { return p.Created <= now.Add(-72*time.Hour).UnixMilli() })
	if h.Areas == nil {
		h.Areas = map[string]string{}
	}
	for _, c := range b.Cards {
		if _, ok := b.Impact.Cards[c.ID]; ok {
			h.Areas[c.ID] = hubArea(c)
			if c.Campaign != nil {
				if h.CampaignHistory == nil {
					h.CampaignHistory = map[string]campaignRecord{}
				}
				if _, known := h.CampaignHistory[c.ID]; !known {
					h.CampaignHistory[c.ID] = campaignRecord{clip(c.Title, 60), c.Campaign.Sources}
				}
			}
		}
	}
	for id := range h.CampaignHistory {
		if d, ok := b.Impact.Cards[id]; !ok || d.Day < day(now.AddDate(0, 0, -28)) {
			delete(h.CampaignHistory, id)
		}
	}
	for id := range h.Areas {
		if _, ok := b.Impact.Cards[id]; !ok {
			delete(h.Areas, id)
		}
	}
	for id, m := range h.Marks {
		if m.At < now.AddDate(0, 0, -56).UnixMilli() || (m.Until != 0 && m.Until <= now.UnixMilli() && !m.Useful && !m.Hidden) {
			delete(h.Marks, id)
		}
	}
	if h.Last < now.Add(-24*time.Hour).UnixMilli() {
		h.Picks = nil
	}
}

// Only actual decisions count. An unmeasured post is neutral. Sparse history
// nudges ranking by a few points at most, even with unanimous decisions.
func (b *Board) hubLearning(now time.Time) map[string]int {
	samples, total := map[string]int{}, map[string]int{}
	for id, area := range b.Hub.Areas {
		d, ok := b.Impact.Cards[id]
		if !ok || d.Day < day(now.AddDate(0, 0, -28)) {
			continue
		}
		points := 0
		switch {
		case d.Status == "denied":
			points = -6
		case d.Approved > 0 && d.Status != "review":
			points = 4
		default:
			continue
		}
		if d.Post != "" && d.Status == "confirmed" {
			if d.Network == "x" {
				if m, ok := b.Impact.X[d.Post]; ok && (m.Likes != nil && *m.Likes > 0 || m.Replies != nil && *m.Replies > 0) {
					points += 4
				}
			} else if m, ok := b.Impact.Posts[d.Post]; ok && m.Reactions > 0 {
				points += 4
			}
		}
		total[area] += points
		samples[area]++
	}
	for k, n := range samples {
		total[k] /= n + 2
	}
	return total
}
func (a *Engine) hubView(obj Object) hubState {
	b, now := a.st.board(), a.now()
	h := b.Hub
	v := hubState{Goal: h.Goal, Daily: h.Daily, Last: h.Last, Items: []hubMatch{}, Gaps: append([]hubGap{}, h.Gaps...)}
	if v.Goal == "" {
		v.Goal = defaultGoal
	}
	learned := b.hubLearning(now)
	seen := map[string]bool{}
	add := func(area string, list []offer) {
		for _, o := range list {
			if o.ID == "" || o.Title == "" {
				continue
			}
			k := relKey(area, o.ID, o.Title, o.Why)
			if seen[k] {
				continue
			}
			seen[k] = true
			m := h.Marks[k]
			if m.Hidden || m.Until > now.UnixMilli() {
				v.Hidden++
				continue
			}
			origin := area
			if area == "today" {
				if c := b.card(o.ID); c != nil {
					origin = hubArea(*c)
				}
			}
			entry := hubMatch{offer: o, Area: area, Key: k, Learned: learned[origin], Useful: m.Useful}
			if h.Last > now.Add(-24*time.Hour).UnixMilli() {
				for _, p := range h.Picks {
					if p.ID == k {
						entry.Reason, entry.Step, entry.Boost = editor.InsightText(p.Reason), editor.InsightText(p.Step), p.Boost
						break
					}
				}
			}
			if entry.Useful {
				entry.Score += 10
			}
			entry.Score = max(1, min(99, entry.Score+entry.Boost+entry.Learned))
			v.Items = append(v.Items, entry)
		}
	}
	// Reuse the already filtered source list from this same board snapshot.
	ideas, _ := obj["Ideas"].(Object)
	sources, _ := ideas["Sources"].([]ideaSource)
	if a.st.Live && len(h.Campaigns) > 0 {
		index := campaignIndex(sources, now)
		for _, plan := range h.Campaigns {
			if preview := plan.preview(b, a.st.Settings, now, index); preview != nil {
				n := len(v.Items)
				score := 82 + min(9, b.Mission.rank(plan.Binding.Objective))
				add("campaigns", []offer{{ID: plan.ID, Title: plan.Draft.Title, Why: plan.Draft.Why, Label: "Add draft to Today", At: plan.Created, Score: score}})
				if n < len(v.Items) {
					v.Items[n].Campaign = preview
				}
			}
		}
	}
	add("memory", a.memoryOffers(obj["Memory"]))
	add("scout", a.scoutOffers(obj["Scout"]))
	add("radar", a.radarOffers(obj["Radar"]))
	add("mission", a.missionOffers(obj["Mission"]))
	add("trips", a.tripsOffers(obj["Agenda"]))
	add("amplify", a.amplifyOffers(obj["Amplify"]))
	add("intel", a.intelOffers(obj["Intel"]))
	add("formats", a.formatOffers(obj["Formats"]))
	for _, c := range b.Cards {
		if c.Status != "review" || c.Day != day(now) {
			continue
		}
		score, why := b.cardPriority(c, now)
		if reason := c.displayReason(); reason != "" {
			why += " · " + clip(reason, 180)
		}
		add("today", []offer{{ID: c.ID, Title: c.Title, Why: why, Label: "Review", At: c.At, URL: c.URL, Score: score}})
	}
	channels := map[string]bool{}
	for _, src := range sources {
		if channels[src.Channel] {
			continue
		}
		channels[src.Channel] = true
		add("ideas", []offer{{ID: src.ID, Title: src.Title, Why: "Find someone who would value this " + src.Channel + " discussion and draft a personal question.", Label: "Find a match", At: src.at, URL: src.URL, Score: 68}})
		if len(channels) >= 4 {
			break
		}
	}
	byScore := func(i, j int) bool {
		x, y := v.Items[i], v.Items[j]
		if x.Score != y.Score {
			return x.Score > y.Score
		}
		return x.Key < y.Key
	}
	sort.Slice(v.Items, byScore)
	// Reserve the best two opportunities from each area, then fill by merit.
	if len(v.Items) > 20 {
		counts := map[string]int{}
		var first, rest []hubMatch
		for _, o := range v.Items {
			counts[o.Area]++
			if counts[o.Area] <= 2 {
				first = append(first, o)
			} else {
				rest = append(rest, o)
			}
		}
		first = first[:min(len(first), 20)]
		v.Items = append(first, rest[:20-len(first)]...)
		sort.Slice(v.Items, byScore)
	}
	for i, gap := range v.Gaps {
		if gap.SourceID != "" {
			v.Gaps[i].Why = editor.InsightText(gap.Why)
		}
	}
	sort.SliceStable(v.Gaps, func(i, j int) bool { return v.Gaps[i].Saved && !v.Gaps[j].Saved })
	return v
}
func (h *hubLog) addGap(g hubGap) error {
	for _, old := range h.Gaps {
		if old.Key == g.Key {
			return errors.New("This idea is already on your list.")
		}
	}
	if len(h.Gaps) >= 40 {
		i := len(h.Gaps) - 1
		for i >= 0 && h.Gaps[i].Saved {
			i--
		}
		if i < 0 {
			return errors.New("Remove a saved idea first.")
		}
		h.Gaps = append(h.Gaps[:i], h.Gaps[i+1:]...)
	}
	h.Gaps = append([]hubGap{g}, h.Gaps...)
	return nil
}
func (a *Engine) hubCommand(method string, p Params) (any, error) {
	now := a.now()
	if method == "hubRun" {
		if !a.st.Live || a.st.Paused || !a.st.Settings.hasWriter() {
			return nil, errors.New("Connect a writer in your personal workspace and resume Circle.")
		}
		return a.startJob(method, p)
	}
	if method == "hubMark" || method == "hubCampaign" {
		valid := false
		for _, m := range a.view()["Hub"].(hubState).Items {
			if method == "hubMark" && m.Key == p.ID || method == "hubCampaign" && m.Campaign != nil && m.ID == p.ID {
				valid = true
				break
			}
		}
		if !valid {
			return nil, ErrStale
		}
	}
	if method == "hubCampaign" {
		err := a.mutate(func(s *State, b *Board) error { return b.queueCampaign(s, p.ID, now) })
		if err != nil {
			return nil, err
		}
		cards := a.st.board().Cards
		return cards[len(cards)-1].ID, nil
	}
	return true, a.mutate(func(s *State, b *Board) error {
		h := &b.Hub
		switch method {
		case "hubOptions":
			goal := strings.TrimSpace(p.Text)
			if len([]rune(goal)) > 800 {
				return errors.New("Keep the goal under 801 characters.")
			}
			if p.Auto && (!s.Live || !s.Settings.hasWriter()) {
				return errors.New("Connect OpenAI before enabling daily discovery.")
			}
			if h.Goal != goal {
				h.Picks = nil
			}
			h.Goal, h.Daily = goal, p.Auto
		case "hubMark":
			if h.Marks == nil {
				h.Marks = map[string]hubMark{}
			}
			m := h.Marks[p.ID]
			m.At = now.UnixMilli()
			switch p.Kind {
			case "useful":
				m.Useful = !m.Useful
			case "snooze":
				m.Until = now.Add(24 * time.Hour).UnixMilli()
			case "hide":
				m.Hidden = true
			default:
				return ErrStale
			}
			h.Marks[p.ID] = m
		case "hubRestore":
			for k, m := range h.Marks {
				m.Hidden = false
				m.Until = 0
				h.Marks[k] = m
			}
		case "hubAdd":
			t, w := strings.TrimSpace(p.Title), strings.TrimSpace(p.Note)
			if t == "" || len([]rune(t)) > 100 || len([]rune(w)) > 350 {
				return errors.New("Enter a title of up to 100 characters and a note of up to 350.")
			}
			return h.addGap(hubGap{Key: relKey(strings.ToLower(t)), Title: t, Why: w, Saved: true})
		case "hubGap":
			for i, g := range h.Gaps {
				if g.Key != p.ID {
					continue
				}
				switch p.Kind {
				case "save":
					h.Gaps[i].Saved = !g.Saved
				case "remove":
					h.Gaps = append(h.Gaps[:i], h.Gaps[i+1:]...)
				default:
					return ErrStale
				}
				return nil
			}
			return ErrStale
		default:
			return ErrStale
		}
		return nil
	})
}
func (a *Engine) discover(ctx context.Context, p Params) error {
	a.mu.Lock()
	cfg := a.st.Settings
	if !a.st.Live || !p.Live || a.st.Paused || !cfg.hasWriter() || p.Allow && !a.st.Real.Hub.Daily {
		a.mu.Unlock()
		return ErrStale
	}
	v := a.view()["Hub"].(hubState)
	in := a.st.Real.campaignInput(cfg, a.now())
	a.mu.Unlock()
	list := make([]editor.Opportunity, 0, len(v.Items))
	for _, m := range v.Items {
		list = append(list, editor.Opportunity{ID: m.Key, Area: m.Area, Title: m.Title, Why: m.Why, Score: m.Score - m.Boost})
	}
	result, err := a.writer(cfg).Discover(ctx, v.Goal, list)
	if err != nil {
		return err
	}
	// Keep public writing isolated from the private ranking request. A failed
	// experiment call should not discard a successful opportunity ranking.
	var drafts []editor.Campaign
	var draftErr error
	if len(in.brief.Signals) > 0 {
		draftCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		write := a.writer(cfg).Campaigns
		drafts, draftErr = write(draftCtx, in.brief)
		cancel()
		if draftErr == nil {
			drafts, draftErr = in.researchCampaigns(ctx, cfg, drafts, a.deepPublic, write)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	current := a.st.Settings
	if ctx.Err() != nil || !a.st.Live || a.st.Paused || current.AIKey != cfg.AIKey || current.OpenAI.Mode != cfg.OpenAI.Mode || current.OpenAI.Active != cfg.OpenAI.Active || p.Allow && !a.st.Real.Hub.Daily {
		return ErrStale
	}
	fresh := a.view()["Hub"].(hubState)
	if fresh.Goal != v.Goal {
		return ErrStale
	}
	return a.mutate(func(_ *State, b *Board) error {
		now := a.now()
		if draftErr != nil {
			b.log(now, "Campaigns unavailable", "The writer could not prepare a cross-source experiment. Other opportunities are ready.", "")
		}
		b.mergeCampaigns(in, drafts, current, now)
		return b.mergeDiscovery(fresh, result, now)
	})
}
func (b *Board) mergeDiscovery(v hubState, result editor.Discovery, now time.Time) error {
	valid := map[string]bool{}
	for _, m := range v.Items {
		valid[m.Key] = true
	}
	h := &b.Hub
	h.Last = now.UnixMilli()
	h.Picks = nil
	for _, p := range result.Picks {
		if valid[p.ID] {
			h.Picks = append(h.Picks, p)
		}
	}
	for _, g := range result.Gaps {
		if valid[g.SourceID] {
			_ = h.addGap(hubGap{Key: relKey(strings.ToLower(g.Title)), Title: g.Title, Why: g.Why, SourceID: g.SourceID})
		}
	}
	b.log(now, "Opportunities refreshed", "Review the ranked suggestions and capability ideas.", "")
	return nil
}
