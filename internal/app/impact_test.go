package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

const impactMe = "https://www.linkedin.com/in/self/"
const impactPeer = "https://www.linkedin.com/in/reviewer/"
const impactPostURL = "https://www.linkedin.com/feed/update/urn:li:activity:123456789/"

func impactExample(t time.Time, age time.Duration, views, likes int) Observation {
	return Observation{Kind: "own", Profile: impactMe, Date: t.Format(time.RFC3339),
		URL: impactPostURL, Seen: t.Add(age).UnixMilli(), Impressions: &views, Reactions: &likes}
}

func TestImpactKeepsComparableSamples(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	posted := now.Add(-42 * time.Hour)
	item := impactExample(posted, 20*time.Hour, 100, 3)
	b := Board{Items: []Observation{item}, Last: map[string]int64{"own": now.Add(-24 * time.Hour).UnixMilli()}}
	b.recordImpact(now)
	if p := b.impactReport(now, impactMe).Current; p.Measured != 0 || p.Rate != nil || p.PostCount != 1 {
		t.Fatalf("early sample: %+v", p)
	}
	b.Items[0] = impactExample(posted, 24*time.Hour, 200, 5)
	b.recordImpact(now)
	b.Items[0] = impactExample(posted, 38*time.Hour, 720, 9)
	b.recordImpact(now)
	b.Items = nil
	b.recordImpact(now)
	p := b.impactReport(now, impactMe).Current
	if p.Measured != 1 || p.CheckDays != 1 || p.Impressions != 200 || p.Reactions != 5 || p.Rate == nil || *p.Rate != 25 {
		t.Fatalf("unstable cumulative metrics: %+v", p)
	}
	if b.impactReport(now, impactPeer).Current.PostCount != 0 {
		t.Fatal("cross-account counts")
	}
	b.recordImpact(now.AddDate(0, 0, 57))
	if len(b.Impact.Posts) != 0 || len(b.Impact.Checks) != 0 {
		t.Error("stale impact rows")
	}
}

func TestImpactResponsesAndDecisions(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	posted := now.Add(-38 * time.Hour)
	b := Board{Items: []Observation{impactExample(posted, 27*time.Hour, 1000, 15)}}
	for i, name := range []string{impactMe, impactPeer, impactPeer, impactPeer} {
		age := time.Hour
		if i == 3 {
			age = 30 * time.Hour
		}
		b.Items = append(b.Items, Observation{Kind: "comment", Profile: name, Date: posted.Add(age).Format(time.RFC3339),
			URL: fmt.Sprintf("%s?commentUrn=urn:li:comment:(activity:123456789,%d)", impactPostURL, i), Seen: posted.Add(age).UnixMilli()})
	}
	b.Items = append(b.Items, b.Items[1], b.Items[2])
	b.Cards = []Card{
		{ID: "published", Day: day(posted), Kind: "post", Created: posted.Add(-time.Minute * 15).UnixMilli(), Approved: posted.UnixMilli(),
			Status: "partial", Rev: 2, Feedback: "private changes", Permalink: impactPostURL, MentionURL: impactPeer},
		{ID: "vote", Day: day(posted), Kind: "reaction", Status: "denied"},
		{ID: "reply", Day: day(posted), Kind: "email", Status: "confirmed", Body: "sensitive email", Rev: 1, Approved: posted.UnixMilli()},
	}
	b.recordImpact(now)
	b.recordImpact(now)
	p := b.impactReport(now, impactMe).Current
	if p.Approved != 2 || p.Denied != 1 || p.Edited != 1 || p.Replies != 1 || p.FirstVersion != 1 || p.Problems != 1 ||
		p.Cards != 3 || p.PublishedDays != 1 || p.DraftDays != 1 || p.WaitMinutes == nil || *p.WaitMinutes != 15 ||
		p.Comments != 2 || p.Participants != 1 || p.TagResponses != 1 || p.Tagged != 1 || p.Rate == nil || *p.Rate != 17 {
		t.Fatalf("wrong response or delivery: %+v", p)
	}
	raw, _ := json.Marshal(b.Impact)
	for _, secret := range []string{"private changes", "sensitive email", impactPostURL, impactPeer, impactMe} {
		if strings.Contains(string(raw), secret) {
			t.Error("impact retained raw content")
		}
	}
	b.Items = nil
	b.clearImpact()
	b.recordImpact(now)
	if r := b.impactReport(now, impactMe).Current; r.Cards != 0 || r.PostCount != 0 {
		t.Fatal("restored cleared history")
	}
}

func TestImpactCalendarAndMissingCounters(t *testing.T) {
	loc := time.FixedZone("local", 3*3600)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, loc)
	b := Board{}
	for _, d := range []int{0, 1, 28, 29, 56, 57} {
		t0 := time.Date(2026, 3, 1-d, 0, 0, 0, 0, loc)
		o := impactExample(t0, 24*time.Hour, 0, 0)
		if d == 0 {
			o.Seen = now.UnixMilli()
		}
		if d == 29 {
			o.Impressions = nil
		}
		o.URL = fmt.Sprintf("%s%d/", strings.TrimSuffix(impactPostURL, "/"), d)
		b.Items = append(b.Items, o)
	}
	b.recordImpact(now)
	r := b.impactReport(now, impactMe)
	if r.Current.From != "2026-02-01" || r.Current.Through != "2026-02-28" || r.Current.Measured != 2 || r.Current.Rate != nil ||
		r.Previous.PostCount != 2 || r.Previous.Measured != 1 || r.Previous.Rate != nil || r.Current.PostCount != 2 || len(r.Timing) != 0 {
		t.Fatalf("wrong date or missing count handling: %+v", r)
	}
}

func TestImpactDemoTiming(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	b := Board{People: []Person{{Star: true, Profile: impactPeer, Checked: now.Add(-time.Hour).UnixMilli()}, {Star: true, Email: "only@email.com"}}}
	b.seedImpact(now)
	r := b.impactReport(now, "")
	if !r.Demo || len(r.Timing) < 2 || r.Timing[0].StartHour != 6 || r.WeeklyEligible != 1 || r.WeeklyChecked != 1 ||
		r.Current.Frequency[0].Days == 0 || r.Current.Frequency[1].Days == 0 || r.Current.Frequency[2].Days == 0 || r.Previous.Rate == nil {
		t.Fatalf("wrong demo report: %+v", r)
	}
}
