package app

import (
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestStrategyRadar")
}

func TestStrategyLearning(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestStrategyLearning")
}
