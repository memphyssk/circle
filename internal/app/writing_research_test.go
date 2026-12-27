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
	skipLegacyContract(t)
	r, in, d := campaignSetup(t)
	b := &r.st.Real
	in.brief.Voice = "canary"
	in.brief.Signals[0].Context = "canary"
	in.brief.Signals = append(in.brief.Signals, editor.CampaignSignal{Text: "canary"})
	d.Primary, d.Secondary = 1, 0
	report := writingReportFixture()
	lookup := func(_ context.Context, _ Config, seed editor.Investigation) (researchItem, error) {
		if seed.Kind != "post" || len(seed.Links) != 1 || seed.Links[0].URL != in.sources[1].URL || strings.Contains(seed.Topic+seed.Context, "canary") || !strings.Contains(seed.Context, "Flat pricing") {
			t.Fatalf("unexpected research scope: %+v", seed)
		}
		return report, nil
	}
	write := func(_ context.Context, b editor.CampaignBrief) ([]editor.Campaign, error) {
		if len(b.Signals) != 2 || b.Signals[0] != in.brief.Signals[1] || len(b.Evidence) == 0 {
			t.Fatalf("bad second pass: %+v", b)
		}
		revised := d
		revised.Body = "Which billing model would work better for retry storms during peak hours?"
		return []editor.Campaign{revised}, nil
	}
	drafts, err := in.researchCampaigns(context.Background(), r.st.Settings, []editor.Campaign{d}, lookup, write)
	if err != nil || len(drafts) != 1 || drafts[0].Primary != 0 || drafts[0].Secondary != 1 || drafts[0].Body == d.Body {
		t.Fatal("failed to restore original signal bindings", drafts, err)
	}
	b.Research.Items = []researchItem{report}
	b.mergeCampaigns(in, drafts, r.st.Settings, r.clock)
	if len(b.Hub.Campaigns) != 1 {
		t.Fatal("missing campaign")
	}
	if err := b.queueCampaign(&r.st, b.Hub.Campaigns[0].ID, r.clock); err != nil {
		t.Fatal(err)
	}
	if c := b.Cards[0]; c.ResearchKey != report.Key || len(c.Findings) == 0 || c.URL != in.sources[0].URL || c.Status != "review" {
		t.Fatal("missing research or wrong source")
	}
}

func TestWritingResearchDisabled(t *testing.T) {
	skipLegacyContract(t)
	off := func(context.Context, Config, editor.Investigation) (researchItem, error) { return researchItem{}, nil }
	r := roamResult{items: []roamItem{{Reply: "existing draft"}}}
	r.researchReplies(context.Background(), Config{}, roamBatch{}, off)
	if r.items[0].Reply != "existing draft" {
		t.Fatal("lost initial discussion draft")
	}
	_, in, d := campaignSetup(t)
	drafts, err := in.researchCampaigns(context.Background(), Config{}, []editor.Campaign{d}, off, nil)
	if err != nil || len(drafts) != 1 || drafts[0] != d {
		t.Fatal("lost initial campaign")
	}
}
