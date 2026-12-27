package app

import (
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

// Reproduce a single insertion, a second reading, and a stop before submit.
// Real publisher and desktop commands, with a simulated browser and AI.
func TestDraftCheckStepFour(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDraftCheckStepFour")
}

func TestDraftCheckScope(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDraftCheckScope")
}

func TestDraftCheckLimit(t *testing.T) {
	r := newXReaderFixture(t)
	p := editor.PublishPage{Site: "x", Format: "comment", Step: 1, Evidence: `{"draft":"","own":[]}`}
	for i := 0; i <= draftCheckLimit; i++ {
		key := id()
		card := Card{ID: key, Network: "x", Account: xReaderSelf, Status: "failed", Rev: 1, ApprovedHash: "original"}
		r.st.Real.Cards = append(r.st.Real.Cards, card)
		r.captureDraft(&publishJob{id: key, card: card, installation: fixtureInstall}, p)
		r.clock = r.clock.Add(time.Second)
	}
	if len(r.liveLog.checks) != draftCheckLimit || r.liveLog.checks[r.st.Real.Cards[0].ID] != nil {
		t.Fatal("wrong capture eviction")
	}
}
