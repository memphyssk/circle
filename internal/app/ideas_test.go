package app

import (
	"context"
	"testing"

	"github.com/local/circle/internal/editor"
)

type planFixture func(editor.IdeaBrief) []editor.Idea

func (f planFixture) Plan(_ context.Context, b editor.IdeaBrief) ([]editor.Idea, error) {
	return f(b), nil
}
func ideaSetup(t *testing.T) (*approvalRig, Params) {
	r, _ := newApprovalRig(t, true)
	cfg := &r.st.Settings
	cfg.Email = "sender@example.org"
	cfg.Gmail.CanSend = true
	b := &r.st.Real
	b.People = []Person{{ID: "dest", Name: "Casey", Profile: li + "in/casey/", Email: "casey@example.org", Note: "Cloud infrastructure, cloud costs and open source."}, {ID: "muted", Name: "Jordan", Email: "muted@example.org", Muted: true, Note: "Cloud costs"}, {ID: "author", Name: "Alex", XProfile: xReaderPeer, Email: "author@example.org", Note: "Cloud costs"}}
	o := readerPeerItem("post", r.clock)
	o.Text = "What happens when cloud costs get rolled into a flat subscription?"
	b.Items = []Observation{o}
	return r, Params{Live: true, Kind: "email", ID: o.ID, OtherID: "dest", Text: "Ask for the strongest counterexample."}
}
func testProposal(b editor.IdeaBrief) []editor.Idea {
	return []editor.Idea{{SourceID: b.Sources[0].ID, PersonID: b.People[0].ID, Channel: "email", Subject: "A different way to price compute?", Reason: "Casey is tracking cloud costs.", Scenario: "Ask for a counterexample", Body: "Hi Casey,\n\nWould a fixed rate change which workloads you keep? I wonder whether predictability matters more than a discount here."}}
}
func TestIdeaXToGmailDraftAndVerifiedSelection(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestIdeaXToGmailDraftAndVerifiedSelection")
}
func TestIdeaLocalAndChangedIdentity(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestIdeaLocalAndChangedIdentity")
}
func TestIdeasRejectUnsupportedSuggestions(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestIdeasRejectUnsupportedSuggestions")
}
