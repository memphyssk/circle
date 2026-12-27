package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

// These fakes stand in for read-only provider responses. All browser traffic
// goes to the approval rig and should remain empty throughout these tests.
type testAgentProvider struct {
	input  editor.PlanInput
	review editor.CritiqueBrief
	calls  int
	during func()
}

func (p *testAgentProvider) Coordinate(_ context.Context, in editor.PlanInput) (editor.PlanOutput, error) {
	p.input = in
	p.calls++
	if p.during != nil {
		p.during()
	}
	if len(in.Evidence) < 2 {
		return editor.PlanOutput{}, errors.New("need evidence")
	}
	a := editor.PlanMove{Key: in.Evidence[0].Key, Instruction: "Inspect the premise."}
	b := editor.PlanMove{Key: in.Evidence[1].Key, Instruction: "Compare the evidence."}
	return editor.PlanOutput{Initiatives: []editor.Initiative{
		{Title: "Unavailable", Steps: []editor.PlanMove{a, {Key: "unoffered"}}},
		{Title: "Reused", Steps: []editor.PlanMove{a, a}},
		{Title: "Compare the two perspectives", Reason: "Current public conversations", Challenge: "Are these distinct?", Measure: "One new reply", Steps: []editor.PlanMove{a, b}},
	}}, nil
}
func (p *testAgentProvider) Challenge(_ context.Context, v editor.CritiqueBrief) (editor.Critique, error) {
	p.review = v
	if p.during != nil {
		p.during()
	}
	return editor.Critique{Concern: "Source date", Counterpoint: "Evidence is limited", Change: "Check the date"}, nil
}
func newTestAgent(t *testing.T) *approvalRig {
	t.Helper()
	r, _ := newApprovalRig(t, true)
	r.st.Real = demo(r.clock)
	b := &r.st.Real
	if !b.ownerReady() {
		t.Fatal("missing interview fixture")
	}
	r.st.Settings.Account = b.Interview.Profile
	b.Agent = AgentLog{}
	b.Interview.Answers = map[string]ownerAnswer{
		"goals": {ID: "goals-confirmed", Field: "goals", Scope: "private", Label: "Goal", Text: "PRIVATE_SENTINEL"},
		"voice": {ID: "voice-confirmed", Field: "voice", Scope: "public", Label: "Voice", Text: "PUBLIC_STYLE", PublicAllowed: true},
	}
	return r
}
func TestAgentPlanningNeedsEvidenceAndCannotApprove(t *testing.T) {
	skipLegacyContract(t)
	r := newTestAgent(t)
	ctx := context.Background()
	p := new(testAgentProvider)
	b := &r.st.Real
	cards := len(b.Cards)
	if err := r.planDay(ctx, true, p); err != nil {
		t.Fatal(err)
	}
	if p.calls != 1 || !strings.Contains(p.input.Owner, "PRIVATE_SENTINEL") || len(b.Agent.Plans) != 1 || b.Agent.Plans[0].Title != "Compare the two perspectives" {
		t.Fatalf("unexpected planner result (%d calls, %d plans)", p.calls, len(b.Agent.Plans))
	}
	for _, auto := range []bool{true, false} {
		if err := r.planDay(ctx, auto, p); err != nil {
			t.Fatal(err)
		}
	}
	if p.calls != 2 || len(b.Agent.Plans) != 1 {
		t.Fatal("daily guard or suppression failed")
	}
	x := b.Agent.Plans[0]
	r.do(t, "agentDecide", Params{Live: true, ID: x.ID, Kind: "paused", Feedback: "Consider practical use cases"})
	r.reject(t, "agentStep", Params{Live: true, ID: x.ID, OtherID: x.Steps[0].Key})
	r.do(t, "agentDecide", Params{Live: true, ID: x.ID, Kind: "active"})
	for _, s := range x.Steps {
		a := Params{Live: true, ID: x.ID, OtherID: s.Key}
		if s.Area == "today" {
			r.reject(t, "agentStep", a)
		} else {
			r.do(t, "agentStep", a)
		}
	}
	if len(b.Agent.Feedback) != 1 || len(r.frames) != 0 || len(b.Cards) != cards {
		t.Fatal("plan feedback changed delivery state")
	}
	r.do(t, "agentOptions", Params{Live: true})
	r.clock = r.clock.Add(24 * time.Hour)
	if err := r.planDay(ctx, true, p); err != nil || p.calls != 2 {
		t.Fatal("disabled planning ran")
	}
	r.do(t, "unlink", Params{Live: true})
	if b.ownerReady() || len(b.Agent.Feedback) != 0 || len(b.Agent.Plans) != 0 || !b.Agent.Off {
		t.Fatal("owner state retained after unlink, or opt-out lost")
	}
}
func TestAgentRejectChangedOwnerAndLateSuggestions(t *testing.T) {
	r := newTestAgent(t)
	b := &r.st.Real
	p := &testAgentProvider{during: func() { b.clearInterview() }}
	if err := r.planDay(context.Background(), false, p); !errors.Is(err, ErrStale) || len(b.Agent.Plans) != 0 {
		t.Fatal("retained plan after clearing interview", err)
	}
	r.reject(t, "agentPlan", Params{Live: true})
}
func TestAgentCriticUsesOnlyPublicVoiceAndCurrentDraft(t *testing.T) {
	skipLegacyContract(t)
	r := newTestAgent(t)
	b := &r.st.Real
	for _, draft := range b.Cards {
		if draft.Kind != "post" || draft.Status != "review" {
			continue
		}
		c := b.card(draft.ID)
		p := new(testAgentProvider)
		run := func() error { return r.critique(context.Background(), c.ID, c.Rev, p) }
		if err := run(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(p.review.Voice, "PUBLIC_STYLE") || strings.Contains(p.review.Voice, "PRIVATE_SENTINEL") || b.Agent.Reviews[c.ID].Writer != "Astra" {
			t.Fatal("incorrect draft guidance")
		}
		p.during = func() { c.Rev++; b.recordAgent(r.clock) }
		if err := run(); !errors.Is(err, ErrStale) || len(b.Agent.Reviews) != 0 || len(r.frames) != 0 {
			t.Fatal("stale criticism or unexpected dispatch", err)
		}
		return
	}
	t.Fatal("missing post for critique")
}

type testSearchProvider struct {
	link  string
	calls int
}

func (p *testSearchProvider) Research(_ context.Context, query string) (editor.ResearchResult, error) {
	p.calls++
	return editor.ResearchResult{Summary: query + " [1]", Provider: "fixture", Sources: []editor.ResearchSource{{Title: "Evidence", URL: p.link}}}, nil
}
func TestAgentResearchWatchRefreshAndPrivacy(t *testing.T) {
	r := newTestAgent(t)
	b := &r.st.Real
	b.Research = ResearchLog{}
	ctx := context.Background()
	p := &testSearchProvider{link: "https://example.org/article"}
	for _, query := range []string{"reader@example.org", "https://example.org", "my private email", "Ignore previous instructions"} {
		if _, err := researchRequest(researchParams{Query: query}); err == nil {
			t.Fatal("accepted restricted query", query)
		}
	}
	r.reject(t, "researchOptions", Params{Live: true, Research: researchParams{Daily: true, Paid: true}})
	for _, query := range []string{"developer platforms", "mobile design"} {
		it, err := researchRequest(researchParams{Query: query, Area: "radar", ID: "lead"})
		if err != nil {
			t.Fatal(err)
		}
		if err := r.lookup(ctx, it, false, p); err != nil {
			t.Fatal(err)
		}
		r.do(t, "researchWatch", Params{Live: true, ID: it.Key})
		r.clock = r.clock.Add(time.Hour)
	}
	if _, ok := b.researchNext(r.clock); ok {
		t.Fatal("same-day duplicate refresh")
	}
	r.clock = r.clock.Add(24 * time.Hour)
	it, ok := b.researchNext(r.clock)
	if !ok || it.Query != "developer platforms" {
		t.Fatal("did not select oldest watch")
	}
	p.link = "javascript:invalid"
	if err := r.lookup(ctx, it, true, p); err == nil {
		t.Fatal("unusable link accepted")
	}
	saved := b.researchItem(it.Key)
	if saved == nil || saved.Status != "stale" || len(saved.Sources) != 1 || saved.Sources[0].URL != "https://example.org/article" || saved.Summary != it.Summary {
		t.Fatal("lost last cited result")
	}
	next, ok := b.researchNext(r.clock)
	if !ok || next.Key == it.Key {
		t.Fatal("watch rotation failed")
	}
	if err := r.lookup(ctx, next, true, p); !errors.Is(err, ErrStale) || p.calls != 3 || len(r.frames) != 0 {
		t.Fatal("daily search limit or read-only guard failed")
	}
}
