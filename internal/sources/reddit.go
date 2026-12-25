package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/local/circle/internal/editor"
)

// RedditAccess identifies a registered installed application. No user
// password, client secret, user token or browser session is required.
type RedditAccess struct {
	ClientID, Username string
}

var clientID = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,80}$`)
var username = regexp.MustCompile(`^[a-zA-Z0-9_-]{3,20}$`)

func (a RedditAccess) Valid() bool {
	return clientID.MatchString(a.ClientID) && username.MatchString(a.Username)
}

// One read-only grant per refresh, shared by all concurrent community jobs.
// The bearer expires in memory with the batch, and is never persisted.
type RedditReader struct {
	Access RedditAccess
	once   sync.Once
	gate   chan struct{}
	token  string
	next   time.Time
	stop   error
}

func (r *RedditReader) Read(ctx context.Context, raw string, now time.Time) (string, []editor.Story, error) {
	return r.read(ctx, client(), raw, now)
}

func (r *RedditReader) read(ctx context.Context, c *http.Client, raw string, now time.Time) (string, []editor.Story, error) {
	target, err := FeedURL("Reddit", raw)
	if err != nil {
		return "", nil, err
	}
	name := PublicID("Reddit", target)
	var listing redditListing
	if err := r.get(ctx, c, "/"+name+"/new", url.Values{"limit": {"25"}}, &listing); err != nil {
		return "", nil, err
	}
	hits, err := listing.posts(now, name)
	if err != nil {
		return "", nil, err
	}
	var stories []editor.Story
	for _, h := range hits[:min(len(hits), 20)] {
		stories = append(stories, h.Story)
	}
	return name, stories, nil
}

// All discovery and subscription requests in a batch share one app-only
// grant and a paced queue. Stop after any access denial or exhausted quota.
func (r *RedditReader) get(ctx context.Context, c *http.Client, path string, params url.Values, dst any) error {
	if !r.Access.Valid() {
		return fmt.Errorf("%w. Connect an approved Reddit app in Sources.", ErrRedditStop)
	}
	r.once.Do(func() { r.gate = make(chan struct{}, 1) })
	select {
	case <-ctx.Done():
		return ctx.Err()
	case r.gate <- struct{}{}:
	}
	defer func() { <-r.gate }()
	if r.stop != nil {
		return r.stop
	}
	if wait := time.Until(r.next); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	copied := *c
	copied.Jar = nil
	copied.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	ua := "macos:" + r.Access.ClientID + ":1.0 (by /u/" + r.Access.Username + ")"
	if r.token == "" {
		token, err := r.exchange(ctx, &copied, ua)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			r.stop = fmt.Errorf("%w. %v", ErrRedditStop, err)
			return r.stop
		}
		r.token = token
	}
	params.Set("raw_json", "1")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://oauth.reddit.com"+path+"?"+params.Encode(), nil)
	if err != nil || req.URL.Host != "oauth.reddit.com" || req.URL.User != nil {
		return errors.New("Invalid Reddit request.")
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+r.token)
	r.next = time.Now().Add(time.Second)
	res, err := copied.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("Could not reach the Reddit API. Try again later.")
	}
	defer res.Body.Close()
	if remaining, err := strconv.ParseFloat(res.Header.Get("X-Ratelimit-Remaining"), 64); err == nil && remaining < 1 {
		r.stop = fmt.Errorf("%w. No Reddit requests remain for this check.", ErrRedditStop)
	}
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone:
		if strings.HasPrefix(path, "/comments/") {
			return ErrRedditClosed
		}
		return errors.New("The Reddit listing was not found.")
	case http.StatusTooManyRequests:
		r.stop = fmt.Errorf("%w. Reddit rate limit reached.", ErrRedditStop)
		return r.stop
	case http.StatusBadRequest:
		return errors.New("Reddit could not run this query.")
	default:
		if res.StatusCode >= 500 {
			return errors.New("Reddit is temporarily unavailable.")
		}
		r.stop = fmt.Errorf("%w. Reddit declined access. Check your app’s approval.", ErrRedditStop)
		return r.stop
	}
	if !decodeReddit(res.Body, 5<<20, dst) {
		return errors.New("Reddit returned an unreadable response.")
	}
	return nil
}

func (r *RedditReader) exchange(ctx context.Context, c *http.Client, ua string) (string, error) {
	form := url.Values{"grant_type": {"https://oauth.reddit.com/grants/installed_client"}, "device_id": {"DO_NOT_TRACK_THIS_DEVICE"}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://www.reddit.com/api/v1/access_token", strings.NewReader(form.Encode()))
	req.SetBasicAuth(r.Access.ClientID, "")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", ua)
	res, err := c.Do(req)
	if err != nil {
		return "", errors.New("Could not reach Reddit to request read access.")
	}
	defer res.Body.Close()
	if res.StatusCode == 429 {
		return "", errors.New("Reddit rate limit reached. Try again at the next daily refresh.")
	}
	var response struct {
		Token string `json:"access_token"`
		Type  string `json:"token_type"`
	}
	if res.StatusCode != 200 || !decodeReddit(res.Body, 32<<10, &response) || !strings.EqualFold(response.Type, "bearer") || response.Token == "" || strings.ContainsAny(response.Token, "\r\n \t") {
		return "", errors.New("Reddit declined the installed app. Check the client ID and your Reddit API approval.")
	}
	return response.Token, nil
}

func decodeReddit(reader io.Reader, max int64, out any) bool {
	data, e := io.ReadAll(io.LimitReader(reader, max+1))
	return e == nil && int64(len(data)) <= max && json.Unmarshal(data, out) == nil
}

func redditExcerpt(text string) string {
	// Reddit's Atom feed appends attribution links after the post.
	if _, body, ok := strings.Cut(text, "<!-- SC_ON -->"); ok {
		post, _, _ := strings.Cut(body, "<!-- SC_OFF -->")
		return post
	}
	post, _, _ := strings.Cut(text, "submitted by")
	return post
}
