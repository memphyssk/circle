package threads

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Match is a text-bearing public post returned by Meta's keyword search.
// The first line in the UI is a preview of Text, never a generated headline.
type Match struct {
	URL, Title, Text string
	Published        time.Time
}

var (
	ErrSearchPermission  = errors.New("Public Threads search needs Meta approval and a token with threads_basic and threads_keyword_search.")
	ErrSearchRate        = errors.New("Threads reached its search limit. Circle can try again later.")
	errSearchUnavailable = errors.New("Threads search is unavailable. Try again later.")
	errSearchToken       = errors.New("Reconnect your Threads account to search for public posts.")
)

type searchPage struct {
	Data []struct {
		ID, Username, Permalink, Text, Timestamp string
		IsReply                                  bool `json:"is_reply"`
	}
	Error *struct{ Code int }
}

// Search reads a single bounded page. The caller chooses public topic terms.
// Meta may restrict unapproved apps to the authenticated user's own posts,
// so an empty result does not establish the absence of public discussion.
// https://developers.facebook.com/documentation/threads/keyword-search
func (c Client) Search(ctx context.Context, token string, who Profile, query string, now time.Time) ([]Match, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !who.Valid() || token == "" || len(token) > 8192 || strings.IndexFunc(token, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return nil, errSearchToken
	}
	query = strings.TrimSpace(query)
	if !utf8.ValidString(query) || utf8.RuneCountInString(query) > 140 || utf8.RuneCountInString(query) < 2 || strings.IndexFunc(query, unicode.IsControl) >= 0 || strings.ContainsAny(query, "@<>") || strings.Contains(query, "://") {
		return nil, errors.New("Use a short public topic for Threads search.")
	}
	oldest := now.Add(-48 * time.Hour)
	params := url.Values{
		"q": {query}, "search_type": {"RECENT"}, "search_mode": {"KEYWORD"},
		"since": {strconv.FormatInt(oldest.Unix(), 10)}, "limit": {"25"},
		"fields": {"id,text,permalink,timestamp,username,is_reply"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://graph.threads.com/v1.0/keyword_search?"+params.Encode(), nil)
	if err != nil {
		return nil, errSearchUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	cli := http.Client{Transport: c.Transport, Timeout: 16 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := cli.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errSearchUnavailable
	}
	defer res.Body.Close()
	const maxPage = 512 << 10
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxPage+1))
	var v searchPage
	parsed := err == nil && len(raw) <= maxPage && json.Unmarshal(raw, &v) == nil
	code := 0
	if parsed && v.Error != nil {
		code = v.Error.Code
	}
	switch {
	case res.StatusCode == 429 || code == 4 || code == 17 || code == 32 || code == 613:
		return nil, ErrSearchRate
	case res.StatusCode == 401 || code == 190:
		return nil, errSearchToken
	case res.StatusCode == 403 || code == 10 || code == 200:
		return nil, ErrSearchPermission
	case !parsed || res.StatusCode != http.StatusOK || v.Error != nil || v.Data == nil || len(v.Data) > 25:
		return nil, errSearchUnavailable
	}
	seen := map[string]bool{}
	var hits []Match
	for _, post := range v.Data {
		if post.IsReply || !number.MatchString(post.ID) || !handle.MatchString(post.Username) || strings.EqualFold(post.Username, who.Username) || len(post.Permalink) > 240 || !OwnedPost(post.Permalink, post.Username) {
			continue
		}
		at, err := time.Parse("2006-01-02T15:04:05-0700", post.Timestamp)
		if err != nil {
			at, err = time.Parse(time.RFC3339, post.Timestamp)
		}
		if err != nil || at.Before(oldest) || at.After(now) {
			continue
		}
		text := strings.Join(strings.Fields(post.Text), " ")
		if text == "" || strings.IndexFunc(text, unicode.IsControl) >= 0 || utf8.RuneCountInString(text) > 1500 {
			continue
		}
		_, shortcode, _ := strings.Cut(strings.TrimSuffix(post.Permalink, "/"), "/post/")
		if seen["id:"+post.ID] || seen["post:"+shortcode] {
			continue
		}
		seen["id:"+post.ID] = true
		seen["post:"+shortcode] = true
		title := text
		if runes := []rune(text); len(runes) > 120 {
			title = strings.TrimSpace(string(runes[:119])) + "…"
		}
		hits = append(hits, Match{URL: strings.TrimSuffix(post.Permalink, "/"), Title: title, Text: text, Published: at.UTC()})
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Published.After(hits[j].Published) })
	return hits, nil
}
