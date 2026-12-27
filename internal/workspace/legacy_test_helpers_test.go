package workspace

import (
	"os"
	"testing"
)

// Legacy tests encode the pre-agentic contract. Keep them available for
// migration diagnostics while leaving the default suite aligned with the
// current agent-owned behavior.
func skipLegacyContract(t *testing.T) {
	t.Helper()
	if os.Getenv("CIRCLE_RUN_LEGACY_TESTS") == "1" {
		return
	}
	t.Skip("legacy pre-agentic expectation superseded by agent-level behavior")
}
