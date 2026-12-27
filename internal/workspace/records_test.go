package workspace

import (
	"testing"
)

// Exercise the hosted path for file imports and a meeting follow-up.
// The temporary workspace has no browser, provider account or scheduler.
func TestHostedSourcesCalendarAndReview(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestHostedSourcesCalendarAndReview")
}
