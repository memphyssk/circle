package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

// No writer, image service or live connection is used in this suite.
type adjustmentWriter struct {
	instruction, kind, network      string
	brief                           editor.Brief
	draft                           editor.Draft
	parts, prior                    []string
	images, writes, interpretations int
	duringWrite                     func()
	err                             error
}

func (w *adjustmentWriter) Interpret(_ context.Context, instruction, kind, network string) (editor.Direction, error) {
	w.interpretations++
	w.instruction, w.kind, w.network = instruction, kind, network
	return editor.LocalDirection(instruction), nil
}
func (w *adjustmentWriter) Invite(_ context.Context, b editor.Brief, people []editor.PublicVoice) (editor.Invitation, error) {
	if len(people) != 1 || people[0].Name != "Maya Chen" || b.Previous != w.draft.Body {
		return editor.Invitation{}, errors.New("invitation missing evidence")
	}
	return editor.Invitation{Choice: 1, Question: "which AI review comment has ever changed your mind?"}, nil
}

func (w *adjustmentWriter) Write(_ context.Context, b editor.Brief) (editor.Draft, error) {
	w.writes++
	w.brief = b
	if w.duringWrite != nil {
		w.duringWrite()
	}
	return w.draft, w.err
}
func (w *adjustmentWriter) RewriteThread(_ context.Context, b editor.Brief, prior []string) ([]string, error) {
	w.brief = b
	w.prior = slices.Clone(prior)
	return slices.Clone(w.parts), w.err
}
func (w *adjustmentWriter) Image(_ context.Context, d editor.Draft) ([]byte, error) {
	w.images++
	if d != w.draft {
		return nil, errors.New("image request used a different draft")
	}
	return approvalPost().Image, nil
}

func revisionFixture(t *testing.T, card Card, edit func(*Board, time.Time)) (*approvalRig, Params) {
	t.Helper()
	r := newXReaderFixture(t)
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.mutate(func(s *State, b *Board) error {
		// All calls in this fixture go to adjustmentWriter.
		s.Settings.AIKey = "fixture"
		s.Settings.CloudImages = true
		b.Samples = "Here is my LinkedIn voice."
		b.XSamples = "Here is my X voice."
		if edit != nil {
			edit(b, r.clock)
		}
		return b.add(card, r.clock)
	}); err != nil {
		t.Fatal(err)
	}
	c := r.st.Real.Cards[0]
	return r, Params{Live: true, ID: c.ID, Rev: c.Rev}
}

func updatedProposal(t *testing.T, r *approvalRig, p Params) Card {
	t.Helper()
	r.reject(t, "approve", p)
	r.reject(t, "batch", Params{Live: true, Selected: []cardKey{{ID: p.ID, Rev: p.Rev}}})
	b := r.settled(t, 0)
	if len(b.Cards) != 1 {
		t.Fatal("adjustment used a new review slot")
	}
	c := b.Cards[0]
	if c.ID != p.ID || c.Rev != p.Rev+1 || c.Slot != 1 || c.Status != "review" || c.Feedback != strings.TrimSpace(p.Feedback) ||
		c.ApprovedHash != "" || c.Approved != 0 || c.Expires != 0 || c.Permalink != "" || c.Result != "" {
		t.Fatalf("revised card escaped review or lost its identity: %+v", c)
	}
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	return c
}

func revisionComment() (Card, Observation) {
	o := Observation{ID: "source", Kind: "post", Public: true, Profile: member, Author: "Jamie", URL: fixturePost, Text: "Which accessibility defects do we miss?"}
	c := Card{Kind: "comment", Account: fixtureAccount, Profile: member, Name: o.Author, URL: o.URL, Target: o.Text, EvidenceID: o.ID, Title: "Accessibility testing", Body: "I would test the checkout with a keyboard."}
	return c, o
}

func TestRevisionPublicCommentBecomesStandalonePost(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRevisionPublicCommentBecomesStandalonePost")
}

func TestRevisionThreadRestructureAndCollapse(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRevisionThreadRestructureAndCollapse")
}

func TestRevisionVoiceArtTagAndTime(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRevisionVoiceArtTagAndTime")
}

func TestRevisionFailurePreservesDraft(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRevisionFailurePreservesDraft")
}

func TestRevisionConcurrentDecisionWins(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRevisionConcurrentDecisionWins")
}
