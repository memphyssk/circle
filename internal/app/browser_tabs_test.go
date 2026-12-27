package app

import (
	"encoding/json"
	"testing"
	"time"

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
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, true)
	r.st.Settings = Config{}
	recorder := &tabRecorder{}
	r.Attach(recorder)
	p := Params{Live: true, Site: "linkedin", Action: "open", URL: "https://another.invalid/", Text: "untrusted"}
	r.reject(t, "browserTab", p) // legacy bridge
	r.Disconnected()
	r.reject(t, "browserTab", p)
	r.Incoming(json.RawMessage(`{"type":"hello","version":"0.13.0","installation":"test-installed","account":"","xAccount":"https://x.com/fixture","linkedInState":"missing","linkedInKeep":true,"xState":"ready","xKeep":false}`))
	v := r.view()["Config"].(Object)
	if v["XObserved"] != "https://x.com/fixture" || v["LinkedInState"] != "missing" || v["LinkedInKeep"] != true || v["XKeep"] != false || v["LastProbe"] != r.clock.Unix() || v["Bridge"] != true || v["Connected"] != false || v["XConnected"] != false {
		t.Fatal(v)
	}
	session := v["BridgeSession"]
	r.do(t, "browserTab", p)
	p.Site = "x"
	p.Action = "check"
	r.do(t, "browserTab", p)
	p.Action = "keep"
	p.Enabled = false
	r.do(t, "browserTab", p)
	if len(recorder.sent) != 3 || !r.expectProbe {
		t.Fatal(recorder.sent)
	}
	for i, cmd := range recorder.sent {
		if cmd["type"] != "tabs" || cmd["installation"] != "test-installed" || cmd["url"] != nil || cmd["text"] != nil || cmd["id"] != nil || cmd["account"] != nil || cmd["action"] != []string{"open", "check", "keep"}[i] {
			t.Fatal(cmd)
		}
	}
	if recorder.sent[2]["enabled"] != false || recorder.sent[0]["site"] != "linkedin" || recorder.sent[1]["site"] != "x" {
		t.Fatal(recorder.sent)
	}
	r.clock = r.clock.Add(time.Minute)
	r.reply(r.Hello)
	if r.expectProbe || r.lastProbe != r.clock.Unix() || session != r.bridgeSession {
		t.Fatal("check was not acknowledged")
	}
	r.active = "busy"
	r.reject(t, "browserTab", p)
	r.active = ""
	p.Site = "gmail"
	r.reject(t, "browserTab", p)
	p.Site = "x"
	p.Action = "execute"
	r.reject(t, "browserTab", p)
	if len(recorder.sent) != 3 {
		t.Fatal(recorder.sent)
	}
	h := r.Hello
	r.Disconnected()
	v = r.view()["Config"].(Object)
	if v["LastProbe"] != int64(0) || v["Bridge"] != false || v["XState"] != "" || v["XObserved"] != "" {
		t.Fatal(v)
	}
	r.reply(h)
	if session == r.bridgeSession {
		t.Fatal("reused session")
	}
	demo, _ := newApprovalRig(t, false)
	demo.Attach(recorder)
	demo.reply(h)
	demo.reject(t, "browserTab", Params{Site: "linkedin", Action: "open"})
	if demo.view()["Config"] != nil || len(recorder.sent) != 3 {
		t.Fatal("demo controls changed Chrome")
	}
}

func TestBrowserTabObservations(t *testing.T) {
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, true)
	h := r.Hello
	h.Version = bridge.TabVersion
	h.LinkedInState = "ready"
	h.XState = "signedOut"
	h.LinkedInKeep = true
	r.reply(h)
	if !r.Hello.supportsFormats() || !r.paired() || r.Hello.XAccount != "" {
		t.Fatal("ready profile lost")
	}
	updates := 0
	r.emit = func(event string, _ any) {
		if event == "changed" {
			updates++
		}
	}
	r.reply(h)
	if updates != 0 {
		t.Fatal("unchanged status redrew workspace")
	}
	h.LinkedInKeep = false
	r.reply(h)
	if updates != 1 {
		t.Fatal("toggle did not redraw")
	}
	for _, state := range []string{"loading", "sleeping", "missing", "signedOut", "unavailable", "unidentified", "conflict", "bogus"} {
		h.LinkedInState = state
		r.reply(h)
		if r.paired() || r.Hello.Account != "" || r.Hello.LinkedInState == "bogus" {
			t.Fatal(state)
		}
	}
	h.LinkedInState = "ready"
	h.Account = "https://invalid.example/"
	r.reply(h)
	if r.paired() || r.Hello.LinkedInState != "unavailable" {
		t.Fatal("invalid identity reported ready")
	}
}

func TestManagedIdentityRequiresReadyTab(t *testing.T) {
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, true)
	r.st.Settings.XAccount, r.st.Settings.XInstallation, r.st.Settings.XWrite = xReaderSelf, fixtureInstall, true
	linkedin := Object{"type": "execute", "account": fixtureAccount, "url": li + "feed/"}
	x := Object{"type": "execute", "account": xReaderSelf, "url": xBase + "home"}
	for _, state := range []string{"", "discovering", "missing", "noAccess", "noScript", "loading", "unidentified", "sleeping", "conflict", "signedOut", "unavailable"} {
		h := profileHello(fixtureAccount, xReaderSelf)
		h.LinkedInState, h.XState = state, state
		r.reply(h)
		if r.Hello.LinkedInState != state || r.Hello.XState != state || r.Hello.Account != "" || r.Hello.XAccount != "" {
			t.Fatalf("status %q must be preserved without an acting identity: %+v", state, r.Hello)
		}
		if r.browserInstallation(linkedin) != "" || r.browserInstallation(x) != "" {
			t.Fatalf("state %q enabled a write", state)
		}
		h.XState = "ready"
		r.reply(h)
		if r.browserInstallation(linkedin) != "" || r.browserInstallation(x) != fixtureInstall {
			t.Fatalf("LinkedIn %q interfered with a verified X account", state)
		}
		h.LinkedInState, h.XState = "ready", state
		r.reply(h)
		if r.browserInstallation(linkedin) != fixtureInstall || r.browserInstallation(x) != "" {
			t.Fatalf("X %q interfered with a verified LinkedIn account", state)
		}
	}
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
