package app

import (
	"testing"
)

func TestRecoveryCheckUsesRealScheduler(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRecoveryCheckUsesRealScheduler")
}

func TestRecoveryCheckCannotExpandOvernightSchedule(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRecoveryCheckCannotExpandOvernightSchedule")
}

func TestRecoveryCheckRequiresPairedDeepReadsAndAuto(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRecoveryCheckRequiresPairedDeepReadsAndAuto")
}

func TestRecoveryCheckSecondPassNeedsStoredProgress(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRecoveryCheckSecondPassNeedsStoredProgress")
}
