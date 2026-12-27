package editor

import (
	"testing"
)

func TestInsightTextKeepsSubstance(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestInsightTextKeepsSubstance")
}

func TestAgentPromptsAndOldFeedNotes(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestAgentPromptsAndOldFeedNotes")
}
