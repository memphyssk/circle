package editor

import (
	"testing"
)

func TestPublishReferralIdentity(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublishReferralIdentity")
}

func TestPublishReferralIsAgentOwnedAtSubmissionAndVerification(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublishReferralIsAgentOwnedAtSubmissionAndVerification")
}
