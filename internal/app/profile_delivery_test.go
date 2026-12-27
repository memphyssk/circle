package app

import (
	"encoding/json"
	"strings"
	"testing"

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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestProfileActionUsesAuthorEvidenceBeforeAndAfterRefresh")
}

func TestProfileActionRejectsUnverifiedOrMisdirectedCompletion(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestProfileActionRejectsUnverifiedOrMisdirectedCompletion")
}

func TestProfileActionRejectsWrongAccountAndControl(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestProfileActionRejectsWrongAccountAndControl")
}

func TestProfileActionDirectConnectCanVerifyAfterDocumentLoss(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestProfileActionDirectConnectCanVerifyAfterDocumentLoss")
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestProfileActionAgentDeliveryAndReconciliation")
}
