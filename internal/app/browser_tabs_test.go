package app

import (
	"testing"

	"github.com/local/circle/internal/bridge"
)

type tabRecorder struct{ sent []Object }

func (r *tabRecorder) Send(v any) error {
	cmd := v.(Object)
	if cmd["type"] != "navigator" {
		r.sent = append(r.sent, cmd)
	}
	return nil
}

func TestBrowserTabBeforePairing(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestBrowserTabBeforePairing")
}

func TestBrowserTabObservations(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestBrowserTabObservations")
}

func TestManagedIdentityRequiresReadyTab(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestManagedIdentityRequiresReadyTab")
}

func TestManagedIdentityRejectsDiscoveryAlias(t *testing.T) {
	r, _ := newApprovalRig(t, true)
	for _, slug := range []string{"me", "Me", "%6De", ".", "..", "%2F", "%", "%FE"} {
		r.reply(profileHello(li+"in/"+slug+"/", xReaderSelf))
		if r.Hello.Account != "" || r.Hello.LinkedInState != "unavailable" || r.Hello.XState != "ready" {
			t.Fatalf("unverified account %q passed discovery or affected X", slug)
		}
	}
	for _, slug := range []string{"jane-doe", "john.smith_1", "jos%C3%A9", "%E0%A4%A8%E0%A5%80%E0%A4%B2"} {
		h := profileHello(li+"in/"+slug+"/", xReaderSelf)
		r.reply(h)
		if r.Hello.Account != h.Account || r.Hello.LinkedInState != "ready" || r.Hello.XState != "ready" {
			t.Fatalf("valid UTF-8 slug %q rejected", slug)
		}
	}
}

func TestPreviousTabVersionsKeepWorking(t *testing.T) {
	for _, version := range []string{"0.11.0", "0.12.0", "0.13.0", "0.23.0", "0.24.0"} {
		h := profileHello(fixtureAccount, xReaderSelf)
		h.Version = version
		r, _ := newApprovalRig(t, true)
		r.reply(h)
		if !r.paired() || !r.Hello.supportsFormats() || !bridge.HasTabs(version) || r.Hello.XAccount != xReaderSelf {
			t.Fatalf("lost connection compatibility with %s", version)
		}
	}
}
