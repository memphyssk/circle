package app

import (
	"testing"
)

func TestReferralPublishingKeepsOriginalDestination(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestReferralPublishingKeepsOriginalDestination")
}
