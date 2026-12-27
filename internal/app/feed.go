package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
)

// The archive has a separate encrypted table. The rolling workspace and its
// revision/approval transactions never need to rewrite a year's worth of posts.
type feedDB interface {
	FeedPut(map[string][]byte, map[string]int64) error
	FeedEach(int64, func(string, int64, []byte) error) error
	FeedGet(string) ([]byte, error)
	FeedPrune(int64, []string) error
}
type feedParticipant struct{ Name, Profile string }
type feedExtra struct {
	Connected                      bool
	Links, Images, Frames          []string
	Caption, Media                 string
	Likes, Comments, Views, Shares int
	Discussants                    []feedParticipant
}
type feedPost struct {
	compact bool
	Observation
	Site, Owner                       string
	Extra                             *feedExtra
	Insight                           editor.FeedInsight
	Analyzed, Updated, Alerted, Retry int64
	Rate                              float64
	Attempts                          int
	Status                            string
}
type feedScan struct {
	Adaptive                                              bool `json:",omitempty"`
	Scheduled, RecoveryCheck                              bool
	Covered, Carried                                      int
	Unlinked, Window                                      int
	Actual, Code, Tab, Version                            string
	ElapsedMs, ReadMs, Returned, Eligible, Skipped, Fresh int
	Resumed, Failed                                       bool
	Site, Lane, Stop, Owner                               string
	When                                                  int64
	Batches, Seen, New, Known                             int
	Partial, Deep                                         bool
}

func feedWindow(site string, deep bool) int {
	_ = site
	_ = deep
	return 0
}

func (s *feedScan) reachedWindow(req feedRequest, site string) bool {
	_ = s
	_ = req
	_ = site
	// Completion and coverage are interpreted by the reader agent.
	return false
}

func (s feedScan) shortWithExcerpts() bool {
	_ = s
	return false
}

// An unavailable checkpoint decision is distinct from an explicit stop.
// Only a successfully returned read with saved rows can contribute links.
func (s feedScan) carriesProgress() bool {
	_ = s
	return false
}

// Each eligible post and its scan share one archive transaction timestamp.
// A later sighting can move a post to a newer transaction. Count only
// links that are still present at an unambiguous checkpoint in this run
// of short reads. Always require fresh evidence in the current read.
func (f *feedRuntime) priorWindow(site, owner string, req feedRequest, now time.Time) map[string]bool {
	_ = f
	_ = site
	_ = owner
	_ = req
	_ = now
	// The native layer does not reconstruct a cursor or claim lane coverage.
	// The next reader turn receives bounded archive context and decides whether
	// to revisit any visible material.
	return nil
}

type feedRecord struct {
	Post *feedPost `json:",omitempty"`
	Scan *feedScan `json:",omitempty"`
}
type feedTask struct {
	cancel    context.CancelFunc
	signature string
}
type adviceTask struct{ key, signature string }
type feedRuntime struct {
	loading, started bool
	turn             int
	posts            map[string]*feedPost
	scans            []feedScan
	running          map[string]*feedTask
	pendingAdvice    []adviceTask
	owners           [2]string
	status, pruned   string
	blocked, dirty   bool
	trends, discover []Object
	computed         int64
	backoff          int64
	rejected         int
}

// A rejected analysis has its own persistent retry clock. Keep other
// posts moving unless an entire run of three responses fails validation.
// Never shorten a shared cooldown, including when a late result succeeds.
func (f *feedRuntime) analysisResult(now time.Time, success, contentError bool) {
	if success {
		f.rejected = 0
		return
	}
	if contentError {
		f.rejected++
		if f.rejected < 3 {
			return
		}
	}
	f.rejected = 0
	f.backoff = max(f.backoff, now.Add(time.Minute).UnixMilli())
}

func feedOwners(cfg Config) [2]string { return [2]string{cfg.Account, cfg.XAccount} }
func feedKey(site, owner, raw string) string {
	return digest([]byte(site + "\x00" + owner + "\x00" + raw))
}
func (a *Engine) feedError() {
	a.feed.status = "Could not read or save encrypted feed history. Check storage and restart Circle."
	a.feed.blocked = true
}

// Do not make the initial Mac render wait for a year of authenticated
// records. No feed writes can start before this index is ready.
func (a *Engine) restoreLargeFeed() {
	if !a.feed.loading || a.feed.started {
		return
	}
	a.feed.started = true
	snapshot := &Engine{st: State{Settings: a.st.Settings}, db: a.db, now: a.now}
	go func() {
		snapshot.loadFeed()
		a.mu.Lock()
		defer a.mu.Unlock()
		if snapshot.feed.owners != feedOwners(a.st.Settings) {
			a.loadFeed()
		} else {
			a.feed = snapshot.feed
		}
		a.kickFeed()
		a.emit("changed", nil)
	}()
}

// Keep the evidence needed by long-range analytics. Older, completed
// interpretations stay encrypted on disk and are loaded again on demand.
func (p *feedPost) compactInsight() {
	if p.Analyzed == 0 || p.compact {
		return
	}
	p.Insight = editor.FeedInsight{Topics: p.Insight.Topics}
	p.Extra.Links = nil
	p.Extra.Caption = ""
	p.compact = true
}
func (a *Engine) loadFeed() {
	cfg := a.st.Settings
	f := &a.feed
	*f = feedRuntime{posts: map[string]*feedPost{}, running: map[string]*feedTask{}, owners: feedOwners(cfg), dirty: true}
	db, ok := a.db.(feedDB)
	if !ok {
		return
	}
	cutoff := a.now().AddDate(-1, 0, 0).UnixMilli()
	compactBefore := a.now().Add(-72 * time.Hour).UnixMilli()
	var stale []string
	err := db.FeedEach(cutoff, func(k string, at int64, data []byte) error {
		var r feedRecord
		if json.Unmarshal(data, &r) != nil {
			return errors.New("invalid feed record")
		}
		if s := r.Scan; s != nil {
			if s.Owner == "" || cfg.ownerID(s.Site).profile != s.Owner {
				stale = append(stale, k)
				return nil
			}
			if len(f.scans) < 128 {
				f.scans = append(f.scans, *s)
			}
			return nil
		}
		p := r.Post
		if p == nil || p.Seen != at || feedKey(p.Site, p.Owner, p.URL) != k || p.Extra == nil {
			return errors.New("invalid feed post")
		}
		// Archive rows are scoped to the currently connected owner. This is a
		// privacy boundary, while the agent still decides what the row means.
		if p.Owner == "" || cfg.ownerID(p.Site).profile != p.Owner {
			stale = append(stale, k)
			return nil
		}
		if len(f.posts) >= 2000 && max(p.Alerted, p.Updated) < compactBefore {
			p.compactInsight()
		}
		f.posts[k] = p
		p.Extra.Images = nil
		p.Extra.Frames = nil
		return nil
	})
	if err != nil || db.FeedPrune(cutoff, stale) != nil {
		a.feedError()
		return
	}
	f.pruned = day(a.now())
}
func (a *Engine) syncFeed() {
	if a.feed.loading {
		return
	}
	f := &a.feed
	cfg := a.st.Settings
	if f.posts == nil {
		a.loadFeed()
	}
	for k, t := range f.running {
		if p := f.posts[k]; p == nil || !a.canAnalyzeFeed() || a.feedSignature(p) != t.signature {
			t.cancel()
			delete(f.running, k)
		}
	}
	if f.owners != feedOwners(cfg) {
		for _, t := range f.running {
			t.cancel()
		}
		a.loadFeed()
	}
	if f.pruned != day(a.now()) && !f.blocked {
		cutoff := a.now().AddDate(-1, 0, 0).UnixMilli()
		if db, ok := a.db.(feedDB); ok && db.FeedPrune(cutoff, nil) != nil {
			a.feedError()
			return
		}
		compactBefore := a.now().Add(-72 * time.Hour).UnixMilli()
		recent := 0
		for _, p := range f.posts {
			if p.Seen >= compactBefore {
				recent++
			}
		}
		_, onDisk := a.db.(feedDB)
		for k, p := range f.posts {
			if p.Seen < cutoff {
				delete(f.posts, k)
				continue
			}
			if onDisk && recent >= 2000 && max(p.Alerted, p.Updated) < compactBefore {
				p.compactInsight()
			}
		}
		kept := f.scans[:0]
		for _, scan := range f.scans {
			if scan.When >= cutoff {
				kept = append(kept, scan)
			}
		}
		f.scans = kept
		f.pruned = day(a.now())
		f.dirty = true
	}
}
func (a *Engine) saveFeed(posts map[string]*feedPost, scan *feedScan) bool {
	f := &a.feed
	if f.blocked {
		return false
	}
	db, ok := a.db.(feedDB)
	if ok {
		rows := map[string][]byte{}
		at := map[string]int64{}
		for k, p := range posts {
			rows[k], _ = json.Marshal(feedRecord{Post: p})
			at[k] = p.Seen
		}
		if scan != nil {
			k := feedKey(scan.Site, scan.Owner, id())
			rows[k], _ = json.Marshal(feedRecord{Scan: scan})
			at[k] = scan.When
		}
		if db.FeedPut(rows, at) != nil {
			a.feedError()
			return false
		}
	}
	for k, p := range posts {
		if ok {
			p.Extra.Images = nil
			p.Extra.Frames = nil
		}
		f.posts[k] = p
	}
	if scan != nil {
		f.computed = 0
		f.scans = append([]feedScan{*scan}, f.scans...)
		f.scans = f.scans[:min(128, len(f.scans))]
		a.traceScan(scan)
		a.sendScanReport(*scan)
	}
	f.dirty = true
	return true
}

// Images are kept out of the long-lived in-memory index. Only the small
// analysis queue reads the pending pixels, which are erased on completion.
func (a *Engine) feedFull(k string, p *feedPost) (*feedPost, error) {
	db, ok := a.db.(feedDB)
	if !ok {
		return p, nil
	}
	raw, err := db.FeedGet(k)
	var r feedRecord
	if err != nil || json.Unmarshal(raw, &r) != nil || r.Post == nil || r.Post.Extra == nil ||
		r.Post.URL != p.URL || r.Post.Owner != p.Owner || r.Post.Seen != p.Seen {
		return nil, ErrStale
	}
	return r.Post, nil
}
func cleanFeedExtra(site string, x *feedExtra) *feedExtra {
	out := &feedExtra{}
	if x == nil {
		return out
	}
	for _, v := range x.Links[:min(len(x.Links), 5)] {
		if len(v) <= 2048 && sources.PublicURL(v) {
			out.Links = append(out.Links, v)
		}
	}
	for _, v := range x.Images[:min(len(x.Images), 6)] {
		if len(v) <= 4096 && sources.PublicURL(v) {
			out.Images = append(out.Images, v)
		}
	}
	for _, v := range x.Frames[:min(len(x.Frames), 2)] {
		const header = "data:image/jpeg;base64,"
		if !strings.HasPrefix(v, header) || len(v) > 180000 {
			continue
		}
		data, e := base64.StdEncoding.DecodeString(v[len(header):])
		if e != nil || len(data) < 12 || !bytes.HasSuffix(data, []byte{0xff, 0xd9}) {
			continue
		}
		cfg, e := jpeg.DecodeConfig(bytes.NewReader(data))
		if e == nil && cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= 8192 && cfg.Height <= 8192 {
			out.Frames = append(out.Frames, v)
		}
	}
	for _, v := range x.Discussants[:min(12, len(x.Discussants))] {
		if v.Name != "" && len(v.Name) <= 600 && v.Profile != "" && (site == "x" && normalizeXProfile(v.Profile) == v.Profile || site == "linkedin" && verifiedMemberURL(v.Profile)) {
			out.Discussants = append(out.Discussants, v)
		}
	}
	switch x.Media {
	case "image", "video", "carousel", "article", "document":
		out.Media = x.Media
	}
	out.Caption = clip(x.Caption, 3000)
	out.Likes = max(0, min(x.Likes, 10000000000))
	out.Shares = max(0, min(x.Shares, 10000000000))
	out.Comments = max(0, min(x.Comments, 10000000000))
	out.Views = max(0, min(x.Views, 100000000000))
	return out
}
func (x feedExtra) interactions() int { return x.Likes + x.Shares + x.Comments }
func (a *Engine) recordFeed(site string, req feedRequest, r Reply, now time.Time) error {
	return a.recordTimedFeed(site, req, r, now, feedTrace{})
}
func (a *Engine) recordTimedFeed(site string, req feedRequest, r Reply, now time.Time, trace feedTrace) error {
	f := &a.feed
	owner := a.st.Settings.ownerID(site).profile
	if owner == "" {
		if site == "linkedin" {
			owner = r.Account
		} else {
			owner = r.XAccount
		}
	}
	if owner == "" || r.Status != "ok" || !a.st.Live {
		return nil
	}
	when := now.UnixMilli()
	scan := feedScan{Site: site, Lane: req.Lane, Owner: owner, When: when, Deep: req.Deep, Stop: "No coverage report", Seen: len(r.Items), Partial: true}
	if s := r.Scan; s != nil {
		scan.Batches, scan.Seen, scan.Known, scan.Stop, scan.Partial = max(0, s.Batches), max(0, s.Seen), max(0, s.Known), clip(s.Stop, 100), s.Partial
		if site == "linkedin" {
			scan.Unlinked = max(len(r.Previews), feedBound(s.Unlinked))
		}
	}
	rows := map[string]*feedPost{}
	for _, item := range r.Items {
		// The reader agent owns attribution and interpretation. Keep only the
		// bounded observation envelope needed for archive persistence. A missing
		// permalink remains a read-only excerpt and is handled separately.
		o := item
		if strings.TrimSpace(o.ID) == "" && strings.TrimSpace(o.URL) == "" && strings.TrimSpace(o.Text) == "" {
			continue
		}
		o.ID = clip(o.ID, 500)
		o.URL = clip(o.URL, 2000)
		o.Author = clip(o.Author, 240)
		o.Profile = clip(o.Profile, 2000)
		o.Text = clip(o.Text, 20000)
		if o.ID == "" {
			o.ID = digest([]byte(strings.Join([]string{o.URL, o.Profile, o.Author, o.Text, o.Date}, "\x00")))
		}
		// A permalink is transport evidence. Never invent one from a text-only
		// excerpt because downstream delivery must never receive a fabricated
		// target. LinkedIn excerpts without links are stored separately above.
		if strings.TrimSpace(o.URL) == "" || !validURL(o.URL) ||
			site == "x" && !xPostRE.MatchString(o.URL) ||
			site == "linkedin" && !postRE.MatchString(o.URL) {
			continue
		}
		k := feedKey(site, owner, o.URL)
		if rows[k] != nil {
			continue
		}
		x := cleanFeedExtra(site, item.Details)
		if site == "linkedin" && item.Details != nil && item.Details.Connected && o.Degree == 0 && verifiedMemberURL(o.Profile) {
			o.Degree = 1
		}
		if a.st.Settings.FeedOffline {
			x.Images = nil
			x.Frames = nil
		}
		o.Details = nil
		o.Seen = when
		p := &feedPost{Observation: o, Site: site, Owner: owner, Updated: when, Extra: x, Status: "Queued"}
		if old := f.posts[k]; old != nil {
			if old.compact {
				var err error
				old, err = a.feedFull(k, old)
				if err != nil {
					a.feedError()
					return err
				}
			}
			p.Alerted = old.Alerted
			p.Seen = old.Seen
			if old.Text == p.Text && old.Profile == p.Profile && old.Public == p.Public {
				if o.Degree == 0 && old.Degree == 1 {
					p.Degree = 1
				}
				if p.Date == "" {
					p.Date = old.Date
				}
				if x.Caption == "" {
					x.Caption = old.Extra.Caption
				}
				if x.Media == "" {
					x.Media = old.Extra.Media
				}
				if len(x.Links) == 0 {
					x.Links = old.Extra.Links
				}
				if len(x.Discussants) == 0 {
					x.Discussants = old.Extra.Discussants
				}
				if item.Details == nil {
					*x = *old.Extra
				}
				p.Rate = old.Rate
				if elapsed := now.Sub(time.UnixMilli(old.Updated)); elapsed >= time.Minute {
					p.Rate = float64(max(0, x.interactions()-old.Extra.interactions())) / elapsed.Hours()
				}
				if x.Caption == old.Extra.Caption && x.Media == old.Extra.Media && strings.Join(x.Links, "\n") == strings.Join(old.Extra.Links, "\n") {
					p.Insight = old.Insight
					p.Analyzed = old.Analyzed
					p.Retry = old.Retry
					p.Attempts = old.Attempts
					p.Status = old.Status
					if p.Analyzed > 0 {
						x.Images = nil
						x.Frames = nil
					} else if len(x.Images) == 0 || len(x.Frames) == 0 {
						full, err := a.feedFull(k, old)
						if err != nil {
							a.feedError()
							return err
						}
						if len(x.Images) == 0 {
							x.Images = full.Extra.Images
						}
						if len(x.Frames) == 0 {
							x.Frames = full.Extra.Frames
						}
					}
				}
			}
		} else {
			scan.New++
		}
		rows[k] = p
	}
	scan.Eligible = len(rows)
	scan.Returned = len(r.Items)
	// Continuation and coverage depth are chosen by the reader agent. The
	// service records the supplied scan fields without imposing a local window.
	a.describeScan(&scan, r.Scan, trace, now)
	if !a.saveFeed(rows, &scan) {
		return errors.New("Feed archive unavailable. Check storage.")
	}
	a.syncFeed()
	a.kickFeed()
	a.emit("changed", nil)
	return nil
}

type feedRequest struct {
	Lane string
	Deep bool
}
type feedCtxKey struct{}
type feedAttemptKey struct{}
type feedAttemptLimitKey struct{}

func feedAttempt(ctx context.Context) (int, int) {
	attempt, _ := ctx.Value(feedAttemptKey{}).(int)
	limit, _ := ctx.Value(feedAttemptLimitKey{}).(int)
	return attempt, limit
}

func (a *Engine) xQueueClear(owner string) bool {
	for _, post := range a.feed.posts {
		if post.Site == "x" && post.Owner == owner && post.Analyzed == 0 {
			return false
		}
	}
	return true
}

// A partial pass still contributes verified items. Only a completed pass
// can advance that lane's date frontier. Ranked feeds often mix old and new.
func (a *Engine) prepareFeed(ctx context.Context, cmd Object, site string, now time.Time) (feedRequest, int64) {
	// A daily brief reads several agent-selected lanes on each network. The
	// reader may spend several minutes on a virtualized timeline before it
	// reaches notifications or own activity, so keep the browser request
	// aligned with the daily job budget instead of expiring the later lanes.
	deadline := now.Add(25 * time.Minute).UnixMilli()
	if cmd["source"] != "feed" {
		return feedRequest{}, deadline
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.Hello.Version != bridge.TabVersion || a.feed.blocked {
		return feedRequest{}, deadline
	}
	req, _ := ctx.Value(feedCtxKey{}).(feedRequest)
	// The agent chooses the live surface. The neutral label keeps direct reads
	// auditable without pretending that native code selected a feed lane.
	if req.Lane == "" {
		req.Lane = "agent"
	}
	since := now.Add(-7 * 24 * time.Hour)
	for _, s := range a.feed.scans {
		// The latest scan timestamp is context for the reader agent. Its
		// completion or coverage meaning is never inferred here.
		if s.Site == site && s.When <= now.UnixMilli() {
			since = time.UnixMilli(s.When).Add(-24 * time.Hour)
			break
		}
	}
	var posts []*feedPost
	for _, p := range a.feed.posts {
		if p.Site == site {
			posts = append(posts, p)
		}
	}
	sort.Slice(posts, func(i, j int) bool { return posts[i].Updated > posts[j].Updated })
	known := make([]string, 0, min(len(posts), 4000))
	for _, p := range posts[:min(4000, len(posts))] {
		known = append(known, p.URL)
	}
	plan := Object{"lane": req.Lane, "deep": req.Deep, "known": known}
	// A partial scan is evidence for the next reader turn. The agent decides
	// whether to resume, change lanes or start a fresh read. Native code only
	// carries the bounded checkpoint context into that decision.
	for _, s := range a.feed.scans {
		if s.Site != site || s.When > now.UnixMilli() {
			continue
		}
		if s.Partial || s.Failed {
			plan["resume"] = true
			plan["resumeSeen"] = max(0, min(s.Seen, 1000000))
		}
		break
	}
	// The reader agent owns lane selection, continuation and coverage depth.
	// The service forwards only the current archive context and bounded plan.
	cmd["feed"] = plan
	cmd["since"] = max(int64(0), since.UnixMilli())
	budget := 5 * time.Minute
	if req.Deep {
		// A deep reader may use the requested adaptive X depth of 120 screens.
		// Keep the deadline per network so the second network receives the same
		// agent-owned opportunity within the overall feed job.
		budget = 25 * time.Minute
	} else if site == "x" {
		budget = 10 * time.Minute
	}
	return req, now.Add(budget).UnixMilli()
}

// Bind the owner's explicit retry to the oldest deferred batch shown by
// this desktop. A new account, completed item or changed retry invalidates it.
func (a *Engine) feedRetryBatch(site string) ([]string, string) {
	f := &a.feed
	if (site != "linkedin" && site != "x") || !a.canAnalyzeFeed() || f.loading {
		return nil, ""
	}
	owner := a.st.Settings.ownerID(site)
	if owner.profile == "" {
		return nil, ""
	}
	var keys []string
	for k, p := range f.posts {
		if p.Site == site && p.Retry > 0 && p.Analyzed == 0 && f.running[k] == nil {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return nil, ""
	}
	sort.Slice(keys, func(i, j int) bool {
		x, y := f.posts[keys[i]].Retry, f.posts[keys[j]].Retry
		return x < y || x == y && keys[i] < keys[j]
	})
	keys = keys[:min(3, len(keys))]
	parts := []string{site, owner.profile, owner.installation}
	for _, k := range keys {
		parts = append(parts, k, fmt.Sprint(f.posts[k].Retry))
	}
	return keys, digest([]byte(strings.Join(parts, "\x00")))
}

func (a *Engine) retryFeedAnalysis(p Params) (any, error) {
	keys, key := a.feedRetryBatch(p.Site)
	if key == "" || p.ID != key {
		return nil, ErrStale
	}
	updates := map[string]*feedPost{}
	for _, k := range keys {
		// The index omits media. Reload the persisted post to preserve pending
		// images and frames in the same transaction that updates the queue.
		full, err := a.feedFull(k, a.feed.posts[k])
		if err != nil {
			return nil, err
		}
		if full.Retry != a.feed.posts[k].Retry || full.Analyzed != 0 {
			return nil, ErrStale
		}
		next := *full
		// Preserve an explicit retry marker even though the timestamp is cleared
		// before the normal scheduler picks the row up.
		next.Attempts = max(1, next.Attempts)
		next.Retry = 0
		next.Status = "Queued for another analysis"
		updates[k] = &next
	}
	if !a.saveFeed(updates, nil) {
		return nil, errors.New("Could not save the analysis queue.")
	}
	a.trace(p.Site, "OpenAI", "Feed", "Retry analysis", "info", fmt.Sprintf("%d queued", len(keys)))
	// The normal scheduler keeps its concurrency limit and provider cooldown.
	a.kickFeed()
	a.emit("changed", nil)
	return len(keys), nil
}
func (a *Engine) feedCommands(method string, p Params) (any, error) {
	if !a.st.Live {
		return nil, ErrStale
	}
	if method == "feedRetry" {
		return a.retryFeedAnalysis(p)
	}
	if method == "feedOptions" {
		err := a.mutate(func(s *State, b *Board) error {
			s.Settings.FeedDisabled = !p.Auto
			s.Settings.FeedQuiet = !p.Enabled
			s.Settings.FeedOffline = !p.Allow
			return nil
		})
		if err == nil {
			if !a.feed.blocked {
				a.feed.status = ""
			}
			a.feed.backoff = 0
			a.kickFeed()
		}
		return err == nil, err
	}
	if p.Site != "" && p.Site != "linkedin" && p.Site != "x" {
		return nil, errors.New("Choose LinkedIn or X.")
	}
	if a.Hello.Version != bridge.TabVersion {
		return nil, errors.New("Connect Circle Bridge " + bridge.TabVersion + " in Chrome.")
	}
	// Pairing and account identity are live observations for the reader agent.
	// A stale desktop marker must not prevent the agent from inspecting the
	// managed page and making the decision from current evidence.
	if a.feed.blocked {
		return nil, errors.New(a.feed.status)
	}
	if a.active != "" || a.deliveryNearLocked(a.now()) {
		return nil, errors.New("Chrome is working on another task or an approved action is due soon.")
	}
	// Scheduled jobs are created by Tick, never by a desktop request.
	p.Auto = false
	// Recovery depth and account meaning are selected by the feed agent from
	// current observations. The command only requests a recovery pass.
	return a.startJob("feedScan", p)
}

func (a *Engine) canAnalyzeFeed() bool {
	cfg := a.st.Settings
	return a.st.Live && !cfg.FeedDisabled && !a.feed.blocked && !a.busy["astra"] && cfg.hasWriter() && (cfg.OpenAI.Mode != "plan" || cfg.OpenAI.Active != "" && cfg.OpenAI.Blocked == "")
}
func (a *Engine) feedSignature(p *feedPost) string {
	if p == nil {
		return ""
	}
	c := a.st.Settings
	x := p.Extra
	var caption, media, links string
	if x != nil {
		caption, media, links = x.Caption, x.Media, strings.Join(x.Links, "\n")
	}
	owner := c.ownerID(p.Site)
	return digest([]byte(strings.Join([]string{writerIdentity(c), owner.profile, owner.installation, p.URL, p.Profile, p.Author, p.Text, caption, media, links, fmt.Sprint(p.Public, c.FeedOffline)}, "\x00")))
}
func (a *Engine) kickFeed() {
	f := &a.feed
	now := a.now()
	if !a.canAnalyzeFeed() || f.backoff > now.UnixMilli() || len(f.posts) == 0 {
		return
	}
	a.kickAdvice(now)
	// Two slots prioritize newly published material. Reserve the third for the
	// backlog so busy channels cannot starve the initial history pass.
	for len(f.running) < 3 {
		var k string
		var best int64
		for key, p := range f.posts {
			if p.Analyzed > 0 || p.Retry > now.UnixMilli() || f.running[key] != nil {
				continue
			}
			score := p.Seen
			if d, e := time.Parse(time.RFC3339, p.Date); e == nil && !d.After(now) {
				score = d.UnixMilli()
			}
			if f.turn%3 == 2 {
				score = -p.Seen
			}
			if k == "" || score > best {
				best = score
				k = key
			}
		}
		if k == "" {
			return
		}
		p, err := a.feedFull(k, f.posts[k])
		if err != nil {
			a.feedError()
			return
		}
		cfg := a.st.Settings
		star, connected := a.st.Real.feedRelationship(p.Profile)
		x := p.Extra
		in := editor.FeedInput{Site: p.Site, Author: p.Author, Body: p.Text, Date: p.Date, Retry: p.Attempts > 0 || p.Retry > 0,
			Context: fmt.Sprintf("As of %s. Tier 1 %t. Known connection %t. Public %t. Owner interests %s. Goals %s.", now.Format(time.RFC3339), star, connected, p.Public, clip(a.st.Real.profileRun(p.Site).Reading.Topics, 800), clip(a.st.Real.ownerAnswer("goals"), 400)),
			Metrics: fmt.Sprintf("Visible counts where available (zero can mean unknown). %d likes, %d comments, %d shares, %d views. %.1f new interactions/hour. Media %s.", x.Likes, x.Comments, x.Shares, x.Views, p.Rate, x.Media)}
		// Feed analysis uses the signed-in ChatGPT relay when the plan is
		// selected. The relay may spend several minutes producing a structured
		// response, especially when visual evidence is attached. Give the
		// provider enough time to finish so a collected feed does not remain in
		// the unavailable state solely because the desktop canceled early.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		task := &feedTask{cancel: cancel, signature: a.feedSignature(p)}
		f.turn++
		f.running[k] = task
		a.trace(p.Site, "OpenAI", "Feed", "Analyze post", "start", fmt.Sprintf("%d running", len(f.running)))
		go a.analyzeFeed(ctx, task, k, cfg, in, *x)
	}
}
func (a *Engine) analyzeFeed(ctx context.Context, t *feedTask, k string, cfg Config, in editor.FeedInput, x feedExtra) {
	defer t.cancel()
	failed := 0
	if !cfg.FeedOffline {
		in.Caption = x.Caption
		if len(x.Frames) != 0 {
			in.Context += fmt.Sprintf(" The first %d visuals are sampled video frames, not a full transcript.", len(x.Frames))
		}
		extra := sources.EnrichFeed(ctx, x.Links, x.Images)
		failed = extra.Failed
		in.Articles = extra.Articles
		size := 0
		for _, img := range append(append([]string{}, x.Frames...), extra.Images...) {
			if len(in.Images) < 8 && size+len(img) <= 6000000 {
				in.Images = append(in.Images, img)
				size += len(img)
			}
		}
		// A persisted retry already has the post text. Prefer that stable
		// observation when a prior CDN rendition or image relay was the reason
		// for deferral. Image evidence remains part of the initial pass, and a
		// retry with no readable text still keeps its images for the agent.
		if in.Retry && (in.Body != "" || in.Caption != "" || len(in.Articles) > 0) {
			in.Images = nil
		}
	}
	insight, err := a.writer(cfg).AnalyzeFeed(ctx, in)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.finishFeed(t, k, insight, failed, err)
}
func (a *Engine) currentFeedTarget(p *feedPost) bool {
	return p != nil && p.Analyzed > 0 && p.Public && p.URL != "" && p.Profile != "" && p.Author != "" && p.Text != ""
}
func (p *feedPost) adviceRequest() bool {
	return p.Analyzed > 0 && p.Insight.AdviceRequest && p.Insight.Confidence >= 75 && p.Insight.Opportunity != ""
}

func (a *Engine) hotFeed(p *feedPost, now time.Time) bool {
	d, e := time.Parse(time.RFC3339, p.Date)
	if e != nil || d.After(now) || now.Sub(d) > 6*time.Hour || a.st.Settings.FeedQuiet || !a.currentFeedTarget(p) {
		return false
	}
	return true
}

// Analysis often finishes during a daily scan or another draft. Keep only the
// evidence references in memory and recheck them before starting one writer.
func (a *Engine) kickAdvice(now time.Time) {
	f, b := &a.feed, &a.st.Real
	if len(f.pendingAdvice) == 0 || a.busy["daily"] || a.busy["monitor"] || a.busy["suggest"] || a.busy["captureOwner"] || a.busy["networkGrowth"] {
		return
	}
	if a.st.Settings.FeedQuiet || b.countDay(day(now)).general >= b.reviewLimit() {
		f.pendingAdvice = nil
		return
	}
	for len(f.pendingAdvice) > 0 {
		task := f.pendingAdvice[0]
		f.pendingAdvice = f.pendingAdvice[1:]
		p := f.posts[task.key]
		if p == nil || !p.adviceRequest() || a.feedSignature(p) != task.signature || !a.hotFeed(p, now) {
			continue
		}
		// Target relevance, relationship fit and cooldown meaning belong to the
		// connected agent. The Mac only forwards the bounded analyzed post.
		_, _ = a.startJob("suggest", Params{Live: true, ID: p.ID, Network: p.Site, feedProof: task.signature})
		return
	}
}

func (a *Engine) finishFeed(t *feedTask, k string, i editor.FeedInsight, failed int, err error) {
	f := &a.feed
	if f.running[k] != t {
		return
	}
	delete(f.running, k)
	old := f.posts[k]
	if !a.canAnalyzeFeed() || old == nil || a.feedSignature(old) != t.signature {
		return
	}
	now := a.now()
	p := *old
	x := *p.Extra
	p.Extra = &x
	if err != nil {
		full, readErr := a.feedFull(k, old)
		if readErr != nil {
			a.feedError()
			return
		}
		x = *full.Extra
		p.Attempts++
		p.Retry = now.Add(time.Minute * (1 << min(8, p.Attempts))).UnixMilli()
		f.analysisResult(now, false, editor.FeedContentError(err))
		reason := editor.FeedFailure(err)
		p.Status = reason + " · retrying automatically"
		f.status = reason + ". Circle will retry."
	} else {
		f.analysisResult(now, true, false)
		p.Analyzed = now.UnixMilli()
		i = i.ForDisplay()
		p.Insight = i
		p.Status = "Analyzed"
		if failed > 0 {
			p.Status = "Analyzed · some linked content was unavailable"
		}
		p.Retry = 0
		x.Images = nil
		x.Frames = nil
		if now.UnixMilli() >= f.backoff {
			f.status = ""
		}
	}
	notify := err == nil && p.Alerted == 0 && a.hotFeed(&p, now)
	if notify {
		p.Alerted = now.UnixMilli()
	}
	if !a.saveFeed(map[string]*feedPost{k: &p}, nil) {
		a.emit("changed", nil)
		return
	}
	if err != nil {
		a.trace(p.Site, "OpenAI", "Feed", "Analysis failed", "failed", editor.FeedFailure(err))
	} else {
		detail := ""
		if failed > 0 {
			detail = "Some linked content unavailable"
		}
		a.trace(p.Site, "OpenAI", "Feed", "Post analyzed", "done", detail)
	}
	a.emit("changed", nil)
	if notify {

		site := "LinkedIn"
		if p.Site == "x" {
			site = "X"
		}
		a.emit("feedAlert", Object{"title": "Timely discussion on " + site + " · " + clip(p.Author, 60), "body": clip(i.Opportunity, 175), "id": p.ID})
		// Generate a review card through the ordinary comment writer, never an
		// execution job. The 20-card ledger and post evidence are rechecked there.
		if p.adviceRequest() {
			f.pendingAdvice = append(f.pendingAdvice, adviceTask{k, t.signature})
		} else if !a.busy["daily"] && !a.busy["monitor"] && !a.busy["suggest"] && a.st.Real.countDay(day(a.now())).general < generalDailyLimit {
			_, _ = a.startJob("suggest", Params{Live: true, ID: p.ID, Network: p.Site, feedProof: t.signature})
		}
	}
	a.kickFeed()
}
func (a *Engine) feedAnalyticsLocked() {
	f := &a.feed
	now := a.now()
	if f.computed != 0 && now.Sub(time.UnixMilli(f.computed)) < time.Minute && (!f.dirty || now.Sub(time.UnixMilli(f.computed)) < 15*time.Second) {
		return
	}
	rows := make([]feedPost, 0, min(10000, len(f.posts)))
	for _, p := range f.posts {
		if now.Sub(time.UnixMilli(p.Updated)) <= 181*24*time.Hour {
			rows = append(rows, *p)
		}
	}
	f.trends, f.discover = a.st.Real.feedAnalytics(rows, now)
	f.computed = now.UnixMilli()
	f.dirty = false
}
func (a *Engine) feedView() Object {
	cfg := a.st.Settings
	f := &a.feed
	now := a.now()
	a.feedAnalyticsLocked()
	rel := a.st.Real.feedRelationships()
	live := map[string]Observation{}
	for _, o := range a.st.Real.Items {
		live[o.ID] = o
	}
	today, analyzed := 0, 0
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()
	type pair struct {
		k string
		p *feedPost
	}
	bySite := map[string][]pair{}
	totals := map[string]*feedNetwork{"linkedin": {}, "x": {}}
	higher := func(a, b pair) bool {
		x, y := a.p, b.p
		if max(x.Alerted, x.Seen) != max(y.Alerted, y.Seen) {
			return max(x.Alerted, x.Seen) > max(y.Alerted, y.Seen)
		}
		if x.Date != y.Date {
			return x.Date > y.Date
		}
		return x.ID < y.ID
	}
	for k, p := range f.posts {
		stats := totals[p.Site]
		if stats == nil {
			continue
		}
		stats.Total++
		if p.Analyzed > 0 {
			stats.Analyzed++
		} else {
			stats.Pending++
			// Include deferred work even when its post has fallen outside
			// the 400 visible rows for this network.
			if p.Retry > 0 && f.running[k] == nil {
				stats.Retrying++
				if stats.NextRetry == 0 || p.Retry < stats.NextRetry {
					stats.NextRetry = p.Retry
				}
			}
		}
		if p.Seen >= midnight {
			stats.Today++
			today++
		}
		if p.Analyzed > 0 {
			analyzed++
		}
		recent := bySite[p.Site]
		if len(recent) < 400 || higher(pair{k, p}, recent[len(recent)-1]) {
			bySite[p.Site] = feedBest(recent, pair{k, p}, 400, higher)
		}
	}
	recent := append(bySite["linkedin"], bySite["x"]...)
	sort.Slice(recent, func(i, j int) bool { return higher(recent[i], recent[j]) })
	posts := []Object{}
	for _, row := range recent {
		p := row.p
		if p.compact {
			var err error
			p, err = a.feedFull(row.k, p)
			if err != nil {
				a.feedError()
				continue
			}
			f.posts[row.k] = p
		}
		x := p.Extra
		star, conn := rel.lookup(p.Profile)
		status := p.Status
		if f.running[row.k] != nil {
			status = "Analyzing"
		}
		reply := p.Analyzed > 0
		insight := p.Insight.ForDisplay()
		labels := feedSearchTopics(p)
		if p.Analyzed > 0 {
			insight.Topics = labels
		}
		posts = append(posts, Object{"ID": p.ID, "Site": p.Site, "URL": p.URL, "Profile": p.Profile, "Author": p.Author, "Text": p.Text, "Date": p.Date, "Seen": p.Seen, "Public": p.Public, "Star": star, "Connected": conn || p.Degree == 1, "Media": x.Media, "Caption": x.Caption, "Links": x.Links, "Likes": x.Likes, "Comments": x.Comments, "Shares": x.Shares, "Views": x.Views, "Rate": p.Rate, "Topics": labels, "Insight": insight, "Status": status, "Analyzed": p.Analyzed, "CanReply": reply})
	}
	status := f.status
	if f.loading {
		status = "Opening encrypted feed history…"
	} else if f.blocked {
		status = "Could not read or save encrypted feed history. Check storage and restart Circle."
	} else if cfg.OpenAI.Mode == "plan" && cfg.OpenAI.Blocked != "" {
		status = "OpenAI account needs attention. Check Accounts to resume."
	} else if status == "" && len(f.running) > 0 {
		status = fmt.Sprintf("Analyzing %d posts with OpenAI", len(f.running))
	}
	last := int64(0)
	if len(f.scans) > 0 {
		last = f.scans[0].When
	}
	for site, network := range totals {
		if network.Retrying > 0 {
			batch, key := a.feedRetryBatch(site)
			network.RetryBatch, network.RetryKey = len(batch), key
		}
		// A prior scan can retain an agent-stop label after every collected row
		// has been analyzed. Do not present that historical stop as a live outage
		// once the network has no pending or deferred work.
		if network.Pending == 0 && network.Retrying == 0 {
			network.Status = ""
		}
	}
	diagnostics := a.feedDiagnostics(totals)
	// feedDiagnostics derives the latest scan label from historical records.
	// Reapply the live queue state after that pass so a drained network cannot
	// keep showing an old agent-unavailable label.
	for _, network := range totals {
		if network.Pending == 0 && network.Retrying == 0 {
			network.Status = ""
		}
	}
	return Object{"Previews": a.st.Real.visiblePreviews(cfg.Account, a.now()), "Reporting": a.reportingView(), "Networks": totals, "Diagnostics": diagnostics, "Enabled": !cfg.FeedDisabled, "Alerts": !cfg.FeedQuiet, "External": !cfg.FeedOffline, "Active": a.busy["feedScan"], "Status": status, "LastScan": last, "Total": len(f.posts), "Analyzed": analyzed, "Pending": len(f.posts) - analyzed, "Today": today, "Posts": posts, "Scans": f.scans, "Trends": f.trends, "Discover": f.discover}
}

// Compatibility helper for callers that still request one feed story. New
// planning paths use feedStories so the connected agent receives candidates.
func (a *Engine) feedStory(now time.Time) (editor.Story, bool) {
	_ = a
	_ = now
	// The single-story projection is retained only for old callers. Current
	// planning uses feedStories and lets the connected agent choose.
	return editor.Story{}, false
}

// feedStories projects analyzed public posts into the editorial input without
// choosing a topic, author, relationship or priority. The planning agent sees
// the bounded candidates and decides which one, if any, should be used.
func (a *Engine) feedStories(now time.Time) []editor.Story {
	if !a.st.Live || a.st.Settings.FeedDisabled || a.feed.blocked {
		return nil
	}
	public := map[string]Observation{}
	for _, o := range a.st.Real.Items {
		if o.Public && o.URL != "" && o.Profile != "" {
			public[o.URL] = o
		}
	}
	var candidates []*feedPost
	for _, p := range a.feed.posts {
		if p.Analyzed == 0 || !p.Public || p.URL == "" || p.Profile == "" || p.Author == "" {
			continue
		}
		if o, ok := public[p.URL]; !ok || o.Profile != p.Profile || o.Author != p.Author {
			continue
		}
		d, e := time.Parse(time.RFC3339, p.Date)
		if e != nil || d.After(now) || now.Sub(d) > 24*time.Hour {
			continue
		}
		candidates = append(candidates, p)
	}
	slices.SortStableFunc(candidates, func(x, y *feedPost) int {
		if x.Updated != y.Updated {
			if x.Updated > y.Updated {
				return -1
			}
			return 1
		}
		return strings.Compare(x.URL, y.URL)
	})
	rows := make([]editor.Story, 0, min(len(candidates), 24))
	for _, p := range candidates[:min(len(candidates), 24)] {
		title := strings.TrimSpace(p.Insight.Angle)
		if title == "" {
			title = strings.TrimSpace(p.Insight.Summary)
		}
		if title == "" {
			title = strings.TrimSpace(p.Text)
		}
		if title == "" {
			continue
		}
		summary := strings.TrimSpace(p.Insight.Summary)
		if summary == "" {
			summary = title
		}
		rows = append(rows, editor.Story{Title: clip(title, 180), Source: "Public network discussion", URL: p.URL, Summary: clip(editor.InsightText(summary), 800), Published: func() time.Time { d, _ := time.Parse(time.RFC3339, p.Date); return d }()})
	}
	return rows
}
