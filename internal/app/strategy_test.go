package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestStrategyPublicBoundary(t *testing.T) {
	now := time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC)
	o := Observation{Kind: "own", Author: "Me", Public: true, Profile: "https://www.linkedin.com/in/own-profile/", URL: impactPostURL, Text: "I believe AI needs stricter testing before release.", Date: now.Add(-time.Hour * 24).Format(time.RFC3339)}
	private := o
	private.URL = "https://www.linkedin.com/feed/update/urn:li:activity:138902890/"
	private.Public = false
	private.Text = "I prefer AI for my private business notes."
	a := &Engine{db: &approvalDB{}, now: func() time.Time { return now }, emit: func(string, any) {}}
	b := a.st.board()
	b.Items = []Observation{o, private}
	b.recordStrategy(now)
	brief := b.strategyView(now).(strategyBrief)
	if len(brief.Memory) != 1 || len(brief.Candidates) != 1 || len(brief.Opinions) != 0 {
		t.Fatal(brief)
	}
	if style := b.strategyStyle("", "AI and evaluation", now); style != "" {
		t.Fatalf("Unapproved opinion escaped %q", style)
	}
	c := brief.Candidates[0]
	if _, err := a.strategyCommand("strategyAccept", Params{ID: c.ID, OtherID: "changed"}); err == nil {
		t.Fatal("stale source accepted")
	}
	if _, err := a.strategyCommand("strategyAccept", Params{ID: c.ID, OtherID: c.Source}); err != nil {
		t.Fatal(err)
	}
	if style := b.strategyStyle("", "AI and evaluation", now); !strings.Contains(style, o.Text) || strings.Contains(style, "private") {
		t.Fatal(style)
	}
	if style := b.strategyStyle("", "Remote work", now); style != "" {
		t.Fatal(style)
	}
	if _, err := a.strategyCommand("strategyForget", Params{ID: c.ID}); err != nil {
		t.Fatal(err)
	}
	if view := b.strategyView(now).(strategyBrief); len(view.Candidates)+len(view.Opinions) > 0 {
		t.Fatal("forgotten opinion resurfaced")
	}
	if _, err := a.strategyCommand("strategyOpinion", Params{Text: "I prefer AI for the initial review."}); err != nil {
		t.Fatal(err)
	}
	b.clearStrategy("")
	if len(b.Strategy.Posts) > 0 || len(b.Strategy.Views) != 1 {
		t.Fatal("unlink removed manual opinion or left network memory")
	}
}

func TestStrategyRadar(t *testing.T) {
	skipLegacyContract(t)
	now := time.Now()
	var b Board
	for i, offset := range []int{51, 26, 5, 1, 0} {
		b.Items = append(b.Items, Observation{Kind: "post", Public: true, Author: fmt.Sprint(i), Profile: fmt.Sprintf("https://www.linkedin.com/in/person-%d/", i), URL: fmt.Sprintf("https://www.linkedin.com/feed/update/urn:li:activity:1222222%d/", i), Text: "I am evaluating the Orbit 3 release.", Date: now.Add(-time.Duration(offset) * time.Hour).Format(time.RFC3339)})
	}
	b.Items = append(b.Items, b.Items[4], b.Items[4])
	b.Items[6].Public = false
	b.Items[6].Profile = "https://www.linkedin.com/in/private/"
	other := b.Items[1]
	other.Profile = "https://www.linkedin.com/in/other-author/"
	other.Text = "I changed my mind about pricing."
	b.Items = append(b.Items, other)
	r := b.radar(now)
	if len(r) != 1 || r[0].Recent != 3 || !r[0].Rising || r[0].Acceleration != 2 || len(r[0].Evidence) != 3 {
		t.Fatal(r)
	}
	b.Items = b.Items[1:]
	r = b.radar(now)
	if len(r) != 1 || r[0].Rising {
		t.Fatal("accelerating with insufficient coverage")
	}
}

func TestStrategyLearning(t *testing.T) {
	skipLegacyContract(t)
	now := time.Now()
	b := Board{}
	b.demoStrategy(now)
	v := b.strategyView(now).(strategyBrief)
	if len(v.Revisit) == 0 || len(v.Learning) == 0 || len(v.Experiments) != 8 {
		t.Fatal(v)
	}
	if v.Experiments[0].Preferred != 0 || v.Experiments[4].Preferred != -1 {
		t.Fatal(v.Experiments)
	}
	first := v.Memory[0]
	if !b.repeatedPost(Card{Body: strings.ToUpper(first.Body), Kind: "post"}, now) || b.repeatedPost(Card{Body: first.Body, Kind: "post", Network: "x"}, now) {
		t.Fatal("duplicate check crossed networks or missed case")
	}
	if n, _ := b.cardPriority(Card{Kind: "post", Title: "AI updates"}, now); n <= 73 {
		t.Fatal(n)
	}
	first.Rate = nil
	b.Strategy.Posts[first.ID] = first
	if v := b.strategyComparison("", "hook", now); v.Arms[0].Measured != 2 || v.Preferred != -1 {
		t.Fatal(v)
	}
	zero := 0.0
	first.Rate = &zero
	b.Strategy.Posts[first.ID] = first
	if v := b.strategyComparison("", "hook", now); v.Arms[0].Measured != 3 || v.Preferred != 0 {
		t.Fatal(v)
	}
	b.Strategy.Tests = map[string]strategyExperiment{"": {Kind: "timing", Start: first.Published}}
	if b.strategyMinute("", now) != 990 || b.strategyMinute("x", now) != 0 {
		t.Fatal("incorrect timing suggestion")
	}
	b.Strategy.Tests[""] = strategyExperiment{Kind: "hook", Start: now.UnixMilli()}
	if v := b.strategyComparison("", "hook", now); !v.Active || v.Arms[0].Posts != 0 || v.Preferred != -1 {
		t.Fatal(v)
	}
	if s := b.strategyStyle("", "automation", now); !strings.Contains(s, "genuine question") {
		t.Fatal(s)
	}
}
