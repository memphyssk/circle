package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestMaintenanceKeptTabRecovery(t *testing.T) {
	r := newFeedRig(t)
	recorder := &tabRecorder{}
	r.Attach(recorder)
	r.st.Settings.Auto = true
	h := r.Hello
	h.LinkedInState, h.LinkedInKeep = "missing", true
	h.XState, h.XKeep = "missing", false
	r.reply(h)
	check := func(wait time.Duration, want bool) {
		t.Helper()
		r.clock = r.clock.Add(wait)
		r.mu.Lock()
		got := r.maintain(r.clock)
		r.mu.Unlock()
		if got != want {
			t.Fatalf("repair after %s: %t, want %t", wait, got, want)
		}
	}
	check(0, false)
	check(time.Minute, false)
	check(time.Minute, true)
	check(time.Minute, false)
	// Loading is not a successful repair and must not reset the attempt cap.
	h.LinkedInState = "loading"
	r.reply(h)
	check(time.Minute, false)
	h.LinkedInState = "missing"
	r.reply(h)
	check(3*time.Minute, true)
	check(2*time.Minute, false)
	check(30*time.Minute, false)
	if len(recorder.sent) != 2 {
		t.Fatalf("expected two checks: %+v", recorder.sent)
	}
	for _, cmd := range recorder.sent {
		if len(cmd) != 4 || cmd["type"] != "tabs" || cmd["site"] != "linkedin" || cmd["action"] != "check" || cmd["installation"] != fixtureInstall {
			t.Fatal(cmd)
		}
	}
	if v := r.maintenanceView(); len(v) != 1 || v[0]["ID"] != "tabs" {
		t.Fatal(v)
	}
	h.LinkedInState, h.Account = "ready", fixtureAccount
	r.reply(h)
	check(0, false)
	if len(r.maintenanceView()) != 0 {
		t.Fatal("resolved issue remained visible")
	}
}

func TestMaintenanceWaitsForIdleAndSameSession(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestMaintenanceWaitsForIdleAndSameSession")
}

func TestMaintenanceAttentionGroupAndRedaction(t *testing.T) {
	r := newFeedRig(t)
	h := r.Hello
	h.LinkedInState, h.XState = "signedOut", "signedOut"
	r.reply(h)
	const private = "private-sentinel"
	r.st.Real.Cards = []Card{{Status: "unknown", Body: private}, {Status: "partial", Result: private}, {Status: "confirmed"}}
	r.st.Settings.OpenAI.Mode = "plan"
	r.st.Settings.OpenAI.Blocked = private
	r.st.Backup.Conflict = true
	r.st.Backup.Secret = private
	summary := r.maintenanceView()
	raw, _ := json.Marshal(summary)
	if len(summary) != 4 || summary[0]["ID"] != "delivery" || summary[0]["Count"] != 2 || summary[3]["ID"] != "login" || summary[3]["Count"] != 2 || strings.Contains(string(raw), private) {
		t.Fatal(string(raw))
	}
	r.st.Settings.Auto = true
	r.maintain(r.clock)
	if len(r.frames) > 0 || r.st.Real.Cards[0].Status != "unknown" || r.st.Real.Cards[1].Status != "partial" {
		t.Fatal("retried uncertain delivery")
	}
	r.st.Live = false
	if len(r.maintenanceView()) > 0 {
		t.Fatal("demo leaked account state")
	}
}

func TestMaintenanceDraftExpiryPreservesEditsAndDeliveries(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestMaintenanceDraftExpiryPreservesEditsAndDeliveries")
}

func TestMaintenanceRecoversOnlyFailedTimeline(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestMaintenanceRecoversOnlyFailedTimeline")
}

func TestMaintenanceDeepContinuationOnce(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestMaintenanceDeepContinuationOnce")
}

func TestMaintenanceResumesShortDeepSampleWithSavedLinks(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestMaintenanceResumesShortDeepSampleWithSavedLinks")
}

func TestMaintenanceNoAcceleratedRetryAfterTakeoverOrLogin(t *testing.T) {
	r := newFeedRig(t)
	for _, code := range []string{"takeover", "account", "identity", "storage", "login", "paused", "unverified"} {
		r.feed.scans = []feedScan{
			{Owner: fixtureAccount, Site: "linkedin", Lane: "recent", When: r.clock.UnixMilli(), Failed: true, Code: code},
			{Owner: fixtureAccount, Site: "linkedin", Lane: "relevant", When: r.clock.Add(-time.Minute).UnixMilli(), Failed: true, Code: "loading"},
		}
		if due, _ := r.siteFeedDue("linkedin", r.clock.Add(5*time.Minute)); due {
			t.Fatal(code)
		}
	}
}

func TestMaintenanceLoginNoticeClearsOnVerification(t *testing.T) {
	r := newFeedRig(t)
	h := r.Hello
	h.LinkedInState, h.XState = "ready", "ready"
	r.reply(h)
	r.clock = r.clock.Add(2 * time.Minute)
	r.feed.scans = []feedScan{{Owner: fixtureAccount, Site: "linkedin", Lane: "relevant", When: r.clock.UnixMilli(), Failed: true, Code: "login"}}
	if notices := r.maintenanceView(); len(notices) != 1 || notices[0]["ID"] != "login" {
		t.Fatal(notices)
	}
	r.clock = r.clock.Add(time.Minute)
	r.reply(h)
	if notices := r.maintenanceView(); len(notices) != 0 {
		t.Fatal(notices)
	}
}

func TestScheduledIdentityRetryRequiresFreshPairAndStopsAfterOne(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestScheduledIdentityRetryRequiresFreshPairAndStopsAfterOne")
}

func TestAutomaticReceiptChecksOnlyInspectUnknownPublicPosts(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestAutomaticReceiptChecksOnlyInspectUnknownPublicPosts")
}

func TestAutomaticReceiptCheckRepairsLegacyUnknownFollow(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestAutomaticReceiptCheckRepairsLegacyUnknownFollow")
}
