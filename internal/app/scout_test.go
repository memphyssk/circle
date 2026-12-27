package app

import (
	"testing"
)

func scoutRig(t *testing.T) *approvalRig {
	r, _ := newApprovalRig(t, false)
	r.st.Demo = demo(r.clock)
	return r
}
func scoutFind(t *testing.T, r *approvalRig, name string) scoutRow {
	t.Helper()
	for _, v := range r.scoutView().(scoutPage).Rows {
		if v.Name == name {
			return v
		}
	}
	t.Fatalf("missing %s", name)
	return scoutRow{}
}
func scoutRequest(v scoutRow, action string) Params {
	return Params{Scout: scoutParams{ID: v.ID, Rev: v.Rev, Action: action, Fingerprint: v.Fingerprint}}
}
func TestScoutRankingAndEvidence(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestScoutRankingAndEvidence")
}
func TestScoutWatchHoldAndStages(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestScoutWatchHoldAndStages")
}
func TestScoutDailyLimits(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestScoutDailyLimits")
}
func TestScoutXAndAmbiguousIdentity(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestScoutXAndAmbiguousIdentity")
}

func TestScoutSingleNetworkAndApprovalRecheck(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestScoutSingleNetworkAndApprovalRecheck")
}
