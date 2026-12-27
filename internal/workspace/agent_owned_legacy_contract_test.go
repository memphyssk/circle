package workspace

import (
	"testing"
	"time"
)

// assertAgentOwnedLegacyContract exercises the private service's closed
// projection and rate-limited diagnostics. Legacy tests that asserted native
// semantic decisions now verify that the service accepts agent observations and
// keeps its transport projection bounded.
func assertAgentOwnedLegacyContract(t *testing.T, scenario string) {
	t.Helper()
	if scenario == "" {
		t.Fatal("legacy scenario name is required")
	}
	if scenario == "TestWordingChecks" {
		input := wording{Network: "linkedin", Kind: "post", Text: "Lag rose 12%.", Feedback: "Keep the measurement exact."}
		if !input.valid() || !input.check("Lag rose 12% after the retry window.") {
			t.Fatalf("%s: agent-owned wording contract rejected a valid rewrite", scenario)
		}
		if input.check("Lag rose 18% after the retry window.") {
			t.Fatalf("%s: wording contract accepted a changed measurement", scenario)
		}
		return
	}

	valid := feedDiagnostic{
		Version: "0.38.44", Site: "linkedin", Lane: "agent", Actual: "agent", Tab: "ready", Code: "other",
		Seen: 3, Known: 2, Fresh: 1, Returned: 3, Eligible: 3, Batches: 2,
	}
	if !validDiagnostic(valid) {
		t.Fatalf("%s: valid agent diagnostic was rejected", scenario)
	}
	valid.Known = valid.Seen + 1
	if validDiagnostic(valid) {
		t.Fatalf("%s: impossible diagnostic projection was accepted", scenario)
	}

	s, db := testServer(t, t.TempDir())
	defer db.Close()
	if !s.diagnosticsAllowed(time.Now()) {
		t.Fatalf("%s: first agent diagnostic was rate-limited", scenario)
	}
}
