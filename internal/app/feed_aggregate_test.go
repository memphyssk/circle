package app

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func aggregateFixture(now time.Time, id, profile string, ago time.Duration, labels ...string) feedPost {
	site := "x"
	if !strings.HasPrefix(profile, xBase) {
		site = "linkedin"
	}
	row := feedPost{
		Site: site,
		Observation: Observation{
			Kind: "post", ID: id, URL: profile + "/status/" + id, Author: strings.TrimPrefix(profile, xBase),
			Profile: profile, Date: now.Add(-ago).Format(time.RFC3339), Seen: now.UnixMilli(),
			Public: true, Text: "Today's report on accessibility.",
		},
	}
	if len(labels) > 0 {
		row.Insight.Topics = labels
		row.Analyzed = now.UnixMilli()
	}
	return row
}

func TestFeedAnalyticsPeriods(t *testing.T) {
	skipLegacyContract(t)
	now := time.Date(2026, 1, 1, 16, 0, 0, 0, time.UTC)
	const liA = "https://www.linkedin.com/in/a/"
	const day = 24 * time.Hour
	b := Board{People: []Person{
		{Profile: liA, XProfile: xBase + "a"},
		{XProfile: xBase + "muted", Muted: true},
	}}
	rows := []feedPost{}
	add := func(profile string, ago time.Duration) *feedPost {
		rows = append(rows, aggregateFixture(now, fmt.Sprint(len(rows)), profile, ago, "Solar storage", "solar   storage"))
		return &rows[len(rows)-1]
	}
	add(liA, 0)
	add(xBase+"a", 20*time.Minute)
	add(xBase+"b", 35*time.Minute).Public = false
	add(xBase+"a", time.Hour)
	add(xBase+"a", 90*time.Minute)
	add(xBase+"a", 6*time.Hour)
	add(xBase+"a", day)
	add(xBase+"a", 7*day)
	add(xBase+"a", 30*day)
	add(xBase+"a", 90*day)
	add(xBase+"a", 180*day)
	add(xBase+"a", -time.Minute)
	add(xBase+"a", time.Minute).Date = ""
	add(xBase+"a", time.Minute).Date = "2 hours ago"
	add(xBase+"muted", time.Minute)
	add(xBase+"b", time.Minute).Kind = "comment"
	add(xBase+"b", time.Minute).Kind = "reshare"
	add(xBase+"b", time.Minute).Text = "RT @original: solar storage"
	// Include an author covering unrelated subjects in each baseline.
	for _, win := range feedTrendWindows {
		row := aggregateFixture(now, "other-"+win.key, xBase+"other", win.span, "Hiring")
		row.Public = false
		rows = append(rows, row)
	}
	duplicate := rows[0]
	duplicate.ID = "other"
	rows = append(rows, duplicate)
	got, first := b.feedAnalytics(rows, now)
	if len(got) != 6 {
		t.Fatalf("trend rows: %v", got)
	}
	for i, win := range []string{"1h", "6h", "24h", "7d", "30d", "90d"} {
		before := 1
		if i == 0 {
			before = 2
		}
		sample := 3
		if i == 0 {
			sample = 2
		}
		want := Object{"Growing": true, "BeforeAuthors": 1, "Sample": sample, "PriorSample": 2, "Window": win, "Topic": "Solar storage", "Authors": 2, "Posts": []int{3, 5, 6, 7, 8, 9}[i], "Before": before}
		if !reflect.DeepEqual(got[i], want) {
			t.Errorf("window %s: got %v want %v", win, got[i], want)
		}
	}
	if len(first) != 1 {
		t.Fatalf("private or muted author suggested: %v", first)
	}
	slices.Reverse(rows)
	again, second := b.feedAnalytics(rows, now)
	if !reflect.DeepEqual(got, again) || !reflect.DeepEqual(first, second) {
		t.Fatalf("order-dependent: %v %v", again, second)
	}
}

func TestFeedAnalyticsDiscovery(t *testing.T) {
	skipLegacyContract(t)
	now := time.Date(2026, 1, 1, 16, 0, 0, 0, time.UTC)
	const (
		known      = "https://www.linkedin.com/in/known/"
		viaArchive = "https://www.linkedin.com/in/archived/"
		viaEmail   = "https://www.linkedin.com/in/mail/"
		emerging   = "https://www.linkedin.com/in/emerging/"
	)
	b := Board{People: []Person{
		{Profile: known},
		{Profile: viaArchive, Export: &exportContact{}},
		{Profile: viaEmail, Email: "a@example.com"},
		{Profile: emerging, Name: "Emerging", Star: true},
		{XProfile: xBase + "follow", Following: true},
		{XProfile: xBase + "follower", Follower: true},
		{XProfile: xBase + "muted", Muted: true},
	}, Items: []Observation{
		{Profile: known, Degree: 1, Kind: "post"},
		{Profile: xBase + "owner", Kind: "own", Public: true, Text: "I write about solar storage."},
	}}
	b.Scout.Tracks = map[string]scoutTrack{"no": {Profile: xBase + "skip", Skip: true}}
	if star, connected := b.feedRelationship(emerging); !star || connected {
		t.Fatalf("auto-import or star implied connection")
	}
	for _, pr := range []string{known, viaArchive, viaEmail, xBase + "follow", xBase + "follower"} {
		if _, connected := b.feedRelationship(pr); !connected {
			t.Errorf("missing known contact %s", pr)
		}
	}
	rows := []feedPost{
		aggregateFixture(now, "1", known, time.Hour, "Solar storage"),
		aggregateFixture(now, "2", viaArchive, time.Hour, "Solar storage"),
		aggregateFixture(now, "3", xBase+"follow", time.Hour, "Off topic"),
		aggregateFixture(now, "4", xBase+"popular", time.Hour, "Unrelated"),
		aggregateFixture(now, "5", xBase+"plain", time.Hour, "Unrelated"),
	}
	for _, i := range []int{0, 1} {
		rows[i].Extra = &feedExtra{Discussants: []feedParticipant{
			{Name: "Emerging", Profile: emerging}, {Name: "Emerging", Profile: emerging},
			{Name: "Known", Profile: known}, {Name: "Imported", Profile: viaArchive}, {Name: "Mail", Profile: viaEmail},
			{Name: "Off site", Profile: "https://example.com/"},
		}}
	}
	rows[2].Extra = &feedExtra{Discussants: []feedParticipant{
		{Name: "Owner", Profile: xBase + "owner"}, {Name: "Skip", Profile: xBase + "skip"},
		{Name: "Muted", Profile: xBase + "muted"}, {Name: "Follower", Profile: xBase + "follower"},
	}}
	rows[3].Extra = &feedExtra{Views: 100000, Likes: 600, Comments: 45, Shares: 44}
	_, d := b.feedAnalytics(rows, now)
	if len(d) != 3 || d[0]["Profile"] != emerging || d[0]["Count"] != 2 || d[0]["Star"] != true || d[0]["Site"] != "linkedin" || !strings.Contains(d[0]["Reason"].(string), "Solar storage") || d[1]["Profile"] != xBase+"popular" {
		t.Fatalf("bad discovery ranking, filtering or attribution: %#v", d)
	}
}

func TestFeedAnalyticsFallbackAndLimits(t *testing.T) {
	skipLegacyContract(t)
	now := time.Date(2026, 1, 1, 16, 0, 0, 0, time.UTC)
	b := Board{}
	fallback := aggregateFixture(now, "0", xBase+"a", time.Minute)
	empty := aggregateFixture(now, "1", xBase+"b", time.Minute)
	fallback.Text = "GTA 6 release date"
	empty.Text = fallback.Text
	empty.Analyzed = now.UnixMilli()
	if !slices.Contains(feedSearchTopics(&fallback), "GTA 6 release") || len(feedSearchTopics(&empty)) != 0 {
		t.Fatal("trend search differs from analyzed labels")
	}
	old := aggregateFixture(now, "2", xBase+"retired", time.Hour, "Obsolete")
	old.Seen--
	newer := old
	newer.Seen++
	newer.Public = false
	newer.Insight.Topics = []string{"Restricted"}
	peer := aggregateFixture(now, "3", xBase+"peer", time.Minute)
	peer.Text = "GTA VI release"
	peer.Public = false
	trends, discovery := b.feedAnalytics([]feedPost{newer, old, fallback, empty, peer}, now)
	if len(discovery) != 2 || len(trends) == 0 || trends[0]["Topic"] != "GTA 6 release" || trends[0]["Posts"] != 2 {
		t.Fatalf("fallback or visibility: %v %v", trends, discovery)
	}
	for _, row := range trends {
		if row["Topic"] == "Obsolete" {
			t.Fatal("superseded post was included")
		}
	}
	var rows []feedPost
	for i := 0; i < 130; i++ {
		rows = append(rows, aggregateFixture(now, fmt.Sprint(i), fmt.Sprintf("%sa%d", xBase, i), time.Minute, fmt.Sprintf("Orbit %d release", i/2)))
	}
	trends, discovery = b.feedAnalytics(rows, now)
	if len(trends) != 6*20 || len(discovery) != 50 {
		t.Fatalf("unexpected result bounds: %d %d", len(trends), len(discovery))
	}
}

func BenchmarkFeedAnalytics(b *testing.B) {
	now := time.Date(2026, 1, 1, 16, 0, 0, 0, time.UTC)
	board := Board{}
	rows := make([]feedPost, 10000)
	for i := range rows {
		row := aggregateFixture(now, fmt.Sprint(i), fmt.Sprintf("%sa%d", xBase, i%1500), time.Duration(i)*time.Minute)
		if i%4 == 0 {
			row.Text = fmt.Sprintf("After a 7-day pilot with %d people, we rebuilt the design system. Next week I will share our research on accessible design, renewable energy and open source funding.", i)
		} else {
			row.Analyzed = now.UnixMilli()
			row.Insight.Topics = []string{"Accessibility", "Design systems", "Open source", "Funding"}
		}
		rows[i] = row
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		board.feedAnalytics(rows, now)
	}
}
