package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/local/circle/internal/bridge"
)

// All requests end at this local transport. Even an unexpected URL cannot
// reach a provider. No real Chrome profile or network credentials are used.
type profileTransport struct {
	inputs    []string
	failFirst bool
}

const profileSummary = "Your writing describes how engineers can test early product ideas."
const profilePostX = "I start each product test with a working prototype and one question."

func (f *profileTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	var body struct {
		Input string
		Text  struct {
			Format struct {
				Name   string
				Schema struct{ Properties map[string]json.RawMessage }
			}
		}
	}
	if req.URL.String() != "https://api.openai.com/v1/responses" || req.Method != "POST" || json.NewDecoder(req.Body).Decode(&body) != nil || body.Input == "" || body.Text.Format.Name != "author_profile" {
		return nil, errors.New("unexpected profile request")
	}
	f.inputs = append(f.inputs, body.Input)
	reading := Object{"Summary": profileSummary,
		"Voice":    "Your tone is direct and the sentences are short.",
		"Topics":   "You discuss testing and inclusive product design.",
		"Audience": "The examples may be useful to product designers.",
	}
	if _, ok := body.Text.Format.Schema.Properties["Insights"]; ok {
		reading["Insights"] = []any{}
	}
	data, _ := json.Marshal(reading)
	if f.failFirst && len(f.inputs) == 1 {
		data = []byte(`{"Summary": "incomplete"}`)
	}
	envelope, _ := json.Marshal(Object{"status": "completed", "output": []Object{{"type": "message", "content": []Object{{"type": "output_text", "text": string(data)}}}}})
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(envelope)))}, nil
}

func profileRig(t *testing.T, writer bool) (*approvalRig, *profileTransport) {
	t.Helper()
	prev := http.DefaultTransport
	fake := new(profileTransport)
	http.DefaultTransport = fake
	t.Cleanup(func() { http.DefaultTransport = prev })
	r, p := newApprovalRig(t, true)
	r.do(t, "unlink", p)
	r.transform = ownerFixtureRead
	if writer {
		r.st.Settings.AIKey = "fixture-key"
	}
	return r, fake
}

func profileHello(account, x string) Reply {
	state := func(observed string) string {
		if observed != "" {
			return "ready"
		}
		return "missing"
	}
	return Reply{Type: "hello", Version: bridge.TabVersion, Installation: fixtureInstall, Account: account, XAccount: x,
		TabStatus: TabStatus{LinkedInState: state(account), XState: state(x)}}
}

// Check the same JSON returned to the desktop, including the case where
// the account is paired but Chrome cannot currently see its page.
type profileSnapshot struct {
	Config struct {
		Account, XAccount     string
		Connected, XConnected bool
	}
	Interview struct {
		Stage, Network, Detail string
		Busy                   bool
		PostCount, XPostCount  int
		DeepAt                 int64
		Reading                struct{ Summary, Voice, Topics, Audience string }
		XReading               struct{ Summary string }
	}
}

func profileState(t *testing.T, r *approvalRig) profileSnapshot {
	t.Helper()
	data, err := r.Handle("state", Params{})
	if err != nil {
		t.Fatal(err)
	}
	var out profileSnapshot
	if err := json.Unmarshal(data.(json.RawMessage), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestProfilePipelinePairAndDelayedWriter(t *testing.T) {
	r, f := profileRig(t, false)
	var stages []string
	r.transform = func(cmd Object, resp *Reply) {
		r.mu.Lock()
		state := r.ownerInterviewState()
		r.mu.Unlock()
		if state.Busy {
			stages = append(stages, state.Stage)
		}
		ownerFixtureRead(cmd, resp)
	}
	r.reply(profileHello(fixtureAccount, ""))
	r.do(t, "pair", Params{Live: true, Account: fixtureAccount})
	r.settled(t, 2)
	if strings.Join(stages, ",") != "readingProfile,readingPosts" {
		t.Fatalf("missing capture phases, got %v", stages)
	}
	for i, src := range []string{"owner", "own"} {
		cmd := r.frames[i].Object
		if cmd["type"] != "read" || cmd["source"] != src || cmd["account"] != fixtureAccount || cmd["installation"] != fixtureInstall || cmd["since"] != int64(0) || (src == "own" && cmd["limit"] != 500) {
			t.Fatalf("unexpected profile scan command %+v", cmd)
		}
	}
	state := profileState(t, r)
	v := state.Interview
	if v.Busy || !state.Config.Connected || v.Network != "linkedin" || v.Stage != "needsAI" || v.PostCount != 1 || v.DeepAt != 0 || v.Reading.Summary != "" || len(f.inputs) != 0 {
		t.Fatalf("profile must wait for a writer on captured evidence, got %+v", state)
	}
	r.st.Settings.AIKey = "fixture-key"
	r.Tick()
	r.settled(t, 2)
	v = profileState(t, r).Interview
	if v.Stage != "complete" || v.DeepAt == 0 || v.Reading.Summary != profileSummary || v.Reading.Voice == "" || v.Reading.Topics == "" || v.Reading.Audience == "" || len(f.inputs) != 1 {
		t.Fatalf("did not automatically finish the profile after connecting a writer, got %+v", v)
	}
}

func TestProfilePipelineRestoredPairAndReconnect(t *testing.T) {
	skipLegacyContract(t)
	r, f := profileRig(t, true)
	// A user returning after an upgrade should get a fresh scan, even if a
	// disabled daily schedule prevented the older build from starting one.
	r.st.Settings.Account, r.st.Settings.Installation = fixtureAccount, fixtureInstall
	r.st.Real.XSamples = "PRIVATE_OTHER_NETWORK"
	r.reply(profileHello("", ""))
	r.Tick()
	r.settled(t, 0)
	state := profileState(t, r)
	if state.Config.Account != fixtureAccount || state.Config.Connected || len(f.inputs) != 0 {
		t.Fatalf("missing tab lost saved identity or started analysis, got %+v", state)
	}
	r.reply(profileHello(fixtureAccount, ""))
	r.Tick()
	r.settled(t, 2)
	v := profileState(t, r).Interview
	if v.Stage != "complete" || v.Network != "linkedin" || v.Reading.Summary != profileSummary || len(f.inputs) != 1 || !strings.Contains(f.inputs[0], "inclusive design") || !strings.Contains(f.inputs[0], fixtureOwnCapture().Text) || strings.Contains(f.inputs[0], "PRIVATE_OTHER_NETWORK") {
		t.Fatalf("failed to build a profile from this owner's evidence, got %+v", v)
	}
	r.Disconnected()
	state = profileState(t, r)
	if state.Config.Connected || state.Config.Account != fixtureAccount || state.Interview.Reading.Summary != profileSummary {
		t.Fatalf("temporary disconnect lost the profile %+v", state)
	}
	r.reply(profileHello(fixtureAccount, ""))
	r.Tick()
	r.settled(t, 2)
	if len(f.inputs) != 1 {
		t.Fatal("reconnect reanalyzed unchanged evidence")
	}
}

func TestProfilePipelineRetryWithoutAnotherCapture(t *testing.T) {
	r, f := profileRig(t, true)
	f.failFirst = true
	r.reply(profileHello(fixtureAccount, ""))
	r.do(t, "pair", Params{Live: true, Account: fixtureAccount})
	r.settled(t, 2)
	v := profileState(t, r).Interview
	if v.Stage != "error" || v.Detail == "" || v.DeepAt != 0 || v.Reading.Summary != "" || v.PostCount != 1 || len(f.inputs) != 1 {
		t.Fatalf("failed write should retain evidence and show a useful error, got %+v", v)
	}
	r.do(t, "analyzeOwner", Params{Live: true})
	r.settled(t, 2)
	v = profileState(t, r).Interview
	if v.Stage != "complete" || v.Reading.Summary != profileSummary || len(f.inputs) != 2 {
		t.Fatalf("writer retry failed %+v", v)
	}
}

func TestProfilePipelineAccountSwitchStopsBeforePosts(t *testing.T) {
	skipLegacyContract(t)
	r, f := profileRig(t, true)
	r.transform = func(cmd Object, resp *Reply) {
		ownerFixtureRead(cmd, resp)
		r.reply(profileHello(li+"in/another-user/", ""))
	}
	r.reply(profileHello(fixtureAccount, ""))
	r.do(t, "pair", Params{Live: true, Account: fixtureAccount})
	b := r.settled(t, 1)
	state := profileState(t, r)
	if state.Config.Account != fixtureAccount || state.Config.Connected || b.Interview.Text != "" || state.Interview.DeepAt != 0 || len(f.inputs) != 0 {
		t.Fatalf("account switch must invalidate the scan before processing, got %+v", state)
	}
}

func profileReadX(cmd Object, resp *Reply) {
	resp.Account, resp.Status = xReaderSelf, "ok"
	resp.Items = []Observation{{Kind: "own", Author: "Alex", Profile: xReaderSelf, URL: xReaderPublished, ID: xReaderPublished, Text: profilePostX, Public: true}}
}
func TestProfilePipelineXOnly(t *testing.T) {
	skipLegacyContract(t)
	r, f := profileRig(t, true)
	r.transform = profileReadX
	r.reply(profileHello("", xReaderSelf))
	r.do(t, "pairX", Params{Live: true, Account: xReaderSelf})
	r.Tick()
	r.settled(t, 1)
	cmd := r.frames[0].Object
	if cmd["type"] != "read" || cmd["source"] != "own" || cmd["url"] != xReaderSelf || cmd["since"] != int64(0) || cmd["limit"] != 500 || cmd["account"] != xReaderSelf || cmd["installation"] != fixtureInstall {
		t.Fatalf("unexpected X scan command %+v", cmd)
	}
	state := profileState(t, r)
	v := state.Interview
	if state.Config.Connected || !state.Config.XConnected || v.Network != "x" || v.XPostCount != 1 || v.PostCount != 0 || v.Stage != "complete" || v.Reading.Summary != profileSummary || len(f.inputs) != 1 || !strings.Contains(f.inputs[0], profilePostX) {
		t.Fatalf("X-only setup should work independently of LinkedIn, got %+v", state)
	}
	r.do(t, "unlinkX", Params{Live: true})
	if v := profileState(t, r).Interview; v.DeepAt != 0 || v.Reading.Summary != "" || v.XPostCount != 0 {
		t.Fatalf("X profile survived unlink %+v", v)
	}
}

// A short history larger than the previous 12/24-sample limits fits in one
// writer request. Every verified original is present, and neither a repost
// nor another author's writing can be added to the profile.
func TestProfilePipelineWholeHistory(t *testing.T) {
	skipLegacyContract(t)
	r, f := profileRig(t, true)
	const total = 36
	r.transform = func(cmd Object, resp *Reply) {
		ownerFixtureRead(cmd, resp)
		if cmd["source"] != "own" {
			return
		}
		resp.Items = nil
		for i := 0; i < total+2; i++ {
			post := fixtureOwnCapture()
			post.URL = fmt.Sprintf("%sfeed/update/urn:li:activity:%d/", li, 1234567000+i)
			post.ID = post.URL
			post.Text = fmt.Sprintf("I tested an accessible prototype with participant number %03d today.", i)
			switch i {
			case total:
				post.Profile = li + "in/another-user/"
			case total + 1:
				post.Kind = "reshare"
			}
			resp.Items = append(resp.Items, post)
		}
	}
	r.reply(profileHello(fixtureAccount, ""))
	r.do(t, "pair", Params{Live: true, Account: fixtureAccount})
	r.settled(t, 2)
	v := profileState(t, r).Interview
	if v.PostCount != total || len(f.inputs) != 1 || v.Stage != "complete" {
		t.Fatalf("incomplete coverage %+v", v)
	}
	for i := 0; i < total+2; i++ {
		token := fmt.Sprintf("participant number %03d", i)
		if strings.Contains(f.inputs[0], token) != (i < total) {
			t.Fatalf("wrong inclusion of %s", token)
		}
	}
}

func TestProfilePipelineIncompletePage(t *testing.T) {
	r, f := profileRig(t, true)
	r.transform = func(cmd Object, resp *Reply) {
		ownerFixtureRead(cmd, resp)
		if cmd["source"] == "owner" {
			resp.Items = nil
			resp.Reason = "No verified profile sections."
		}
	}
	r.reply(profileHello(fixtureAccount, ""))
	r.do(t, "pair", Params{Live: true, Account: fixtureAccount})
	r.settled(t, 2)
	v := profileState(t, r).Interview
	if v.PostCount != 1 || len(f.inputs) != 1 || v.DeepAt == 0 || v.Reading.Summary != profileSummary || v.Stage != "partial" {
		t.Fatalf("authored posts should support a provisional profile without a verified headline %+v", v)
	}
}

// An empty LinkedIn page must not turn a working X profile into a
// disconnected account, or silently reuse its writing for LinkedIn.
func TestProfilePipelineTwoAccountsAndRetry(t *testing.T) {
	skipLegacyContract(t)
	r, f := profileRig(t, true)
	r.transform = profileReadX
	r.reply(profileHello("", xReaderSelf))
	r.do(t, "pairX", Params{Live: true, Account: xReaderSelf})
	r.settled(t, 1)
	r.reply(profileHello(fixtureAccount, xReaderSelf))
	r.transform = func(cmd Object, resp *Reply) { resp.Status = "ok" }
	r.do(t, "pair", Params{Live: true, Account: fixtureAccount})
	r.settled(t, 3)
	empty := profileState(t, r)
	if !empty.Config.Connected || !empty.Config.XConnected || empty.Interview.PostCount != 0 || empty.Interview.XReading.Summary != profileSummary || len(f.inputs) != 1 {
		t.Fatalf("unreadable LinkedIn page lost the X profile or mixed network data %+v", empty)
	}
	r.transform = ownerFixtureRead
	r.do(t, "captureOwner", Params{Live: true, Network: "linkedin"})
	r.settled(t, 5)
	v := profileState(t, r).Interview
	if v.Network != "linkedin" || v.Stage != "complete" || v.XReading.Summary != profileSummary || v.PostCount != 1 || v.XPostCount != 1 || len(f.inputs) != 2 || strings.Contains(f.inputs[1], profilePostX) || !strings.Contains(f.inputs[1], fixtureOwnCapture().Text) {
		t.Fatalf("LinkedIn retry should preserve and isolate both profiles %+v", v)
	}
}

func TestProfilePipelineToneAndPlanningUseMatchedEvidence(t *testing.T) {
	r, _ := profileRig(t, true)
	r.reply(profileHello(fixtureAccount, ""))
	r.do(t, "pair", Params{Live: true, Account: fixtureAccount})
	b := r.settled(t, 2)
	ai := b.LinkedInRun.Reading
	style := b.editorialStyle(&b, "", "Design", "Use plain English.", r.clock)
	if !strings.Contains(style, ai.Voice) || !strings.Contains(style, "Use plain English.") || strings.Contains(style, ai.Summary) || strings.Contains(style, ai.Audience) {
		t.Fatal("public style should include voice only", style)
	}
	if strings.Contains(b.editorialStyle(&b, "x", "Design", "", r.clock), ai.Voice) {
		t.Fatal("linked profile leaked across networks")
	}
	if ctx := b.ownerPlanningContext(); !strings.Contains(ctx, ai.Topics) || !strings.Contains(ctx, ai.Audience) {
		t.Fatal("missing planning context")
	}
}

func TestProfilePipelinePairedOnlyOnceDuringOtherScan(t *testing.T) {
	r, f := profileRig(t, true)
	r.reply(profileHello(fixtureAccount, xReaderSelf))
	r.transform = func(cmd Object, resp *Reply) {
		if cmd["account"] == xReaderSelf {
			if _, err := r.Handle("pair", Params{Live: true, Account: fixtureAccount}); err != nil {
				t.Errorf("could not link second network during profile scan: %v", err)
			}
			profileReadX(cmd, resp)
			return
		}
		ownerFixtureRead(cmd, resp)
	}
	r.do(t, "pairX", Params{Live: true, Account: xReaderSelf})
	r.settled(t, 1)
	r.Tick()
	b := r.settled(t, 3)
	if b.LinkedInRun.Built == 0 || b.XRun.Built == 0 || len(f.inputs) != 2 {
		t.Fatal("second profile was lost")
	}
	r.Tick()
	r.settled(t, 3)
	if len(f.inputs) != 2 {
		t.Fatal("duplicate profile requests")
	}
}

func TestManagedProfileUpgradeRetriesOnceAfterVerifiedRecovery(t *testing.T) {
	skipLegacyContract(t)
	r, f := profileRig(t, true)
	cfg := &r.st.Settings
	cfg.Account, cfg.Installation = fixtureAccount, fixtureInstall
	r.st.Real.LinkedInRun = ProfileRun{
		Account: fixtureAccount, Installation: fixtureInstall, Attempt: r.clock.UnixMilli(),
		ScanIssue: "View Profile",
	}
	h := profileHello(fixtureAccount, "")
	h.Version = "0.12.0"
	r.reply(h)
	r.Tick()
	r.settled(t, 0)
	h.Version = bridge.TabVersion
	h.LinkedInState = "discovering"
	r.reply(h)
	r.Tick()
	r.settled(t, 0)
	state := profileState(t, r)
	if state.Config.Connected || state.Interview.Stage != "waiting" || strings.Contains(state.Interview.Detail, "View Profile") {
		t.Fatalf("discovery used stale instructions or authorized the account: %+v", state)
	}
	h.LinkedInState = "ready"
	r.st.Paused = true
	r.reply(h)
	r.Tick()
	r.settled(t, 0)
	r.st.Paused = false
	r.Tick()
	b := r.settled(t, 2)
	if len(f.inputs) != 1 || b.LinkedInRun.Built == 0 || b.LinkedInRun.AttemptVersion != bridge.TabVersion {
		t.Fatal("automatic recovery did not build one verified profile")
	}
	r.Disconnected()
	r.reply(h)
	r.Tick()
	r.settled(t, 2)
	if len(f.inputs) != 1 {
		t.Fatal("repeated the AI request after reconnect")
	}
}

func TestManagedProfileUpgradeDoesNotLoopOnEmptyX(t *testing.T) {
	skipLegacyContract(t)
	r, f := profileRig(t, true)
	r.st.Settings.XAccount, r.st.Settings.XInstallation = xReaderSelf, fixtureInstall
	r.st.Real.XRun = ProfileRun{Account: xReaderSelf, Installation: fixtureInstall, Attempt: r.clock.UnixMilli(), ScanIssue: "Earlier X failure"}
	r.transform = func(_ Object, resp *Reply) {
		resp.Account, resp.Status = xReaderSelf, "error"
	}
	h := profileHello("", xReaderSelf)
	r.reply(h)
	r.Tick()
	b := r.settled(t, 1)
	if b.XRun.AttemptVersion != bridge.TabVersion || b.XRun.Scanned != 0 || b.XRun.ScanIssue == "" {
		t.Fatal("missing or invented X evidence")
	}
	r.Disconnected()
	r.reply(h)
	r.Tick()
	r.settled(t, 1)
	if len(f.inputs) != 0 {
		t.Fatal("an empty scan must not incur AI spend")
	}
}

func TestManagedProfileUpgradeKeepsCompletedRun(t *testing.T) {
	r, f := profileRig(t, true)
	r.st.Settings.XAccount, r.st.Settings.XInstallation = xReaderSelf, fixtureInstall
	now := r.clock.UnixMilli()
	r.st.Real.XRun = ProfileRun{Account: xReaderSelf, Installation: fixtureInstall, Attempt: now, Scanned: now, Built: now, PostCount: 2}
	r.reply(profileHello("", xReaderSelf))
	r.Tick()
	r.settled(t, 0)
	if len(f.inputs) != 0 {
		t.Fatal("upgrading the bridge repeated a completed analysis")
	}
}
