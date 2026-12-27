package app

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNoSecretView(t *testing.T) {
	r, _ := newApprovalRig(t, true)
	r.st.Settings.AIKey = "never-export-secret"
	r.st.Settings.Gmail.RefreshToken = "never-export-refresh"
	r.st.Settings.Gmail.ClientSecret = "never-export-client"
	v, err := r.Handle("state", Params{})
	if err != nil {
		t.Fatal(err)
	}
	b, e := json.Marshal(v)
	if e != nil || strings.Contains(string(b), "never-export") {
		t.Fatal("secret in public view")
	}
}
func TestPairWithLiveDefaultsReleasesOnlyApprovedVersion(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPairWithLiveDefaultsReleasesOnlyApprovedVersion")
}

func TestPairClearsScheduled(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPairClearsScheduled")
}
