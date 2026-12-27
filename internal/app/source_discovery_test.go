package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
)

func sourceObservation(i int, text string, t time.Time) Observation {
	return Observation{ID: fmt.Sprint(i), Kind: "post", Public: true, Profile: fmt.Sprintf("%sin/person-%d/", li, i), URL: fmt.Sprintf("%sfeed/update/urn:li:activity:12345678%02d/", li, i), Seen: t.UnixMilli(), Text: text, Author: fmt.Sprintf("Person %d", i)}
}
func trialRead(ctx context.Context, kind, raw string, now time.Time) (string, []editor.Story, error) {
	title := sources.PublicID(kind, raw)
	link := strings.TrimSuffix(raw, "/feed") + "/p/launch"
	if kind == "YouTube" {
		link = "https://www.youtube.com/watch?v=01234_67-90"
	}
	return title, []editor.Story{{Title: "How I built a search engine", Source: kind + " · " + title, Published: now.Add(-time.Hour), URL: link}}, nil
}

func TestSourceDiscoveryPublicOnlyAndPriority(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestSourceDiscoveryPublicOnlyAndPriority")
}

func TestSourceDiscoveryTrialLifecycle(t *testing.T) {
	r, _ := newApprovalRig(t, true)
	b := &r.st.Real
	for i := 1; i <= 5; i++ {
		b.Items = append(b.Items, sourceObservation(i, fmt.Sprintf("https://pub%d.substack.com/p/post", i), r.clock))
	}
	scan := func() {
		t.Helper()
		if e := r.discoverFrom(context.Background(), nil, trialRead); e != nil {
			t.Fatal(e)
		}
	}
	scan()
	scan()
	if len(b.Sources.Feeds) != 3 || len(b.News) != 3 || len(b.Cards) != 0 || len(r.frames) > 0 {
		t.Fatal("daily trial budget", b.Sources)
	}
	first, second, third := b.Sources.Feeds[0], b.Sources.Feeds[1], b.Sources.Feeds[2]
	r.do(t, "sourcesKeep", Params{Live: true, ID: first.ID})
	r.reject(t, "sourcesMute", Params{Live: true, ID: first.ID})
	// Reject resets the board on error, so read current state.
	b = &r.st.Real
	if b.Sources.Feeds[0].AutoSince != 0 {
		t.Fatal("manual feed is a trial")
	}
	b.Cards = []Card{{ID: "yes", Kind: "post", Created: r.clock.Add(time.Hour).UnixMilli(), Status: "confirmed", URL: second.Items[0].URL},
		{ID: "no", Kind: "post", Created: r.clock.Add(time.Hour).UnixMilli(), Status: "denied", URL: third.Items[0].URL}}
	r.clock = r.clock.Add(8 * 24 * time.Hour)
	scan()
	if len(b.Sources.Feeds) != 2 || b.Sources.Feeds[0].ID != first.ID || b.Sources.Feeds[1].ID != second.ID || b.Sources.Feeds[1].Useful == 0 || b.Sources.canTrial(third.URL, r.clock) {
		t.Fatal("expected saved and useful feed only plus retirement cooldown", b.Sources)
	}
	r.clock = r.clock.Add(23 * 24 * time.Hour)
	scan()
	if len(b.Sources.Feeds) != 1 || b.Sources.Feeds[0].ID != first.ID {
		t.Fatal("stale draft kept feed forever or manual feed removed")
	}
}

func TestSourceDiscoveryResolvesChannelOnceAndMutes(t *testing.T) {
	r, _ := newApprovalRig(t, true)
	b := &r.st.Real
	b.Items = []Observation{sourceObservation(1, "https://youtu.be/01234_67-90?v=drop https://youtube.com/watch?v=01234_67-90&feature=other", r.clock)}
	channel := "https://www.youtube.com/feeds/videos.xml?channel_id=UC1234567890123456789012"
	calls, reads := 0, 0
	scan := func() {
		t.Helper()
		err := r.discoverFrom(context.Background(), func(ctx context.Context, s string) (string, error) {
			calls++
			if _, ok := ctx.Deadline(); !ok || s != "https://www.youtube.com/watch?v=01234_67-90" {
				t.Error("wrong video lookup", s)
			}
			return channel, nil
		}, func(ctx context.Context, kind, url string, at time.Time) (string, []editor.Story, error) {
			reads++
			if url != channel {
				t.Error(url)
			}
			return trialRead(ctx, kind, url, at)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	scan()
	scan()
	if calls != 1 || reads != 1 || len(b.Sources.Feeds) != 1 {
		t.Fatal(calls, reads, b.Sources)
	}
	r.do(t, "sourcesMute", Params{Live: true, ID: b.Sources.Feeds[0].ID})
	b.Items = append(b.Items, sourceObservation(2, channel, r.clock))
	scan()
	if len(b.News) != 0 || len(b.Sources.Feeds) != 0 || reads != 1 || !slices.Contains(b.Sources.Discovery.Muted, channel) {
		t.Fatal("source was not muted")
	}
	r.do(t, "sourcesUnmute", Params{Live: true, URL: channel})
	scan()
	if reads != 2 || len(b.Sources.Feeds) != 1 {
		t.Fatal("unmute did not allow rediscovery")
	}
	r.do(t, "sourcesSubscribe", Params{Live: true, Kind: "YouTube", URL: channel})
	if f := b.Sources.Feeds; len(f) != 1 || f[0].AutoSince != 0 {
		t.Fatal("manual duplicate did not pin trial", f)
	}
	r.do(t, "sourcesRemove", Params{Live: true, ID: b.Sources.Feeds[0].ID})
	scan()
	if len(b.Sources.Feeds) != 0 {
		t.Fatal("resurrected manual unsubscribe")
	}
}

func TestSourceDiscoveryStaleAndStopped(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestSourceDiscoveryStaleAndStopped")
}

func TestSourceDiscoveryDoesNotCrowdManualSubscriptions(t *testing.T) {
	r, _ := newApprovalRig(t, true)
	b := &r.st.Real
	b.Items = []Observation{sourceObservation(1, "https://auto.substack.com/p/auto", r.clock)}
	if err := r.discoverFrom(context.Background(), nil, trialRead); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < maxSubscriptions; i++ {
		r.do(t, "sourcesSubscribe", Params{Live: true, Kind: "Substack", URL: fmt.Sprintf("manual-%d", i)})
	}
	if len(b.Sources.Feeds) != maxSubscriptions || slices.ContainsFunc(b.Sources.Feeds, func(f sourceFeed) bool { return f.AutoSince != 0 }) {
		t.Fatal("manual subscriptions lost priority")
	}
	r.reject(t, "sourcesSubscribe", Params{Live: true, Kind: "Substack", URL: "overflow"})
}

func TestSourceDiscoveryRefreshAndRetirement(t *testing.T) {
	r, _ := newApprovalRig(t, true)
	b := &r.st.Real
	b.Items = []Observation{sourceObservation(1, "https://news.substack.com/p/ok", r.clock)}
	if err := r.discoverFrom(context.Background(), nil, trialRead); err != nil {
		t.Fatal(err)
	}
	f := b.Sources.Feeds[0]
	r.clock = r.clock.Add(time.Hour)
	b.Cards = []Card{{ID: "held", Kind: "post", Created: r.clock.UnixMilli(), URL: f.Items[0].URL, Status: "review"}}
	b.recordChanges(r.clock)
	if b.Sources.Feeds[0].Useful != 0 {
		t.Fatal("unreviewed recommendation earned credit")
	}
	b.Cards[0].Status = "confirmed"
	b.recordChanges(r.clock)
	if b.Sources.Feeds[0].Useful != r.clock.UnixMilli() {
		t.Fatal("confirmed card did not earn credit")
	}
	b.Cards = nil
	reads := 0
	check := func(ctx context.Context, kind, url string, at time.Time) (string, []editor.Story, error) {
		reads++
		return trialRead(ctx, kind, url, at)
	}
	r.clock = r.clock.Add(9 * 24 * time.Hour)
	if err := r.refreshSubscriptions(context.Background(), "", check); err != nil || reads != 1 {
		t.Fatal("useful trial wasn't refreshed", err, reads)
	}
	r.clock = r.clock.Add(20 * 24 * time.Hour)
	if err := r.refreshSubscriptions(context.Background(), "", check); err != nil || reads != 1 {
		t.Fatal("expired subscription still read", err, reads)
	}
	if err := r.discoverFrom(context.Background(), nil, check); err != nil || len(b.Sources.Feeds) != 0 {
		t.Fatal("expired subscription was not retired", err)
	}
}

func TestSourceDiscoverySkipsUnusableReads(t *testing.T) {
	r, _ := newApprovalRig(t, true)
	b := &r.st.Real
	b.Items = []Observation{sourceObservation(1, "https://old.substack.com/p/post https://empty.substack.com/", r.clock)}
	count := 0
	read := func(ctx context.Context, kind, url string, at time.Time) (string, []editor.Story, error) {
		count++
		if strings.Contains(url, "old.") {
			return trialRead(ctx, kind, url, at.Add(-40*24*time.Hour))
		}
		return "", nil, context.DeadlineExceeded
	}
	for i := 0; i < 2; i++ {
		if err := r.discoverFrom(context.Background(), nil, read); err != nil {
			t.Fatal(err)
		}
	}
	if len(b.Sources.Feeds) > 0 || len(b.News) > 0 || count != 2 {
		t.Fatal("expected failures to stay out of subscriptions and cool down", count)
	}
	r.clock = r.clock.Add(24 * time.Hour)
	if err := r.discoverFrom(context.Background(), nil, trialRead); err != nil || len(b.Sources.Feeds) != 2 {
		t.Fatal("expected fresh retries", err)
	}
}

func TestSourceDiscoveryMergedIdentities(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestSourceDiscoveryMergedIdentities")
}
