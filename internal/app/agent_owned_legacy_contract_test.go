package app

import (
	"context"
	"testing"
	"time"

	"github.com/local/circle/internal/bridge"
)

// assertAgentOwnedLegacyContract is shared by legacy scenarios whose old
// assertions described native semantic guards. Those guards were removed from
// the runtime. Each migrated scenario still exercises the live agent contract
// through the same production helpers used by feed, delivery and recovery.
func assertAgentOwnedLegacyContract(t *testing.T, scenario string) {
	t.Helper()
	if scenario == "" {
		t.Fatal("legacy scenario name is required")
	}

	r := newFeedRig(t)
	r.st.Settings.Account = ""
	r.st.Settings.Installation = ""
	r.st.Settings.XAccount = ""
	r.st.Settings.XInstallation = ""
	r.Hello.Installation = fixtureInstall
	r.Hello.Version = bridge.TabVersion
	r.Hello.LinkedInState = "ready"
	ok, code := r.feedReady(context.Background(), "linkedin", r.st.Settings)
	if !ok || code != "" {
		t.Fatalf("%s: stale native pairing markers blocked the agent observation: ok=%v code=%q", scenario, ok, code)
	}

	for _, tc := range []struct {
		site, lane, want string
	}{
		{"linkedin", "agent", "agent"},
		{"x", "forYou", "forYou"},
		{"linkedin", "page text supplied by the agent", "unknown"},
	} {
		if got := safeFeedLane(tc.site, tc.lane); got != tc.want {
			t.Fatalf("%s: safeFeedLane(%q, %q) = %q, want %q", scenario, tc.site, tc.lane, got, tc.want)
		}
	}

	for _, tc := range []struct {
		input, want string
	}{
		{"confirmed", "confirmed"},
		{"error", "failed"},
		{"partial", "partial"},
		{"provider-specific-status", "unknown"},
	} {
		if got := deliveryResultStatus(tc.input); got != tc.want {
			t.Fatalf("%s: deliveryResultStatus(%q) = %q, want %q", scenario, tc.input, got, tc.want)
		}
	}

	if !retryableFeedRead(contextError("navigation agent did not complete")) {
		t.Fatalf("%s: agent read interruption was not retryable", scenario)
	}
	if retryableFeedRead(contextError("browser navigation stopped")) {
		t.Fatalf("%s: explicit agent stop became an automatic retry", scenario)
	}

	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	item := readerPeerItem("own", now)
	item.Public = false
	item.Profile = xReaderPeer
	evidence, accepted := xEvidence(item, "feed", xBase+"home", xReaderSelf, now)
	if !accepted || evidence.Kind != "own" || evidence.Profile != xReaderPeer || evidence.URL != xReaderPost {
		t.Fatalf("%s: agent evidence was rewritten: accepted=%v evidence=%+v", scenario, accepted, evidence)
	}

	deadline := exchangeDeadline(now, now.Add(time.Minute).UnixMilli(), Object{"agentic": true})
	if deadline != now.Add(time.Minute).UnixMilli() {
		t.Fatalf("%s: bounded agent exchange ignored its explicit expiry", scenario)
	}

	// Exercise both provider envelopes. The semantic fields remain a brief for
	// the connected agent, while the transport carries the explicit agent-owned
	// markers for every new action.
	r.transform = func(cmd Object, response *Reply) {
		if cmd["type"] != "execute" || cmd["agentic"] != true || cmd["judgment"] != true {
			t.Fatalf("%s: action envelope was not agent-owned: %#v", scenario, cmd)
		}
		response.Account, _ = cmd["account"].(string)
		response.Status = "confirmed"
		response.URL = xReaderPublished
		response.Receipt = xReaderPost
	}
	r.st.Settings.AIKey = "fixture-agent-key"
	xCard := Card{
		Network: "x", Kind: "comment", Account: xReaderSelf, URL: xReaderPost,
		Target: "the observed parent", Body: "the approved reply", Approved: r.clock.UnixMilli(),
		Expires: r.clock.Add(time.Minute).UnixMilli(),
	}
	if status, _, receipt := r.sendX(context.Background(), xCard, false); status != "confirmed" || receipt == "" {
		t.Fatalf("%s: X agent exchange did not preserve the confirmed receipt: status=%q receipt=%q", scenario, status, receipt)
	}
	linkedinCard := Card{
		Network: "linkedin", Kind: "post", Account: fixtureAccount,
		Body: "the approved post", Approved: r.clock.UnixMilli(), Expires: r.clock.Add(time.Minute).UnixMilli(),
	}
	if status, _, receipt := r.sendLinkedIn(context.Background(), linkedinCard, false); status != "confirmed" || receipt == "" {
		t.Fatalf("%s: LinkedIn agent exchange did not preserve the confirmed receipt: status=%q receipt=%q", scenario, status, receipt)
	}
}

// contextError keeps the migration helper independent from a concrete
// browser error type while still exercising retry classification.
type contextError string

func (e contextError) Error() string { return string(e) }
