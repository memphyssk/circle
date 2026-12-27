package editor

import (
	"net/http"
	"testing"
)

func clearJoke() (*http.Response, error) {
	return response(200, ideaEnvelope(`{"Reading":"They automated approval and now someone approves the machine.","Problem":"clear"}`))
}

func TestViewerGetsOnlyActionsAndTriggersBoundedRewrite(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestViewerGetsOnlyActionsAndTriggersBoundedRewrite")
}

func TestUnclearFilmKeepsPublicCopy(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestUnclearFilmKeepsPublicCopy")
}
