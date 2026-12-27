package app

import (
	"testing"
)

// Exercise both real dispatch routes with a synthetic Chrome sender. As with
// the native packet tests, the fixture never opens a browser or contacts a
// provider. Every case includes a separate, verified author source reply.
func TestFormatImageTransport(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFormatImageTransport")
}
