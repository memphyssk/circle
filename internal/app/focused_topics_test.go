package app

import (
	"slices"
	"testing"
)

func TestFocusedTopicNames(t *testing.T) {
	for text, want := range map[string]string{
		"The Nobel Prize decision matters.":         "Nobel Prize",
		"Looking at the nobel prize shortlist.":     "Nobel Prize",
		"Who wins the #NobelPrize?":                 "Nobel Prize",
		"Nobel Peace Prize nominations":             "Nobel Peace Prize",
		"Who thinks the GTA 6 release is slipping?": "GTA 6 release",
		"GTA VI release date":                       "GTA 6 release",
		"release of #GTA6":                          "GTA 6 release",
		"I am ready for the GTA6 launch.":           "GTA 6 release",
		"The EU AI Act":                             "EU AI Act",
		"A closer look at the GPT-5.2 release.":     "GPT 5.2 release",
		"Did the AWS outage affect you?":            "AWS outage",
		"The Chicago Marathon":                      "Chicago Marathon",
		"The OpenAI outage":                         "OpenAI outage",
		"When iOS 19 arrives":                       "iOS 19",
	} {
		if got := textTopics(text); len(got) != 1 || got[0] != want {
			t.Errorf("%q = %q, want %q", text, got, want)
		}
	}
	for _, raw := range []string{"AI & Machine Learning", "AI and Machine Learning", "machine learning", "AI", "automation", "AI trends", "latest AI news", "AI tools", "Generative AI", "OpenAI", "Design", "AI agents", "AI & ML", "Funding & investment", "AI news", "AI industry trends", "Machine Learning and AI", "Machine Learning News", "Tech Industry", "Artificial Intelligence", "open source", "Software Engineering", "Hiring", "Pricing & Growth", "Artificial intelligence & machine learning", "The future of AI", "AI AI", "AI innovation"} {
		if got := focusLabels(raw, []string{raw}); len(got) != 0 {
			t.Errorf("category %q became topic %q", raw, got)
		}
	}
}
func TestFocusedLegacyTopicProjection(t *testing.T) {
	p := feedPost{Observation: Observation{Text: "A look at the Nobel Prize."}, Analyzed: 1}
	p.Insight.Topics = []string{"AI & Machine Learning", "Design"}
	if got := feedSearchTopics(&p); !slices.Equal(got, []string{"Nobel Prize"}) {
		t.Fatal(got)
	}
	if len(p.Insight.Topics) != 2 {
		t.Fatal("old result mutated")
	}
	p.Insight.Topics = []string{"AI", "Orion subscription cancellation fees", "Orion subscription cancellation fees"}
	if got := feedSearchTopics(&p); !slices.Equal(got, []string{"Orion subscription cancellation fees"}) {
		t.Fatal(got)
	}
	p.Insight.Topics = nil
	if got := feedSearchTopics(&p); len(got) > 0 {
		t.Fatal("empty model output was overridden")
	}
}
func TestCurrentTopicsRequireGrowthAndReach(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCurrentTopicsRequireGrowthAndReach")
}
