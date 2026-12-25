package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func TestRoamTopicsSources(t *testing.T) {
	now := time.Date(2026, 12, 17, 15, 30, 0, 0, time.UTC)
	b := Board{}
	b.LinkedInRun.Reading.Topics = "You write about database migration failures."
	b.Strategy.Posts = map[string]strategyPost{
		"1": {Body: "Accessibility audits were a surprise", Public: true, Published: now.UnixMilli()},
		"2": {Body: "I keep notes on database migration failures.", Public: true, Published: now.AddDate(0, 0, -50).UnixMilli()},
	}
	for _, name := range []string{"Robin", "Anna"} {
		b.Items = append(b.Items, Observation{Kind: "post", Author: name, Public: true, Text: "Is the GTA VI release delayed?", Date: now.Format(time.RFC3339)})
	}
	b.News = []editor.Story{
		{Source: "TechCrunch", Title: "The Nobel Prize results", Published: now},
		{Source: "Hacker News", Title: "Database outage incident reports", Published: now},
	}
	got := b.roamTopics(now)
	if len(got) < 4 || !strings.EqualFold(got[0], "database migration failures") || got[1] != "GTA 6 release" || !strings.Contains(strings.ToLower(got[2]), "database") {
		t.Fatal(got)
	}
	if !slices.Contains(got, "Nobel Prize") {
		t.Fatal(got)
	}
}
func TestRoamTopicsVisibility(t *testing.T) {
	now := time.Now()
	b := Board{Samples: "Canary Voice", XSamples: "Canary Samples", People: []Person{{Star: true, Note: "Canary Note"}}}
	b.Mission.Focus = "Code review bottlenecks"
	b.Interview.Answers = map[string]ownerAnswer{"topics": {Field: "topics", Scope: "private", Text: "Canary Topics", PublicAllowed: true}}
	b.Interview.Profile = "https://www.linkedin.com/in/author/"
	b.Interview.Text = "About: Canary Interview Import"
	b.Interview.Imported = true
	b.Interview.Report.Samples = 1
	b.Interview.Fingerprint = "ready"
	if !b.ownerReady() {
		t.Fatal("fixture")
	}
	b.XRun.Reading.Topics = "Canary unverified model guess"
	b.Sources.Notes = []sourceNote{{Text: "Canary Note"}}
	b.Strategy.Posts = map[string]strategyPost{
		"1": {URL: "https://example.org/1", Public: true, Body: "Canary Formerly Public", Published: now.UnixMilli()},
		"2": {Public: false, Body: "Canary Private", Published: now.UnixMilli()},
		"3": {Public: true, Body: "Canary Outdated", Published: now.AddDate(-1, 0, 0).UnixMilli()},
	}
	b.Items = []Observation{
		{Kind: "own", URL: "https://example.org/1", Public: false, Text: "Canary Newly Private", Date: now.Format(time.RFC3339)},
		{Kind: "own", Public: true, Text: "Latency budgets. @canary www.canary.xyz canary.dev/p u/Canary r/Canary https://canary.com/path?x=3 sk-canarykey", Date: now.Format(time.RFC3339)},
		{Kind: "email", Public: true, Text: "Canary Mail", Date: now.Format(time.RFC3339)},
	}
	for _, n := range []string{"Anna", "Xavier"} {
		b.Items = append(b.Items, Observation{Kind: "post", Public: false, Author: n, Text: "Canary release", Date: now.Format(time.RFC3339)}, Observation{Kind: "post", Public: true, Author: n, Text: "r/Canary outage", Date: now.Format(time.RFC3339)})
	}
	b.News = []editor.Story{{Source: "Hacker News", Title: "Canary Old", Published: now.Add(-49 * time.Hour)}, {Source: "private", Title: "Canary confidential", Published: now}}
	got := b.roamTopics(now)
	if !slices.Contains(got, "Latency budgets") || !slices.Contains(got, "Code review bottlenecks") || strings.Contains(strings.ToLower(strings.Join(got, " ")), "canary") {
		t.Fatal(got)
	}
	a := b.Interview.Answers["topics"]
	a.Scope = "public"
	a.Text = "inference budget optimization"
	b.Interview.Answers["topics"] = a
	if !slices.Contains(b.roamTopics(now), a.Text) {
		t.Fatal("ignored approved public interests")
	}
}
func TestRoamTopicsColdStartAndDiversity(t *testing.T) {
	now := time.Now()
	b := Board{}
	fallback := b.roamTopics(now)
	if len(fallback) < 1 || len(fallback) > 4 {
		t.Fatal(fallback)
	}
	b.News = []editor.Story{{Source: "VentureBeat", Title: "The EU AI Act", Published: now}}
	qs := b.roamTopics(now)
	if qs[0] != "EU AI Act" || !slices.Contains(qs, "EU AI Act impact") || slices.Contains(qs, fallback[0]) {
		t.Fatal(qs)
	}
	b.Strategy.Posts = map[string]strategyPost{}
	for i := 1; i <= 40; i++ {
		b.Strategy.Posts[fmt.Sprint(i)] = strategyPost{Body: fmt.Sprintf("Orion %d release", i%20), Published: now.AddDate(0, 0, -i).UnixMilli(), Public: true}
	}
	got := b.roamTopics(now)
	if len(got) != 12 || !slices.Contains(got[:3], "EU AI Act") {
		t.Fatal(got)
	}
	for i := 0; i < 8; i++ {
		if !slices.Equal(got, b.roamTopics(now)) {
			t.Fatal("unstable ranking")
		}
	}
	used := map[string]bool{}
	for _, q := range got {
		if !specificLabel(q) || used[topicIdentity(q)] || len(strings.Fields(q)) > 4 {
			t.Fatal(q)
		}
		used[topicIdentity(q)] = true
	}
}

func TestRoamTopicsPublicProfile(t *testing.T) {
	now := time.Now()
	b := Board{}
	b.Interview.Automatic = true
	b.ingestOwner("https://www.linkedin.com/in/owner/", "Name: Sam Example\nHeadline: Kubernetes\nAbout: I focus on software testing.", now)
	got := b.roamTopics(now)
	if len(got) < 2 || !slices.Contains(got, "Kubernetes alternatives") || !slices.Contains(got, "software testing mistakes") || strings.Contains(strings.Join(got, " "), "Sam") {
		t.Fatal(got)
	}
}
