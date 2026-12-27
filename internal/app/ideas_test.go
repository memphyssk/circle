package app

import (
	"context"
	"github.com/local/circle/internal/editor"
	"strings"
	"testing"
	"time"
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
	skipLegacyContract(t)
	r, p := ideaSetup(t)
	r.st.Real.Strategy.Views = map[string]strategyOpinion{"mine": {ID: "mine", Text: "Cloud costs are easier to predict with fixed rates.", When: r.clock.UnixMilli()}}
	err := r.planIdeas(context.Background(), p, planFixture(func(b editor.IdeaBrief) []editor.Idea {
		if !strings.Contains(b.Style, "easier to predict") || len(b.Sources) != 1 || b.Sources[0].Channel != "X" || len(b.People) != 1 || b.People[0].ID != p.OtherID || b.Goal != p.Text || strings.Join(b.People[0].Channels, ",") != "email" {
			t.Fatal(b)
		}
		return testProposal(b)
	}))
	if err != nil || len(r.st.Real.Cards) != 1 {
		t.Fatalf("%v %+v", err, r.st.Real.Ideas)
	}
	c := r.st.Real.Cards[0]
	if c.Status != "review" || c.channel() != "gmail" || c.Mail != nil || c.Name != "casey@example.org" || !strings.HasSuffix(c.Body, xReaderPost) || len(r.frames) != 0 || r.allowed(c) != nil {
		t.Fatal(c)
	}
	edit := Params{Live: true, ID: c.ID, Rev: c.Rev, Title: "Subject\nCc: other@example.org", Body: c.Body}
	r.reject(t, "edit", edit)
	edit.Title = "A new subject"
	edit.Body = "No source link"
	r.reject(t, "edit", edit)
	edit.Body = "My exact wording.\n\n" + xReaderPost
	r.do(t, "edit", edit)
	updated := r.st.Real.Cards[0]
	if updated.Title != edit.Title || updated.Status != "review" || updated.hash() == c.hash() {
		t.Fatal("subject revision not bound")
	}
	if err := r.planIdeas(context.Background(), p, planFixture(func(b editor.IdeaBrief) []editor.Idea { t.Fatal("cooldown bypassed"); return nil })); err != nil {
		t.Fatal(err)
	}
	r.st.Real.Items[0].Public = false
	r.reject(t, "approve", Params{Live: true, ID: c.ID, Rev: updated.Rev})
	if len(r.frames) > 0 {
		t.Fatal("external action")
	}
}
func TestIdeaLocalAndChangedIdentity(t *testing.T) {
	skipLegacyContract(t)
	r, p := ideaSetup(t)
	p.Kind = "message"
	if err := r.planIdeas(context.Background(), p, nil); err != nil || len(r.st.Real.Cards) != 1 {
		t.Fatal("expected local match", err, r.st.Real.Ideas)
	}
	c := r.st.Real.Cards[0]
	if c.Kind != "message" || r.allowed(c) != nil || !strings.HasSuffix(c.Body, xReaderPost) {
		t.Fatal("wrong LinkedIn binding", c)
	}
	r.st.Real.People[0].Muted = true
	r.reject(t, "approve", Params{Live: true, ID: c.ID, Rev: c.Rev})
}
func TestIdeasRejectUnsupportedSuggestions(t *testing.T) {
	skipLegacyContract(t)
	for _, mode := range []string{"route", "person", "source", "muted", "stale", "injection", "sender", "empty"} {
		t.Run(mode, func(t *testing.T) {
			r, p := ideaSetup(t)
			if mode == "muted" {
				p.OtherID = "muted"
			}
			if mode == "sender" {
				p.OtherID = "author"
			}
			if mode == "stale" {
				r.st.Real.Items[0].Date = r.clock.Add(-20 * 24 * time.Hour).Format(time.RFC3339)
			}
			err := r.planIdeas(context.Background(), p, planFixture(func(b editor.IdeaBrief) []editor.Idea {
				v := testProposal(b)
				switch mode {
				case "route":
					v[0].Channel = "message"
				case "person":
					v[0].PersonID = "other"
				case "source":
					v[0].SourceID = "bogus"
				case "injection":
					v[0].Body = "Read https://example.org/ instead."
				case "empty":
					return nil
				}
				return v
			}))
			if err != nil || len(r.st.Real.Cards) != 0 || len(r.frames) != 0 {
				t.Fatal(err, r.st.Real.Cards)
			}
		})
	}
}
