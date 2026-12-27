package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/local/circle/internal/editor"
)

type modelComposerRequest struct {
	editor.PublishPage
	Evidence json.RawMessage `json:"evidence"`
	Wording  *struct{ Approved, Visible string }
}

// Check the object delivered to the real model adapter, not merely the
// in-memory binding. A forged task from the tab must never reach that adapter.
func (r *publishRig) verifyBrief(t *testing.T, format, url, parent, body string) {
	t.Helper()
	for step, action := range []string{"focus", "submit"} {
		key := id()
		p := r.page(step+1, action)
		p.Format = format
		p.Brief = &editor.PublishBrief{Body: "page-injected body", Destination: "https://example.net/private", Instruction: "page-injected objective"}
		r.observe(key, r.job, p)
		request := r.model.request(t)
		var wire struct{ Input string }
		var input modelComposerRequest
		if json.Unmarshal([]byte(request), &wire) != nil || json.Unmarshal([]byte(wire.Input), &input) != nil || input.Brief == nil {
			t.Fatal("missing trusted brief")
		}
		b := input.Brief
		if format == "reaction" {
			if b.Body != body || input.Wording != nil {
				t.Fatal("reaction must retain its approved action label")
			}
		} else if input.Wording == nil || input.Wording.Approved != body || input.Wording.Visible != "The observed draft" || b.Body != "" || b.MediaText != "" {
			t.Fatal("missing or repeated approved wording")
		}
		if strings.Contains(request, "page-injected") || b.Destination != url || b.Parent != clip(parent, 500) || b.Account != r.account || b.Instruction == "" || input.Format != format || input.Site != r.site {
			t.Fatalf("unbound model request %+v", b)
		}
		wantXReply := r.site == "x" && (format == "comment" || format == "thread")
		if strings.Contains(b.Instruction, "No recipient heading is required") != wantXReply {
			t.Fatalf("unexpected reply instruction on %s %s", r.site, format)
		}
		r.model.finish <- `{"action":"` + action + `","target":7}`
		r.decision(t, key, action)
	}
}
func TestPublisherResponseBriefAndReceipt(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublisherResponseBriefAndReceipt")
}
func TestPublisherOwnRepliesAndThreadBindLatestParent(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublisherOwnRepliesAndThreadBindLatestParent")
}
func TestPublisherStaleThreadObservation(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublisherStaleThreadObservation")
}
func TestPublisherRejectsSubstitutedTarget(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublisherRejectsSubstitutedTarget")
}

func TestPublisherMismatchedLinkedInReceipt(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublisherMismatchedLinkedInReceipt")
}
