package editor

import (
	"testing"
)

// Choose the first action even in adversarial cases. A model's preference
// must never override the saved approval, phase or receipt scope.
func TestXLocalDeliveryScope(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXLocalDeliveryScope")
}

func TestXDeviceSourceLink(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXDeviceSourceLink")
}
