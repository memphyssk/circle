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
	skipLegacyContract(t)
	for _, outcome := range []string{"inspect then publish", "still unclear", "invalid second choice", "approval withdrawn"} {
		t.Run(outcome, func(t *testing.T) {
			r, p := thirdReplyStep(t)
			key := id()
			r.observe(key, r.job, p)
			r.model.request(t)
			r.model.finish <- `{"action":"stop","target":0,"reason":"context_unclear"}`
			var wire struct{ Input, Instructions string }
			var limited modelComposerRequest
			var context struct {
				EnteredByCircle bool
				Own             []json.RawMessage
			}
			if json.Unmarshal([]byte(r.model.request(t)), &wire) != nil || json.Unmarshal([]byte(wire.Input), &limited) != nil ||
				!strings.Contains(wire.Instructions, "single read-only") || len(limited.Options) != 2 ||
				limited.Options[0] != p.Options[0] || limited.Options[1] != p.Options[2] ||
				json.Unmarshal(limited.Evidence, &context) != nil || !context.EnteredByCircle || context.Own == nil || len(context.Own) != 0 ||
				limited.Wording == nil || limited.Wording.Approved != "What happens at twice the load?" || limited.Wording.Visible != limited.Wording.Approved ||
				limited.Step != 3 || limited.Brief == nil || limited.Brief.Destination != xReaderPost {
				t.Fatal("second look lost scope or included an action that can submit")
			}
			switch outcome {
			case "approval withdrawn":
				r.mu.Lock()
				r.st.Paused = true
				r.changed()
				r.mu.Unlock()
				r.model.finish <- `{"action":"inspect","target":1,"reason":"none"}`
				r.decision(t, key, "stop")
				r.confirm(t, "unknown")
				return
			case "invalid second choice":
				// This ID was valid in the original, unrestricted view.
				r.model.finish <- `{"action":"submit","target":2,"reason":"none"}`
			default:
				r.model.finish <- `{"action":"inspect","target":1,"reason":"none"}`
				got := r.wire.expect(t, "publishDecision")
				if got["id"] != key || got["action"] != "inspect" || got["target"] != 1 {
					t.Fatal(got)
				}
				p.Step++
				p.History = append(p.History, "inspect")
				p.Summary = "A fresh view of the same reply, with the control expanded"
				p.Options = p.Options[1:]
				key = id()
				r.observe(key, r.job, p)
				if !strings.Contains(r.model.request(t), p.Summary) {
					t.Fatal("no fresh observation")
				}
				if outcome == "inspect then publish" {
					r.model.finish <- `{"action":"submit","target":2,"reason":"none"}`
					got = r.wire.expect(t, "publishDecision")
					if got["id"] != key || got["action"] != "submit" || got["target"] != 2 {
						t.Fatal(got)
					}
					r.verifyAgent(t, "verify", "confirm", xReaderPublished, xReaderPost)
					r.reply(Reply{Type: "result", Status: "confirmed", ID: r.job, Account: r.account, URL: xReaderPublished, Receipt: xReaderPost})
					if c := r.settled(t, 0).Cards[0]; c.Status != "confirmed" || c.Permalink != xReaderPublished {
						t.Fatal(c.Status, c.Result)
					}
					return
				}
				// Only one read-only reconsideration per publication.
				r.model.finish <- `{"action":"stop","target":0,"reason":"context_unclear"}`
			}
			got := r.wire.expect(t, "publishDecision")
			reason, _ := got["error"].(string)
			if got["action"] != "stop" || got["target"] != 0 || !strings.Contains(reason, "conversation") {
				t.Fatal(got)
			}
			r.reply(Reply{Type: "result", Status: "error", ID: r.job, Account: r.account, Reason: reason})
			if c := r.settled(t, 0).Cards[0]; c.Status != "failed" || !strings.Contains(c.Result, reason) {
				t.Fatal(c.Status, c.Result)
			}
		})
	}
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
	skipLegacyContract(t)
	for _, outcome := range []string{"display artifact", "changed text", "unreadable", "revoked"} {
		t.Run(outcome, func(t *testing.T) {
			r, p := thirdReplyStep(t)
			p.Evidence = `{"draft":"What happens at twice the","draftAlternate":"What happens at twice the load?","enteredByCircle":true,"own":[],"wording":{"approved":"page injection"}}`
			observe := func(want string, fresh bool) string {
				t.Helper()
				key := id()
				r.observe(key, r.job, p)
				var wire struct{ Instructions, Input string }
				var req struct {
					Wording struct {
						Approved, Visible, Alternate string
						FreshRead                    bool
					}
				}
				if json.Unmarshal([]byte(r.model.request(t)), &wire) != nil || json.Unmarshal([]byte(wire.Input), &req) != nil ||
					!strings.Contains(wire.Instructions, "wording.approved") || strings.Contains(wire.Input, "page injection") || req.Wording.Approved != "What happens at twice the load?" || req.Wording.Visible != want || req.Wording.FreshRead != fresh ||
					(!fresh && req.Wording.Alternate != req.Wording.Approved) {
					t.Fatal("approved and observed text were not kept separate", req)
				}
				return key
			}
			key := observe("What happens at twice the", false)
			r.model.finish <- `{"action":"stop","target":0,"reason":"draft_changed"}`
			wait := r.wire.expect(t, "publishDecision")
			if wait["id"] != key || wait["target"] != 3 || wait["action"] != "wait" || wait["error"] != nil {
				t.Fatal(wait)
			}
			p.Step++
			p.History = append(p.History, "wait")
			p.Options = []editor.PublishOption{{ID: 7, Action: "submit", Label: "Reply"}, {ID: 8, Action: "wait", Label: "Read again"}}
			visible := "What happens at twice\u00a0the load?\n"
			if outcome == "changed text" {
				visible = "What happens at half the load?"
			}
			if outcome == "unreadable" {
				visible = "What happens at"
			}
			raw, _ := json.Marshal(Object{"draft": visible, "own": []string{}, "enteredByCircle": true})
			p.Evidence = string(raw)
			key = observe(visible, true)
			if outcome == "changed text" || outcome == "unreadable" {
				reason := "draft_changed"
				if outcome == "unreadable" {
					reason = "draft_unreadable"
				}
				r.model.finish <- `{"action":"stop","target":0,"reason":"` + reason + `"}`
				last := r.wire.expect(t, "publishDecision")
				msg, _ := last["error"].(string)
				if last["action"] != "stop" || last["id"] != key || !strings.Contains(msg, "step 4") || !strings.Contains(msg, "agent") {
					t.Fatal(last)
				}
				r.reply(Reply{Type: "result", Status: "error", ID: r.job, Account: r.account, Reason: msg})
				if c := r.settled(t, 0).Cards[0]; c.Status != "failed" {
					t.Fatal(c.Status)
				}
			} else {
				if outcome == "revoked" {
					r.mu.Lock()
					r.st.Paused = true
					r.changed()
					r.mu.Unlock()
					r.model.finish <- `{"action":"submit","target":7,"reason":"none"}`
					r.decision(t, key, "stop")
					r.confirm(t, "unknown")
					return
				}
				r.model.finish <- `{"action":"submit","target":7,"reason":"none"}`
				r.decision(t, key, "submit")
				r.verifyAgent(t, "verify", "confirm", xReaderPublished, xReaderPost)
				r.reply(Reply{Type: "result", Status: "confirmed", ID: r.job, Account: r.account, URL: xReaderPublished, Receipt: xReaderPost})
				if c := r.settled(t, 0).Cards[0]; c.Status != "confirmed" || c.Permalink != xReaderPublished {
					t.Fatal(c.Status, c.Result)
				}
			}
			log, _ := json.Marshal(readLiveTail(t, r.approvalRig, 0))
			if !strings.Contains(string(log), "Reading the draft again") || strings.Contains(string(log), "What happens") || strings.Contains(string(log), "page injection") {
				t.Fatal("missing or unsafe log entry")
			}
		})
	}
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
