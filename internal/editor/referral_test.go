package editor

import (
	"encoding/json"
	"testing"
)

func referralResult(choice int, body, why string) string {
	raw, _ := json.Marshal(Recommendation{Choice: choice, Body: body, Why: why})
	return string(raw)
}

const (
	referralRequest = "We still lose a few writes every time we promote a replica."
	referralAnswer  = "I'd compare the commit positions first. [person] traced the same gap to a lagging replica."
	referralReason  = "The write loss during promotion matches their public account of replication lag."
)

func TestRecommendVoiceEvidenceAndPrivacy(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRecommendVoiceEvidenceAndPrivacy")
}

func TestRecommendOptionalReply(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRecommendOptionalReply")
}

func TestRecommendNoModelCall(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRecommendNoModelCall")
}

func TestRecommendRejectsInvalidOutput(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRecommendRejectsInvalidOutput")
}

func TestRecommendLengthAfterMention(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRecommendLengthAfterMention")
}
