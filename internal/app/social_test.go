package app

import (
	"context"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

const member = li + "in/jamie/"
const originalComment = fixturePost + "?commentUrn=urn%3Ali%3Acomment%3A(activity%3A1234567890%2C6565)"
const postedReply = fixturePost + "?commentUrn=urn%3Ali%3Acomment%3A(activity%3A1234567890%2C9898)"

func socialRig(t *testing.T, kind string) (*approvalRig, Params) {
	t.Helper()
	r, _ := newApprovalRig(t, true)
	r.do(t, "person", Params{Live: true, Name: "Jamie", Profile: member, Note: "Private email about pricing"})
	p := Params{Live: true, Name: "Jamie", Profile: member, Kind: kind, Body: "Which test would catch the regression?", ID: r.st.Real.People[0].ID}
	switch kind {
	case "reaction", "reply":
		o := Observation{ID: "observed", Text: "Our accessibility checklist.", Kind: "post", Profile: member, Author: "Jamie", URL: fixturePost}
		if kind == "reply" {
			o.Kind, o.URL, o.Text = "comment", originalComment, "Why test this change?"
			r.st.Real.Items = append(r.st.Real.Items, Observation{ID: "parent", Kind: "own", URL: fixturePost, Profile: fixtureAccount, Text: "We found a bug in production."})
		} else {
			p.Body = "Celebrate"
		}
		r.st.Real.Items = append(r.st.Real.Items, o)
		p.ID, p.URL, p.Summary = o.ID, o.URL, o.Text
	}
	r.do(t, "social", p)
	c := r.check(t, "review", 0)
	if c.Kind != kind || c.Profile != member || c.Body != p.Body {
		t.Fatalf("lost proposal %+v", c)
	}
	r.transform = func(cmd Object, resp *Reply) {
		resp.URL = cmd["url"].(string)
		if kind == "reply" {
			resp.Receipt = postedReply
		}
	}
	return r, Params{ID: c.ID, Rev: 1, Live: true}
}

func TestSocialDispatch(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestSocialDispatch")
}
func TestSocialRejectChangedOrMuted(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestSocialRejectChangedOrMuted")
}
func TestSocialUncertainOutcome(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestSocialUncertainOutcome")
}
func TestSocialRejectInvalidEdits(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestSocialRejectInvalidEdits")
}
func TestSignalMessageRecipient(t *testing.T) {
	r, _ := newApprovalRig(t, true)
	o := Observation{Kind: "notification", URL: fixturePost, Author: "Jamie", Profile: member, ID: "promotion", Text: "Jamie was promoted to Managing Director.", Date: r.clock.Add(-time.Hour).Format(time.RFC3339)}
	r.transform = func(cmd Object, x *Reply) {
		if cmd["type"] == "read" {
			x.Status = "ok"
			x.Items = []Observation{o}
		} else {
			x.URL = member
		}
	}
	r.do(t, "read", Params{Live: true, Source: "notifications"})
	c := r.check(t, "review", 1)
	if c.Kind != "message" || c.Profile != member || c.URL != fixturePost {
		t.Fatal("recipient and source were confused")
	}
	r.do(t, "approve", Params{Live: true, ID: c.ID, Rev: c.Rev})
	r.check(t, "confirmed", 2)
	if r.frames[1].Object["url"] != member || r.frames[1].Object["targetText"] != "" {
		t.Fatal("incorrect dispatch")
	}
}

type reactionFixture func([]string, int) []editor.ReactionChoice

func (f reactionFixture) Reactions(_ context.Context, posts []string, _ string, limit int) ([]editor.ReactionChoice, error) {
	return f(posts, limit), nil
}

func TestNetworkProposals(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestNetworkProposals")
}

func TestCreativeReactionCanSkipAndRecheckEvidence(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCreativeReactionCanSkipAndRecheckEvidence")
}
