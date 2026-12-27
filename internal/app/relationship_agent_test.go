package app

import (
	"testing"
)

// Reuse the normal writer and approval code. No request leaves this fixture.
// The first pass has no personal names or private conversation excerpts.
// The second sees only the chosen contact, public item and shared topic.
func TestRelationshipAgentSelection(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRelationshipAgentSelection")
}
