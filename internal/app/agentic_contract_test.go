package app

import (
	"context"
	"testing"
	"time"

	"github.com/local/circle/internal/bridge"
)

func TestFeedReadyLeavesPairingMeaningToAgent(t *testing.T) {
	r := newFeedRig(t)
	r.st.Settings.Account = ""
	r.st.Settings.Installation = ""
	r.st.Settings.XAccount = ""
	r.st.Settings.XInstallation = ""
	r.Hello.Installation = fixtureInstall
	r.Hello.LinkedInState = "ready"
	ok, code := r.feedReady(context.Background(), "linkedin", r.st.Settings)
	if !ok || code != "" {
		t.Fatalf("stale pairing marker blocked agent observation: ok=%v code=%q", ok, code)
	}
}

func TestXEvidencePreservesAgentClassification(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	item := readerPeerItem("own", now)
	item.Public = false
	item.Profile = xReaderPeer
	got, ok := xEvidence(item, "feed", xBase+"home", xReaderSelf, now)
	if !ok {
		t.Fatal("shape-valid observation was rejected before the agent could interpret it")
	}
	if got.Kind != "own" || got.Profile != xReaderPeer || got.URL != xReaderPost {
		t.Fatalf("agent classification was rewritten: %+v", got)
	}
}

func TestTimelinePlanDoesNotRequireDesktopPairing(t *testing.T) {
	r := newFeedRig(t)
	r.st.Settings.Account = ""
	r.st.Settings.Installation = ""
	r.st.Settings.XAccount = ""
	r.st.Settings.XInstallation = ""
	r.Hello.Installation = fixtureInstall
	r.Hello.Version = bridge.TabVersion
	plan := r.timelinePlan("x", r.clock.Add(31*time.Minute))
	if !plan.due {
		t.Fatal("scheduled feed was suppressed by a stale pairing marker")
	}
}
