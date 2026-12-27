package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/local/circle/internal/editor"
)

func writingReportFixture() researchItem {
	return researchItem{Key: "report", Sources: []editor.ResearchSource{{Title: "A field trial", URL: "https://example.org/trial", Excerpt: "Retry storms increased load during the first hour of the benchmark."}}}
}

func TestWeeklyPublicWritingSeed(t *testing.T) {
	seed := publicWritingSeed("long", "Queue latency "+strings.Repeat("word ", 500), "Regional prices rose twice as fast. @canary https://example.org/canary canary@example.org")
	if seed.Topic == "" || !strings.Contains(seed.Context, "Regional prices") || strings.Contains(seed.Context+seed.Topic, "canary") || seed.Person != "" || seed.Profile != "" || len(seed.Links) > 0 {
		t.Fatalf("bad public summary: %+v", seed)
	}
}

func TestDiscussionResearchSelection(t *testing.T) {
	r := roamResult{items: []roamItem{
		{ID: "r", Title: "Retry storms", Excerpt: "Queue latency during traffic bursts. u/canary", Reply: "first draft", Query: "canary"},
		{ID: "t", Title: "Load balancing", Reply: "thin draft"},
		{ID: "not-selected", Title: "canary"},
	}}
	n := 0
	lookup := func(_ context.Context, _ Config, seed editor.Investigation) (researchItem, error) {
		n++
		if seed.Kind != "reply" || strings.Contains(seed.Topic+seed.Context, "canary") {
			t.Fatalf("nonpublic or irrelevant discussion input: %+v", seed)
		}
		if n == 2 {
			return researchItem{}, errors.New("no matching evidence")
		}
		return writingReportFixture(), nil
	}
	job := roamBatch{brief: editor.RoamBrief{Style: "canary"}, writer: roamWriteFunc(func(_ context.Context, b editor.RoamBrief) ([]editor.RoamIdea, error) {
		if len(b.Candidates) != 1 || b.Candidates[0].ID != "r" || len(b.Candidates[0].Evidence) == 0 {
			t.Fatalf("bad second pass: %+v", b)
		}
		return []editor.RoamIdea{{ID: "r", Reply: "grounded"}, {ID: "not-selected", Reply: "wrong"}}, nil
	})}
	r.researchReplies(context.Background(), Config{}, job, lookup)
	if n != 2 || r.items[0].Reply != "grounded" || r.items[0].ResearchKey != "report" || r.items[1].Reply != "" || r.items[2].Reply != "" {
		t.Fatalf("wrong result: %+v", r)
	}
}

func TestCampaignResearchSelection(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCampaignResearchSelection")
}

func TestWritingResearchDisabled(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestWritingResearchDisabled")
}
