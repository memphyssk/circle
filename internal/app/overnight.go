package app

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
)

// Cloud jobs have a short lease. They cannot read the encrypted backup.
// Interests and subscriptions are independent, explicit opt-ins.
type briefingOptions struct {
	Off, Channels, Private, PendingDelete, Weekly bool
}
type overnightRuntime struct {
	origin, message, editionMessage string
	next, nextEdition               time.Time
	loading, writing                bool
	checked                         int64
	feeds, failed                   int
	stories                         []editor.Story
}
type cloudHeadline struct {
	Source, Title, URL, Summary, Feed string
	Published                         time.Time
	Match, Outlets                    int
}
type cloudReading struct {
	Checked              int64
	CheckedFeeds, Failed int
	Stories              []cloudHeadline
}
type watchInputs struct {
	Feeds []string
	Terms map[string]int
}

var watchWord = regexp.MustCompile(`[\p{L}\p{N}]+(?:\.[0-9]+)*`)
var watchSub = regexp.MustCompile(`^https://[a-z0-9][a-z0-9-]{0,61}\.substack\.com/feed$`)

func watchedChannels(b *Board) []string {
	out := []string{}
	for _, f := range b.Sources.Feeds {
		if f.Kind != "YouTube" && (f.Kind != "Substack" || !watchSub.MatchString(f.URL)) {
			continue
		}
		if u, e := sources.FeedURL(f.Kind, f.URL); e == nil && u == f.URL && !slices.Contains(out, u) {
			out = append(out, u)
		}
		if len(out) == 20 {
			break
		}
	}
	sort.Strings(out)
	return out
}
func watchHMAC(key []byte, text string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(text))
	return m.Sum(nil)
}
func watchRequest(b *Board, o briefingOptions, token string, now time.Time) watchInputs {
	p := watchInputs{[]string{}, map[string]int{}}
	if o.Channels {
		p.Feeds = watchedChannels(b)
	}
	if !o.Private {
		return p
	}
	freq := map[string]int{}
	add := func(text string, w int) {
		seen := map[string]bool{}
		for _, s := range watchWord.FindAllString(strings.ToLower(text), 110) {
			if len(s) < 4 || len(s) > 48 || topicStop[s] || seen[s] {
				continue
			}
			seen[s] = true
			freq[s] += w
		}
	}
	for _, s := range b.Strategy.Posts {
		if s.Public && s.Published >= now.AddDate(0, 0, -45).UnixMilli() && s.Published <= now.UnixMilli() {
			add(strings.Join(s.Topics, " "), 3)
			add(s.Body, 1)
		}
	}
	for _, person := range b.People {
		if person.Star && !person.Muted {
			add(person.Note, 2)
		}
	}
	var keys []string
	for k := range freq {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if freq[keys[i]] == freq[keys[j]] {
			return keys[i] < keys[j]
		}
		return freq[keys[i]] > freq[keys[j]]
	})
	key := watchHMAC([]byte(token), "Circle/overnight/v1/interest")
	for _, s := range keys[:min(len(keys), 96)] {
		p.Terms[hex.EncodeToString(watchHMAC(key, s))] = min(freq[s], 8)
	}
	return p
}
func (c cloudClient) readBrief(ctx context.Context, p watchInputs, stop bool) (cloudReading, error) {
	var out cloudReading
	if !c.valid() {
		return out, errBackupOffline
	}
	method := "POST"
	data, _ := json.Marshal(p)
	if stop {
		method = "DELETE"
		data = nil
	}
	req, err := http.NewRequestWithContext(ctx, method, c.origin+"/v1/brief", bytes.NewReader(data))
	if err != nil {
		return out, errBackupOffline
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Transport: c.transport, Timeout: 18 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return out, errBackupOffline
	}
	defer res.Body.Close()
	if stop && res.StatusCode == 204 {
		return out, nil
	}
	if res.StatusCode == 404 {
		return out, errors.New("Update Circle Cloud to enable overnight reading.")
	}
	if res.StatusCode != 200 || stop {
		return out, errors.New("Circle Cloud couldn’t sync overnight reading.")
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
	if err != nil || len(raw) > 2<<20 || json.Unmarshal(raw, &out) != nil || len(out.Stories) > 72 || out.CheckedFeeds > 23 || out.Failed < 0 || out.Failed > out.CheckedFeeds || out.Checked < 0 {
		return cloudReading{}, errBackupResponse
	}
	return out, nil
}
func (r cloudReading) fresh(b *Board, p watchInputs, now time.Time) []editor.Story {
	var list []editor.Story
	if r.Checked == 0 || r.Checked > now.Add(time.Minute*5).UnixMilli() || r.Checked < now.Add(-48*time.Hour).UnixMilli() {
		return nil
	}
	for _, h := range r.Stories {
		if h.Published.After(now) || now.Sub(h.Published) > 48*time.Hour || !sources.PublicURL(h.URL) || len(h.Title) < 4 || len(h.Title) > 800 || len(h.Summary) > 1800 {
			continue
		}
		var src string
		switch h.Feed {
		case "https://techcrunch.com/feed/":
			src = "TechCrunch"
		case "https://venturebeat.com/feed/":
			src = "VentureBeat"
		case "https://news.ycombinator.com/rss":
			src = "Hacker News"
		default:
			if slices.Contains(p.Feeds, h.Feed) {
				for _, f := range b.Sources.Feeds {
					if f.URL == h.Feed {
						src = f.Kind + " · " + f.label()
						break
					}
				}
			}
		}
		if src != "" {
			list = append(list, editor.Story{Source: src, Title: clip(h.Title, 180), Summary: clip(h.Summary, 420), URL: h.URL, Published: h.Published})
		}
	}
	return mergeNews(list, nil)
}
func (a *Engine) overnightView() Object {
	r, o := a.overnight, a.st.Briefing
	v := Object{"Enabled": !o.Off, "Private": o.Private, "Channels": o.Channels, "Pending": o.PendingDelete, "Weekly": o.Weekly, "Writing": r.writing, "EditionMessage": r.editionMessage, "Edition": a.st.Real.Newsletter, "Loading": r.loading}
	if r.origin != "" && r.origin == a.st.Backup.URL {
		v["Message"] = r.message
		if !o.Off {
			v["Checked"] = r.checked
			v["Feeds"] = r.feeds
			v["Failed"] = r.failed
			list := a.overnightStories()
			v["Stories"] = list[:min(6, len(list))]
		}
	}
	return v
}
func (a *Engine) overnightStories() []editor.Story {
	r := a.overnight
	if a.st.Briefing.Off || r.origin == "" || r.origin != a.st.Backup.URL {
		return nil
	}
	var rows []editor.Story
	for _, s := range r.stories {
		if a.now().Sub(s.Published) > 48*time.Hour {
			continue
		}
		if strings.Contains(s.Source, " · ") {
			if !a.st.Briefing.Channels || !slices.ContainsFunc(a.st.Real.Sources.Feeds, func(f sourceFeed) bool { return s.Source == f.Kind+" · "+f.label() }) {
				continue
			}
		}
		rows = append(rows, s)
	}
	return rows
}
func (a *Engine) tickOvernight() {
	if !a.st.Live || a.backup.restoring {
		return
	}
	now := a.now()
	if !a.st.Paused && a.st.Briefing.Weekly && a.st.Real.Newsletter.Body == "" && !a.overnight.writing && !now.Before(a.overnight.nextEdition) && now.Hour() >= 8 && len(a.busy) == 0 {
		a.overnight.nextEdition = now.Add(3 * time.Hour)
		if t := a.st.Real.Newsletter.Created; t == 0 || now.Sub(time.UnixMilli(t)) >= 7*24*time.Hour {
			_ = a.beginEdition(true)
		}
	}
	r, cfg, o := &a.overnight, a.st.Backup, a.st.Briefing
	if cfg.URL == "" || r.loading || cfg.Conflict || (!o.PendingDelete && (o.Off || a.st.Paused || cfg.Paused)) || r.origin == cfg.URL && now.Before(r.next) {
		return
	}
	c := cloudClient{cfg.URL, cfg.Secret, a.backup.transport}
	if !c.valid() {
		return
	}
	if r.origin != cfg.URL {
		r.stories = nil
		r.checked = 0
		r.failed = 0
		r.feeds = 0
	}
	r.origin = cfg.URL
	r.loading = true
	r.message = ""
	input := watchRequest(&a.st.Real, o, cfg.Secret, now)
	go func() {
		res, err := c.readBrief(context.Background(), input, o.PendingDelete)
		a.mu.Lock()
		defer a.mu.Unlock()
		r.loading = false
		if c.origin != a.st.Backup.URL || c.token != a.st.Backup.Secret || a.st.Briefing.Private != o.Private || a.st.Briefing.Channels != o.Channels || a.st.Briefing.Off != o.Off || a.backup.restoring {
			return
		}
		now := a.now()
		r.next = now.Add(15 * time.Minute)
		if err != nil {
			r.message = err.Error()
			r.next = now.Add(time.Minute * 5)
			a.changed()
			return
		}
		if o.PendingDelete {
			r.stories = nil
			r.checked = 0
			r.failed = 0
			r.feeds = 0
			if err := a.mutate(func(s *State, _ *Board) error { s.Briefing.PendingDelete = false; return nil }); err != nil {
				r.message = "Couldn’t save the change in this workspace."
				a.changed()
			}
			return
		}
		if !a.st.Live || a.st.Paused || a.st.Backup.Paused || a.st.Backup.Conflict {
			return
		}
		if res.Checked == 0 {
			r.next = now.Add(75 * time.Second)
		}
		r.checked = res.Checked
		r.failed = res.Failed
		r.feeds = res.CheckedFeeds
		r.stories = res.fresh(&a.st.Real, input, now)
		if len(r.stories) > 0 {
			// Merge only new evidence so an unchanged poll never triggers a new backup.
			merged := mergeNews(a.st.Real.News, r.stories)
			if len(merged) > len(a.st.Real.News) {
				merged = slices.DeleteFunc(merged, func(s editor.Story) bool { return now.Sub(s.Published) > 48*time.Hour })
				err = a.mutate(func(s *State, b *Board) error { b.News = orderNews(merged, b.publicTopics(now), now); return nil })
				if err == nil {
					return
				}
				r.message = "Couldn’t save the new stories in this workspace."
			}
		}
		a.changed()
	}()
}
func (a *Engine) overnightCommand(method string, p Params) (any, error) {
	if !a.st.Live || a.backup.restoring || p.telegram != nil || p.phone != nil {
		return nil, ErrStale
	}
	if strings.HasPrefix(method, "edition") {
		return a.editionCommand(method, p)
	}
	if a.overnight.loading || a.st.Backup.URL == "" {
		return nil, errors.New("Wait for the cloud connection to finish.")
	}
	if method == "overnightOptions" {
		err := a.mutate(func(s *State, b *Board) error {
			o := &s.Briefing
			o.Off = !p.Enabled
			o.Channels = p.Enabled && p.Allow
			o.Private = p.Enabled && p.Auto
			o.PendingDelete = !p.Enabled
			return nil
		})
		if err != nil {
			return nil, err
		}
		a.overnight.stories = nil
		a.overnight.checked = 0
	} else if method != "overnightRefresh" {
		return nil, ErrStale
	}
	a.overnight.next = time.Time{}
	a.tickOvernight()
	return true, nil
}
