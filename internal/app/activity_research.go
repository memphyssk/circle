package app

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

// Activity is evidence for editorial judgment, never a new feed target.
// Parent belongs to someone else's message. A repost or reaction describes
// the original item and cannot be attributed to the member as their words.
type activityRow struct {
	Kind, Profile, URL, Text, Author, Date string
	Parent                                 string `json:",omitempty"`
	Checked                                int64  `json:",omitempty"`
}

const activityTTL = 12 * time.Hour

func activityScope(c Config) string {
	return relKey("activity", c.Account, c.Installation, c.XAccount, c.XInstallation)
}

// Only exact public profiles, or identities explicitly joined on one
// unambiguous contact record, can contribute to the same history.
func (b *Board) activityProfiles(cfg Config, profile string) []string {
	allowed := func(s string) bool {
		return s != "" && (verifiedMemberURL(s) || normalizeXProfile(s) == s) && !sameProfile(s, cfg.Account) && !sameProfile(s, cfg.XAccount) && !b.isMuted(s, "")
	}
	if !allowed(profile) {
		return nil
	}
	profiles := []string{profile}
	other := ""
	matches := 0
	for _, p := range b.People {
		switch {
		case sameProfile(p.Profile, profile):
			matches++
			other = p.XProfile
		case sameProfile(p.XProfile, profile):
			matches++
			other = p.Profile
		}
	}
	if matches == 1 && allowed(other) {
		linked := 0
		for _, p := range b.People {
			if sameProfile(p.Profile, other) || sameProfile(p.XProfile, other) {
				linked++
			}
		}
		if linked == 1 {
			profiles = append(profiles, other)
		}
	}
	return profiles
}

func activityDate(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t, _ = time.Parse(time.DateOnly, s)
	}
	return t
}

func parseActivity(o Observation, profile string, now time.Time) (activityRow, bool) {
	var empty activityRow
	if !o.Public || o.Profile != profile || o.ID == "" || strings.TrimSpace(o.Author) == "" || len(o.Text) > 24000 || len(o.Parent) > 6400 {
		return empty, false
	}
	if o.Date != "" {
		when := activityDate(o.Date)
		if when.IsZero() || when.After(now.Add(5*time.Minute)) || when.Before(now.AddDate(0, -6, 0)) {
			return empty, false
		}
	}
	if verifiedMemberURL(profile) {
		switch o.Kind {
		case "reply":
			if commentParent(o.URL) == "" {
				return empty, false
			}
		case "post", "reaction", "repost":
			if !postRE.MatchString(o.URL) {
				return empty, false
			}
		default:
			return empty, false
		}
	} else if normalizeXProfile(profile) == profile && profile != "" {
		switch o.Kind {
		case "reply", "post":
			if !xOwnedStatus(o.URL, profile) {
				return empty, false
			}
		case "repost":
			if !xPostRE.MatchString(o.URL) || xOwnedStatus(o.URL, profile) {
				return empty, false
			}
		default:
			return empty, false
		}
	} else {
		return empty, false
	}
	if o.Kind == "reply" || o.Kind == "post" {
		o.Text = authorWords(o.Text)
	}
	body := walkText(o.Text, 620)
	if body == "" {
		return empty, false
	}
	row := activityRow{Kind: o.Kind, Profile: profile, URL: o.URL, Text: body, Author: clip(strings.TrimSpace(o.Author), 160), Date: o.Date}
	if o.Kind == "reply" {
		row.Parent = walkText(o.Parent, 260)
	}
	return row, true
}

func activityID(raw string) string {
	if parent := commentParent(raw); parent != "" {
		u, _ := url.Parse(raw)
		return parent + "?" + u.Query().Get("commentUrn")
	}
	return raw
}

func orderedActivity(rows []activityRow, exclude string) []activityRow {
	// Preserve the strongest attributable signal first. A cross-posted
	// comment or a reaction to the same item shouldn't inflate the pattern.
	order := map[string]int{"reply": 0, "post": 1, "repost": 2, "reaction": 3}
	slices.SortStableFunc(rows, func(a, b activityRow) int {
		if n := cmp.Compare(order[a.Kind], order[b.Kind]); n != 0 {
			return n
		}
		if n := activityDate(b.Date).Compare(activityDate(a.Date)); n != 0 {
			return n
		}
		return cmp.Compare(b.Checked, a.Checked)
	})
	seen := map[string]bool{activityID(exclude): true}
	var result []activityRow
	for _, row := range rows {
		key := activityID(row.URL)
		if seen[key] || row.URL == commentParent(exclude) {
			continue
		}
		seen[key] = true
		result = append(result, row)
		if len(result) == 40 {
			break
		}
	}
	return result
}

func activityLine(row activityRow) string {
	prefix := "LinkedIn"
	if strings.HasPrefix(row.Profile, xBase) {
		prefix = "X"
	}
	if date := activityDate(row.Date); !date.IsZero() {
		prefix += " " + date.Format("2 Jan 2006")
	}
	body := clip(row.Text, 360)
	switch row.Kind {
	case "reply":
		prefix += " · Their own reply — "
		if row.Parent != "" {
			body = clip(row.Text, 275) + " | Parent by someone else — " + clip(row.Parent, 128)
		}
	case "post":
		prefix += " · Their own post — "
	case "reaction":
		prefix += " · Reacted to this topic, position unknown, original author's text — "
	case "repost":
		prefix += " · Reposted this, position unknown, original author's text — "
	default:
		return ""
	}
	return prefix + body
}

// Keep earlier arguments prominent, leaving room for at least one of
// each available signal. A long run of replies need not hide every post.
func activityHints(rows []activityRow, limit int) []string {
	if limit < 1 {
		return nil
	}
	types := map[string]bool{}
	for _, row := range rows {
		types[row.Kind] = true
	}
	var out []string
	seen := map[string]bool{}
	counts := map[string]int{}
	for _, row := range rows {
		if len(out) >= limit {
			break
		}
		if seen[row.Text] || counts[row.Kind] > 0 && limit-len(out) <= len(types) ||
			(row.Kind == "reaction" || row.Kind == "repost") && counts[row.Kind] >= 3 || row.Kind == "post" && counts[row.Kind] >= 4 {
			continue
		}
		line := activityLine(row)
		if line == "" {
			continue
		}
		delete(types, row.Kind)
		seen[row.Text] = true
		counts[row.Kind]++
		out = append(out, line)
	}
	return out
}

// Read prior public conversations already observed on either site. This is
// independent of the target's exchanges with the account owner.
func (b *Board) activityHistory(cfg Config, profiles []string, exclude string, now time.Time) ([]activityRow, map[string]bool) {
	var rows []activityRow
	cached := map[string]bool{}
	publicPosts := map[string]bool{}
	seen := map[string]bool{}
	for i := len(b.Items) - 1; i >= 0; i-- {
		o := b.Items[i]
		if o.Kind == "post" || o.Kind == "own" {
			if _, ok := publicPosts[o.URL]; !ok {
				publicPosts[o.URL] = o.Public
			}
		}
	}
	for i := len(b.Items) - 1; i >= 0; i-- {
		o := b.Items[i]
		if !slices.Contains(profiles, o.Profile) {
			continue
		}
		o.Parent = ""
		key := activityID(o.URL)
		if seen[key] {
			continue
		}
		seen[key] = true
		if key == activityID(exclude) || o.Seen > 0 && o.Seen < now.AddDate(0, -6, 0).UnixMilli() {
			continue
		}
		switch o.Kind {
		case "comment":
			visible, known := publicPosts[commentParent(o.URL)]
			if known && !visible {
				continue
			}
			o.Public = visible || o.Public
			o.Kind = "reply"
		case "notification":
			// A captured X notification can be a mention. Only the dedicated
			// profile reader distinguishes replies from original public posts.
			if !xOwnedStatus(o.URL, o.Profile) {
				continue
			}
			o.Kind = "post"
		case "post":
		default:
			continue
		}
		if row, ok := parseActivity(o, o.Profile, now); ok {
			rows = append(rows, row)
		}
	}
	scope := activityScope(cfg)
	for _, it := range b.Research.Items {
		if it.ActivityScope != scope || it.Status != "ready" {
			continue
		}
		for _, row := range it.Activity {
			if !slices.Contains(profiles, row.Profile) || row.Checked <= 0 || row.Checked > now.UnixMilli() || row.Checked <= now.Add(-activityTTL).UnixMilli() {
				continue
			}
			if parent := commentParent(row.URL); parent != "" {
				if pub, ok := publicPosts[parent]; ok && !pub {
					continue
				}
			}
			// Never resurrect a post which has since lost visibility.
			if pub, ok := publicPosts[row.URL]; ok && !pub {
				continue
			}
			cached[row.Profile] = true
			rows = append(rows, row)
		}
	}
	return orderedActivity(rows, exclude), cached
}

func (a *Engine) canReadActivity(cfg Config, profile string, now time.Time) bool {
	if !a.navigatorOffer().enabled || a.active != "" || a.busy["send"] || a.deliveryNearLocked(now) || a.st.Real.isMuted(profile, "") {
		return false
	}
	if verifiedMemberURL(profile) {
		return a.paired() && profile != cfg.Account
	}
	return normalizeXProfile(profile) == profile && a.xPaired() && profile != cfg.XAccount
}

func (a *Engine) readActivityPage(ctx context.Context, cfg Config, profile, route string, manual bool) ([]activityRow, bool, error) {
	a.mu.Lock()
	now := a.now()
	paid := a.st.Real.Research.Paid
	if !a.researchCurrent(cfg, paid, !manual) {
		a.mu.Unlock()
		return nil, false, ErrStale
	}
	if !a.canReadActivity(cfg, profile, now) {
		a.mu.Unlock()
		return nil, false, nil
	}
	account, site := cfg.Account, "linkedin"
	if strings.HasPrefix(profile, xBase) {
		account, site = cfg.XAccount, "x"
	}
	session := a.bridgeSession
	a.trace(site, "Research", "Public activity", "Reading recent public conversations", "start", "")
	a.mu.Unlock()
	cmd := Object{"type": "read", "account": account, "source": "engagement", "profile": profile, "url": route, "since": int64(0), "limit": 20}
	r, err := a.exchange(ctx, cmd, nil, now.Add(95*time.Second).UnixMilli())
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil {
		return nil, false, ctx.Err()
	}
	if !a.researchCurrent(cfg, paid, !manual) || session != a.bridgeSession || a.st.Real.isMuted(profile, "") {
		return nil, false, ErrStale
	}
	if r.Status == "paused" {
		if err := a.mutate(func(s *State, _ *Board) error { s.Paused = true; return nil }); err != nil {
			return nil, false, err
		}
		return nil, false, ErrStale
	}
	observed := r.Account
	if site == "x" && r.XAccount != "" {
		observed = r.XAccount
	}
	if err != nil || r.Status != "ok" || observed != account || len(r.Items) > 20 || !a.canReadActivity(cfg, profile, a.now()) {
		a.trace(site, "Research", "Public activity", "No new activity available", "info", "")
		return nil, false, nil
	}
	var rows []activityRow
	for _, o := range r.Items {
		if route == profile+"recent-activity/comments/" && o.Kind != "reply" || route == profile+"recent-activity/reactions/" && o.Kind != "reaction" {
			continue
		}
		row, ok := parseActivity(o, profile, a.now())
		if ok {
			row.Checked = a.now().UnixMilli()
			rows = append(rows, row)
		}
	}
	a.trace(site, "Research", "Public activity", "Checked public activity", "done", fmt.Sprintf("%d items", len(rows)))
	return rows, true, nil
}

// Inspect the selected member, never an entire shortlist. A browser read
// failure leaves ordinary public research available. A stale account or
// changed identity cancels this proposal instead of switching subjects.
func (a *Engine) memberActivity(ctx context.Context, cfg Config, profile, exclude string, manual bool) ([]activityRow, error) {
	a.mu.Lock()
	b := &a.st.Real
	paid := b.Research.Paid
	if !cfg.hasWriter() || !manual && b.Research.Off || !a.st.Live {
		a.mu.Unlock()
		return nil, nil
	}
	profiles := b.activityProfiles(cfg, profile)
	if len(profiles) == 0 {
		a.mu.Unlock()
		return nil, nil
	}
	rows, cached := b.activityHistory(cfg, profiles, exclude, a.now())
	a.mu.Unlock()
	var fresh []activityRow
	for _, p := range profiles {
		if !manual && cached[p] {
			continue
		}
		a.mu.Lock()
		current := a.researchCurrent(cfg, paid, !manual) && slices.Equal(profiles, b.activityProfiles(cfg, profile))
		ok := a.canReadActivity(cfg, p, a.now())
		a.mu.Unlock()
		if !current {
			return nil, ErrStale
		}
		if !ok {
			continue
		}
		if strings.HasPrefix(p, xBase) {
			items, _, err := a.readActivityPage(ctx, cfg, p, p+"/with_replies", manual)
			if err != nil {
				return nil, err
			}
			fresh = append(fresh, items...)
		} else {
			comments, _, err := a.readActivityPage(ctx, cfg, p, p+"recent-activity/comments/", manual)
			if err != nil {
				return nil, err
			}
			fresh = append(fresh, comments...)
			// Use the mixed activity view when no separate reactions view loads.
			others, _, err := a.readActivityPage(ctx, cfg, p, p+"recent-activity/reactions/", manual)
			if err != nil {
				return nil, err
			}
			if len(others) == 0 {
				others, _, err = a.readActivityPage(ctx, cfg, p, p+"recent-activity/all/", manual)
				if err != nil {
					return nil, err
				}
			}
			fresh = append(fresh, others...)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.researchCurrent(cfg, paid, !manual) || !slices.Equal(profiles, a.st.Real.activityProfiles(cfg, profile)) {
		return nil, ErrStale
	}
	return orderedActivity(append(fresh, rows...), exclude), ctx.Err()
}

func (it *researchItem) attachActivity(rows []activityRow, cfg Config) {
	if len(rows) > 0 {
		it.Activity = rows
		it.ActivityScope = activityScope(cfg)
		it.ActivityOwner = relKey(cfg.Account)
	}
}

func (it *researchItem) withActivityFallback(r webReport, paid bool, err error) error {
	if err == nil {
		err = it.applyReport(r, paid)
	}
	if err == editor.ErrNoContribution && len(it.Activity) > 0 {
		it.Sources, it.Findings, it.Summary = nil, nil, ""
		it.Queries, it.Pages, it.Provider = r.Queries, r.Pages, "Public activity"
		return nil
	}
	return err
}

func (b *Board) rememberActivity(it researchItem) {
	if prev := b.researchItem(it.Key); prev != nil {
		it.Watch = prev.Watch
		*prev = it
	} else {
		b.Research.Items = append([]researchItem{it}, b.Research.Items...)
	}
}

// Revisions must respect a later split, merge or mute of the linked record.
func (b *Board) linkedActivity(rows []activityRow, cfg Config, profile string) []activityRow {
	profiles := b.activityProfiles(cfg, profile)
	var selected []activityRow
	for _, row := range rows {
		if slices.Contains(profiles, row.Profile) {
			selected = append(selected, row)
		}
	}
	return selected
}

// Make a verified public reply eligible as topical evidence for the
// existing tag selector. Keep this out of the general observations stream.
func (b *Board) tagReplies(account string, now time.Time) []Observation {
	if b.Research.Off || account == "" {
		return nil
	}
	var out []Observation
	public := map[string]bool{}
	for _, o := range b.Items {
		if o.Kind == "post" || o.Kind == "own" {
			public[o.URL] = o.Public
		}
	}
	owner := relKey(account)
	for _, it := range b.Research.Items {
		if it.ActivityOwner != owner || it.Status != "ready" || it.At < now.Add(-topicWindow).UnixMilli() || it.At > now.UnixMilli() {
			continue
		}
		for _, row := range it.Activity {
			if row.Kind != "reply" || row.Checked <= 0 || !verifiedMemberURL(row.Profile) || row.Date == "" {
				continue
			}
			parent := commentParent(row.URL)
			if parent == "" {
				continue
			}
			if visible, known := public[parent]; known && !visible {
				continue
			}
			out = append(out, Observation{Kind: "comment", URL: row.URL, Author: row.Author, Profile: row.Profile, Public: true, Text: row.Text, Date: row.Date})
		}
	}
	return out
}
