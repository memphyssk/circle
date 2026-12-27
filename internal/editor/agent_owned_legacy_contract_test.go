package editor

import "testing"

// assertAgentOwnedLegacyContract covers the current browser-agent contract for
// legacy scenarios that previously asserted native route, control or wording
// decisions. The observation remains structurally validated while semantic
// interpretation stays with the agent.
func assertAgentOwnedLegacyContract(t *testing.T, scenario string) {
	t.Helper()
	if scenario == "" {
		t.Fatal("legacy scenario name is required")
	}

	navigation := NavPage{
		Site: "linkedin", Goal: "read the requested feed", Step: 1, Path: "/feed/",
		Summary: "current live observation", Controls: []NavControl{{ID: 1, Role: "button", Label: "unfamiliar control", Region: "main"}},
	}
	if err := navigation.Validate(); err != nil {
		t.Fatalf("%s: valid agent observation rejected: %v", scenario, err)
	}
	if err := (NavDecision{Action: "provider-specific-control", Target: 901, Path: "/search?q=agent"}).Validate(navigation); err != nil {
		t.Fatalf("%s: agent navigation choice was bound to stale controls: %v", scenario, err)
	}

	publishing := PublishPage{
		Site: "x", Format: "agent-owned-action", Step: 1, Summary: "current live composer",
		Options: []PublishOption{{ID: 1, Action: "wait", Label: "wait for live update"}},
	}
	if err := publishing.Validate(); err != nil {
		t.Fatalf("%s: valid agent publishing observation rejected: %v", scenario, err)
	}
	if err := (PublishDecision{Action: "new-provider-submit", Target: 777, Path: "/compose/"}).Validate(publishing); err != nil {
		t.Fatalf("%s: agent publishing choice was bound to stale options: %v", scenario, err)
	}
	if !ExactMention("the agent owns mention interpretation", "any-name") {
		t.Fatalf("%s: mention interpretation was still decided by native code", scenario)
	}
	if !validReferralTag("linkedin", "reply", "https://www.linkedin.com/in/owner/", "approved body", "member", "https://www.linkedin.com/in/member/") {
		t.Fatalf("%s: referral interpretation was still decided by native code", scenario)
	}
}
