package editor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Public indexes supply headline leads. There is no generative call on this
// route and no article fetch, including redirects to publisher-controlled sites.
const (
	gdeltIndex = "https://api.gdeltproject.org/api/v2/doc/doc"
	hnIndex    = "https://hn.algolia.com/api/v1/search_by_date"
)

type indexedStory struct {
	ResearchSource
	indexed time.Time
}
type indexResult struct {
	items       []indexedStory
	unavailable bool
}

// GDELT is a shared, rate-limited resource. A second lookup during the
// cooldown can still get Hacker News leads without queueing another request.
var gdeltWindow struct {
	sync.Mutex
	until time.Time
}

func reserveGDELT(now time.Time) bool {
	gdeltWindow.Lock()
	defer gdeltWindow.Unlock()
	if now.Before(gdeltWindow.until) {
		return false
	}
	gdeltWindow.until = now.Add(6 * time.Second)
	return true
}

func (a OpenAI) searchIndexes(ctx context.Context, q string, now time.Time) (ResearchResult, error) {
	transport := a.transport
	if transport == nil {
		transport = publicFeeds
	}
	client := &http.Client{Transport: transport, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	// Drop operator punctuation before interpolating into either search language.
	terms := strings.FieldsFunc(q, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) })
	clean := strings.Join(terms, " ")
	if clean == "" {
		return ResearchResult{}, errResearchInput
	}
	since := now.AddDate(0, 0, -30)
	var news, stories indexResult
	var wg sync.WaitGroup
	if a.transport != nil || reserveGDELT(now) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			params := url.Values{
				"query": {strings.ToLower(clean) + " sourcelang:english"}, "mode": {"artlist"}, "sort": {"datedesc"},
				"timespan": {"30d"}, "maxrecords": {"15"}, "format": {"json"},
			}
			var v struct {
				Articles []struct{ Title, URL, SeenDate string }
			}
			raw, err := get(ctx, client, gdeltIndex+"?"+params.Encode(), 384<<10)
			if err != nil || json.Unmarshal(raw, &v) != nil || v.Articles == nil {
				news.unavailable = true
				return
			}
			for _, s := range v.Articles {
				at, err := time.Parse("20060102T150405Z", s.SeenDate)
				if err == nil {
					news.add(s.Title, s.URL, at, since, now, "Indexed by GDELT")
				}
			}
		}()
	} else {
		news.unavailable = true
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		params := url.Values{
			"query": {clean}, "tags": {"story"}, "hitsPerPage": {"15"},
			"numericFilters": {fmt.Sprintf("created_at_i>%d", since.Unix())},
		}
		var v struct {
			Hits []struct {
				Title, URL string
				Created    string `json:"created_at"`
			}
		}
		raw, err := get(ctx, client, hnIndex+"?"+params.Encode(), 384<<10)
		if err != nil || json.Unmarshal(raw, &v) != nil || v.Hits == nil {
			stories.unavailable = true
			return
		}
		for _, s := range v.Hits {
			at, err := time.Parse(time.RFC3339, s.Created)
			if err == nil {
				stories.add(s.Title, s.URL, at, since, now, "Submitted to Hacker News")
			}
		}
	}()
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return ResearchResult{}, err
	}
	items := append(news.items, stories.items...)
	if len(items) == 0 {
		if news.unavailable || stories.unavailable {
			return ResearchResult{}, errors.New("public search indexes were unavailable or returned no usable leads. Try again later")
		}
		return ResearchResult{}, errors.New("no recent public headlines matched. Try fewer, more specific keywords")
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].indexed.After(items[j].indexed) })
	r := ResearchResult{Provider: "Public indexes"}
	seen := map[string]bool{}
	for _, s := range items {
		key, title := newsKey(s.URL), strings.ToLower(s.Title)
		if seen[key] || seen[title] {
			continue
		}
		seen[key], seen[title] = true, true
		r.Sources = append(r.Sources, s.ResearchSource)
		if len(r.Sources) == 8 {
			break
		}
	}
	var lines []string
	if news.unavailable {
		lines = append(lines, "The GDELT news index was unavailable.")
	}
	if stories.unavailable {
		lines = append(lines, "Hacker News search was unavailable.")
	}
	for i, s := range r.Sources {
		lines = append(lines, fmt.Sprintf("%s [%d]", s.Title, i+1))
	}
	r.Summary = strings.Join(lines, "\n")
	return r, nil
}

func (r *indexResult) add(title, link string, at, since, now time.Time, source string) {
	if len(r.items) >= 15 || at.Before(since) || at.After(now.Add(time.Minute)) || researchURL(link) == "" {
		return
	}
	title = plain(title, 180)
	if title == "" || researchLink.MatchString(title) || researchCommand.MatchString(title) || strings.ContainsAny(title, "[]") {
		return
	}
	r.items = append(r.items, indexedStory{
		ResearchSource: ResearchSource{Title: title, URL: link, Excerpt: source + " · " + at.UTC().Format("2 Jan 2006") + " UTC"},
		indexed:        at,
	})
}
