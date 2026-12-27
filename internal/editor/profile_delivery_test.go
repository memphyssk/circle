package editor

import "testing"

func TestProfileActionsAreScopedToOneNetworkAndMember(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestProfileActionsAreScopedToOneNetworkAndMember")
}
