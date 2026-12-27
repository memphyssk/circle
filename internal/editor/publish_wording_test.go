package editor

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestComposerWordingSingleCopy(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestComposerWordingSingleCopy")
}

func TestComposerMediaWordingSingleCopy(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestComposerMediaWordingSingleCopy")
}

func TestComposerWordingScope(t *testing.T) {
	for _, phase := range []string{"verify", "reconcile"} {
		p := responsePublishFixture("x", "comment", pubXSelf, pubXPeer, "Approval")
		p.Phase, p.Evidence, p.Baseline = phase, `{"candidates":[]}`, `{"draft":"Approval","own":[]}`
		got, err := p.modelInput()
		want, _ := json.Marshal(p)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatal("verification evidence changed", phase, err)
		}
	}
	for _, phrase := range []string{"wording.approved", "wording.visible", "NEVER additional text", "specific extra words verbatim", "no changed passage", "draft_unreadable"} {
		if !strings.Contains(wordingGuidance, phrase) {
			t.Errorf("missing reviewer guidance %q", phrase)
		}
	}
	if strings.Contains(publishGuidance, "brief.body") || strings.Contains(publishGuidance, "evidence.draft ") {
		t.Fatal("prompt still asks for duplicate text fields")
	}
}
