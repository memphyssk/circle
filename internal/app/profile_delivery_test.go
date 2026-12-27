package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func profileDeliveryFixture(kind string) (Card, Observation) {
	c := Card{Kind: kind, Name: "Jamie", Target: "Independent study of model costs", EvidenceID: "author-post",
		Account: fixtureAccount, Profile: member, Body: "Connect"}
	post := fixturePost
	switch kind {
	case "follow":
		c.Network, c.Account, c.Profile, c.Body, post = "x", xReaderSelf, xReaderPeer, "Follow", xReaderPost
	case "invitation":
		c.Body = "I enjoyed your work on model costs."
	}
	c.URL = c.Profile
	return c, Observation{ID: c.EvidenceID, Kind: "post", URL: post, Text: " " + c.Target + " ", Profile: c.Profile, Author: c.Name, Public: true}
}

func TestProfileActionUsesAuthorEvidenceBeforeAndAfterRefresh(t *testing.T) {
	skipLegacyContract(t)
	for _, kind := range []string{"connect", "follow", "invitation"} {
		t.Run(kind, func(t *testing.T) {
			c, o := profileDeliveryFixture(kind)
			c.Status = "approved"
			b := Board{Items: []Observation{o}, Cards: []Card{c}}
			if c.validate() != nil || b.authorActionCheck(c) != nil {
				t.Fatal("valid public evidence should work without an existing contact")
			}
			if kind != "follow" {
				b.Items[0].Degree = 1
				if b.authorActionCheck(c) == nil {
					t.Fatal("existing connection was eligible for another invitation")
				}
				b.Items[0] = o
			}
			b.staleSources(time.Now())
			if b.Cards[0].Status != "approved" {
				t.Fatal("refresh compared the evidence post URL to the destination profile")
			}
			for i, change := range []func(*Card){
				func(c *Card) { c.Profile = c.Account; c.URL = c.Profile },
				func(c *Card) { c.URL = o.URL },
				func(c *Card) { c.Network = "threads" },
				func(c *Card) { c.Name = "Another author" },
				func(c *Card) { c.Comment = "Additional content" },
				func(c *Card) { c.Profile = c.Profile + "other"; c.URL = c.Profile },
				func(c *Card) { c.Account = "" },
				func(c *Card) { c.Target += " changed" },
				func(c *Card) { c.EvidenceID = "missing" },
				func(c *Card) { c.Body = "" },
			} {
				v := c
				change(&v)
				if v.validate() == nil && b.authorActionCheck(v) == nil {
					t.Fatalf("accepted modified action %d", i)
				}
			}
			for i, change := range []func(*Observation){
				func(o *Observation) { o.Kind = "notification" },
				func(o *Observation) { o.Author = "Other" },
				func(o *Observation) { o.Profile = fixtureAccount },
				func(o *Observation) { o.URL = c.Profile },
				func(o *Observation) { o.Public = false },
				func(o *Observation) { o.Text = "New version" },
			} {
				b.Items[0] = o
				change(&b.Items[0])
				if b.authorActionCheck(c) == nil {
					t.Fatalf("accepted changed evidence %d", i)
				}
			}
			b.staleSources(time.Now())
			if b.Cards[0].Status != "closed" {
				t.Fatal("stale action survived refresh")
			}
			b.Items[0] = o
			b.People = []Person{{Profile: c.Profile, XProfile: c.Profile, Muted: true}}
			if b.authorActionCheck(c) == nil {
				t.Fatal("muted author delivered")
			}
		})
	}
}

func TestProfileActionRejectsUnverifiedOrMisdirectedCompletion(t *testing.T) {
	skipLegacyContract(t)
	for _, kind := range []string{"follow", "connect"} {
		t.Run(kind, func(t *testing.T) {
			c, o := profileDeliveryFixture(kind)
			r := beginApproved(t, c, o)
			exerciseProfileStep(t, r, c, 1, "submit", "", Object{"draft": c.Body, "own": []Object{}})
			url := c.Profile
			if kind == "connect" {
				exerciseProfileStep(t, r, c, 1, "confirm", "verify", Object{"candidates": []Object{{"id": 7, "text": "Invitation pending", "url": c.Profile}}})
				url = c.Account
			}
			r.reply(Reply{Type: "result", Status: "confirmed", ID: r.job, Account: r.account, URL: url})
			if got := r.settled(t, 0).Cards[0]; got.Status != "unknown" || got.Permalink != "" {
				t.Fatal("accepted an unverified profile result")
			}
		})
	}
}

func TestProfileActionRejectsWrongAccountAndControl(t *testing.T) {
	skipLegacyContract(t)
	for _, kind := range []string{"follow", "connect"} {
		t.Run(kind, func(t *testing.T) {
			c, o := profileDeliveryFixture(kind)
			r := newXReaderFixture(t)
			r.st.Real.Items = []Observation{o}
			if err := r.allowed(c); err != nil {
				t.Fatal(err)
			}
			if kind == "follow" {
				r.st.Settings.XAccount = xBase + "elsewhere"
			} else {
				r.st.Settings.Account = li + "in/elsewhere/"
			}
			if r.allowed(c) == nil {
				t.Fatal("account change did not stop approval")
			}
			j := publishJob{format: kind, brief: editor.PublishBrief{Body: c.Body}}
			for _, data := range []Object{
				{"draft": "Undo", "own": []Object{}},
				{"draft": c.Body, "own": []Object{}, "pending": true},
				{"draft": c.Body, "own": []Object{}, "pending": true, "direct": true},
			} {
				raw, _ := json.Marshal(data)
				p := editor.PublishPage{Evidence: string(raw), Options: []editor.PublishOption{{Action: "submit"}}}
				if j.validEvidence(p) {
					t.Fatal("accepted a different action or a direct completion before Connect")
				}
			}
		})
	}
}

func TestProfileActionDirectConnectCanVerifyAfterDocumentLoss(t *testing.T) {
	skipLegacyContract(t)
	c, o := profileDeliveryFixture("connect")
	r := beginApproved(t, c, o)
	reject := func(step int, phase, action string) {
		t.Helper()
		p := r.page(step, action)
		p.Format, p.Phase, p.Evidence = "connect", phase, `{"draft":"Connect","own":[],"candidates":[]}`
		key := id()
		r.observe(key, r.job, p)
		r.decision(t, key, "stop")
	}
	reject(1, "verify", "wait")
	exerciseProfileStep(t, r, c, 1, "scroll", "", Object{"draft": nil, "own": []Object{}})
	exerciseProfileStep(t, r, c, 2, "connect", "", Object{"draft": c.Body, "own": []Object{}})
	// Chrome lost the original document. Only the read-only verifier can
	// continue after it reports the replacement profile, never a new click.
	reject(2, "verify", "wait")
	exerciseProfileStep(t, r, c, 1, "wait", "verify", Object{"candidates": []Object{}})
	reject(2, "", "submit")
	exerciseProfileStep(t, r, c, 2, "confirm", "verify", Object{"candidates": []Object{{"id": 7, "text": "Invitation pending", "url": c.Profile}}})
	r.reply(Reply{Type: "result", Status: "confirmed", ID: r.job, Account: r.account, URL: c.Profile})
	if got := r.settled(t, 0).Cards[0]; got.Status != "confirmed" || got.Permalink != c.Profile {
		t.Fatal("lost direct invitation receipt")
	}
}

func exerciseProfileStep(t *testing.T, r *publishRig, c Card, step int, action, phase string, evidence Object) {
	t.Helper()
	p := r.page(step, action)
	p.Format, p.Phase = c.Kind, phase
	raw, _ := json.Marshal(evidence)
	p.Evidence = string(raw)
	key := id()
	r.observe(key, r.job, p)
	request := r.model.request(t)
	var wire struct{ Input, Instructions string }
	var actual editor.PublishPage
	if json.Unmarshal([]byte(request), &wire) != nil || json.Unmarshal([]byte(wire.Input), &actual) != nil || actual.Brief == nil ||
		actual.Brief.Destination != c.Profile || actual.Brief.Parent != c.Name || actual.Brief.Account != c.Account || actual.Brief.Body != c.Body || strings.Contains(request, c.Target) {
		t.Fatal("unexpected profile brief")
	}
	if phase == "" && (!strings.Contains(wire.Instructions, "ellipsis") || !strings.Contains(wire.Instructions, "Follow")) ||
		phase != "" && (!strings.Contains(wire.Instructions, "independent read-only") || !strings.Contains(wire.Instructions, "Invitation pending") || (phase == "verify") != (actual.Baseline != "")) {
		t.Fatal("incorrect profile action guidance")
	}
	r.model.finish <- `{"action":"` + action + `","target":7}`
	r.decision(t, key, action)
}

func TestProfileActionAgentDeliveryAndReconciliation(t *testing.T) {
	skipLegacyContract(t)
	for _, test := range []struct {
		name, kind    string
		direct, retry bool
	}{
		{"follow", "follow", false, false}, {"follow retry", "follow", false, true},
		{"confirmation dialog", "connect", false, false}, {"direct click", "connect", true, false}, {"pending retry", "connect", true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			c, o := profileDeliveryFixture(test.kind)
			r := beginApproved(t, c, o)
			step, state := 1, "Following"
			evidence := Object{"draft": c.Body, "own": []Object{}}
			if c.Kind == "connect" {
				state = "Invitation pending"
				exerciseProfileStep(t, r, c, step, "open", "", Object{"draft": nil, "own": []Object{}})
				step++
				exerciseProfileStep(t, r, c, step, "connect", "", evidence)
				step++
				// A second immediate-send choice cannot reach the model.
				key := id()
				p := r.page(step, "connect")
				p.Format, p.Evidence = c.Kind, `{"draft":"Connect","own":[]}`
				r.observe(key, r.job, p)
				r.decision(t, key, "stop")
				if test.direct {
					evidence["pending"], evidence["direct"] = true, true
				}
			}
			exerciseProfileStep(t, r, c, step, "submit", "", evidence)
			phase := "verify"
			if test.retry {
				r.reply(Reply{Type: "result", Status: "unknown", ID: r.job, Account: r.account})
				unknown := r.settled(t, 0).Cards[0]
				r.do(t, "retryDelivery", Params{Live: true, ID: unknown.ID, Rev: unknown.Rev})
				cmd := r.wire.expect(t, "execute")
				if cmd["reconcile"] != true || cmd["url"] != c.Profile || cmd["profile"] != c.Profile || cmd["author"] != c.Name || cmd["targetText"] != "" || cmd["account"] != c.Account || cmd["kind"] != c.Kind || cmd["body"] != c.Body {
					t.Fatal("unbound retry")
				}
				if c.Kind == "follow" && cmd["verifyOnly"] != true {
					t.Fatal("follow retry was allowed to submit before a read-only receipt check")
				}
				r.job, phase = cmd["id"].(string), "reconcile"
			}
			for _, candidate := range []Object{
				{"id": 7, "text": state, "url": c.Account},
				{"id": 7, "text": state, "url": c.Profile, "receipt": o.URL},
				{"id": 7, "text": c.Body, "url": c.Profile},
			} {
				key := id()
				p := r.page(1, "confirm")
				raw, _ := json.Marshal(Object{"candidates": []Object{candidate}})
				p.Format, p.Phase, p.Evidence = c.Kind, phase, string(raw)
				r.observe(key, r.job, p)
				r.decision(t, key, "stop")
			}
			exerciseProfileStep(t, r, c, 1, "confirm", phase, Object{"candidates": []Object{{"id": 7, "text": state, "url": c.Profile, "receipt": ""}}})
			r.reply(Reply{Type: "result", Status: "confirmed", ID: r.job, Account: r.account, URL: c.Profile})
			got := r.settled(t, 0).Cards[0]
			if got.Status != "confirmed" || got.Permalink != c.Profile {
				t.Fatalf("missing delivery: %s %s", got.Status, got.Result)
			}
			log, _ := json.Marshal(readLiveTail(t, r.approvalRig, 0))
			if strings.Contains(string(log), c.Target) || strings.Contains(string(log), c.Name) || strings.Contains(string(log), c.Profile) {
				t.Fatal("profile data exposed in live log")
			}
		})
	}
}
