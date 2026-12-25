// Package threads publishes single text posts through Meta's Threads Graph API.
// Only the local engine holds a user token. No browser cookies are needed.
package threads

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type Client struct {
	Transport http.RoundTripper
}

type Profile struct {
	ID       string
	Username string
}

var (
	number    = regexp.MustCompile(`^[1-9][0-9]{0,30}$`)
	handle    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.]{0,29}$`)
	permalink = regexp.MustCompile(`^https://(?:www\.)?threads\.(?:com|net)/@([A-Za-z0-9_.]+)/post/[A-Za-z0-9_-]+/?$`)
)

func (p Profile) Valid() bool {
	return number.MatchString(p.ID) && handle.MatchString(p.Username)
}

type response struct {
	ID, Username, Permalink, Status string
	Error                           *struct{ Code int }
}

func (c Client) request(ctx context.Context, token, path string, form url.Values) (response, int) {
	method := http.MethodGet
	var body io.Reader
	if form != nil {
		method = http.MethodPost
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://graph.threads.net/v1.0/"+path, body)
	if err != nil {
		return response{}, 0
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	client := &http.Client{
		Transport:     c.Transport,
		Timeout:       20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Do(req)
	if err != nil {
		return response{}, 0
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 32<<10))
	var v response
	if err != nil || json.Unmarshal(data, &v) != nil {
		return response{}, res.StatusCode
	}
	return v, res.StatusCode
}

func (c Client) Me(ctx context.Context, token string) (Profile, error) {
	if token == "" || len(token) > 8192 || strings.ContainsAny(token, " \t\r\n") {
		return Profile{}, errors.New("Enter a Threads user access token.")
	}
	v, code := c.request(ctx, token, "me?fields=id,username", nil)
	p := Profile{v.ID, v.Username}
	if code != http.StatusOK || v.Error != nil || !p.Valid() {
		if code == 400 || code == 401 || code == 403 {
			return Profile{}, errors.New("Threads could not verify this account. Check the token and threads_basic permission.")
		}
		return Profile{}, errors.New("Could not reach a verified Threads profile. Check your connection.")
	}
	return p, nil
}

func OwnedPost(link, username string) bool {
	match := permalink.FindStringSubmatch(link)
	return len(match) == 2 && match[1] == username
}

// See https://developers.facebook.com/documentation/threads/posts and
// /troubleshooting. Polling a container is read-only. Never repeat a publish
// POST, even if looking up the optional permalink fails. A valid post ID is
// the receipt and can be recorded independently of the share URL.
func (c Client) Publish(ctx context.Context, token string, account Profile, text string, authorized func() bool) (status, message, link string) {
	actor, err := c.Me(ctx, token)
	if err != nil {
		return "failed", err.Error(), ""
	}
	if actor != account || authorized == nil || !authorized() || ctx.Err() != nil {
		return "failed", "Threads account or approval changed before publishing.", ""
	}
	container, code := c.request(ctx, token, actor.ID+"/threads", url.Values{
		"media_type": {"TEXT"}, "text": {text},
	})
	if code != http.StatusOK || container.Error != nil || !number.MatchString(container.ID) {
		return "failed", "Threads could not prepare this post. Check the access token and threads_content_publish permission.", ""
	}
	for attempt := 0; ; attempt++ {
		check, code := c.request(ctx, token, container.ID+"?fields=status,error_message", nil)
		if code != http.StatusOK || check.Error != nil || check.ID != "" && check.ID != container.ID {
			return "failed", "Could not verify the Threads draft before publishing.", ""
		}
		if check.Status == "FINISHED" {
			break
		}
		if check.Status == "PUBLISHED" {
			return "unknown", "Threads reports this draft was already published. Check the profile.", ""
		}
		if check.Status != "IN_PROGRESS" || attempt >= 3 || !authorized() {
			return "failed", "Threads did not finish preparing the post in time.", ""
		}
		select {
		case <-ctx.Done():
			return "failed", "Threads timed out before publication.", ""
		case <-time.After(time.Minute):
		}
	}
	if !authorized() || ctx.Err() != nil {
		return "failed", "Threads approval changed while preparing the post.", ""
	}
	v, code := c.request(ctx, token, actor.ID+"/threads_publish", url.Values{"creation_id": {container.ID}})
	if code >= 400 && code < 500 && v.Error != nil {
		return "failed", "Threads rejected the post. Check threads_content_publish access and account limits.", ""
	}
	if code != http.StatusOK || v.Error != nil || !number.MatchString(v.ID) {
		return "unknown", "Threads did not confirm delivery. Check the profile before posting again.", ""
	}
	receipt, code := c.request(ctx, token, v.ID+"?fields=id,username,permalink", nil)
	if code == http.StatusOK && receipt.Error == nil && receipt.ID == v.ID && receipt.Username == actor.Username && OwnedPost(receipt.Permalink, actor.Username) {
		link = receipt.Permalink
	}
	return "confirmed", "Published on Threads as @" + actor.Username + " · " + v.ID, link
}
