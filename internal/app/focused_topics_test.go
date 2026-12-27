package app

import (
	"fmt"
	"slices"
	"testing"
	"time"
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
	skipLegacyContract(t)
	now := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
	b := Board{}
	var rows []feedPost
	add := func(author, text string, ago time.Duration) {
		o := aggregateFixture(now, fmt.Sprint(len(rows)), xBase+author, ago)
		o.Text = text
		rows = append(rows, o)
		b.Items = append(b.Items, o.Observation)
	}
	check := func(want string, rising bool) {
		t.Helper()
		ts := b.currentTopics(b.Items, now)
		fx, _ := b.feedAnalytics(rows, now)
		v := []Object{}
		for _, row := range fx {
			if row["Window"] == "24h" {
				v = append(v, row)
			}
		}
		if want == "" {
			if len(ts)+len(v) != 0 {
				t.Fatalf("unexpected trend: %v / %v", ts, v)
			}
			return
		}
		if len(ts) != 1 || ts[0].Name != want || ts[0].Growing != rising || len(v) != 1 || v[0]["Topic"] != want || v[0]["Growing"] != rising {
			t.Fatalf("wanted %s growing=%v, got %v / %v", want, rising, ts, v)
		}
	}
	add("a", "GTA 6 release", time.Hour)
	add("a", "GTA VI release", 2*time.Hour)
	add("b", "AI and machine learning", time.Hour)
	add("c", "AI & Machine learning", time.Hour)
	add("d", "RT @a: GTA 6 release", time.Hour)
	add("e", "GTA 6 release", -time.Hour)
	add("f", "GTA 6 release", 48*time.Hour)
	check("", false)
	add("b", "The GTA6 launch", time.Hour)
	check("GTA 6 release", false)
	add("c", "GTA 6 release", 24*time.Hour)
	check("", false) // More authors now, smaller share of the feed
	add("b", "Design", 25*time.Hour)
	check("GTA 6 release", true)
	add("a", "GTA 6 release", 30*time.Hour)
	check("", false)
	add("c", "GTA VI release", 2*time.Hour)
	add("m", "Design", time.Hour)
	add("n", "Design", time.Hour)
	check("", false) // An increase in head count, but a smaller share
	add("j", "Design", 26*time.Hour)
	check("GTA 6 release", true)
}
