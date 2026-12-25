package app

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/local/circle/internal/creative"
	"github.com/local/circle/internal/editor"
)

// Review cards are the durable queue. On a restart the first tick discovers
// unfinished work again. Only backoff and provider handles live in memory.
type giphyWorker struct {
	search  func(context.Context, string) ([]creative.Match, error)
	fetch   func(context.Context, string, string, bool) (reactionMedia, error)
	active  *giphyTask
	cancel  context.CancelFunc
	retries map[string]giphyRetry
}
type giphyRetry struct {
	rev, count int
	after      time.Time
	queries    []string
}
type giphyTask struct {
	fallback, previousAlt, previousQuery    string
	id, day, owner, writer, format, session string
	rev, formatRev                          int
	still                                   bool
	input                                   editor.CreativeInput
	queries                                 []string
	scores                                  map[string]int
}

func (w *giphyWorker) waiting() map[string]int64 {
	out := map[string]int64{}
	for id, r := range w.retries {
		out[id] = r.after.UnixMilli()
	}
	return out
}

// Only deterministic, pre-submit media failures may create a new draft.
// A changed audience, interrupted send, uncertain receipt or partial post
// must stay in the normal reconciliation flow.
func (c Card) canRecoverGiphy() bool {
	if c.Status != "failed" || c.Kind != "post" || c.FormatID != "" || c.Publish == nil || c.Publish.Kind != "video" || !gifID.MatchString(c.GiphyID) || c.GiphyQuery == "" || c.Permalink != "" || c.SourceReceipt != "" || len(c.ThreadReceipts) > 0 || c.RetryFrom == "unknown" {
		return false
	}
	if c.RetrySeal != "" {
		if c.retrySeal() != c.RetrySeal {
			return false
		}
	} else if c.Approved <= 0 || c.ApprovedHash == "" || c.hash() != c.ApprovedHash {
		return false
	}
	return c.Network == "" && strings.HasPrefix(c.Result, "Cannot verify the edited LinkedIn video. Media panels ") ||
		c.Network == "x" && c.Result == "X did not finish processing the video."
}

func (a *Engine) giphyEligible(c *Card, now time.Time) bool {
	if c == nil || !a.giphyOnly || !a.st.Live || a.st.Paused || a.backup.restoring ||
		(c.Status != "review" && !c.canRecoverGiphy()) || c.Kind != "post" || c.Day != day(now) || c.Permalink != "" ||
		c.Manual || c.ID == a.revising || (c.Network != "" && c.Network != "x") {
		return false
	}
	cfg, b := a.st.Settings, &a.st.Real
	owner := cfg.Account
	if c.Network == "x" {
		owner = cfg.XAccount
	}
	if c.Account != owner {
		return false
	}
	if c.FormatID == "" {
		// Check automatic selections from the prior build once. Preserve all manual picks.
		return c.canRecoverGiphy() || c.GiphyID == "" || !c.GiphyChecked && c.GiphyQuery != "" && c.GiphyQuery != "reaction" && cfg.hasWriter()
	}
	it := b.formatItem(c.FormatID)
	return it != nil && it.CardID == c.ID && it.Day == c.Day && activeFormat(it.Format) && it.canClip() &&
		it.Motion == nil && it.Bound == formatSeal(*c) && (it.PartnerID == "" || it.Consent && b.partnerValid(*it))
}

func (t *giphyTask) current(a *Engine, now time.Time) bool {
	b := &a.st.Real
	c := b.card(t.id)
	if !a.giphyEligible(c, now) || c.Rev != t.rev || c.Day != t.day || c.Account != t.owner || c.FormatID != t.format ||
		writerIdentity(a.st.Settings) != t.writer || (c.FormatID == "" && (c.giphyStill() || a.localBrowser() || c.canRecoverGiphy()) != t.still || t.fallback != "" && (!c.canRecoverGiphy() || c.GiphyID != t.fallback || c.Alt != t.previousAlt)) {
		return false
	}
	if t.format == "" {
		return true
	}
	it := b.formatItem(t.format)
	return it.Rev == t.formatRev && (it.Concepts == nil && t.session == "" || it.Concepts != nil && it.Concepts.ID == t.session)
}

// Called with the engine lock after commits and by the workspace scheduler.
// Serial selection keeps two simultaneous drafts from picking the same clip.
func (a *Engine) kickGiphy() {
	w := a.memes
	if w == nil {
		return
	}
	now := a.now()
	if w.active != nil {
		if !w.active.current(a, now) {
			w.cancel()
		}
		return
	}
	b, cfg := &a.st.Real, a.st.Settings
	for id, r := range w.retries {
		c := b.card(id)
		if c == nil || c.Rev != r.rev || c.Day != day(now) || !c.canRecoverGiphy() && (c.Status != "review" || c.GiphyID != "" && c.GiphyChecked) {
			delete(w.retries, id)
		}
	}
	for i := range b.Cards {
		c := &b.Cards[i]
		if !a.giphyEligible(c, now) {
			continue
		}
		retry := w.retries[c.ID]
		if now.Before(retry.after) {
			continue
		}
		body, _, _ := strings.Cut(c.Body, "\n\n@")
		t := &giphyTask{id: c.ID, day: c.Day, rev: c.Rev, format: c.FormatID, owner: c.Account, writer: writerIdentity(cfg),
			still: c.giphyStill() || a.localBrowser(), queries: retry.queries, scores: map[string]int{},
			input: editor.CreativeInput{GiphyOnly: true, Topic: c.Title, Detail: body, Network: c.Network, Taste: b.Formats.examples()}}
		if c.canRecoverGiphy() {
			t.still, t.fallback, t.previousAlt, t.previousQuery = true, c.GiphyID, c.Alt, c.GiphyQuery
		}
		if it := b.formatItem(t.format); it != nil {
			t.still = false
			t.formatRev = it.Rev
			t.input.Topic, t.input.Detail, t.input.Audience = it.Topic, it.Draft.Body, it.Audience
			if it.Concepts != nil {
				t.session = it.Concepts.ID
				t.queries = reactionQueries(t.input, it.Concepts.CreativeRound)
			}
		}
		for _, v := range b.Formats.giphyRatings() {
			if t.scores[v.Asset] != 0 {
				continue
			}
			t.scores[v.Asset] = -100
			if v.Like {
				t.scores[v.Asset] = 10
			}
		}
		for _, other := range b.Cards {
			if other.Day != c.Day {
				continue
			}
			id := other.GiphyID
			if it := b.formatItem(other.FormatID); it != nil && it.Motion != nil {
				id = it.Motion.Ref
			}
			if id != "" {
				t.scores[id] -= 30
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 115*time.Second)
		w.active, w.cancel = t, cancel
		go a.matchGiphy(ctx, t, cfg)
		return
	}
}

var reactionPhrase = regexp.MustCompile("^[a-zA-Z]+( [a-zA-Z]+){1,4}$")

// Prefer the critic's winner and other kept options. A veto or an unavailable
// writer falls back to public reaction phrases, never raw post excerpts.
func reactionQueries(in editor.CreativeInput, round editor.CreativeRound) []string {
	var queries []string
	seen := map[string]bool{}
	add := func(q string) {
		q = strings.ToLower(strings.Join(strings.Fields(q), " "))
		if !seen[q] && len(q) <= 60 && reactionPhrase.MatchString(q) {
			queries = append(queries, q)
			seen[q] = true
		}
	}
	if pick, ok := round.Winner(); ok && pick.Kind == "gif" {
		add(pick.Query)
	}
	for i, c := range round.Ideas {
		if c.Kind != "gif" || i >= len(round.Reviews) {
			continue
		}
		if round.Reviews[i].Decision == "keep" {
			add(c.Query)
		} else {
			seen[strings.ToLower(c.Query)] = true
		}
	}
	text := strings.ToLower(in.Topic + " " + in.Detail)
	for _, rule := range []struct{ words, query string }{
		{"waiting|delayed|deadline|still loading|too slow|latency", "still waiting"},
		{"automation|automated|manual check|spreadsheet|paperwork|approval", "office facepalm"},
		{"meeting|calendar|standup|inbox|email|zoom call", "office eye roll"},
		{"money|price|cost|expensive|budget|discount|billing|revenue|spend", "checking wallet"},
		{"error|bug |broken|crash|outage|incident|failure|debug", "frustrated computer"},
		{"launched|milestone|congrats|celebrate|finally|success", "happy dance"},
		{"scale|traffic|growth|growing|increase|doubled", "mind blown"},
		{"security|risk|privacy|trust|fraud|suspicious", "suspicious look"},
		{"design|feedback|review|decision|strategy|question", "thinking hard"},
		{"software|code|data|developer|model|agent|robot| ai ", "computer reaction"},
	} {
		for _, word := range strings.Split(rule.words, "|") {
			if strings.Contains(text, word) {
				add(rule.query)
				break
			}
		}
	}
	add("interesting reaction")
	add("thinking reaction")
	add("raised eyebrow")
	return queries
}

func (w *giphyWorker) selectReaction(ctx context.Context, t *giphyTask) (reactionMedia, string) {
	tried := map[string]bool{}
	var repeats []creative.Match
	var repeatQuery string
	fetch := func(q string, hits []creative.Match, repeat bool) (reactionMedia, bool) {
		for _, hit := range hits {
			if ctx.Err() != nil {
				break
			}
			if !gifID.MatchString(hit.ID) || tried[hit.ID] || t.scores[hit.ID] <= -100 {
				continue
			}
			if !repeat && t.scores[hit.ID] < 0 {
				if repeatQuery == "" {
					repeatQuery = q
				}
				if q == repeatQuery {
					repeats = append(repeats, hit)
				}
				continue
			}
			tried[hit.ID] = true
			alt := strings.TrimSpace(hit.Title)
			if !publishText(alt, 300) || linkRE.MatchString(alt) {
				alt = "GIPHY reaction · " + q
			}
			attempt, cancel := context.WithTimeout(ctx, 7*time.Second)
			m, err := w.fetch(attempt, hit.ID, alt, t.still)
			cancel()
			if err == nil {
				return m, true
			}
		}
		return reactionMedia{}, false
	}
	for _, q := range t.queries[:min(len(t.queries), 5)] {
		if ctx.Err() != nil {
			break
		}
		lookup, cancel := context.WithTimeout(ctx, 7*time.Second)
		hits, err := w.search(lookup, q)
		cancel()
		if err != nil {
			continue
		}
		score := func(hit creative.Match) int {
			n := t.scores[hit.ID]
			for _, word := range strings.Fields(q) {
				if word != "reaction" && strings.Contains(strings.ToLower(hit.Title), word) {
					n++
				}
			}
			return n
		}
		slices.SortStableFunc(hits, func(x, y creative.Match) int { return score(y) - score(x) })
		if m, ok := fetch(q, hits, false); ok {
			return m, q
		}
	}
	if m, ok := fetch(repeatQuery, repeats, true); ok {
		return m, repeatQuery
	}
	return reactionMedia{}, ""
}

func (a *Engine) matchGiphy(ctx context.Context, t *giphyTask, cfg Config) {
	w := a.memes
	var plan editor.CreativeRound
	if t.fallback == "" && len(t.queries) == 0 {
		if cfg.hasWriter() {
			review, cancel := context.WithTimeout(ctx, 50*time.Second)
			plan, _ = a.writer(cfg).Concepts(review, t.input)
			cancel()
		}
		t.queries = reactionQueries(t.input, plan)
	}
	var m reactionMedia
	var q string
	if t.fallback != "" {
		frame, e := w.fetch(ctx, t.fallback, t.previousAlt, true)
		if e == nil && frame.id == t.fallback && len(frame.still) > 0 && len(frame.clip) == 0 {
			m, q = frame, t.previousQuery
		}
	} else if cfg.hasWriter() {
		m, q = w.judgeFrames(ctx, t, a.writer(cfg))
	}
	reviewed := m.id != ""
	if !reviewed && t.fallback == "" {
		m, q = w.selectReaction(ctx, t)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	if ctx.Err() != context.Canceled && t.current(a, now) {
		saved := false
		if m.id != "" && ctx.Err() == nil {
			err := a.mutate(func(s *State, b *Board) error {
				c := b.card(t.id)
				if t.fallback != "" {
					if !c.canRecoverGiphy() {
						return ErrStale
					}
					c.Status, c.ApprovedHash, c.RetryFrom, c.RetrySeal, c.Result = "review", "", "", "", ""
					c.At, c.Approved, c.Expires = 0, 0, 0
				}
				c.Rev++
				c.GiphyChecked = true
				if c.GiphyID != "" && !reviewed {
					// Keep the existing choice if a visual check was unavailable.
					return nil
				}
				if t.format != "" {
					it := b.formatItem(t.format)
					it.Motion = &motionClip{Provider: "giphy", Ref: m.id, Hash: digest(m.clip), Alt: m.alt, Automatic: true}
					it.Rev++
					if it.Concepts == nil && len(plan.Ideas) == 5 {
						it.Concepts = &conceptSession{ID: id(), Topic: it.Topic, Audience: it.Audience, Network: it.Network, Package: it.ID, Rev: it.Rev, At: now.UnixMilli(), Brief: conceptKey(it.Topic, it.Draft.Body, it.Audience, it.Network), CreativeRound: plan}
						b.Formats.remember(*it.Concepts)
					}
					c.Alt, c.Image, c.GiphyQuery = m.alt, nil, ""
					c.Publish = &Publication{Kind: "video", Title: it.Motion.title(), FormatRev: it.Rev, Assets: []PublicationAsset{m.asset()}}
					it.Bound = formatSeal(*c)
				} else {
					c.GiphyQuery = q
					m.apply(c)
				}
				if err := c.validate(); err != nil {
					return err
				}
				if err := b.guardPackage(*c, now); err != nil {
					return err
				}
				action := "GIPHY meme attached"
				if reviewed {
					action = "GIPHY preview checked and attached"
				}
				if t.fallback != "" {
					action = "GIPHY still prepared for fresh approval after video upload failed"
				}
				b.log(now, action, c.Title, "")
				return nil
			})
			saved = err == nil
		}
		if saved {
			delete(w.retries, t.id)
		} else {
			if w.retries == nil {
				w.retries = map[string]giphyRetry{}
			}
			n := w.retries[t.id].count
			delay := []time.Duration{20 * time.Second, time.Minute, 3 * time.Minute, 10 * time.Minute}
			w.retries[t.id] = giphyRetry{rev: t.rev, count: n + 1, after: now.Add(delay[min(n, len(delay)-1)]), queries: t.queries}
		}
	}
	w.cancel()
	w.active, w.cancel = nil, nil
	a.kickGiphy()
	a.changed()
}
