package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/local/circle/internal/editor"
)

// Reproduce the third X reply observation with three options after typing. Only mocked Chrome and AI are used.
func thirdReplyStep(t *testing.T) (*publishRig, editor.PublishPage) {
	t.Helper()
	c := Card{Kind: "comment", Network: "x", Account: xReaderSelf, Profile: xReaderPeer,
		Name: "Jamie", Target: "Our recent infrastructure launch.", Body: "What happens at twice the load?",
		URL: xReaderPost, EvidenceID: "target"}
	item := Observation{ID: c.EvidenceID, Text: c.Target, Kind: "post", Profile: c.Profile, Author: c.Name, URL: c.URL, Public: true}
	r := beginApproved(t, c, item)
	for i, action := range []string{"focus", "type"} {
		key := id()
		p := r.page(i+1, action)
		p.Format, p.Evidence = "comment", `{"draft":"","own":[],"enteredByCircle":false}`
		r.observe(key, r.job, p)
		r.model.request(t)
		r.model.finish <- `{"action":"` + action + `","target":7,"reason":"none"}`
		r.decision(t, key, action)
	}
	p := r.page(3, "submit")
	p.Format = "comment"
	p.History = []string{"focus", "type"}
	p.Options = []editor.PublishOption{
		{ID: 1, Action: "inspect", Label: "Inspect private control label"},
		{ID: 2, Action: "submit", Label: "Send the reply"},
		{ID: 3, Action: "wait", Label: "Wait for X"},
	}
	p.Evidence = `{"draft":"What happens at twice the load?","enteredByCircle":true,"own":[]}`
	return r, p
}

func TestXReplySecondLook(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXReplySecondLook")
}

func TestXReplyConflictsExplainStopImmediately(t *testing.T) {
	for _, code := range []string{"participants", "duplicate", "account", "challenge", "destination", "audience", "restricted"} {
		t.Run(code, func(t *testing.T) {
			r, p := thirdReplyStep(t)
			key := id()
			r.observe(key, r.job, p)
			r.model.request(t)
			r.model.finish <- `{"action":"stop","target":0,"reason":"` + code + `"}`
			d := r.wire.expect(t, "publishDecision")
			reason, _ := d["error"].(string)
			detail := (editor.PublishDecision{Action: "stop", Reason: code}).StopDetail()
			if d["action"] != "stop" || d["target"] != 0 || detail == "" || !strings.Contains(reason, "step 3") ||
				!strings.Contains(reason, detail) || len(r.model.start) != 0 {
				t.Fatal(d)
			}
			r.reply(Reply{Type: "result", Status: "error", ID: r.job, Account: r.account, Reason: reason})
			if c := r.settled(t, 0).Cards[0]; c.Status != "failed" || !strings.Contains(c.Result, detail) {
				t.Fatal(c.Status, c.Result)
			}
			trace, _ := json.Marshal(readLiveTail(t, r.approvalRig, 0))
			log := string(trace)
			if !strings.Contains(log, "Step 3 · inspect, submit, wait") || !strings.Contains(log, detail) ||
				strings.Contains(log, "private control label") || strings.Contains(log, p.Summary) ||
				strings.Contains(log, "twice the load") || strings.Contains(log, xReaderPost) {
				t.Fatal(log)
			}
		})
	}
}

// A model-reported conflict at step 3 can authorize only a wait. The
// previous decision cannot submit and no step can retype a populated field.
func TestXFreshDraftAfterStepThree(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXFreshDraftAfterStepThree")
}

func TestApprovedMediaWording(t *testing.T) {
	for _, tc := range []struct {
		card     Card
		expected string
	}{
		{Card{Alt: "Two clocks"}, `{"imageDescriptions":["Two clocks"]}`},
		{Card{Publish: &Publication{Kind: "gallery", Assets: []PublicationAsset{{Alt: "First"}, {Alt: "Second"}}}}, `{"imageDescriptions":["First","Second"]}`},
		{Card{Publish: &Publication{Kind: "document", Title: "The test"}}, `{"documentTitle":"The test"}`},
		{Card{Publish: &Publication{Kind: "poll", Question: "Pick?", Options: []string{"A", "B"}}}, `{"poll":["Pick?","A","B"]}`},
		{Card{Network: "x", Body: "Context. Pick?", Publish: &Publication{Kind: "poll", Question: "Pick?", Options: []string{"A", "B"}}}, `{"poll":["Context. Pick?","A","B"]}`},
		{Card{Publish: &Publication{Kind: "video", Title: "Private rendering title"}}, ""},
	} {
		if got := tc.card.approvedMediaText(); got != tc.expected {
			t.Fatal(got, tc.expected)
		}
	}
}
