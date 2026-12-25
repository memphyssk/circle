package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
	"github.com/local/circle/internal/threads"
)

func (a *Engine) roamMode() string {
	if a.st.Settings.Reddit.Valid() {
		return "Reddit API"
	}
	if a.roamChrome() {
		return "Chrome"
	}
	return ""
}
func nextDiscussion(last int64, now time.Time) time.Time {
	t := now
	if last > 0 {
		regular := time.UnixMilli(last).In(now.Location()).Add(4 * time.Hour)
		if regular.After(t) {
			t = regular
		}
	}
	if t.Hour() >= 22 {
		t = t.AddDate(0, 0, 1)
		return time.Date(t.Year(), t.Month(), t.Day(), 8, 0, 0, 0, t.Location())
	}
	if t.Hour() < 8 {
		return time.Date(t.Year(), t.Month(), t.Day(), 8, 0, 0, 0, t.Location())
	}
	return t
}
func (a *Engine) roamView() Object {
	l := a.st.Real.Roam
	mode := a.roamMode()
	now := a.now()
	th := a.st.Settings.Threads
	ready := th.searchReady(now)
	ok := mode != "" || ready
	next := int64(0)
	if (mode != "" || th.connected()) && !l.Off && a.st.Settings.Auto && !a.st.Paused {
		if !ok {
			now = time.UnixMilli(th.SearchRetry).In(now.Location())
		}
		next = nextDiscussion(l.Last, now).UnixMilli()
	}
	// Earlier builds saved setup instructions in the last scan's notice.
	message := strings.ReplaceAll(l.Message, threads.ErrSearchPermission.Error(), "")
	message = strings.ReplaceAll(message, "Threads search was unavailable. Check your connection and search permission.", "")
	return Object{
		"Available": ok, "Mode": mode, "Busy": a.busy["roam"], "Enabled": !l.Off,
		"ThreadsReady": ready, "ThreadsLimited": th.connected() && !ready,
		"Last": l.Last, "Next": next, "Message": strings.TrimSpace(message), "Queries": l.Queries,
		"Scanned": l.Scanned, "Communities": l.Communities, "Muted": l.Muted, "Items": l.Items,
	}
}
func (a *Engine) roamCommand(method string, p Params) (any, error) {
	if !a.st.Live || a.backup.restoring || p.phone != nil || p.telegram != nil {
		return nil, ErrStale
	}
	if method == "roamScan" {
		return true, a.startDiscussions(false)
	}
	now := a.now()
	err := a.mutate(func(s *State, b *Board) error {
		l := &b.Roam
		switch method {
		case "roamOptions":
			l.Off = !p.Enabled
			return nil
		case "roamMute":
			if !strings.HasPrefix(p.Name, "r/") || !slices.ContainsFunc(l.Items, func(x roamItem) bool { return x.Community == p.Name }) {
				return ErrStale
			}
			if len(l.Muted) >= 100 {
				return errors.New("Unmute a community to make room.")
			}
			l.Muted = append(l.Muted, p.Name)
			sort.Strings(l.Muted)
			l.clean(now)
			return nil
		case "roamUnmute":
			l.Muted = slices.DeleteFunc(l.Muted, func(name string) bool { return name == p.Name })
			return nil
		}
		i := slices.IndexFunc(l.Items, func(x roamItem) bool { return x.ID == p.ID && x.Rev == p.Rev })
		if i < 0 {
			return ErrStale
		}
		x := &l.Items[i]
		switch method {
		case "roamSave":
			body := strings.TrimSpace(p.Body)
			if body == "" || utf8.RuneCountInString(body) > 900 || strings.ContainsRune(body, 0) || x.Community == "Threads" && editor.ThreadsWeight(body) > 460 {
				return errors.New("Keep the reply within 900 characters on Reddit or 460 on Threads.")
			}
			for i := range b.Cards {
				c := &b.Cards[i]
				if c.Kind == "discussion" && c.EvidenceID == x.ID && c.Day == day(now) {
					if c.Status != "review" || a.revising == c.ID {
						return ErrStale
					}
					c.PreviousBody = c.Body
					c.Body = body
					c.Rev++
				}
			}
			x.Reply = body
			x.Edited = true
			x.Rev++
		case "roamDismiss", "roamUseful":
			if l.Signals == nil {
				l.Signals = make(map[string]roamSignal)
			}
			if method == "roamUseful" && x.Useful {
				x.Useful = false
				delete(l.Signals, x.ID)
				x.Rev++
				return nil
			}
			l.Signals[x.ID] = roamSignal{At: now.UnixMilli(), Community: x.Community, Topic: digest([]byte(strings.ToLower(x.Query))), Useful: method == "roamUseful"}
			if method == "roamDismiss" {
				l.Items = slices.Delete(l.Items, i, i+1)
			} else {
				x.Useful = true
				x.Rev++
			}
		default:
			return ErrStale
		}
		return nil
	})
	if err == nil && method == "roamOptions" && a.cancelRoam != nil {
		a.cancelRoam()
	}
	return true, err
}
func (a *Engine) scheduleDiscussions(brief bool) {
	if !a.st.Live || a.st.Paused || a.st.Real.Roam.Off || len(a.busy) > 0 || a.active != "" || a.backup.restoring {
		return
	}
	now := a.now()
	last := a.st.Real.Roam.Last
	if brief {
		if last > 0 && day(time.UnixMilli(last).In(now.Location())) == day(now) {
			return
		}
	} else if !a.st.Settings.Auto || nextDiscussion(last, now).After(now) {
		return
	}
	if a.deliveryNearLocked(now) {
		return
	}
	_ = a.startDiscussions(true)
}
func (a *Engine) startDiscussions(automatic bool) error {
	if !a.st.Live || a.st.Paused || a.backup.restoring || len(a.busy) > 0 || a.active != "" || a.deliveryNearLocked(a.now()) {
		return errors.New("Resume Circle and wait for the active task or scheduled delivery to finish.")
	}
	cfg := a.st.Settings
	src := &a.st.Real
	l := src.Roam
	if automatic && l.Off {
		return ErrStale
	}
	mode := a.roamMode()
	now := a.now()
	searchThreads := cfg.Threads.searchReady(now)
	if mode == "" && !searchThreads {
		if cfg.Threads.connected() {
			return errors.New("Threads search is temporarily unavailable.")
		}
		return errors.New("Connect Circle Bridge " + bridge.TabVersion + " or a Threads account.")
	}
	l.Muted = slices.Clone(l.Muted)
	l.Items = slices.Clone(l.Items)
	l.Signals = maps.Clone(l.Signals)
	job := roamBatch{now: now, previous: l}
	switch mode {
	case "Chrome":
		job.read = roamBrowser{a, a.Hello.Installation, a.bridgeSession}
	case "Reddit API":
		job.read = &sources.RedditReader{Access: cfg.Reddit}
	}
	if searchThreads {
		client := a.threadsClient
		job.threads = func(ctx context.Context, query string, at time.Time) ([]threads.Match, error) {
			return client.Search(ctx, cfg.Threads.Token, cfg.Threads.Profile, query, at)
		}
	}
	staleLocked := func() bool {
		current := a.st.Settings
		return !a.st.Live || a.st.Paused || a.backup.restoring || current.Account != cfg.Account || current.XAccount != cfg.XAccount ||
			current.Reddit != cfg.Reddit || searchThreads && (current.Threads.Token != cfg.Threads.Token || current.Threads.Profile != cfg.Threads.Profile || current.Threads.Checked != cfg.Threads.Checked) ||
			writerIdentity(current) != writerIdentity(cfg) || automatic && a.st.Real.Roam.Off
	}
	if cfg.hasWriter() {
		voice, network := src, ""
		if cfg.Account == "" && cfg.XAccount != "" {
			voice = &Board{Voice: src.XVoice, Samples: src.XSamples}
			network = "x"
		}
		writer := a.writer(cfg)
		job.writer = writer
		job.evidence = src.discussionSearchBrief(now, mode != "")
		job.planner = func(ctx context.Context, brief editor.RoamSearchBrief) ([]string, error) {
			terms, err := writer.PlanDiscussionSearch(ctx, brief)
			if err != nil {
				return nil, err
			}
			// Planning may have yielded while the owner changed accounts or paused.
			a.mu.Lock()
			defer a.mu.Unlock()
			if ctx.Err() != nil || staleLocked() {
				return nil, ErrStale
			}
			return terms, nil
		}
		job.brief = editor.RoamBrief{Style: src.authorStyle(voice, network, cfg.Style), Samples: strings.Split(voice.Samples, "\n\n")}
	} else {
		job.terms = l.topics(src, now)
		if len(job.terms) == 0 {
			return errors.New("No current public topics are available.")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	a.cancelRoam = cancel
	a.busy["roam"] = true
	a.changed()
	go func() {
		defer cancel()
		result := job.collect(ctx)
		if job.writer != nil {
			result.researchReplies(ctx, cfg, job, a.deepPublic)
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(a.busy, "roam")
		a.cancelRoam = nil
		if ctx.Err() == context.Canceled || staleLocked() {
			a.changed()
			return
		}
		if ctx.Err() != nil {
			result.note("The scan reached its time limit. Earlier matches are still available.")
		}
		now := a.now()
		err := a.mutate(func(s *State, b *Board) error {
			if result.searchDenied {
				s.Settings.Threads.SearchRetry = now.Add(24 * time.Hour).UnixMilli()
			}
			l := &b.Roam
			l.merge(result, now)
			if job.planner != nil && len(result.queries) == 0 {
				b.log(now, "Discussion search skipped", l.Message, "")
				return nil
			}
			b.queueDiscussions(now)
			b.log(now, "Discussions checked", fmt.Sprintf("%d posts across %d Reddit communities. %d discussions available.", l.Scanned, l.Communities, len(l.Items)), "")
			return nil
		})
		if err != nil {
			a.emit("notice", "Couldn’t save this discussion scan.")
			a.changed()
		}
	}()
	return nil
}
func (l *roamLog) merge(r roamResult, now time.Time) {
	l.Last = now.UnixMilli()
	l.Queries = r.queries
	l.Scanned = r.count
	l.Communities = r.communities
	l.Message = clip(strings.Join(r.notices, " "), 450)
	// Keep manual work during concurrent scans, and never resurrect a
	// dismissed discussion or a muted community on the next refresh.
	var fresh, kept, older []roamItem
	added := map[string]bool{}
	for _, v := range l.Items {
		if v.Edited || v.Useful {
			kept = append(kept, v)
			added[v.ID] = true
		}
	}
	for _, v := range r.items {
		if added[v.ID] || slices.Contains(l.Muted, v.Community) {
			continue
		}
		if mark, ok := l.Signals[v.ID]; ok {
			if !mark.Useful {
				continue
			}
			v.Useful = true
		}
		if old := slices.IndexFunc(l.Items, func(row roamItem) bool { return row.ID == v.ID }); old >= 0 {
			v.Rev = l.Items[old].Rev + 1
		}
		added[v.ID] = true
		fresh = append(fresh, v)
	}
	for _, v := range l.Items {
		if !added[v.ID] {
			older = append(older, v)
		}
	}
	items := append(append(kept, fresh...), older...)
	l.Items = slices.DeleteFunc(items, func(v roamItem) bool { return r.drop[v.ID] })
	l.clean(now)
	l.Items = l.Items[:min(len(l.Items), max(8, len(kept)))]
}

// Research only the discussions selected for an answer, at most four.
// Keep unanswered threads discoverable, but never queue the preliminary
// answer if the research or the final draft failed.
func (r *roamResult) researchReplies(ctx context.Context, cfg Config, job roamBatch, lookup writingLookup) {
	brief := job.brief
	brief.Candidates = nil
	selected := map[string]*roamItem{}
	for i := range r.items {
		x := &r.items[i]
		if x.Reply == "" {
			continue
		}
		report, err := lookup(ctx, cfg, publicWritingSeed("reply", x.Title, x.Excerpt))
		if err == nil && report.Key == "" {
			continue // Research disabled.
		}
		x.Reply = ""
		if err != nil {
			r.note("Some discussions have no supported answer yet.")
			continue
		}
		x.ResearchKey = report.Key
		selected[x.ID] = x
		brief.Candidates = append(brief.Candidates, editor.RoamCandidate{
			ID: x.ID, Community: x.Community, Match: x.Query, Title: x.Title, Excerpt: x.Excerpt,
			Replies: x.Replies, Comments: x.Comments, Evidence: report.writingEvidence(),
		})
	}
	if len(brief.Candidates) == 0 {
		return
	}
	ideas, err := job.writer.Roam(ctx, brief)
	if err != nil {
		r.note("The writer could not finish the researched replies.")
		return
	}
	for _, idea := range ideas {
		if x := selected[idea.ID]; x != nil && idea.Reply != "" {
			x.Reply, x.Why, x.Gap = idea.Reply, idea.Why, idea.Gap
			delete(selected, idea.ID)
		}
	}
}
