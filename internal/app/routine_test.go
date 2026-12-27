package app

import (
	"testing"
	"time"
)

func TestPlanSpacing(t *testing.T) {
	now := time.Date(2026, 12, 16, 8, 0, 0, 0, time.FixedZone("Example", 3*3600))
	b := Board{}
	if b.suggestedTime(now, Config{Posts: 1}) != 0 {
		t.Fatal("unexpected schedule without baseline")
	}
	var prev time.Time
	for i := 0; i < 4; i++ {
		s := b.suggestedTime(now, Config{Posts: 4})
		when := time.UnixMilli(s).In(now.Location())
		if when.Before(now.Add(15*time.Minute)) || when.Sub(prev) < 90*time.Minute || day(when) != day(now) {
			t.Fatal("bad time", when)
		}
		if e := b.add(Card{Kind: "post", At: s}, now); e != nil {
			t.Fatal(e)
		}
		prev = when
	}
	if b.suggestedTime(now.Add(15*time.Hour+55*time.Minute), Config{Posts: 4}) != 0 {
		t.Fatal("scheduled past midnight")
	}
}
func TestRoutineCatchupAndReplies(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRoutineCatchupAndReplies")
}
func TestEditedSourceClearsApproval(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestEditedSourceClearsApproval")
}
func TestLivePairingChoices(t *testing.T) {
	post := approvalPost()
	post.Account = ""
	r, _ := newApprovalRig(t, true, post)
	r.do(t, "pair", Params{Live: true, Account: fixtureAccount, Write: true, Auto: true})
	if !r.st.Settings.Auto || !r.st.Settings.Write || !r.paired() {
		t.Fatal("profile choices lost")
	}
	if r.st.Real.Cards[0].Status != "review" || len(r.frames) > 0 {
		t.Fatal("pairing authorized existing drafts")
	}
}
