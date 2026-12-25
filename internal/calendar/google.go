// Package calendar imports a short read-only window from the primary Google
// calendar. It cannot change an event, send an invitation or open attachments.
package calendar

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	authURL   = "https://accounts.google.com/o/oauth2/v2/auth"
	tokenURL  = "https://oauth2.googleapis.com/token"
	infoURL   = "https://openidconnect.googleapis.com/v1/userinfo"
	eventsURL = "https://www.googleapis.com/calendar/v3/calendars/primary/events"
	scope     = "https://www.googleapis.com/auth/calendar.events.readonly"
)

var (
	ErrReconnect   = errors.New("Reconnect Google Calendar with a desktop OAuth client and read-only event access.")
	ErrIdentity    = errors.New("The Google Calendar account changed. Disconnect the previous account before switching.")
	ErrUnavailable = errors.New("Calendar could not refresh. Check your connection, Calendar API access and Google permissions.")
	ErrIncomplete  = errors.New("Google returned incomplete calendar data. Your last successful calendar was kept.")
)

// Only projected event fields leave this package. Event titles and participants
// are untrusted calendar content, never provider commands.
type Event struct {
	ID, Title, URL, Source string
	Location               string `json:",omitempty"`
	StartZone, EndZone     string `json:",omitempty"`
	Free                   bool   `json:",omitempty"`
	Start, End             int64
	Guests                 []Guest
	AllDay                 bool
}
type Guest struct{ Name, Email string }
type Result struct {
	Events   []Event
	Skipped  int
	More     bool
	Canceled map[string]bool `json:"-"`
}
type Config struct {
	ClientID, ClientSecret, Email, Subject, RefreshToken string
	transport                                            http.RoundTripper
}

func (c Config) Connected() bool {
	return c.RefreshToken != "" && c.Subject != "" && c.ClientID != "" && validEmail(c.Email)
}
func validEmail(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && len(s) <= 254 && !strings.ContainsAny(s, "\r\n\x00")
}
func tidy(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	return string(r[:min(limit, len(r))])
}
func eventID(source, raw string) string {
	d := sha256.Sum256([]byte(source + "\x00" + raw))
	return hex.EncodeToString(d[:16])
}
func sortEvents(events []Event) {
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].Start == events[j].Start {
			return events[i].ID < events[j].ID
		}
		return events[i].Start < events[j].Start
	})
}
func (c Config) request(ctx context.Context, endpoint, access string, form url.Values, data any) error {
	method := http.MethodGet
	var body io.Reader
	if form != nil {
		method = http.MethodPost
		form.Set("client_id", c.ClientID)
		if c.ClientSecret != "" {
			form.Set("client_secret", c.ClientSecret)
		}
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return ErrUnavailable
	}
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	client := http.Client{Timeout: 25 * time.Second, Transport: c.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || form != nil && resp.StatusCode == 400 {
		return ErrReconnect
	}
	if resp.StatusCode != 200 {
		return ErrUnavailable
	}
	maxBytes := 4 << 20
	if !strings.HasPrefix(endpoint, eventsURL) {
		maxBytes = 65536
	}
	bytes, err := io.ReadAll(io.LimitReader(resp.Body, int64(maxBytes+1)))
	if err != nil || len(bytes) > maxBytes || json.Unmarshal(bytes, data) != nil {
		return ErrIncomplete
	}
	return nil
}

type token struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Scope   string `json:"scope"`
}

func (c Config) session(ctx context.Context, form url.Values) (Config, string, error) {
	var t token
	if err := c.request(ctx, tokenURL, "", form, &t); err != nil {
		return Config{}, "", err
	}
	consent := form.Get("grant_type") == "authorization_code"
	if t.Access == "" || consent && t.Refresh == "" || ((consent || t.Scope != "") && !strings.Contains(" "+t.Scope+" ", " "+scope+" ")) {
		return Config{}, "", ErrReconnect
	}
	var profile struct {
		Sub, Email string
		Verified   bool `json:"email_verified"`
	}
	if err := c.request(ctx, infoURL, t.Access, nil, &profile); err != nil {
		return Config{}, "", err
	}
	if !profile.Verified || profile.Sub == "" || !validEmail(profile.Email) {
		return Config{}, "", ErrReconnect
	}
	if c.Subject != "" && (c.Subject != profile.Sub || !strings.EqualFold(profile.Email, c.Email)) {
		return Config{}, "", ErrIdentity
	}
	c.Email, c.Subject = profile.Email, profile.Sub
	if t.Refresh != "" {
		c.RefreshToken = t.Refresh
	}
	return c, t.Access, nil
}

func random() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", ErrUnavailable
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}
func callback(host, state string, ch chan<- string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		q := r.URL.Query()
		if r.Method != "GET" || r.Host != host || r.URL.Path != "/" || len(q["state"]) != 1 || q.Get("state") != state || len(q["code"]) > 1 {
			http.Error(w, "Invalid callback.", http.StatusBadRequest)
			return
		}
		code := q.Get("code")
		if q.Get("error") != "" {
			code = ""
		}
		if code == "" {
			io.WriteString(w, "Sign-in stopped. Return to Circle.")
		} else {
			io.WriteString(w, "Return to Circle to finish connecting Calendar.")
		}
		select {
		case ch <- code:
		default:
		}
	})
}

// Connect uses the system browser, a single random loopback listener and PKCE.
func (c Config) Connect(ctx context.Context, open func(string)) (Config, error) {
	if c.ClientID == "" || open == nil {
		return Config{}, ErrReconnect
	}
	state, e := random()
	if e != nil {
		return Config{}, e
	}
	verifier, e := random()
	if e != nil {
		return Config{}, e
	}
	challenge := sha256.Sum256([]byte(verifier))
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return Config{}, errors.New("The Google Calendar sign-in callback could not start on this Mac.")
	}
	redirect := "http://" + listener.Addr().String() + "/"
	ch := make(chan string, 1)
	server := http.Server{ReadHeaderTimeout: 5 * time.Second, MaxHeaderBytes: 16384, ErrorLog: log.New(io.Discard, "", 0), Handler: callback(listener.Addr().String(), state, ch)}
	go func() { _ = server.Serve(listener) }()
	defer func() {
		short, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = server.Shutdown(short)
		_ = listener.Close()
	}()
	u := url.Values{
		"client_id": {c.ClientID}, "response_type": {"code"}, "redirect_uri": {redirect}, "access_type": {"offline"},
		"scope": {"openid email " + scope}, "prompt": {"select_account consent"}, "state": {state},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"},
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	open(authURL + "?" + u.Encode())
	select {
	case code := <-ch:
		if code == "" {
			return Config{}, errors.New("Calendar sign-in was canceled.")
		}
		next, _, e := c.session(ctx, url.Values{"code": {code}, "code_verifier": {verifier}, "redirect_uri": {redirect}, "grant_type": {"authorization_code"}})
		return next, e
	case <-ctx.Done():
		return Config{}, errors.New("Calendar sign-in timed out. Reconnect to try again.")
	}
}

type stamp struct{ DateTime, Date, TimeZone string }

func (v stamp) parse(loc *time.Location) (time.Time, error) {
	if v.Date != "" {
		return time.ParseInLocation(time.DateOnly, v.Date, loc)
	}
	if t, err := time.Parse(time.RFC3339, v.DateTime); err == nil {
		return t, nil
	}
	if v.TimeZone != "" {
		zone, err := time.LoadLocation(v.TimeZone)
		if err == nil {
			return time.ParseInLocation("2006-01-02T15:04:05", v.DateTime, zone)
		}
	}
	return time.Time{}, ErrIncomplete
}

type googleEvent struct {
	ID, Summary, Status, HTMLLink, Location, Transparency string
	Start, End                                            stamp
	Attendees                                             []struct {
		Email, DisplayName, ResponseStatus string
		Resource, Self                     bool
	}
	AttendeesOmitted bool
}

func (g googleEvent) project(now time.Time, account string) (Event, bool) {
	start, e1 := g.Start.parse(now.Location())
	end, e2 := g.End.parse(now.Location())
	if g.ID == "" || g.Status == "cancelled" || e1 != nil || e2 != nil || !end.After(start) || !inWindow(start, end, now) {
		return Event{}, false
	}
	e := Event{Source: "Google", ID: eventID("Google", g.ID), Title: tidy(g.Summary, 160), Location: tidy(g.Location, 200), Start: start.UnixMilli(), End: end.UnixMilli(), AllDay: g.Start.Date != ""}
	e.Free = g.Transparency == "transparent"
	if !e.AllDay {
		e.StartZone = clockZone(start, g.Start.TimeZone)
		e.EndZone = clockZone(end, g.End.TimeZone)
	}
	if u, err := url.Parse(g.HTMLLink); err == nil && u.Scheme == "https" && u.User == nil && u.Host == "calendar.google.com" && len(g.HTMLLink) < 2000 {
		e.URL = g.HTMLLink
	}
	if e.Title == "" {
		e.Title = "Busy"
	}
	seen := map[string]bool{}
	for _, person := range g.Attendees {
		email := strings.ToLower(person.Email)
		if person.Self || strings.EqualFold(email, account) {
			if person.ResponseStatus == "declined" {
				return Event{}, false
			}
			continue
		}
		if person.Resource || person.ResponseStatus == "declined" || !validEmail(email) || seen[email] || g.AttendeesOmitted || len(g.Attendees) > 26 {
			continue
		}
		seen[email] = true
		e.Guests = append(e.Guests, Guest{Name: tidy(person.DisplayName, 100), Email: email})
	}
	return e, true
}
func inWindow(start, end, now time.Time) bool {
	return end.After(now.AddDate(0, 0, -7)) && start.Before(now.AddDate(0, 0, 14))
}

// Read renews credentials and notifies the Mac about refresh-token rotation
// before fetching events. A failed page never replaces the local snapshot.
func (c Config) Read(ctx context.Context, now time.Time, save func(Config) error) (Result, error) {
	if !c.Connected() {
		return Result{}, ErrReconnect
	}
	next, access, err := c.session(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {c.RefreshToken}})
	if err != nil {
		return Result{}, err
	}
	if next.RefreshToken != c.RefreshToken && (save == nil || save(next) != nil) {
		return Result{}, ErrReconnect
	}
	q := url.Values{"singleEvents": {"true"}, "orderBy": {"startTime"}, "showDeleted": {"false"}, "maxResults": {"100"}, "maxAttendees": {"27"},
		"timeMin": {now.AddDate(0, 0, -7).Format(time.RFC3339)}, "timeMax": {now.AddDate(0, 0, 14).Format(time.RFC3339)},
		"eventTypes": {"default", "birthday", "fromGmail"},
		"fields":     {"nextPageToken,items(id,summary,location,status,transparency,htmlLink,start,end,attendeesOmitted,attendees(email,displayName,self,resource,responseStatus))"}}
	var result Result
	seen := map[string]bool{}
	for page := 0; page < 4; page++ {
		var data struct {
			Items         []googleEvent
			NextPageToken string
		}
		if err := c.request(ctx, eventsURL+"?"+q.Encode(), access, nil, &data); err != nil {
			return Result{}, err
		}
		if len(data.Items) > 100 || len(data.NextPageToken) > 8192 {
			return Result{}, ErrIncomplete
		}
		for _, g := range data.Items {
			event, ok := g.project(now, c.Email)
			if !ok {
				result.Skipped++
				continue
			}
			if seen[event.ID] {
				continue
			}
			seen[event.ID] = true
			result.Events = append(result.Events, event)
		}
		result.More = data.NextPageToken != ""
		if !result.More {
			break
		}
		q.Set("pageToken", data.NextPageToken)
	}
	sortEvents(result.Events)
	return result, nil
}
