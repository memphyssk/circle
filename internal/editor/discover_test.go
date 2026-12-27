package editor

import (
	"testing"
)

const discoveryValid = `{"picks":[{"id":"O2","reason":"The pilot is nearing its first review.","step":"Compare the two trial results before choosing a question.","boost":15},{"id":"O1","reason":"You recently checked in about this.","step":"Wait for the next milestone before following up.","boost":-10}],"gaps":[{"title":"Trial comparison","why":"A side by side view could make changes between pilots easier to see.","sourceID":"O2"}]}`

func TestDiscoverBothWriterRoutes(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDiscoverBothWriterRoutes")
}

func TestDiscoveryInputChecks(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDiscoveryInputChecks")
}
func TestDiscoveryRejectsInvalidResults(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDiscoveryRejectsInvalidResults")
}

func TestDiscoveryNoCrossRecordLeaks(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDiscoveryNoCrossRecordLeaks")
}
