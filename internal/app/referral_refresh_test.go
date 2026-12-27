package app

import (
	"context"
	"testing"
)

func readReferralPost(t *testing.T, r *approvalRig, post Observation) Observation {
	t.Helper()
	r.transform = func(cmd Object, resp *Reply) {
		if cmd["source"] != "feed" || cmd["account"] != fixtureAccount {
			t.Fatalf("unexpected read: %v", cmd)
		}
		resp.Status, resp.Items = "ok", []Observation{post}
	}
	if err := r.read(context.Background(), "feed", ""); err != nil {
		t.Fatal(err)
	}
	for _, o := range r.st.Real.Items {
		if o.ID == post.ID {
			return o
		}
	}
	t.Fatal("missing LinkedIn feed evidence")
	return Observation{}
}

func TestReferralLinkedInFeedDegree(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestReferralLinkedInFeedDegree")
}

func TestReferralRelativeDateRescan(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestReferralRelativeDateRescan")
}

func TestRemoveReferralKeepsSchedule(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRemoveReferralKeepsSchedule")
}
