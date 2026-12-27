package editor

import (
	"testing"
)

func TestPerspectivesRequest(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPerspectivesRequest")
}
func TestPerspectivesInvalid(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPerspectivesInvalid")
}

func TestPerspectiveShortHeadline(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPerspectiveShortHeadline")
}
