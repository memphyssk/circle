package editor

import (
	"testing"
)

func TestCampaignWriter(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCampaignWriter")
}
