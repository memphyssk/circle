package app

import (
	"encoding/json"
	"github.com/local/circle/internal/editor"
	"strings"
	"testing"
)

func (r *publishRig) verifyAgent(t *testing.T, phase, action, url, receipt string) {
	t.Helper()
	key := id()
	r.mu.Lock()
	format, body := r.publisher.format, r.publisher.brief.Body
	r.mu.Unlock()
	p := r.page(1, action)
	p.Phase, p.Format = phase, format
	p.Baseline = `{"draft":"extension-supplied baseline"}`
	evidence, _ := json.Marshal(Object{"candidates": []Object{{"id": 7, "url": url, "receipt": receipt, "text": body, "detail": "public post"}}})
	p.Evidence = string(evidence)
	r.observe(key, r.job, p)
	raw := r.model.request(t)
	var wire struct {
		Input        string
		Instructions string
	}
	var actual editor.PublishPage
	if json.Unmarshal([]byte(raw), &wire) != nil || json.Unmarshal([]byte(wire.Input), &actual) != nil ||
		!strings.Contains(wire.Instructions, "independent read-only") || actual.Phase != phase || actual.Brief.Body != body || actual.Evidence != p.Evidence ||
		strings.Contains(actual.Baseline, "extension-supplied") || (phase == "verify") != (actual.Baseline != "") {
		t.Fatalf("wrong verifier context: %s", phase)
	}
	r.model.finish <- `{"action":"` + action + `","target":7}`
	r.decision(t, key, action)
}
func TestJudgmentRequiresAgentReceipt(t *testing.T) {
	skipLegacyContract(t)
	for _, test := range []string{"no verification", "changed reference", "confirmed"} {
		t.Run(test, func(t *testing.T) {
			r := beginPublish(t, "x")
			r.verifyBrief(t, "image", xBase+"home", "", xReviewPost().Body)
			if test != "no verification" {
				u := xReaderPublished
				if test == "changed reference" {
					u = threadReceipt(99)
				}
				r.verifyAgent(t, "verify", "confirm", u, "")
			}
			if test == "confirmed" {
				r.confirm(t, "confirmed")
			} else {
				r.confirm(t, "unknown")
			}
		})
	}
}

func TestJudgmentUsesTwoAgentPassesBeforeConfirmingReceipt(t *testing.T) {
	skipLegacyContract(t)
	r := beginPublish(t, "x")
	r.verifyBrief(t, "image", xBase+"home", "", xReviewPost().Body)
	p := r.page(1, "confirm")
	p.Phase = "verify"
	p.DoubleCheck = true
	p.Evidence = `{"candidates":[{"id":7,"url":"` + xReaderPublished + `","receipt":"","text":"` + xReviewPost().Body + `","detail":"public post"}]}`
	key := id()
	r.observe(key, r.job, p)
	first := r.model.request(t)
	if !strings.Contains(first, "final independent review") {
		t.Fatal("missing agent double-check instruction")
	}
	r.model.finish <- `{"action":"confirm","target":7}`
	second := r.model.request(t)
	if !strings.Contains(second, "final independent review") {
		t.Fatal("missing second agent review")
	}
	r.model.finish <- `{"action":"confirm","target":7}`
	r.decision(t, key, "confirm")
}
func TestJudgmentVerificationNeverOffersSubmit(t *testing.T) {
	skipLegacyContract(t)
	r := beginPublish(t, "x")
	r.verifyBrief(t, "image", xBase+"home", "", xReviewPost().Body)
	for _, action := range []string{"type", "submit", "attach", "proceed", "confirm"} {
		p := r.page(1, action)
		p.Phase = "verify"
		key := id()
		r.observe(key, r.job, p)
		r.decision(t, key, "stop")
	}
	if len(r.model.start) != 0 {
		t.Fatal("invalid options sent to verifier")
	}
	r.confirm(t, "unknown")
}
func TestJudgmentReconcileFindsEarlierReply(t *testing.T) {
	skipLegacyContract(t)
	c := Card{Kind: "comment", Account: fixtureAccount, Profile: member, Name: "Jamie", Target: "Public product release and its cost.", Body: "What does that mean for small teams?", URL: fixturePost}
	r := beginApproved(t, c)
	r.verifyBrief(t, c.Kind, c.URL, c.Target, c.Body)
	r.reply(Reply{Type: "result", Status: "unknown", ID: r.job, Account: r.account})
	unknown := r.settled(t, 0).Cards[0]
	r.do(t, "retryDelivery", Params{Live: true, ID: unknown.ID, Rev: unknown.Rev})
	cmd := r.wire.expect(t, "execute")
	if cmd["reconcile"] != true {
		t.Fatal("missing reconcile")
	}
	r.job = cmd["id"].(string)
	key := id()
	p := r.page(1, "submit")
	p.Format = c.Kind
	r.observe(key, r.job, p)
	r.decision(t, key, "stop")
	r.verifyAgent(t, "reconcile", "confirm", c.URL, postedReply)
	r.reply(Reply{Type: "result", Status: "confirmed", ID: r.job, Account: r.account, URL: c.URL, Receipt: postedReply})
	if got := r.settled(t, 0).Cards[0]; got.Status != "confirmed" || got.Permalink != postedReply {
		t.Fatal("missing recovered receipt")
	}
}

func TestJudgmentLinkedInActions(t *testing.T) {
	skipLegacyContract(t)
	for _, kind := range []string{"message", "invitation", "reaction"} {
		t.Run(kind, func(t *testing.T) {
			c := Card{Kind: kind, Account: fixtureAccount, Profile: member, URL: member, Name: "Jamie", Body: "How did your test go?", Target: "A private note from a different conversation"}
			var items []Observation
			parent := c.Name
			if kind == "reaction" {
				c.EvidenceID = "reaction-target"
				c.Target, c.URL, c.Body = "Public product launch", fixturePost, "Celebrate"
				parent = c.Target
				items = []Observation{{ID: c.EvidenceID, Text: c.Target, Kind: "post", Author: c.Name, Profile: c.Profile, URL: c.URL, Public: true}}
			}
			r := beginApproved(t, c, items...)
			r.verifyBrief(t, c.Kind, c.URL, parent, c.Body)
			r.verifyAgent(t, "verify", "confirm", c.URL, "")
			r.reply(Reply{Type: "result", Status: "confirmed", ID: r.job, Account: r.account, URL: c.URL})
			got := r.settled(t, 0).Cards[0]
			if got.Status != "confirmed" || got.Permalink != c.URL {
				t.Fatalf("missing agent receipt for %s", kind)
			}
			log, _ := json.Marshal(readLiveTail(t, r.approvalRig, 0))
			if strings.Contains(string(log), c.Body) || strings.Contains(string(log), c.Target) {
				t.Fatal("outreach evidence in log")
			}
		})
	}
}

func TestVerifierNavigatesToXRepliesAndConfirmsOnlyTheObservedReply(t *testing.T) {
	skipLegacyContract(t)
	for _, phase := range []string{"verify", "reconcile"} {
		t.Run(phase, func(t *testing.T) {
			c := Card{Kind: "comment", Network: "x", Account: xReaderSelf, Profile: xReaderPeer, Name: "Jamie", Target: "Public product release and its cost.", Body: "What does that mean for small teams?", URL: xReaderPost, EvidenceID: "target"}
			item := Observation{ID: c.EvidenceID, Text: c.Target, Kind: "post", Profile: c.Profile, Author: c.Name, URL: c.URL, Public: true}
			r := beginApproved(t, c, item)
			r.verifyBrief(t, c.Kind, c.URL, c.Target, c.Body)
			if phase == "reconcile" {
				r.reply(Reply{Type: "result", Status: "unknown", ID: r.job, Account: r.account})
				unknown := r.settled(t, 0).Cards[0]
				r.do(t, "retryDelivery", Params{Live: true, ID: unknown.ID, Rev: unknown.Rev})
				cmd := r.wire.expect(t, "execute")
				if cmd["reconcile"] != true {
					t.Fatal("missing reconciliation phase")
				}
				r.job = cmd["id"].(string)
			}
			for i, path := range []string{"/circle_reader/with_replies", "/circle_reader/status/28700"} {
				key := id()
				p := r.page(i+1, "navigate")
				p.Format, p.Phase = c.Kind, phase
				p.Evidence = `{"page":"/reader_b/status/12345","candidates":[],"links":[]}`
				if i > 0 {
					p.Evidence = `{"page":"/circle_reader/with_replies","candidates":[],"leads":[{"url":"https://x.com/circle_reader/status/28700","text":"What does that mean for small teams?"}]}`
				}
				r.observe(key, r.job, p)
				request := r.model.request(t)
				if !strings.Contains(request, "with_replies") || !strings.Contains(request, "navigate") {
					t.Fatal("missing verification guidance")
				}
				r.model.finish <- `{"action":"navigate","target":7,"path":"` + path + `"}`
				d := r.wire.expect(t, "publishDecision")
				if d["job"] != r.job || d["id"] != key || d["target"] != 7 || d["action"] != "navigate" || d["path"] != path {
					t.Fatalf("lost browser decision %v", d)
				}
				r.mu.Lock()
				unchanged := r.publisher.phase == phase && r.publisher.verifiedURL == "" && r.publisher.verifiedReceipt == ""
				r.mu.Unlock()
				if !unchanged {
					t.Fatal("reading a page counted as a publication")
				}
			}
			key := id()
			p := r.page(3, "confirm")
			p.Format, p.Phase = c.Kind, phase
			raw, _ := json.Marshal(Object{"candidates": []Object{{"id": 7, "text": c.Body, "url": xReaderPublished, "receipt": c.URL}}})
			p.Evidence = string(raw)
			r.observe(key, r.job, p)
			r.model.request(t)
			r.model.finish <- `{"action":"confirm","target":7}`
			r.decision(t, key, "confirm")
			r.reply(Reply{Type: "result", Status: "confirmed", ID: r.job, Account: r.account, URL: xReaderPublished, Receipt: c.URL})
			if got := r.settled(t, 0).Cards[0]; got.Status != "confirmed" || got.Permalink != xReaderPublished {
				t.Fatalf("observed reply lost %s %s", got.Status, got.Permalink)
			}
			rows, _ := json.Marshal(readLiveTail(t, r.approvalRig, 0).Rows)
			if !strings.Contains(string(rows), "Open page") || strings.Contains(string(rows), "with_replies") || strings.Contains(string(rows), c.Body) {
				t.Fatal("verification log exposed page or draft")
			}
		})
	}
}

func TestVerificationKeepsMovingWithRollingHistory(t *testing.T) {
	skipLegacyContract(t)
	r := beginPublish(t, "x")
	r.verifyBrief(t, "image", xBase+"home", "", xReviewPost().Body)
	for step := 1; step <= 20; step++ {
		p := r.page(step, "navigate")
		p.History = p.History[max(0, len(p.History)-15):]
		p.Phase, p.Evidence = "verify", `{"page":"/search","candidates":[],"links":[]}`
		key := id()
		r.observe(key, r.job, p)
		r.model.request(t)
		r.model.finish <- `{"action":"navigate","target":7,"path":"/circle_reader/with_replies"}`
		r.decision(t, key, "navigate")
	}
	// The rolling window must not make an earlier request reusable.
	stale := r.page(20, "navigate")
	stale.Phase, stale.History = "verify", stale.History[:15]
	key := id()
	r.observe(key, r.job, stale)
	r.decision(t, key, "stop")
	if len(r.model.start) != 0 {
		t.Fatal("stale navigation reached the model")
	}
	r.confirm(t, "unknown")
}

func TestHostedUnknownCanRecoverPostWithoutReplayingIt(t *testing.T) {
	skipLegacyContract(t)
	for _, network := range []string{"x", "linkedin"} {
		t.Run(network, func(t *testing.T) {
			c, home, receipt := xReviewPost(), xBase+"home", xReaderPublished
			if network == "linkedin" {
				c, home, receipt = approvalPost(), li+"feed/", fixturePost
			}
			r := beginApproved(t, c)
			r.verifyBrief(t, "image", home, "", c.Body)
			r.reply(Reply{Type: "result", Status: "unknown", ID: r.job, Account: r.account})
			u := r.settled(t, 0).Cards[0]
			r.do(t, "retryDelivery", Params{Live: true, ID: u.ID, Rev: u.Rev})
			r.wire.expect(t, "attachment")
			cmd := r.wire.expect(t, "execute")
			if cmd["reconcile"] != true || cmd["verifyOnly"] != true || cmd["kind"] != "post" {
				t.Fatal("unknown original was not read-only")
			}
			r.job = cmd["id"].(string)
			r.verifyAgent(t, "reconcile", "confirm", receipt, "")
			r.reply(Reply{Type: "result", Status: "confirmed", ID: r.job, Account: r.account, URL: receipt})
			reply := r.wire.expect(t, "execute")
			if reply["kind"] != "comment" || reply["url"] != receipt || reply["body"] != c.Comment || reply["verifyOnly"] != nil || reply["retry"] != nil {
				t.Fatal("recovered original did not continue with its approved source only")
			}
			r.job = reply["id"].(string)
			r.reply(Reply{Type: "result", Status: "error", ID: r.job, Account: r.account, Reason: "Stopped before submit."})
			result := r.settled(t, 0).Cards[0]
			if result.Permalink != receipt || result.Status != "partial" {
				t.Fatalf("lost recovered original, got %s %s", result.Status, result.Permalink)
			}
		})
	}
}
