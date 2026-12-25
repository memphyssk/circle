// Package editor prepares evidence and drafts. It has no publication tools.
package editor

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Published is the feed publication or HN submission time, not the date of the
// event described in an article. Summary contains feed evidence only.
type Story struct {
	Source     string    `json:"source"`
	Title      string    `json:"title"`
	URL        string    `json:"url"`
	Discussion string    `json:"discussion,omitempty"`
	Summary    string    `json:"summary,omitempty"`
	Published  time.Time `json:"published"`
	Score      int       `json:"score,omitempty"`
}

const (
	hnHost = "hacker-news.firebaseio.com"
	hnBase = "https://" + hnHost + "/v0/"
	tcFeed = "https://techcrunch.com/feed/"
	vbFeed = "https://venturebeat.com/feed/"
)

// A new client is built for each refresh. Keep throttling across manual and
// daily refreshes in this process, with independent clocks for each publisher.
type feedTransport struct {
	base  http.RoundTripper
	now   func() time.Time
	mu    sync.Mutex
	until map[string]time.Time
}

var publicFeeds = &feedTransport{base: http.DefaultTransport, now: time.Now}

type feedLimited struct{ until time.Time }

func (e *feedLimited) Error() string {
	return "HTTP 429. Paused until " + e.until.UTC().Format("2 Jan 15:04:05 UTC") + "."
}

func retryTime(value string, now time.Time) time.Time {
	value = strings.TrimSpace(value)
	if seconds, err := strconv.ParseUint(value, 10, 32); err == nil {
		return now.Add(time.Duration(max(1, seconds)) * time.Second)
	}
	if t, err := http.ParseTime(value); err == nil && t.After(now) {
		return t
	}
	// Some feeds omit Retry-After. Avoid hammering them on repeated refresh.
	return now.Add(15 * time.Minute)
}

func (t *feedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	host := strings.TrimPrefix(strings.ToLower(req.URL.Hostname()), "www.")
	t.mu.Lock()
	until := t.until[host]
	t.mu.Unlock()
	if t.now().Before(until) {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, &feedLimited{until}
	}
	resp, err := t.base.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusTooManyRequests {
		return resp, err
	}
	_ = resp.Body.Close()
	until = retryTime(resp.Header.Get("Retry-After"), t.now())
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.until == nil {
		t.until = make(map[string]time.Time)
	}
	// Several HN submissions can already be in flight. Keep the longest wait.
	if until.After(t.until[host]) {
		t.until[host] = until
	}
	return nil, &feedLimited{t.until[host]}
}

// FetchNews collects up to 48 hours of public stories. A failed provider
// contributes warnings, without discarding results from another provider.
func FetchNews(ctx context.Context, now time.Time) ([]Story, []string) {
	client := &http.Client{Transport: publicFeeds, Timeout: 8 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		from := strings.TrimPrefix(via[0].URL.Host, "www.")
		to := strings.TrimPrefix(req.URL.Host, "www.")
		if len(via) > 3 || from != to || req.URL.Scheme != "https" || req.URL.User != nil {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	return fetchNews(ctx, now, client)
}

type feedResult struct {
	stories  []Story
	warnings []string
}

func fetchNews(ctx context.Context, now time.Time, client *http.Client) ([]Story, []string) {
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	results := make([]feedResult, 3)
	for i, pub := range []struct{ source, endpoint string }{{"TechCrunch", tcFeed}, {"VentureBeat", vbFeed}} {
		wg.Add(1)
		go func(i int, source, endpoint string) {
			defer wg.Done()
			raw, err := get(ctx, client, endpoint, 5<<20)
			if err == nil {
				results[i].stories, err = parseFeed(raw, source)
			}
			if err != nil {
				results[i].warnings = []string{source + " • " + err.Error()}
			}
		}(i, pub.source, pub.endpoint)
	}
	wg.Add(1)
	go func() { defer wg.Done(); results[2] = fetchHN(ctx, client) }()
	wg.Wait()
	index := map[string]int{}
	var stories []Story
	var warnings []string
	for _, result := range results {
		warnings = append(warnings, result.warnings...)
		fresh := false
		for _, s := range result.stories {
			if s.Published.Before(now.Add(-48*time.Hour)) || s.Published.After(now) {
				continue
			}
			fresh = true
			key := newsKey(s.URL)
			if j, ok := index[key]; ok {
				// Prefer the publisher's date and summary over commentary on HN.
				if s.Discussion != "" && s.Score >= stories[j].Score {
					stories[j].Discussion = s.Discussion
					stories[j].Score = s.Score
				}
				continue
			}
			index[key] = len(stories)
			stories = append(stories, s)
		}
		if !fresh && len(result.stories) != 0 {
			warnings = append(warnings, result.stories[0].Source+" • No stories in the past 48 hours.")
		}
	}
	sort.SliceStable(stories, func(i, j int) bool { return stories[i].Published.After(stories[j].Published) })
	return stories, warnings
}

func get(ctx context.Context, client *http.Client, target string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, errors.New("invalid feed address")
	}
	req.Header.Set("User-Agent", "Circle/1.0 (desktop RSS reader)")
	req.Header.Set("Accept", "application/rss+xml, application/xml, text/xml, application/json")
	r, err := client.Do(req)
	if err != nil {
		var limited *feedLimited
		if errors.As(err, &limited) {
			return nil, limited
		}
		return nil, errors.New("connection failed or timed out")
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", r.StatusCode)
	}
	return bounded(r.Body, limit)
}

func bounded(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, errors.New("incomplete or oversized response")
	}
	return data, nil
}

var webTags = regexp.MustCompile("(?is)<[^>]{0,1000}>")

func plain(s string, max int) string {
	s = html.UnescapeString(webTags.ReplaceAllString(s, " "))
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) || unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	return clip(strings.Join(strings.Fields(s), " "), max)
}

func clip(s string, max int) string {
	if len(s) <= max {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return strings.TrimSpace(string(r[:max-1])) + "…"
}

// The reader never fetches article URLs. Only explicit, public-looking HTTPS
// links may be returned for review or included in a source comment.
func sourceURL(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "https://") || len(s) > 1225 || strings.ContainsAny(s, "\\<> \"'") || strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return ""
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost") || net.ParseIP(host) != nil {
		return ""
	}
	return s
}

func newsKey(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return s
	}
	q := u.Query()
	for k := range q {
		if strings.HasPrefix(strings.ToLower(k), "utm_") || k == "gclid" || k == "fbclid" {
			q.Del(k)
		}
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") + strings.TrimSuffix(u.EscapedPath(), "/") + "?" + q.Encode()
}

func parseFeed(raw []byte, source string) ([]Story, error) {
	var doc struct {
		Items []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			Description string `xml:"description"`
			Date        string `xml:"pubDate"`
		} `xml:"channel>item"`
	}
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return nil, errors.New("invalid RSS response")
	}
	var stories []Story
	for _, item := range doc.Items {
		title := plain(item.Title, 300)
		link := sourceURL(item.Link)
		var t time.Time
		for _, layout := range []string{time.RFC1123Z, time.RFC1123, time.RFC3339, time.RFC822Z, "Mon, 2 Jan 2006 15:04:05 -0700"} {
			var err error
			t, err = time.Parse(layout, strings.TrimSpace(item.Date))
			if err == nil {
				break
			}
		}
		if title == "" || link == "" || t.IsZero() {
			continue
		}
		stories = append(stories, Story{Source: source, Title: title, URL: link, Published: t.UTC(), Summary: plain(item.Description, 850)})
	}
	if len(stories) == 0 {
		return nil, errors.New("no usable RSS items")
	}
	return stories, nil
}

func fetchHN(ctx context.Context, client *http.Client) feedResult {
	var result feedResult
	var heldUntil time.Time
	seen := map[int64]bool{}
	var ids []int64
	for _, name := range []string{"topstories", "newstories"} {
		data, err := get(ctx, client, hnBase+name+".json", 256<<10)
		var list []int64
		if err != nil || json.Unmarshal(data, &list) != nil || len(list) == 0 {
			var limited *feedLimited
			if errors.As(err, &limited) {
				heldUntil = limited.until
				break
			}
			result.warnings = append(result.warnings, "Hacker News • "+name+" unavailable")
			continue
		}
		for i, id := range list {
			if i == 12 {
				break
			}
			if id <= 0 || seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	// A bounded worker pool and stable slots keep request volume small and
	// results deterministic even when HN serves items out of order.
	items := make([]Story, len(ids))
	limits := make([]time.Time, len(ids))
	jobs := make(chan int, len(ids))
	for i := range ids {
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	for w := 0; w < 5; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				id := ids[i]
				data, err := get(ctx, client, fmt.Sprintf("%sitem/%d.json", hnBase, id), 256<<10)
				var item struct {
					ID, Time               int64
					Title, URL, Type, Text string
					Score                  int
					Dead, Deleted          bool
				}
				if err != nil || json.Unmarshal(data, &item) != nil || item.ID != id {
					var limited *feedLimited
					if errors.As(err, &limited) {
						limits[i] = limited.until
					}
					continue
				}
				items[i].Source = "Hacker News" // Successful fetch, including jobs and dead submissions.
				if item.Dead || item.Deleted || item.Type != "story" || item.Time <= 0 {
					continue
				}
				discussion := fmt.Sprintf("https://news.ycombinator.com/item?id=%d", id)
				link := sourceURL(item.URL)
				if link == "" {
					link = discussion
				}
				items[i] = Story{Source: "Hacker News", Title: plain(item.Title, 300), URL: link, Discussion: discussion, Score: item.Score, Published: time.Unix(item.Time, 0).UTC(), Summary: plain(item.Text, 850)}
			}
		}()
	}
	wg.Wait()
	lost := 0
	for i, item := range items {
		if limits[i].After(heldUntil) {
			heldUntil = limits[i]
		}
		if item.Source == "" {
			lost++
		}
		if item.Title != "" {
			result.stories = append(result.stories, item)
		}
	}
	if lost > 0 {
		result.warnings = append(result.warnings, fmt.Sprintf("Hacker News • %d submissions unavailable", lost))
	}
	if !heldUntil.IsZero() {
		result.warnings = append(result.warnings, "Hacker News • "+(&feedLimited{heldUntil}).Error())
	}
	return result
}
