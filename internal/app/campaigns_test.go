package app

import (
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func campaignSetup(t *testing.T) (*approvalRig, campaignInput, editor.Campaign) {
	t.Helper()
	r, _ := ideaSetup(t)
	b := &r.st.Real
	b.Mission.begin()
	b.Mission.Tracks["business"] = missionTrack{Priority: 20}
	b.News = []editor.Story{{Title: "Flat pricing for bursty workloads", URL: "https://example.org/cloud", Source: "Hacker News", Published: r.clock.Add(-time.Hour)}}
	in := b.campaignInput(r.st.Settings, r.clock)
	if len(in.brief.Signals) != 2 || in.brief.Objective != "business" || in.brief.Network != "LinkedIn" || in.brief.Signals[0].Context != "A connection" {
		t.Fatalf("bad public evidence %+v", in.brief)
	}
	d := editor.Campaign{Primary: 0, Secondary: 1, Title: "A cloud bill swap", Why: "Both sources point to the same billing dilemma.", Body: "When would a higher but predictable cloud bill be worth it? Share one example.", Caption: "The invoice has entered the chat.", FollowUp: "If two teams respond, compare the tradeoffs.", Measure: "Two examples in a week."}
	return r, in, d
}

func TestCampaignApprovalAndEvidence(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCampaignApprovalAndEvidence")
}

func TestCampaignStaleInputsAndAccount(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCampaignStaleInputsAndAccount")
}

func TestCampaignXAndDailyBudget(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCampaignXAndDailyBudget")
}

func TestCampaignLearningAfterRollover(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCampaignLearningAfterRollover")
}

func TestCampaignChannelsAndRedditAge(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCampaignChannelsAndRedditAge")
}
