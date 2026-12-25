package app

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
)

const (
	maxSubscriptions = 20
	maxAutoFeeds     = 8
	maxDailyTrials   = 3
	sourceTrial      = 7 * 24 * time.Hour
	sourceRetention  = 28 * 24 * time.Hour
)

type sourceDiscovery struct {
	Muted []string
	Retry map[string]int64
	Day   string
	Added int
}

type sourceLead struct {
	kind, seed string
	voices     map[string]bool
	star       bool
	recent     int64
}

var sharedSourceLink = regexp.MustCompile(`https://[^\s<>"']+`)

// Include only current public observations, matching archived link metadata,
// and industry headlines. A trial feed cannot nominate itself or another feed.
func (a *Engine) sourceLeads(now time.Time) []*sourceLead {
	b, cfg := &a.st.Real, a.st.Settings
	leads := map[string]*sourceLead{}
	add := func(raw, who string, star bool, at int64) {
		kind, seed := sources.DiscoverySeed(strings.TrimRight(raw, ".,;:!?)]}’”"))
		if kind == "" || !b.Sources.canTrial(seed, now) {
			return
		}
		lead := leads[seed]
		if lead == nil {
			lead = &sourceLead{kind: kind, seed: seed, voices: map[string]bool{}}
			leads[seed] = lead
		}
		lead.voices[who] = true
		lead.star = lead.star || star
		lead.recent = max(lead.recent, at)
	}
	if !cfg.FeedOffline && !cfg.FeedDisabled {
		people := b.feedRelationships()
		for _, o := range b.Items {
			if o.Kind != "post" || !o.Public || o.Profile == "" || o.Profile == cfg.Account || o.Profile == cfg.XAccount {
				continue
			}
			posted := time.UnixMilli(o.Seen)
			if o.Date != "" {
				t, err := time.Parse(time.RFC3339, o.Date)
				if err != nil {
					t, err = time.ParseInLocation(time.DateOnly, o.Date, now.Location())
				}
				if err != nil {
					continue
				}
				posted = t
			}
			if posted.After(now) || now.Sub(posted) > sourceTrial {
				continue
			}
			who := feedProfileKey(o.Profile)
			if who == "" {
				continue
			}
			star := false
			if p := people[who]; p != nil {
				if p.muted || p.skip || p.self {
					continue
				}
				who, star = p.alias, p.star
			}
			site, owner := "linkedin", cfg.Account
			if xOwnedStatus(o.URL, o.Profile) {
				site, owner = "x", cfg.XAccount
			} else if !postRE.MatchString(o.URL) {
				continue
			}
			if owner == "" {
				continue
			}
			for _, link := range sharedSourceLink.FindAllString(o.Text, 5) {
				add(link, who, star, posted.UnixMilli())
			}
			p := a.feed.posts[feedKey(site, owner, o.URL)]
			if p != nil && p.Extra != nil && p.Public && p.Text == o.Text && p.Profile == o.Profile && p.Owner == owner && p.URL == o.URL {
				for _, link := range p.Extra.Links {
					add(link, who, star, posted.UnixMilli())
				}
			}
		}
	}
	for _, s := range b.News {
		if s.Published.After(now) || now.Sub(s.Published) > 48*time.Hour {
			continue
		}
		switch s.Source {
		case "TechCrunch", "VentureBeat", "Hacker News":
			add(s.URL, s.Source, false, s.Published.UnixMilli())
			for _, link := range sharedSourceLink.FindAllString(s.Summary, 3) {
				add(link, s.Source, false, s.Published.UnixMilli())
			}
		}
	}
	out := make([]*sourceLead, 0, len(leads))
	for _, l := range leads {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if len(x.voices) != len(y.voices) {
			return len(x.voices) > len(y.voices)
		}
		if x.star != y.star {
			return x.star
		}
		if x.recent != y.recent {
			return x.recent > y.recent
		}
		return x.seed < y.seed
	})
	return out
}

func (l *SourcesLog) canTrial(target string, now time.Time) bool {
	return !slices.Contains(l.Discovery.Muted, target) && l.Discovery.Retry[target] <= now.UnixMilli() &&
		!slices.ContainsFunc(l.Feeds, func(f sourceFeed) bool { return f.URL == target })
}

func (l *SourcesLog) room(now time.Time) int {
	auto := 0
	for _, f := range l.Feeds {
		if f.AutoSince != 0 {
			auto++
		}
	}
	added := 0
	if l.Discovery.Day == day(now) {
		added = l.Discovery.Added
	}
	return max(0, min(maxDailyTrials-added, maxAutoFeeds-auto, maxSubscriptions-len(l.Feeds)))
}

func (d *sourceDiscovery) deferFeed(raw string, until time.Time) {
	if d.Retry == nil {
		d.Retry = map[string]int64{}
	}
	d.Retry[raw] = until.UnixMilli()
}

func (f *sourceFeed) trialEnds() int64 {
	if f.AutoSince == 0 {
		return 0
	}
	if f.Useful != 0 {
		return time.UnixMilli(f.Useful).Add(sourceRetention).UnixMilli()
	}
	return time.UnixMilli(f.AutoSince).Add(sourceTrial).UnixMilli()
}

// Capture approval while the card still exists. The daily ledger clears
// at midnight, before the next scheduled source refresh.
func (b *Board) recordSourceUse(now time.Time) {
	for i := range b.Sources.Feeds {
		b.Sources.Feeds[i].measureUse(b.Cards, now)
	}
}

// Credit only decisions tied to this feed's actual article URLs. Regenerating
// drafts or rechecking an old approval must never prolong a trial.
func (f *sourceFeed) measureUse(cards []Card, now time.Time) {
	if f.AutoSince == 0 {
		return
	}
	for _, c := range cards {
		if c.URL == "" || c.Created < f.AutoSince || c.Created <= f.Useful || c.Created > now.UnixMilli() {
			continue
		}
		switch c.Status {
		case "approved", "sending", "linking", "confirmed":
			if slices.ContainsFunc(f.Items, func(s editor.Story) bool { return s.URL == c.URL }) {
				f.Useful = c.Created
			}
		}
	}
}

// Manual subscriptions take priority over the least recently useful trial.
func (b *Board) retireSource(now time.Time, makeRoom bool) bool {
	idx := -1
	for i, f := range b.Sources.Feeds {
		if f.AutoSince == 0 || !makeRoom && f.trialEnds() > now.UnixMilli() {
			continue
		}
		if idx < 0 || f.trialEnds() < b.Sources.Feeds[idx].trialEnds() {
			idx = i
		}
	}
	if idx < 0 {
		return false
	}
	old := b.Sources.Feeds[idx]
	b.Sources.Discovery.deferFeed(old.URL, now.Add(30*24*time.Hour))
	b.dropSubscription(old)
	return true
}

func (b *Board) dropSubscription(f sourceFeed) {
	b.Sources.Feeds = slices.DeleteFunc(b.Sources.Feeds, func(v sourceFeed) bool { return v.ID == f.ID })
	urls := map[string]bool{}
	for _, v := range f.Items {
		urls[v.URL] = true
	}
	b.News = slices.DeleteFunc(b.News, func(v editor.Story) bool {
		if v.Source != f.Kind+" · "+f.label() && !(urls[v.URL] && strings.HasPrefix(v.Source, f.Kind+" · ")) {
			return false
		}
		// Two publishers can have the same title.
		for _, saved := range b.Sources.Feeds {
			if slices.ContainsFunc(saved.Items, func(item editor.Story) bool { return v.URL == item.URL }) {
				return false
			}
		}
		return true
	})
}

type sourceResolver func(context.Context, string) (string, error)

func (a *Engine) discoverSubscriptions(ctx context.Context) error {
	return a.discoverFrom(ctx, sources.ResolveDiscovery, sources.FetchDiscovered)
}

func (a *Engine) discoveryActive(ctx context.Context) bool {
	return ctx.Err() == nil && a.st.Live && !a.st.Paused && !a.backup.restoring && !a.deliveryNearLocked(a.now())
}

func (a *Engine) discoverFrom(parent context.Context, resolve sourceResolver, read readSubscription) error {
	a.mu.Lock()
	if !a.discoveryActive(parent) {
		a.mu.Unlock()
		return nil
	}
	now := a.now()
	owners := feedOwners(a.st.Settings)
	if slices.ContainsFunc(a.st.Real.Sources.Feeds, func(f sourceFeed) bool { return f.AutoSince > 0 && f.trialEnds() <= now.UnixMilli() }) {
		err := a.mutate(func(_ *State, b *Board) error {
			b.recordSourceUse(now)
			for b.retireSource(now, false) {
			}
			return nil
		})
		if err != nil {
			a.mu.Unlock()
			return err
		}
	}
	room := a.st.Real.Sources.room(now)
	if room == 0 {
		a.mu.Unlock()
		return nil
	}
	leads := a.sourceLeads(now)
	a.mu.Unlock()
	if len(leads) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(parent, 18*time.Second)
	defer cancel()

	// Bound first checks even on very large timelines. Remember attempted
	// aliases so an unavailable video cannot starve the next channel.
	attempts := map[string]int64{}
	type trial struct {
		seed string
		feed sourceFeed
	}
	var found []trial
	var lookups, reads int
	for _, lead := range leads {
		if len(found) >= room || reads >= maxDailyTrials || ctx.Err() != nil || a.deferWeekly(ctx) {
			break
		}
		if _, ok := attempts[lead.seed]; ok {
			continue
		}
		target := lead.seed
		if canonical, err := sources.FeedURL(lead.kind, lead.seed); err != nil || canonical != lead.seed {
			if lookups >= 4 {
				continue
			}
			lookups++
			resolved, e := resolve(ctx, lead.seed)
			attempts[lead.seed] = now.Add(24 * time.Hour).UnixMilli()
			if e != nil {
				continue
			}
			target = resolved
			attempts[lead.seed] = now.Add(sourceTrial).UnixMilli()
		}
		kind, canonical := sources.DiscoverySeed(target)
		if kind == "" || kind != lead.kind || canonical != target {
			continue
		}
		if _, ok := attempts[target]; ok {
			continue
		}
		a.mu.Lock()
		ok := a.discoveryActive(ctx) && feedOwners(a.st.Settings) == owners && a.st.Real.Sources.canTrial(target, now)
		a.mu.Unlock()
		if !ok {
			continue
		}
		reads++
		title, stories, e := read(ctx, kind, target, now)
		attempts[target] = now.Add(24 * time.Hour).UnixMilli()
		if e != nil || !slices.ContainsFunc(stories, func(s editor.Story) bool { return !s.Published.After(now) && now.Sub(s.Published) <= sourceRetention }) {
			continue
		}
		found = append(found, trial{lead.seed, sourceFeed{ID: id(), Kind: kind, URL: target, Title: title, Items: stories, At: now.UnixMilli(), AutoSince: now.UnixMilli()}})
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.discoveryActive(parent) || feedOwners(a.st.Settings) != owners || len(attempts) == 0 {
		return nil
	}
	// Revalidate public evidence and mutes after each network operation.
	valid := map[string]bool{}
	for _, l := range a.sourceLeads(now) {
		valid[l.seed] = true
	}
	return a.mutate(func(_ *State, b *Board) error {
		l := &b.Sources
		d := &l.Discovery
		if d.Day != day(now) {
			d.Day = day(now)
			d.Added = 0
		}
		added := 0
		for _, t := range found {
			if !valid[t.seed] || !l.canTrial(t.feed.URL, now) || l.room(now) == 0 {
				continue
			}
			l.Feeds = append(l.Feeds, t.feed)
			delete(attempts, t.feed.URL)
			d.Added++
			added++
		}
		for key, until := range d.Retry {
			if until <= now.UnixMilli() {
				delete(d.Retry, key)
			}
		}
		for key, until := range attempts {
			if d.Retry[key] < until {
				d.deferFeed(key, time.UnixMilli(until))
			}
		}
		if added != 0 {
			b.News = orderNews(mergeNews(b.News, b.sourceStories(now)), b.publicTopics(now), now)
			detail := "Started a week-long trial for one new source."
			if added > 1 {
				detail = fmt.Sprintf("Started week-long trials for %d new sources.", added)
			}
			b.log(now, "Reading list updated", detail, "")
		}
		return nil
	})
}
