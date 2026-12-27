package editor

import (
	"strings"
	"testing"
)

func TestInsightTextKeepsSubstance(t *testing.T) {
	skipLegacyContract(t)
	const project = "A first-person announcement suggests a project or launch."
	for in, want := range map[string]string{
		project + " Check the original before reaching out.":                                       project,
		"Please verify the dates before posting. " + project:                                       project,
		"Before contacting them, review the profile. " + project:                                   project,
		"Sales rose 2.5%. Check the source first. Costs rose faster.":                              "Sales rose 2.5%. Costs rose faster.",
		"Check the original source.":                                                               "",
		"Credit checked against the selected public work. Verify the wording and follow-up links.": "Credit checked against the selected public work.",
		"Verify it on the profile before sending. Few original writing samples are available.":     "",
		"Might be a launch.\nCheck the date before sending.\nThe date is unknown.":                 "Might be a launch.\nThe date is unknown.",
		"Check which users return after the trial.":                                                "Check which users return after the trial.",
		"Verify a signature before installation.":                                                  "Verify a signature before installation.",
		"People check the source before sharing.":                                                  "People check the source before sharing.",
		"The results rely on a sample of 14. They exclude renewals.":                               "The results rely on a sample of 14. They exclude renewals.",
	} {
		if got := InsightText(in); got != want || InsightText(got) != got {
			t.Errorf("%q => %q, want %q", in, got, want)
		}
	}
}

func TestAgentPromptsAndOldFeedNotes(t *testing.T) {
	skipLegacyContract(t)
	for _, prompt := range []string{instructions, planningBoundary, ideaInstructions, formatInstructions, feedGuide, discoveryGuide, ownerInstructions, profileInstructions} {
		if !strings.Contains(prompt, insightStyle) {
			t.Error("editorial instruction missing")
		}
	}
	const aside = "Check the original before reaching out."
	f := FeedInsight{Summary: "Demand rose. " + aside, Opportunity: aside, Urgency: 99, Article: "The study is a pilot.", Topics: []string{"Pilot"}}
	got := f.ForDisplay()
	if got.Summary != "Demand rose." || got.Opportunity != "" || got.Urgency != 0 || got.Article != f.Article || got.Topics[0] != f.Topics[0] || f.Opportunity != aside {
		t.Fatal(got)
	}
}
