package editor

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestCampaignWriter(t *testing.T) {
	skipLegacyContract(t)
	if !planningArea("campaigns") {
		t.Fatal("campaigns missing from agent planning")
	}
	const valid = `{"campaigns":[{"primary":"S1","secondary":"S2","title":"A cloud bill swap — daily","why":"Both discussions agree on the problem but disagree on pricing.","body":"When is a predictable cloud bill worth it — even at a premium? Share an example.","caption":"The invoice — now online","followUp":"Compare the cost tradeoffs if two people answer.","measure":"Two replies this week."}]}`
	b := CampaignBrief{Evidence: []string{"Compute ledger finding sk-secret-example https://example.org"}, Objective: "business", Network: "LinkedIn", Signals: []CampaignSignal{
		{Channel: "X", Text: "Flat pricing for compute? https://example.org/private sk-secret-example"},
		{Channel: "YouTube", Text: "We are looking for lower costs. hello@example.org"},
		{Channel: "X", Text: "Another claim about compute."},
	}}
	out := valid
	ai := OpenAI{Key: "fake", transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(raw), "Compute ledger finding") || strings.Contains(string(raw), "example.org") || strings.Contains(string(raw), "sk-secret-example") || strings.Contains(string(raw), `"tools":`) || !strings.Contains(string(raw), "public_campaigns") {
			t.Fatal("wrong campaign context")
		}
		return response(200, ideaEnvelope(out))
	})}
	drafts, err := ai.Campaigns(context.Background(), b)
	if err != nil || len(drafts) != 1 || drafts[0].Primary != 0 || drafts[0].Secondary != 1 || !strings.Contains(drafts[0].Body, " -- ") || !strings.Contains(drafts[0].Title, " -- ") || !strings.Contains(drafts[0].Caption, " -- ") {
		t.Fatal("failed to resolve a supported campaign", err)
	}
	for _, edit := range [][2]string{{"S2", "S1"}, {"S2", "S3"}, {"S2", "S4"}, {"Share an example.", "See https://example.org"}, {"Share an example.", "Hello @anyone"}, {"Share an example.", "See S2"}, {`"primary"`, `"primary":"S3","primary"`}} {
		out = strings.Replace(valid, edit[0], edit[1], 1)
		if _, err := ai.Campaigns(context.Background(), b); err == nil {
			t.Fatal("accepted unsupported campaign", edit)
		}
	}
	out = `{"campaigns":[]}`
	if empty, err := ai.Campaigns(context.Background(), b); err != nil || len(empty) != 0 {
		t.Fatal("cannot abstain")
	}
}
