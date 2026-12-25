package editor

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestNewsBackoffIsPerPublisher(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	var calls int
	guard := &feedTransport{
		now: func() time.Time { return now },
		base: roundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.String() == vbFeed {
				resp, _ := response(429, "rate limited")
				resp.Header.Set("Retry-After", "120")
				return resp, nil
			}
			return response(200, "ok")
		}),
	}
	c := &http.Client{Transport: guard}
	read := func(endpoint string) error {
		_, err := get(context.Background(), c, endpoint, 1000)
		return err
	}
	err := read(vbFeed)
	var limited *feedLimited
	if !errors.As(err, &limited) || !strings.Contains(err.Error(), "HTTP 429") ||
		!limited.until.Equal(now.Add(2*time.Minute)) {
		t.Fatalf("missing rate limit detail: %v", err)
	}
	if err := read(tcFeed); err != nil {
		t.Fatalf("healthy source impacted: %v", err)
	}
	now = now.Add(119 * time.Second)
	for _, u := range []string{vbFeed, "https://www.venturebeat.com/feed/"} {
		if err := read(u); !errors.As(err, &limited) || calls != 2 {
			t.Fatalf("refresh during cooldown made another request: %v (%d calls)", err, calls)
		}
	}
	now = now.Add(time.Second)
	if err := read(vbFeed); !errors.As(err, &limited) || calls != 3 {
		t.Fatalf("refresh did not resume: %v (%d calls)", err, calls)
	}
}

func TestNewsRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	for value, wait := range map[string]time.Duration{
		"10":               10 * time.Second,
		"0":                time.Second,
		"":                 15 * time.Minute,
		"-3":               15 * time.Minute,
		"junk":             15 * time.Minute,
		"9999999999999999": 15 * time.Minute,
		now.Add(3 * time.Hour).Format(http.TimeFormat):    3 * time.Hour,
		now.Add(-2 * time.Minute).Format(http.TimeFormat): 15 * time.Minute,
	} {
		if got := retryTime(value, now); !got.Equal(now.Add(wait)) {
			t.Errorf("Retry-After %q gave %v", value, got)
		}
	}
}

func TestNewsEmptyWindowHasSeparateWarning(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	c := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case tcFeed, vbFeed:
			date := now
			if r.URL.String() == vbFeed {
				date = now.Add(-49 * time.Hour)
			}
			return response(200, fmt.Sprintf("<rss><channel><item><title>Example</title><link>https://example.org/new</link><pubDate>%s</pubDate></item></channel></rss>", date.Format(time.RFC3339)))
		default:
			return response(503, "")
		}
	})}
	stories, warnings := fetchNews(context.Background(), now, c)
	if len(stories) != 1 || stories[0].Source != "TechCrunch" || !strings.Contains(strings.Join(warnings, " "), "VentureBeat • No stories in the past 48 hours.") {
		t.Fatalf("unexpected stories %+v warnings %v", stories, warnings)
	}
}

func TestNewsHNLimitReportedOnce(t *testing.T) {
	for _, phase := range []string{"list", "item"} {
		t.Run(phase, func(t *testing.T) {
			guard := &feedTransport{now: time.Now, base: roundTrip(func(r *http.Request) (*http.Response, error) {
				if phase == "item" && strings.Contains(r.URL.Path, "stories") {
					return response(200, "[1,2,3,4,5,6,7,8,9]")
				}
				return response(429, "")
			})}
			res := fetchHN(context.Background(), &http.Client{Transport: guard})
			if len(res.stories) != 0 || strings.Count(strings.Join(res.warnings, " "), "Hacker News • HTTP 429. Paused until") != 1 {
				t.Fatalf("unexpected HN report %+v", res)
			}
		})
	}
}
