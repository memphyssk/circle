package editor

import (
	"testing"
)

func TestNewsletterRequest(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestNewsletterRequest")
}
