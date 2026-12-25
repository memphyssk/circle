package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestObjectiveCommandsAndSeries(t *testing.T) {
	r, _ := newApprovalRig(t, false)
	b := &r.st.Demo
	b.Last["day"] = r.now().UnixMilli()
	b.Mission.Focus = "Engineering teams"
	r.reject(t, "missionObjective", Params{ID: "unknown"})
	r.do(t, "missionObjective", Params{ID: "business"})
	if b.Mission.lead() != "business" || b.missionPriority(Card{Kind: "email"}, r.now()) <= 0 || !strings.HasPrefix(b.missionGoal(), "Prioritize business") {
		t.Fatal("direction ignored")
	}
	r.reject(t, "missionSeries", Params{Kind: "field"})
	r.reject(t, "missionSeries", Params{Rev: b.Mission.Rev, Kind: "anything goes"})
	r.do(t, "missionSeries", Params{Rev: b.Mission.Rev, Kind: "trade"})
	if style := b.editorialStyle(b, "", "Design", "", r.now()); !strings.Contains(style, "absurd invoice") {
		t.Fatal(style)
	}
	b.Cards = []Card{{Kind: "post", Network: "x", Day: day(r.now()), Status: "review"}}
	if b.seriesInstruction("x", r.now()) != "" || b.seriesInstruction("", r.now()) == "" || b.seriesInstruction("x", r.now().AddDate(0, 0, 7)) == "" {
		t.Fatal("series pacing should be weekly per channel")
	}
	r.do(t, "missionTrack", Params{Rev: b.Mission.Rev, Kind: "pause", ID: "business"})
	if b.Mission.Primary != "" || b.Mission.lead() == "business" {
		t.Fatal("paused primary still selected")
	}
	r.reject(t, "missionObjective", Params{Rev: b.Mission.Rev, ID: "business"})
	r.do(t, "missionSeries", Params{Rev: b.Mission.Rev, Kind: "none"})
	if b.seriesInstruction("", r.now()) != "" {
		t.Fatal("disabled series still used")
	}
	r.do(t, "missionAdaptive", Params{Rev: b.Mission.Rev, Allow: false})
	if !b.Mission.FixedMix || len(r.frames) != 0 {
		t.Fatal("planning changed execution")
	}
}

func TestObjectiveDecisionFeedbackAndWithdrawal(t *testing.T) {
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	var b Board
	b.Mission.Focus = "Product design"
	for i := 0; i < 4; i++ {
		b.Cards = append(b.Cards, Card{ID: fmt.Sprint("reply", i), Day: day(now), Kind: "reply", Status: "denied", Body: "Private body"})
		b.Cards = append(b.Cards, Card{ID: fmt.Sprint("email", i), Day: day(now), Kind: "email", Status: "confirmed", Approved: now.UnixMilli(), PreviousBody: "Private original", Feedback: "Private feedback"})
	}
	for i := 0; i < 2; i++ {
		b.recordImpact(now)
		b.recordMission(now)
	}
	if b.Mission.Feedback["business"] != 1 || b.Mission.Feedback["influence"] != -2 || b.Mission.lead() != "business" {
		t.Fatal(b.Mission.Feedback)
	}
	if b.missionPriority(Card{Kind: "reply"}, now) >= 0 {
		t.Fatal("repeatedly denied review items not downweighted")
	}
	raw, _ := json.Marshal(b.Impact.Cards)
	if strings.Contains(string(raw), "Private") {
		t.Fatal("stored correspondence in activity records")
	}
	b.Cards[1].Status = "review"
	b.recordImpact(now)
	b.recordMission(now)
	if b.Mission.Feedback["business"] != 0 {
		t.Fatal("canceled approval still contributes")
	}
	b.Mission.FixedMix = true
	b.recordMission(now)
	if len(b.Mission.Feedback) > 0 {
		t.Fatal("should honor fixed mix")
	}
	b.Mission.FixedMix = false
	b.recordMission(now.AddDate(0, 0, 28))
	if len(b.Mission.Feedback) > 0 {
		t.Fatal("stale decisions")
	}
}

func TestObjectiveMixRespectsEvidenceAndManualChoice(t *testing.T) {
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	var b Board
	b.Mission.Focus = "Product design"
	b.Mission.Mix = []int{50, 50, 0, 0, 0, 0, 0}
	b.Strategy.Posts = map[string]strategyPost{}
	for i := 0; i < 6; i++ {
		rate, body := 2.0, "I like to read."
		if i >= 3 {
			rate, body = 11, "According to the report, everyone reads."
		}
		id := fmt.Sprint(i)
		b.Strategy.Posts[id] = strategyPost{ID: id, Published: now.AddDate(0, 0, -5).UnixMilli(), Public: true, Body: body, Rate: &rate}
	}
	v := b.missionPortfolio("", now)
	if v.Next != "industry" || len(v.Adjustments) != 2 || b.missionPortfolio("x", now).Next != "opinion" {
		t.Fatal(v)
	}
	b.Mission.Mix = []int{100, 0, 0, 0, 0, 0, 0}
	if b.missionPortfolio("", now).Next != "opinion" {
		t.Fatal("overrode zero mix target")
	}
	b.Mission.Mix = []int{50, 50, 0, 0, 0, 0, 0}
	b.Mission.FixedMix = true
	if b.missionPortfolio("", now).Next != "opinion" {
		t.Fatal("ignored opt out")
	}
	b.Mission.FixedMix = false
	b.Strategy.Posts = nil
	for i := 0; i < 4; i++ {
		b.Cards = append(b.Cards, Card{ID: fmt.Sprint(i), Day: day(now.AddDate(0, 0, -1)), Kind: "post", Body: "This is my opinion", Status: "denied"})
	}
	b.recordImpact(now)
	if v := b.missionPortfolio("", now); v.Next != "industry" || len(v.Adjustments) != 1 {
		t.Fatal(v)
	}
}

func TestObjectiveWeeklyWindowAndAdaptiveInterview(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.FixedZone("UTC+3", 3*3600))
	var b Board
	b.Mission.Focus = "Architecture"
	for i, name := range []string{"Robin", "Max", "Muted", "Today"} {
		p := b.person(name, strings.ToLower(name)+"@example.org", "")
		p.Muted = i == 2
		for j, dir := range []string{"out", "in"} {
			dt := now.AddDate(0, 0, []int{-7, -14, -1, 0}[i]).Add(time.Duration(j) * time.Hour)
			b.relationEntry("Gmail", fmt.Sprintf("%d-%d", i, j), p.Email, dir, "Private agenda", "", dt)
		}
	}
	v := b.objectives(now, b.missionEvidence(now))
	if v.Last.Reciprocal != 1 || v.Prior.Reciprocal != 1 || !slices.Equal(v.Stronger, []string{"Robin"}) || !slices.Equal(v.Quiet, []string{"Max"}) || v.Start != "2026-12-10" || v.Through != "2026-12-16" {
		t.Fatal(v)
	}
	posts := []ownerPost{{Text: "A sample post about software design."}}
	b.Interview.Answers = map[string]ownerAnswer{"goals": {Text: "Goals", At: now.UnixMilli()}, "voice": {Text: "Voice", At: now.UnixMilli()}}
	for i := 0; i < 3; i++ {
		b.Cards = append(b.Cards, Card{ID: fmt.Sprint(i), Day: day(now.AddDate(0, 0, -5)), Kind: "post", Status: "denied", Body: "Private draft"})
	}
	b.recordImpact(now)
	q := b.ownerQuestions(posts, now)[0]
	if q.ID != "tune-drafts" || len(q.Choices) == 0 || strings.Contains(q.Reason, "Private") {
		t.Fatal(q)
	}
	b.Interview.Deferred = map[string]int64{q.ID: -1}
	if b.ownerQuestions(posts, now)[0].ID == q.ID {
		t.Fatal("ignored skip")
	}
}

func TestObjectivePairedWriterLearnsApprovedEdits(t *testing.T) {
	now := time.Now()
	var b Board
	b.LinkedInRun = ProfileRun{Account: "paired", Built: now.UnixMilli()}
	b.LinkedInRun.Reading.Voice = "Form short sentences."
	b.Voice.Edits = map[string]voiceEdit{"a": {Accepted: true, Preferences: []string{"Use dry humor"}}, "b": {Accepted: true, Preferences: []string{"Use dry humor"}}}
	if !b.missionReady() || !strings.Contains(b.editorialStyle(&b, "", "News", "", now), "Use dry humor") {
		t.Fatal("paired voice discarded feedback")
	}
	if strings.Contains(b.editorialStyle(&Board{}, "x", "News", "", now), "Use dry humor") {
		t.Fatal("feedback crossed accounts")
	}
}

func TestObjectiveWeeklyLearningChangesPlan(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	var b Board
	b.Mission.Focus = "Product design"
	for i := 0; i < 2; i++ {
		p := b.person(fmt.Sprint("Person ", i), fmt.Sprintf("person%d@example.org", i), "")
		b.relationEntry("Gmail", fmt.Sprint("op", i), p.Email, "in", "We are hiring. Private agenda.", "", now.AddDate(0, 0, -2))
	}
	b.planMission(now)
	if b.Mission.WeeklyFocus != "business" || b.Mission.adaptiveWeight("business") != 2 || !strings.Contains(b.missionGoal(), "business openings") || strings.Contains(b.missionGoal(), "Private agenda") {
		t.Fatal(b.Mission.WeeklyFocus, b.missionGoal())
	}
	b.Mission.Primary = "influence"
	if b.Mission.lead() != "influence" {
		t.Fatal("weekly learning overrode explicit objective")
	}
	b.Mission.FixedMix = true
	b.planMission(now)
	if b.Mission.WeeklyFocus != "" || b.Mission.adaptiveWeight("business") != 0 {
		t.Fatal("learning stayed active after opt out")
	}
}
