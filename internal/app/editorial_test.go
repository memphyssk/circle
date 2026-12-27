package app

import (
	"strings"
	"testing"
	"time"
)

func TestPlainInsightsAcrossProjections(t *testing.T) {
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, false)
	r.st.Demo = demo(r.clock)
	b := &r.st.Demo
	const aside = "Check the original before reaching out."
	const idea = "A first-person announcement suggests a project or launch."
	c := &b.Cards[0]
	c.Reason, c.Body, c.Target = idea+" "+aside, aside, aside
	b.Agent.Plans = []agentPlan{{Reason: c.Reason, Note: aside, Steps: []agentStep{{Instruction: "Compare both dates. " + aside}}}}
	b.Research.Items = []researchItem{{Provider: "Public indexes", Summary: "Headline leads only. Check the original reporting before relying on these claims.\n" + aside + " [1]"}}
	view := r.view()
	card := view["Cards"].([]Card)[0]
	if card.Reason != idea || card.Body != aside || card.Target != aside || c.Reason != idea+" "+aside {
		t.Error("the projected rationale or source was wrong")
	}
	if v := phoneCard(*c, time.UTC); v["Reason"] != idea || v["Body"] != aside {
		t.Error("phone review diverged")
	}
	private := Card{Reason: "It’s time for a check-in. Private note · " + aside}
	if private.displayReason() != private.Reason {
		t.Error("modified private note")
	}
	plan := view["Agent"].(Object)["Plans"].([]agentPlan)[0]
	if plan.Note != aside || plan.Reason != idea || plan.Steps[0].Instruction != "Compare both dates." || !strings.Contains(b.Agent.Plans[0].Steps[0].Instruction, aside) {
		t.Fatal("plan projection modified the source or lost the owner's note")
	}
	if got := view["Research"].(Object)["Items"].([]researchItem)[0].Summary; got != aside+" [1]" {
		t.Fatal("headline or citation changed", got)
	}
	if signal := intelFind(view["Intel"].(intelReport), "project"); signal.Detail != idea || len(signal.Proof) == 0 {
		t.Fatal(signal)
	}
	for _, v := range view["Hub"].(hubState).Items {
		if strings.Contains(v.Why, aside) {
			t.Error("legacy reminder leaked into an opportunity")
		}
	}
	if len(r.frames) != 0 || c.Status != "review" {
		t.Fatal("view authorized an action")
	}
}

func TestHiddenWriterDirections(t *testing.T) {
	const adjustment = "Make it shorter."
	for _, card := range []Card{
		{Kind: "comment", Rev: 1, Feedback: angleHint + "What changed?"},
		{Kind: "post", Rev: 1, Feedback: adaptationHint},
		{Kind: "message", Rev: 2, Feedback: adjustment + outreachHint, Idea: &ideaBinding{}},
	} {
		out := card.reviewCopy()
		if out.Feedback != "" && out.Feedback != adjustment || card.Idea != nil && out.Feedback != adjustment {
			t.Fatal("writer directions leaked or adjustment was lost", out.Feedback)
		}
	}
}
