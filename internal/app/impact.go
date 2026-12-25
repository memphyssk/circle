package app

import (
	"fmt"
	"slices"
	"time"
)

// Keep a small, encrypted history independent of the daily review queue.
// No message, feedback, title, image, email address or profile URL is copied.
type xReading struct {
	At                    int64
	Views, Likes, Replies *int
}
type xSnapshot struct {
	LastViewAt            int64     `json:",omitempty"`
	LastViews             *int      `json:",omitempty"`
	DetailAttempt         int64     `json:",omitempty"`
	ViewsSampled          int64     `json:",omitempty"`
	Latest                *xReading `json:",omitempty"`
	Published, Sampled    int64
	Views, Likes, Replies *int
}
type ImpactLog struct {
	X         map[string]xSnapshot
	Cards     map[string]impactDecision
	Posts     map[string]impactPost
	Responses map[string]impactResponse
	Checks    map[string]bool
	Ignore    map[string]string
	Demo      bool
}

type impactDecision struct {
	// Hashed owner and focused topic keys scope later review preferences.
	// ArtCue records a requested image treatment only on an unchanged image.
	Owner, ArtCue        string
	Topics               [3]string
	Network              string
	Day, Kind, Status    string
	Area, Bucket         string
	Created, Approved    int64
	Edited, FirstVersion bool
	Post, Tag            string
}

type impactPost struct {
	Owner                  string
	Published, Sampled     int64
	Impressions, Reactions int
}

type impactResponse struct {
	Parent, Actor   string
	Published, Seen int64
}

type impactGroup struct {
	Days, Posts, Impressions, Engagements int
	Rate                                  *float64
}

type impactPeriod struct {
	ThreadsDrafts, ThreadsPublished                                     int
	XObserved, XMeasured                                                int
	XLatestPosts, XLatestViews, XLatestLikes, XLatestReplies            int
	XLatestViewCount, XLatestLikeCount, XLatestReplyCount               int
	XWaiting, XMissing, XLate                                           int
	XViews, XLikes, XResponses                                          int
	XViewCount, XLikeCount, XResponseCount                              int
	XDrafts, XPublished, XReplies                                       int
	From, Through                                                       string
	CheckDays, PostDays, PostCount, Measured                            int
	Impressions, Reactions, Comments, Participants                      int
	Tagged, TagResponses                                                int
	Cards, Approved, FirstVersion, Edited, Denied, Unreviewed, Problems int
	DraftDays, PublishedDays, Replies                                   int
	WaitMinutes, Rate                                                   *float64
	Frequency                                                           [4]impactGroup
}

type impactTiming struct {
	StartHour, Posts, Days int
	Median                 float64
}

type impactSummary struct {
	RecentLinkedInPosts, RecentLinkedInImpressions, RecentLinkedInReactionPosts, RecentLinkedInReactions int
	Adaptive                                                                                             []string
	XWeeklyChecked, XWeeklyEligible                                                                      int
	Current, Previous                                                                                    impactPeriod
	Timing                                                                                               []impactTiming
	WeeklyChecked, WeeklyEligible                                                                        int
	Demo                                                                                                 bool
}

func impactID(s string) string {
	if s == "" {
		return ""
	}
	return digest([]byte(s))[:32]
}

func (b *Board) clearImpact() {
	// Old cards may remain in the ledger until midnight, e.g. to resolve
	// an interrupted action. Don't import them into the next account.
	b.Impact = ImpactLog{Ignore: map[string]string{}}
	for _, c := range b.Cards {
		b.Impact.Ignore[c.ID] = c.Day
	}
}

func (b *Board) clearXImpact() {
	b.Impact.X = nil
	if b.Impact.Ignore == nil {
		b.Impact.Ignore = map[string]string{}
	}
	for key, d := range b.Impact.Cards {
		if d.Network == "x" {
			delete(b.Impact.Cards, key)
		}
	}
	for _, c := range b.Cards {
		if c.Network == "x" {
			b.Impact.Ignore[c.ID] = c.Day
		}
	}
}

func (b *Board) clearLinkedInImpact() {
	x := b.Impact.X
	cards := b.Impact.Cards
	ignore := b.Impact.Ignore
	b.clearImpact()
	b.Impact.X = x
	b.Impact.Cards = map[string]impactDecision{}
	for k, v := range cards {
		if v.Network == "x" || v.Network == "threads" || v.Kind == "email" {
			b.Impact.Cards[k] = v
		}
	}
	for _, c := range b.Cards {
		if (c.Network == "x" || c.Network == "threads" || c.Kind == "email") && ignore[c.ID] == "" {
			delete(b.Impact.Ignore, c.ID)
		}
	}
}

func (b *Board) recordImpact(now time.Time) {
	h := &b.Impact
	if h.Cards == nil {
		h.Cards = map[string]impactDecision{}
	}
	if h.Posts == nil {
		h.Posts = map[string]impactPost{}
	}
	if h.Responses == nil {
		h.Responses = map[string]impactResponse{}
	}
	if h.Checks == nil {
		h.Checks = map[string]bool{}
	}
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -56)
	first := day(start)
	for k, c := range h.Cards {
		if c.Day < first {
			delete(h.Cards, k)
		}
	}
	for k, p := range h.X {
		if p.Published < start.UnixMilli() {
			delete(h.X, k)
		}
	}
	for k, p := range h.Posts {
		if p.Published < start.UnixMilli() {
			delete(h.Posts, k)
		}
	}
	for k, c := range h.Responses {
		if c.Published < start.UnixMilli() {
			delete(h.Responses, k)
		}
	}
	for k := range h.Checks {
		if k < first {
			delete(h.Checks, k)
		}
	}
	for k, d := range h.Ignore {
		if d < first {
			delete(h.Ignore, k)
		}
	}

	if checked := b.Last["own"]; checked >= start.UnixMilli() && checked > 0 && checked <= now.UnixMilli() {
		h.Checks[day(time.UnixMilli(checked).In(now.Location()))] = true
	}
	for _, c := range b.Cards {
		if c.Day < first || c.Day > day(now) || c.ID == "" || h.Ignore[c.ID] != "" {
			continue
		}
		row, exists := h.Cards[c.ID]
		newTarget := !exists || row.Network != c.Network || row.Kind != c.Kind
		if newTarget {
			row = impactDecision{Day: c.Day, Kind: c.Kind, Network: c.Network, Edited: row.Edited || exists}
			// Older app versions did not keep creation time.
			row.Created = c.Created
		}
		if c.Kind == "post" && (newTarget || row.Status != c.Status) {
			row.Owner = impactID(c.Account)
			row.Topics = adaptiveTopics(c.Title)
		}
		row.Status = c.Status
		row.Area = missionArea(c)
		if c.Kind == "post" {
			row.ArtCue = ""
			if c.ArtRevision == 0 && (c.ImageCue == "dry" || c.ImageCue == "absurd") && len(c.Image) > 0 {
				row.ArtCue = c.ImageCue
			}
			row.Bucket = missionClass(c.Body)
			if c.Amplify != nil {
				row.Bucket = "amplify"
			}
		}
		row.Edited = row.Edited || c.Feedback != "" || c.PreviousBody != ""
		if row.Approved == 0 && c.Approved > 0 {
			row.Approved, row.FirstVersion = c.Approved, !row.Edited
		}
		if c.confirmedThreadsPost() || c.Network == "x" && c.Kind == "post" && xOwnedStatus(c.Permalink, c.Account) {
			row.Post = impactID(c.Permalink)
		}
		if c.Kind == "post" && postRE.MatchString(c.Permalink) {
			row.Post, row.Tag = impactID(c.Permalink), impactID(c.MentionURL)
		}
		h.Cards[c.ID] = row
	}

	for _, o := range b.Items {
		if (o.Kind != "own" && o.Kind != "comment") || o.Seen <= 0 || o.Seen > now.UnixMilli() {
			continue
		}
		when, err := time.Parse(time.RFC3339, o.Date)
		if err != nil || when.Before(start) || when.UnixMilli() > o.Seen {
			continue
		}
		if o.Kind == "own" && xOwnedStatus(o.URL, o.Profile) {
			// A fixed observation age makes the two X periods comparable. Missing
			// metrics never become zero or get filled in by a later observation.
			if h.X == nil {
				h.X = map[string]xSnapshot{}
			}
			key := impactID(o.URL)
			v, ok := h.X[key]
			if !ok {
				v.Published = when.UnixMilli()
			}
			age := time.UnixMilli(o.Seen).Sub(when)
			// Surface real counters even when the first observation was too late
			// for a comparable sample. Never infer a zero or sum repeated reads.
			if v.Published == when.UnixMilli() && (o.Impressions != nil || o.Reactions != nil || o.Comments != nil) &&
				(v.Latest == nil || v.Latest.At < o.Seen) {
				v.Latest = &xReading{o.Seen, o.Impressions, o.Reactions, o.Comments}
			}
			if o.Impressions != nil && v.Published == when.UnixMilli() && o.Seen > v.LastViewAt {
				v.LastViews, v.LastViewAt = o.Impressions, o.Seen
			}
			if v.Sampled == 0 && v.Published == when.UnixMilli() && age >= 24*time.Hour && age <= 48*time.Hour && (o.Impressions != nil || o.Reactions != nil || o.Comments != nil) {
				v.Sampled = o.Seen
				v.Views, v.Likes, v.Replies = o.Impressions, o.Reactions, o.Comments
				if v.Views != nil {
					v.ViewsSampled = o.Seen
				}
			}
			if ok || len(h.X) < 10000 {
				h.X[key] = v
			}
			continue
		}
		if !profileRE.MatchString(o.Profile) {
			continue
		}
		if o.Kind == "comment" {
			if parent := commentParent(o.URL); parent != "" {
				k := impactID(o.URL)
				if _, ok := h.Responses[k]; !ok && len(h.Responses) < 10000 {
					h.Responses[k] = impactResponse{impactID(parent), impactID(o.Profile), when.UnixMilli(), o.Seen}
				}
			}
			continue
		}
		if !postRE.MatchString(o.URL) {
			continue
		}
		k := impactID(o.URL)
		p, ok := h.Posts[k]
		if !ok {
			if len(h.Posts) >= 4096 {
				continue
			}
			p = impactPost{Owner: impactID(o.Profile), Published: when.UnixMilli()}
		}
		// Freeze the first paired measurement at comparable post age.
		// Don't add cumulative counters across repeat reads.
		age := time.UnixMilli(o.Seen).Sub(when)
		if p.Sampled == 0 && p.Owner == impactID(o.Profile) && p.Published == when.UnixMilli() &&
			age >= 24*time.Hour && age < 48*time.Hour && o.Impressions != nil && o.Reactions != nil &&
			*o.Impressions >= 0 && *o.Reactions >= 0 && *o.Impressions < 1e12 && *o.Reactions < 1e12 {
			p.Sampled, p.Impressions, p.Reactions = o.Seen, *o.Impressions, *o.Reactions
		}
		h.Posts[k] = p
	}
}

func impactRate(n, impressions int) *float64 {
	if impressions <= 0 {
		return nil
	}
	r := 1000 * float64(n) / float64(impressions)
	return &r
}

func impactMedian(values []float64) *float64 {
	if len(values) == 0 {
		return nil
	}
	slices.Sort(values)
	m := (values[(len(values)-1)/2] + values[len(values)/2]) / 2
	return &m
}

func (b *Board) impactReport(now time.Time, account string) impactSummary {
	h := b.Impact
	loc := now.Location()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	out := impactSummary{Demo: h.Demo, Adaptive: b.adaptiveNotes(now, account)}
	owner := impactID(account)
	// Activity rows without a full timestamp can show exact counters. Keep
	// those daily observations separate from fixed-age comparisons.
	if !h.Demo && profileRE.MatchString(account) {
		latest := map[string]Observation{}
		for _, o := range b.Items {
			if o.Kind == "own" && o.Profile == account && postRE.MatchString(o.URL) && o.Seen >= now.Add(-24*time.Hour).UnixMilli() && o.Seen <= now.UnixMilli() && o.Seen > latest[o.URL].Seen {
				latest[o.URL] = o
			}
		}
		for _, o := range latest {
			if o.Impressions == nil || *o.Impressions < 0 || *o.Impressions >= 1e12 {
				continue
			}
			out.RecentLinkedInPosts++
			out.RecentLinkedInImpressions += *o.Impressions
			if o.Reactions != nil && *o.Reactions >= 0 && *o.Reactions < 1e12 {
				out.RecentLinkedInReactionPosts++
				out.RecentLinkedInReactions += *o.Reactions
			}
		}
	}
	if h.Demo {
		owner = "demo"
	}
	for _, p := range b.People {
		if p.Star && !p.Muted && xProfileRE.MatchString(p.XProfile) {
			out.XWeeklyEligible++
			if p.XChecked >= now.AddDate(0, 0, -7).UnixMilli() && p.XChecked <= now.UnixMilli() {
				out.XWeeklyChecked++
			}
		}
		if p.Star && !p.Muted && profileRE.MatchString(p.Profile) {
			out.WeeklyEligible++
			if p.Checked >= now.AddDate(0, 0, -7).UnixMilli() && p.Checked <= now.UnixMilli() {
				out.WeeklyChecked++
			}
		}
	}
	// Count distinct, dated responses from other profiles on the author's
	// posts only. The general comment counter can include our own links.
	responses := map[string][]impactResponse{}
	for _, c := range h.Responses {
		p, ok := h.Posts[c.Parent]
		if !ok || p.Owner != owner || c.Actor == "" || c.Actor == owner || c.Published < p.Published || c.Seen > p.Sampled {
			continue
		}
		responses[c.Parent] = append(responses[c.Parent], c)
	}
	var hours [4][]float64
	var dates [4]map[string]bool
	for i := range dates {
		dates[i] = map[string]bool{}
	}
	for idx, period := range []*impactPeriod{&out.Current, &out.Previous} {
		end := today.AddDate(0, 0, -28*idx)
		start := end.AddDate(0, 0, -28)
		period.From, period.Through = day(start), day(end.AddDate(0, 0, -1))
		in := func(d string) bool { return d >= period.From && d <= period.Through }
		for _, m := range h.X {
			if !in(day(time.UnixMilli(m.Published).In(loc))) {
				continue
			}
			period.XObserved++
			if x := m.Latest; x != nil {
				period.XLatestPosts++
				views := x.Views
				if views == nil {
					views = m.LastViews
				}
				if views != nil {
					period.XLatestViewCount++
					period.XLatestViews += *views
				}
				if x.Likes != nil {
					period.XLatestLikeCount++
					period.XLatestLikes += *x.Likes
				}
				if x.Replies != nil {
					period.XLatestReplyCount++
					period.XLatestReplies += *x.Replies
				}
			}
			if m.Sampled == 0 {
				switch {
				case now.Sub(time.UnixMilli(m.Published)) <= 48*time.Hour:
					period.XWaiting++
				case m.Latest != nil:
					period.XLate++
				default:
					period.XMissing++
				}
				continue
			}
			period.XMeasured++
			if m.Views != nil {
				period.XViews += *m.Views
				period.XViewCount++
			}
			if m.Likes != nil {
				period.XLikes += *m.Likes
				period.XLikeCount++
			}
			if m.Replies != nil {
				period.XResponses += *m.Replies
				period.XResponseCount++
			}
		}
		for d := range h.Checks {
			if in(d) {
				period.CheckDays++
			}
		}
		drafts, published := map[string]bool{}, map[string]bool{}
		tags := map[string]string{}
		var waits []float64
		for _, c := range h.Cards {
			if !in(c.Day) {
				continue
			}
			period.Cards++
			if c.Network == "threads" && c.Kind == "post" {
				period.ThreadsDrafts++
				if c.Status == "confirmed" {
					period.ThreadsPublished++
					// A media ID confirms publication even without a permalink.
					published[c.Day] = true
				}
			}
			if c.Network == "x" {
				if c.Kind == "post" {
					period.XDrafts++
					if c.Post != "" {
						period.XPublished++
					}
				}
				if c.Kind == "comment" && c.Status == "confirmed" {
					period.XReplies++
				}
			}
			if c.Kind == "post" {
				drafts[c.Day] = true
			}
			if c.Post != "" {
				published[c.Day] = true
				if c.Tag != "" {
					tags[c.Post] = c.Tag
				}
			}
			if c.Approved > 0 {
				period.Approved++
				if c.FirstVersion {
					period.FirstVersion++
				}
				if c.Created > 0 && c.Approved >= c.Created {
					waits = append(waits, float64(c.Approved-c.Created)/60000)
				}
			} else if c.Status == "review" {
				period.Unreviewed++
			}
			if c.Edited {
				period.Edited++
			}
			switch c.Status {
			case "denied":
				period.Denied++
			case "failed", "partial", "unknown", "sending", "linking":
				period.Problems++
			case "confirmed":
				if c.Kind == "reply" || c.Kind == "email" {
					period.Replies++
				}
			}
		}
		period.WaitMinutes = impactMedian(waits)
		period.DraftDays, period.PublishedDays = len(drafts), len(published)
		people := map[string]bool{}
		counts := map[string]int{}
		daily := map[string]*impactGroup{}
		for k, p := range h.Posts {
			t := time.UnixMilli(p.Published).In(loc)
			d := day(t)
			if p.Owner != owner || !in(d) {
				continue
			}
			counts[d]++
			period.PostCount++
			if p.Sampled == 0 {
				continue
			}
			period.Measured++
			period.Impressions += p.Impressions
			period.Reactions += p.Reactions
			n := len(responses[k])
			period.Comments += n
			if tags[k] != "" {
				period.Tagged++
			}
			responded := false
			for _, response := range responses[k] {
				people[response.Actor] = true
				if response.Actor == tags[k] {
					responded = true
				}
			}
			if responded {
				period.TagResponses++
			}
			if daily[d] == nil {
				daily[d] = &impactGroup{}
			}
			g := daily[d]
			g.Posts++
			g.Impressions += p.Impressions
			g.Engagements += p.Reactions + n
			if rate := impactRate(p.Reactions+n, p.Impressions); rate != nil {
				i := t.Hour() / 6
				hours[i] = append(hours[i], *rate)
				dates[i][d] = true
			}
		}
		period.PostDays = len(counts)
		period.Participants = len(people)
		period.Rate = impactRate(period.Reactions+period.Comments, period.Impressions)
		for d, count := range counts {
			row := &period.Frequency[min(4, count)-1]
			row.Days++
			if group := daily[d]; group != nil {
				row.Posts += group.Posts
				row.Impressions += group.Impressions
				row.Engagements += group.Engagements
			}
			row.Rate = impactRate(row.Engagements, row.Impressions)
		}
	}
	for i, rates := range hours {
		if len(dates[i]) < 3 {
			continue
		}
		out.Timing = append(out.Timing, impactTiming{i * 6, len(rates), len(dates[i]), *impactMedian(rates)})
	}
	slices.SortStableFunc(out.Timing, func(a, b impactTiming) int {
		switch {
		case a.Median > b.Median:
			return -1
		case a.Median < b.Median:
			return 1
		}
		return 0
	})
	return out
}

// Deterministic fictional history is isolated from the personal board.
func (b *Board) seedImpact(now time.Time) {
	h := ImpactLog{Cards: map[string]impactDecision{}, Posts: map[string]impactPost{}, Responses: map[string]impactResponse{}, Checks: map[string]bool{}, Demo: true}
	for d := 1; d <= 56; d++ {
		t := now.AddDate(0, 0, -d)
		date := day(t)
		if d%16 != 0 {
			h.Checks[date] = true
		}
		posts := 1
		if d%3 == 0 {
			posts = 2
		}
		if d%9 == 0 {
			posts = 3
		}
		for j := 0; j < posts; j++ {
			key := fmt.Sprintf("%d-%d", d, j)
			hour := []int{9, 14, 19}[(d+j)%3]
			start := time.Date(t.Year(), t.Month(), t.Day(), hour, 0, 0, 0, t.Location())
			views := 630 + (d*151+j*77)%710
			if d < 29 {
				views += 190
			}
			count := views * (18 + hour%9 + d%6) / 1000
			if hour == 9 {
				count += 13
			}
			if d < 29 {
				count += 6
			}
			p := impactPost{Owner: "demo", Published: start.UnixMilli()}
			if d >= 2 && d%16 != 0 {
				p.Sampled, p.Impressions, p.Reactions = start.Add(26*time.Hour).UnixMilli(), views, count
			}
			h.Posts[key] = p
			c := impactDecision{Day: date, Kind: "post", Status: "confirmed", Created: start.Add(-time.Duration(13+d%20) * time.Minute).UnixMilli(), Approved: start.Add(-5 * time.Minute).UnixMilli(), FirstVersion: d%5 != 0, Edited: d%5 == 0, Post: key}
			for x := 0; x < 2+d%4; x++ {
				tag := fmt.Sprintf("p%d", (d*7+x+j)%50)
				if x == 0 && d%3 == 0 {
					c.Tag = tag
				}
				h.Responses[fmt.Sprintf("%s-%d", key, x)] = impactResponse{key, tag, start.Add(time.Hour).UnixMilli(), start.Add(2 * time.Hour).UnixMilli()}
			}
			if c.Tag == "" && d%4 == 0 {
				c.Tag = "no reply"
			}
			h.Cards[key] = c
		}
		row := impactDecision{Day: date, Kind: "reply", Status: "confirmed", Approved: t.UnixMilli(), Created: t.Add(-12 * time.Minute).UnixMilli(), FirstVersion: true}
		if d%6 == 0 {
			row.Status, row.Approved = "denied", 0
		}
		h.Cards["reply-"+date] = row
	}
	b.Impact = h
}

// A failed notification check used to skip own posts for the whole monitor
// pass. Only revisit them when the first comparable reading is due.
func (a *Engine) dueXMeasurement(now time.Time) bool {
	if now.Hour() < 8 || now.Hour() >= 21 || !a.xPaired() || a.feedTabState("x") != "ready" ||
		now.Sub(a.maintenance.lastImpact) < 2*time.Hour {
		return false
	}
	b := &a.st.Real
	last := b.Last["x.own"]
	if now.Sub(time.UnixMilli(last)) < time.Hour {
		return false
	}
	for _, post := range b.Impact.X {
		age := now.Sub(time.UnixMilli(post.Published))
		if post.Sampled == 0 && age >= 24*time.Hour && age <= 48*time.Hour {
			return true
		}
	}
	// Owner posts can be missing from the first profile sample. A confirmed
	// receipt can schedule a read but cannot supply a metric or publication time.
	for _, c := range b.Cards {
		if c.Kind != "post" || c.Network != "x" || c.Status != "confirmed" || c.Account != a.st.Settings.XAccount || !xOwnedStatus(c.Permalink, c.Account) {
			continue
		}
		age := now.Sub(time.UnixMilli(c.Approved))
		if age >= 24*time.Hour && age <= 48*time.Hour && b.Impact.X[impactID(c.Permalink)].Sampled == 0 {
			return true
		}
	}
	return false
}
