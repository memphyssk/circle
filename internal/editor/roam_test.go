package editor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func roamTestBrief() RoamBrief {
	return RoamBrief{
		Style:   "A wry aside and practical observations. fake-custom-api",
		Samples: []string{"A week of surprise bills is why I read the pricing page before a demo. https://secret.example.com"},
		Candidates: []RoamCandidate{
			{ID: "local-id-123", Community: "r/programming", Title: "Would retries help with our queue backlog?", Excerpt: "Timeouts and retries peak every morning. u/injecteduser https://queue.example.com", Match: "Production reliability", Comments: 31, Replies: []string{"[deleted]", "Try using a longer timeout. sk-test-fixture", "hello@example.org"}},
			{ID: "local-id-456", Community: "Threads", Title: "What drives a cloud bill up?", Excerpt: "The pricing tiers look almost the same.", Match: "Usage based pricing", Comments: -1},
		}}
}

const roamOne = `{"id":"T1","why":"A retry loop fits your interest in service reliability.","gap":"The sampled replies suggest increasing the timeout. Explain how retries affect demand.","reply":"Before raising the timeout, split arrivals by original job and retry. If most of the queue is duplicate work, giving it more time could make the backlog worse."}`
const roamTwo = `{"id":"T2","why":"Their billing question fits your interest in pricing.","gap":"Separate the effect of a busy day from a higher tier.","reply":"Try pricing the same busy day under each tier. Which line item jumps first when traffic doubles, and does that change the cheaper option?"}`

func roamEnvelope(rows ...string) string { return `{"ideas":[` + strings.Join(rows, ",") + `]}` }
func TestRoamRoutes(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRoamRoutes")
}
func TestRoamInputBoundaries(t *testing.T) {
	ai := OpenAI{Key: "fixture", transport: roundTrip(func(r *http.Request) (*http.Response, error) { t.Fatal("unexpected writer call"); return nil, nil })}
	if ideas, e := ai.Roam(context.Background(), RoamBrief{}); e != nil || len(ideas) != 0 {
		t.Fatal(ideas, e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := ai.Roam(ctx, roamTestBrief()); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	for _, edit := range []func(*RoamBrief){
		func(b *RoamBrief) { b.Candidates[0].ID = b.Candidates[1].ID },
		func(b *RoamBrief) { b.Candidates[0].ID = "" },
		func(b *RoamBrief) { b.Candidates[0].Community = "https://example.org/r/test" },
		func(b *RoamBrief) { b.Candidates[0].Title = ""; b.Candidates[0].Excerpt = "" },
		func(b *RoamBrief) { b.Candidates = make([]RoamCandidate, 11) },
	} {
		b := roamTestBrief()
		edit(&b)
		if _, err := ai.Roam(context.Background(), b); !errors.Is(err, errRoamInput) {
			t.Fatal(err)
		}
	}
}
func TestRoamResponseBoundaries(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRoamResponseBoundaries")
}

func TestRoamLimits(t *testing.T) {
	b := roamTestBrief()
	for i := 2; i < 10; i++ {
		b.Candidates = append(b.Candidates, RoamCandidate{ID: fmt.Sprintf("local-%d", i), Community: "r/golang", Title: "Should I change this?", Excerpt: strings.Repeat("y ", 900), Replies: []string{"a", "b", "c", "d", "e", "f"}})
	}
	ai := OpenAI{Key: "fixture", transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		var req struct{ Input string }
		var seen RoamBrief
		if json.NewDecoder(r.Body).Decode(&req) != nil || json.Unmarshal([]byte(req.Input), &seen) != nil || len(seen.Candidates) != 10 {
			t.Fatal("bad payload")
		}
		c := seen.Candidates[9]
		if len([]rune(c.Excerpt)) > 900 || len(c.Replies) != 5 || c.ID != "T10" {
			t.Fatal("candidate limit")
		}
		return response(200, ideaEnvelope(roamEnvelope(roamOne, roamTwo, roamOne, roamOne, roamTwo)))
	})}
	if _, e := ai.Roam(context.Background(), b); !errors.Is(e, errRoamOutput) {
		t.Fatal(e)
	}
}

func TestRoamFiguresBoundToThread(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRoamFiguresBoundToThread")
}

func TestRoamDiscussionSpecificResearch(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRoamDiscussionSpecificResearch")
}
