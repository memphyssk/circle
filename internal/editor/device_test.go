package editor

import (
	"testing"
)

func TestDeviceMessageBoundaries(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDeviceMessageBoundaries")
}

func TestDeviceTimelineSelection(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDeviceTimelineSelection")
}

func TestDeviceLinkedInTimelineSelection(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDeviceLinkedInTimelineSelection")
}
