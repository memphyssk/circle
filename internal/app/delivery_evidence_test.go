package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/local/circle/internal/editor"
)

func (r *publishRig) verifyAgent(t *testing.T, phase, action, url, receipt string) {
	t.Helper()
	key := id()
	r.mu.Lock()
	format, body := r.publisher.format, r.publisher.brief.Body
	r.mu.Unlock()
	p := r.page(1, action)
	p.Phase, p.Format = phase, format
	p.Baseline = `{"draft":"extension-supplied baseline"}`
	evidence, _ := json.Marshal(Object{"candidates": []Object{{"id": 7, "url": url, "receipt": receipt, "text": body, "detail": "public post"}}})
	p.Evidence = string(evidence)
	r.observe(key, r.job, p)
	raw := r.model.request(t)
	var wire struct {
		Input        string
		Instructions string
	}
	var actual editor.PublishPage
	if json.Unmarshal([]byte(raw), &wire) != nil || json.Unmarshal([]byte(wire.Input), &actual) != nil ||
		!strings.Contains(wire.Instructions, "independent read-only") || actual.Phase != phase || actual.Brief.Body != body || actual.Evidence != p.Evidence ||
		strings.Contains(actual.Baseline, "extension-supplied") || (phase == "verify") != (actual.Baseline != "") {
		t.Fatalf("wrong verifier context: %s", phase)
	}
	r.model.finish <- `{"action":"` + action + `","target":7}`
	r.decision(t, key, action)
}
func TestJudgmentRequiresAgentReceipt(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestJudgmentRequiresAgentReceipt")
}

func TestJudgmentUsesTwoAgentPassesBeforeConfirmingReceipt(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestJudgmentUsesTwoAgentPassesBeforeConfirmingReceipt")
}
func TestJudgmentVerificationNeverOffersSubmit(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestJudgmentVerificationNeverOffersSubmit")
}
func TestJudgmentReconcileFindsEarlierReply(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestJudgmentReconcileFindsEarlierReply")
}

func TestJudgmentLinkedInActions(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestJudgmentLinkedInActions")
}

func TestVerifierNavigatesToXRepliesAndConfirmsOnlyTheObservedReply(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestVerifierNavigatesToXRepliesAndConfirmsOnlyTheObservedReply")
}

func TestVerificationKeepsMovingWithRollingHistory(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestVerificationKeepsMovingWithRollingHistory")
}

func TestHostedUnknownCanRecoverPostWithoutReplayingIt(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestHostedUnknownCanRecoverPostWithoutReplayingIt")
}
