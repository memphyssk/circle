package editor

import (
	"testing"
)

func TestPublishStopReasonsAreBounded(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublishStopReasonsAreBounded")
}

func TestXSecondLookScope(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXSecondLookScope")
}

func TestDraftReadScope(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDraftReadScope")
}

func TestWordingModelInput(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestWordingModelInput")
}
