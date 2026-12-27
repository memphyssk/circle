package app

import (
	"testing"
)

func TestPlainInsightsAcrossProjections(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPlainInsightsAcrossProjections")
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
