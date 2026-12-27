package app

import (
	"encoding/json"
	"errors"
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestProfilePipelineRestoredPairAndReconnect")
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestProfilePipelineAccountSwitchStopsBeforePosts")
}

func profileReadX(cmd Object, resp *Reply) {
	resp.Account, resp.Status = xReaderSelf, "ok"
	resp.Items = []Observation{{Kind: "own", Author: "Alex", Profile: xReaderSelf, URL: xReaderPublished, ID: xReaderPublished, Text: profilePostX, Public: true}}
}
func TestProfilePipelineXOnly(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestProfilePipelineXOnly")
}

// A short history larger than the previous 12/24-sample limits fits in one
// writer request. Every verified original is present, and neither a repost
// nor another author's writing can be added to the profile.
func TestProfilePipelineWholeHistory(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestProfilePipelineWholeHistory")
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestProfilePipelineTwoAccountsAndRetry")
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestManagedProfileUpgradeRetriesOnceAfterVerifiedRecovery")
}

func TestManagedProfileUpgradeDoesNotLoopOnEmptyX(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestManagedProfileUpgradeDoesNotLoopOnEmptyX")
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
