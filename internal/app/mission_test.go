package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func TestMissionDirectionFeedbackAndBoundaries(t *testing.T) {
	r, _ := newApprovalRig(t, false)
	b := &r.st.Demo
	b.Last["day"] = r.now().UnixMilli()
	b.planMission(r.now())
	if b.Mission.Last != 0 || b.missionStyle("", r.now()) != "" || b.missionGoal() != "" {
		t.Fatal("personalized before a profile or direction")
	}
	options := b.Mission.options()
	if !slices.Equal(options.Voice, []int{90, 95, 100, 75, 85, 65, 20, 85}) || !slices.Equal(options.Mix, []int{25, 20, 15, 15, 10, 10, 5}) {
		t.Fatal(options)
	}
	options.Focus = "How should founders think about AI?"
	bad := b.Mission.options()
	bad.Mix[4]++
	r.reject(t, "missionPreferences", Params{Mission: bad})
	r.do(t, "missionPreferences", Params{Mission: options})
	r.reject(t, "missionPreferences", Params{Mission: options})
	p := Params{Rev: b.Mission.Rev, ID: "business", Kind: "redirect", Mission: missionParams{Target: 9, Focus: "Find an early stage partner"}}
	r.do(t, "missionTrack", p)
	if goal := b.missionGoal(); !strings.Contains(goal, "early stage partner") {
		t.Fatal(goal)
	}
	if style := b.missionStyle("", r.now()); strings.Contains(style, "early stage partner") || !strings.Contains(style, "creativity 90") || len([]rune(style)) > 300 {
		t.Fatal(style)
	}
	p.Rev, p.Kind = b.Mission.Rev, "more"
	r.do(t, "missionTrack", p)
	if b.missionPriority(Card{Kind: "email"}, r.now()) <= 0 {
		t.Fatal("feedback did not affect ranking")
	}
	p.Rev, p.Kind = b.Mission.Rev, "pause"
	r.do(t, "missionTrack", p)
	if strings.Contains(b.missionGoal(), "early stage partner") || b.missionPriority(Card{Kind: "email"}, r.now()) != 0 {
		t.Fatal("paused direction still in use")
	}
	p.Rev, p.Kind = b.Mission.Rev, "cancel"
	r.do(t, "missionTrack", p)
	r.do(t, "missionPlan", Params{Rev: b.Mission.Rev})
	if b.Mission.Tracks["business"].State != "stopped" || len(b.Cards) != 0 || len(r.frames) > 0 {
		t.Fatal("planning reopened a stopped track or dispatched a card")
	}
	if len(r.missionOffers(r.missionView())) == 0 {
		t.Fatal("missing plan handoff")
	}
	r.do(t, "missionEnabled", Params{Rev: b.Mission.Rev, Allow: false})
	if b.missionGoal() != "" || b.missionStyle("", r.now()) != "" || len(r.missionOffers(r.missionView())) != 0 {
		t.Fatal("paused strategy leaked into planning")
	}
}

func TestMissionCalendarAndOutcomes(t *testing.T) {
	now := time.Date(2026, 12, 16, 16, 0, 0, 0, time.FixedZone("fixture", 3*60*60))
	w, mo := missionStarts(now)
	if day(w) != "2026-12-14" || day(mo) != "2026-12-01" {
		t.Fatal(w, mo)
	}
	var b Board
	b.Mission.Focus = "Conversations"
	p := b.person("Alex", "alex@example.org", "https://www.linkedin.com/in/test-alex/")
	p.Star = true
	for i, n := range []int{65, 10, 9, 3} {
		direction := "in"
		if n == 10 {
			direction = "out"
		}
		b.relationEntry("Gmail", fmt.Sprint(i), p.Email, direction, "We are hiring. Private agenda.", "", now.AddDate(0, 0, -n))
	}
	b.Archive.Messages = []relationEvent{{ID: "one", Source: "LinkedIn export", Identity: p.Profile, Direction: "in", Text: "Private agenda.", At: now.UnixMilli()}}
	b.planMission(now)
	b.planMission(now)
	if len(b.Mission.Reviews) != 2 {
		t.Fatal("duplicate reviews")
	}
	v := b.missionEvidence(now).measure(mo, now.Add(time.Millisecond))
	if v.Respondents != 1 || v.Business != 1 || v.Repeat != 1 || v.Reactivated != 1 || v.Reciprocal != 1 || v.Replies != 1 || v.TierOne != 1 || v.NewPeople > 0 {
		t.Fatal(v)
	}
	raw, _ := json.Marshal(b.Mission)
	if strings.Contains(string(raw), "Private agenda") {
		t.Fatal("private correspondence in plan")
	}
	b.planMission(now.AddDate(0, 0, 7))
	if len(b.Mission.Reviews) != 3 || b.Mission.Reviews[0].Cycle != "Week" {
		t.Fatal(b.Mission.Reviews)
	}
	b.planMission(now.AddDate(0, 1, 0))
	if len(b.Mission.Reviews) != 5 {
		t.Fatal("month and week rollover")
	}
}

func TestMissionExperimentOwnership(t *testing.T) {
	now := time.Now()
	b := Board{}
	b.Mission.Focus = "Product design"
	b.demoStrategy(now)
	b.planMission(now)
	if b.Strategy.Tests[""].Kind != "hook" || b.Strategy.Tests["x"].Kind != "" {
		t.Fatal(b.Strategy.Tests)
	}
	for k, p := range b.Strategy.Posts {
		p.Published = now.Add(time.Minute).UnixMilli()
		b.Strategy.Posts[k] = p
	}
	b.planMission(now.Add(2 * time.Hour))
	if b.Strategy.Tests[""].Kind != "format" || b.Mission.Labs[""].Prior == "" {
		t.Fatal("measured test did not rotate", b.Mission.Labs)
	}
	delete(b.Strategy.Tests, "")
	b.planMission(now.Add(3 * time.Hour))
	b.planMission(now.AddDate(0, 0, 1))
	if b.Strategy.Tests[""].Kind != "" || !b.Mission.Labs[""].Paused {
		t.Fatal("manual stop ignored")
	}
	b.Strategy.Tests["x"] = strategyExperiment{Kind: "humor", Start: now.UnixMilli()}
	b.planMission(now.AddDate(0, 1, 0))
	b.suspendMissionLabs()
	if b.Strategy.Tests["x"].Kind != "humor" {
		t.Fatal("manual comparison lost")
	}
}

func TestMissionPublishingMixAndEvidence(t *testing.T) {
	skipLegacyContract(t)
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	b := Board{}
	b.Mission.Focus = "AI writing"
	news := []editor.Story{{Title: "Clinical research", Published: now}, {Title: "AI agents", Published: now}}
	if sorted := b.missionStories(news, "", now); sorted[0].Title != "AI agents" || news[0].Title == "AI agents" {
		t.Fatal("did not promote evidence or mutated caller slice")
	}
	when := now.AddDate(0, 0, -17).UnixMilli()
	b.Strategy.Posts = map[string]strategyPost{"one": {ID: "one", URL: impactPostURL, Body: "I believe AI should be tested.", Topics: []string{"AI & machine learning"}, Published: when, Public: true}, "hidden": {ID: "hidden", Body: "Do not publish", Published: when}}
	portfolio := b.missionPortfolio("", now)
	if portfolio.Total != 1 || portfolio.Next != "industry" || b.missionPortfolio("x", now).Total != 0 {
		t.Fatal(portfolio)
	}
	stories := b.missionStories(news, "", now)
	if len(stories) != 3 || !strings.Contains(stories[0].Summary, "should be tested") || strings.Contains(stories[0].Summary, "Do not publish") {
		t.Fatal(stories)
	}
	b.Mission.Labels = map[string]string{"one": "experiment"}
	if v := b.missionPortfolio("", now); v.Counts[6] != 1 || v.Next != "opinion" {
		t.Fatal(v)
	}
	delete(b.Strategy.Posts, "one")
	b.recordMission(now)
	if len(b.Mission.Labels) != 0 || len(b.missionFollowups("", now)) > 0 {
		t.Fatal("post survived disconnect")
	}
}
