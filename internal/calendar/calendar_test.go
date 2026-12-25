package calendar

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

var testDay = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

func TestImportIndividualMeetings(t *testing.T) {
	data := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:test
LOCATION:Paris\, France
SUMMARY:Developer\, commu
 nity
DTSTART;TZID=America/New_York:20261216T100000
DTEND:20261216T163000Z
ATTENDEE:mailto:me@example.org
ATTENDEE;CN="Smith: Jo; A":MAILTO:JO@example.org
ATTENDEE:mailto:jo@example.org
ATTENDEE;PARTSTAT=DECLINED:mailto:no@example.org
ATTENDEE;CUTYPE=ROOM:mailto:room@example.org
BEGIN:VALARM
SUMMARY:IGNORE
END:VALARM
END:VEVENT
BEGIN:VEVENT
UID:holiday
DTSTART;VALUE=DATE:20261217
END:VEVENT
BEGIN:VEVENT
UID:decline
DTSTART:20261215T163000Z
ATTENDEE;PARTSTAT=DECLINED:mailto:me@example.org
END:VEVENT
BEGIN:VEVENT
UID:rule
DTSTART:20261215T163000Z
RRULE:FREQ=DAILY
END:VEVENT
BEGIN:VEVENT
UID:cancel
DTSTART:20261215T163000Z
STATUS:CANCELLED
END:VEVENT
END:VCALENDAR`
	g, err := Import(strings.ReplaceAll(data, "\n", "\r\n"), "Me@example.org", testDay)
	if err != nil || len(g.Events) != 2 || g.Skipped != 3 {
		t.Fatal(g, err)
	}
	e := g.Events[0]
	if e.Start != testDay.Add(3*time.Hour).UnixMilli() || e.Title != "Developer, community" || e.Location != "Paris, France" || len(e.Guests) != 1 || e.Guests[0] != (Guest{Name: "Smith: Jo; A", Email: "jo@example.org"}) || !g.Events[1].AllDay {
		t.Fatal(g)
	}
	for _, raw := range []string{strings.Repeat("X", 524289), data[:len(data)-15], strings.Replace(data, "END:VALARM", "END:VEVENT", 1), "BEGIN:VCALENDAR\nVERSION:2.0\nEND:VCALENDAR"} {
		if _, err := Import(raw, "", testDay); err == nil {
			t.Fatal("bad import accepted")
		}
	}
}

type mockHTTP func(*http.Request) (*http.Response, error)

func (m mockHTTP) RoundTrip(r *http.Request) (*http.Response, error) { return m(r) }
func reply(s string) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(s))}, nil
}

func TestReadWithRotationAndPagination(t *testing.T) {
	var saved Config
	c := Config{ClientID: "desktop", Subject: "abc", Email: "me@example.org", RefreshToken: "old"}
	pages := 0
	c.transport = mockHTTP(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == tokenURL {
			if r.Method != "POST" || r.FormValue("refresh_token") != "old" || r.FormValue("grant_type") != "refresh_token" {
				t.Fatal("invalid refresh")
			}
			return reply(`{"access_token":"access","refresh_token":"new","scope":"` + scope + `"}`)
		}
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer access" {
			t.Fatal("missing auth")
		}
		if r.URL.String() == infoURL {
			return reply(`{"email_verified":true,"email":"me@example.org","sub":"abc"}`)
		}
		q := r.URL.Query()
		if saved.RefreshToken != "new" || !strings.HasPrefix(r.URL.String(), eventsURL+"?") || q.Get("singleEvents") != "true" || q.Get("timeMax") == "" || strings.Contains(q.Get("fields"), "description") {
			t.Fatal("wrong event request")
		}
		pages++
		if q.Get("pageToken") == "p2" {
			return reply(`{"items":[{"id":"new","start":{"date":"2026-12-18"},"end":{"date":"2026-12-19"}}]}`)
		}
		return reply(`{"nextPageToken":"p2","items":[{"id":"abc","summary":"Launch","location":"Berlin","start":{"dateTime":"2026-12-16T11:00:00Z"},"end":{"dateTime":"2026-12-16T11:30:00Z"},"htmlLink":"https://calendar.google.com@example.org/wrong","attendees":[{"email":"ME@example.org"},{"email":"Jo@example.org"},{"email":"no@example.org","responseStatus":"declined"},{"email":"room@example.org","resource":true}]},{"id":"declined","start":{"date":"2026-12-16"},"end":{"date":"2026-12-17"},"attendees":[{"self":true,"responseStatus":"declined"}]}]}`)
	})
	got, err := c.Read(context.Background(), testDay, func(v Config) error { saved = v; return nil })
	if err != nil || pages != 2 || len(got.Events) != 2 || got.Skipped != 1 || got.More {
		t.Fatal(got, err)
	}
	e := got.Events[0]
	if len(e.Guests) != 1 || e.Guests[0].Email != "jo@example.org" || e.URL != "" || e.Location != "Berlin" || !got.Events[1].AllDay {
		t.Fatal(got)
	}
}

func TestReadRejectsChangedAccountOrMissingScope(t *testing.T) {
	for _, tt := range []struct {
		granted string
		err     error
	}{{scope, ErrIdentity}, {"email", ErrReconnect}} {
		c := Config{ClientID: "desktop", Subject: "abc", Email: "me@example.org", RefreshToken: "old"}
		c.transport = mockHTTP(func(r *http.Request) (*http.Response, error) {
			switch r.URL.String() {
			case tokenURL:
				return reply(`{"access_token":"access","scope":"` + tt.granted + `"}`)
			case infoURL:
				return reply(`{"sub":"different","email":"me@example.org","email_verified":true}`)
			default:
				t.Fatal("event request without verified consent")
			}
			return nil, nil
		})
		if _, err := c.Read(context.Background(), testDay, nil); !errors.Is(err, tt.err) {
			t.Fatal(err)
		}
	}
}

func TestCallbackBindsHostAndState(t *testing.T) {
	ch := make(chan string, 1)
	h := callback("127.0.0.1:8999", "random", ch)
	for _, path := range []string{"example.org/?state=random", "127.0.0.1:8999/?state=bad", "127.0.0.1:8999/?state=random&state=random", "127.0.0.1:8999/?state=random&code=dup"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+path+"&code=abc", nil))
		if w.Code != 400 || len(ch) != 0 {
			t.Fatal("accepted invalid callback")
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:8999/?state=random&code=abc", nil))
	if w.Code != 200 || len(ch) != 1 || <-ch != "abc" {
		t.Fatal("callback rejected")
	}
}

func TestDesktopSignInPKCE(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var challenge, redirect string
	c := Config{ClientID: "desktop", ClientSecret: "secret"}
	c.transport = mockHTTP(func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case tokenURL:
			h := sha256.Sum256([]byte(r.FormValue("code_verifier")))
			if r.FormValue("grant_type") != "authorization_code" || r.FormValue("code") != "code" || r.FormValue("client_secret") != "secret" || r.FormValue("redirect_uri") != redirect || base64.RawURLEncoding.EncodeToString(h[:]) != challenge {
				t.Fatal("wrong code exchange")
			}
			return reply(`{"access_token":"access","refresh_token":"new","scope":"` + scope + `"}`)
		case infoURL:
			return reply(`{"sub":"abc","email":"me@example.org","email_verified":true}`)
		default:
			t.Fatal("unexpected provider request")
		}
		return nil, nil
	})
	next, err := c.Connect(ctx, func(raw string) {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		challenge, redirect = q.Get("code_challenge"), q.Get("redirect_uri")
		if !strings.HasPrefix(raw, authURL+"?") || !strings.HasPrefix(redirect, "http://127.0.0.1:") || len(q.Get("state")) < 32 || q.Get("code_challenge_method") != "S256" || q.Get("scope") != "openid email "+scope || strings.Contains(raw, "secret") {
			t.Fatal("unexpected authorization parameters")
		}
		req, e := http.NewRequestWithContext(ctx, "GET", redirect+"?code=code&state="+url.QueryEscape(q.Get("state")), nil)
		if e != nil {
			t.Fatal(e)
		}
		// The only real socket used by this test is the temporary localhost callback.
		resp, e := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
		if e != nil {
			t.Fatal(e)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("loopback status %d", resp.StatusCode)
		}
	})
	if err != nil || !next.Connected() || next.RefreshToken != "new" {
		t.Fatal(err)
	}
}

func TestFailedSecondPageDiscardsPartialResults(t *testing.T) {
	c := Config{ClientID: "desktop", Subject: "abc", Email: "me@example.org", RefreshToken: "old"}
	c.transport = mockHTTP(func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case tokenURL:
			return reply(`{"access_token":"access"}`)
		case infoURL:
			return reply(`{"sub":"abc","email":"me@example.org","email_verified":true}`)
		}
		if r.URL.Query().Get("pageToken") == "" {
			return reply(`{"nextPageToken":"next","items":[{"id":"one","start":{"date":"2026-12-17"},"end":{"date":"2026-12-18"}}]}`)
		}
		return reply(`{"items":[`)
	})
	got, err := c.Read(context.Background(), testDay, nil)
	if !errors.Is(err, ErrIncomplete) || len(got.Events) > 0 {
		t.Fatal(got, err)
	}
}
