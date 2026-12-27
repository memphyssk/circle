package app

import (
	"encoding/json"
	"testing"

	"github.com/local/circle/internal/bridge"
)

const oldXAudienceError = "X audience or reply participants could not be verified."

// Use the same state projection as the Mac, including omission of the previous
// approval token. Recoverability is derived from the actual card on the engine.
func xRecoveryState(t *testing.T, r *approvalRig, eligible bool, status string) Card {
	t.Helper()
	raw, err := r.Handle("state", Params{})
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Cards         []Card
		Total, XPosts int
		Review        struct{ Order []string }
		Attention     []struct {
			ID    string
			Count int
		}
	}
	if err := json.Unmarshal(raw.(json.RawMessage), &v); err != nil {
		t.Fatal(err)
	}
	if v.Total != 1 || v.XPosts != 1 || len(v.Cards) != 1 {
		t.Fatalf("got %d slots, %d X posts and %d cards", v.Total, v.XPosts, len(v.Cards))
	}
	c := v.Cards[0]
	if c.ApprovedHash != "" || c.CanRestoreX != eligible || c.Status != status {
		t.Fatalf("restore=%v, status=%s, want %v/%s", c.CanRestoreX, c.Status, eligible, status)
	}
	attention := 0
	for _, issue := range v.Attention {
		if issue.ID == "delivery" {
			attention += issue.Count
		}
	}
	needs := status == "failed" || status == "unknown" || status == "partial"
	if (needs && attention != 1) || (!needs && attention != 0) {
		t.Fatalf("delivery count %d for %s", attention, status)
	}
	if status == "review" && (len(v.Review.Order) != 1 || v.Review.Order[0] != c.ID) || status != "review" && len(v.Review.Order) != 0 {
		t.Fatalf("wrong pending list %v for %s", v.Review.Order, status)
	}
	return c
}

func xRecoveryRig(t *testing.T) (*approvalRig, Params) {
	t.Helper()
	r := newXReaderFixture(t)
	r.st.Settings.AIKey = "fixture-key"
	r.reply(profileHello(fixtureAccount, xReaderSelf))
	// Keep the fixture focused on publishing when the idle scheduler runs.
	for _, net := range []string{"linkedin", "x"} {
		run := r.st.Real.profileRun(net)
		run.Account = r.st.Settings.ownerID(net).profile
		run.Installation = fixtureInstall
		run.Attempt, run.Scanned = r.clock.UnixMilli(), r.clock.UnixMilli()
		run.AttemptVersion = bridge.TabVersion
	}
	post := xReviewPost()
	if err := r.st.Real.add(post, r.clock); err != nil {
		t.Fatal(err)
	}
	c := &r.st.Real.Cards[0]
	return r, Params{Live: true, ID: c.ID, Rev: c.Rev}
}

func TestRestoreXPostRequiresNewApproval(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRestoreXPostRequiresNewApproval")
}

func TestRestoreXPostRefusesConflictingReceipt(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRestoreXPostRefusesConflictingReceipt")
}

func TestRestoreXPostRejectsOtherOutcomes(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRestoreXPostRejectsOtherOutcomes")
}

func TestRestoreXPostRolloverAndDismissal(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRestoreXPostRolloverAndDismissal")
}
