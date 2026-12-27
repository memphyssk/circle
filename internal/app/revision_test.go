package app

import (
	"bytes"
	"context"
	"errors"
	"reflect"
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
	skipLegacyContract(t)
	old, source := revisionComment()
	r, p := revisionFixture(t, old, func(b *Board, _ time.Time) { b.Items = []Observation{source} })
	p.Feedback = "  Turn this comment into a broader X post and make it wry.  "
	p.Body = "This client-supplied replacement must never become the new text."
	p.Account = xReaderPeer
	p.URL = "https://invalid.example/other"
	w := &adjustmentWriter{draft: editor.Draft{Body: "What if we tested checkout with the mouse unplugged?", Alt: "A single button with no keyboard shortcut."}}
	if err := r.revise(context.Background(), p, w); err != nil {
		t.Fatal(err)
	}
	c := updatedProposal(t, r, p)
	if w.kind != "comment" || w.network != "" || w.instruction != strings.TrimSpace(p.Feedback) || w.writes != 1 || w.images != 1 ||
		w.brief.Kind != "post" || w.brief.Network != "x" || w.brief.Feedback != w.instruction || w.brief.Previous != old.Body ||
		w.brief.Summary != old.Target || !slices.Equal(w.brief.Samples, []string{"Here is my X voice."}) {
		t.Fatal("writer did not get the public source, direction and target voice", w)
	}
	if c.Kind != "post" || c.Network != "x" || c.Account != xReaderSelf || c.Body != w.draft.Body || c.PreviousBody != old.Body ||
		c.URL != old.URL || c.Comment != old.URL || c.Profile != "" || c.EvidenceID != "" || c.Manual || c.Alt != w.draft.Alt || len(c.Image) == 0 {
		t.Fatalf("wrong destination or inherited reply binding: %+v", c)
	}
}

func TestRevisionThreadRestructureAndCollapse(t *testing.T) {
	skipLegacyContract(t)
	old := xReviewPost()
	old.Thread = []string{"How would you test the way back?"}
	r, p := revisionFixture(t, old, nil)
	p.Feedback = "Make this a three-part X thread."
	w := &adjustmentWriter{parts: []string{"What breaks if the mouse disappears?", "Try the checkout using Tab alone.", "Can you fix an error without starting over?"}}
	if err := r.revise(context.Background(), p, w); err != nil {
		t.Fatal(err)
	}
	c := updatedProposal(t, r, p)
	if !slices.Equal(w.prior, old.Thread) || w.brief.Previous != old.Body || w.writes != 0 || w.images != 0 ||
		!slices.Equal(c.Thread, w.parts[1:]) || c.Body != w.parts[0] || c.Comment != old.Comment || !bytes.Equal(c.Image, old.Image) ||
		c.PreviousBody != old.Body+"\n\n"+old.Thread[0] {
		t.Fatal("thread structure or existing media changed unexpectedly")
	}
	p.Rev, p.Feedback = c.Rev, "Combine these into a single X post."
	w.draft.Body = "Can you pay, recover from an error and finish checkout using only a keyboard?"
	if err := r.revise(context.Background(), p, w); err != nil {
		t.Fatal(err)
	}
	one := updatedProposal(t, r, p)
	if !strings.Contains(w.brief.Previous, w.parts[2]) || w.writes != 1 || one.Body != w.draft.Body || len(one.Thread) != 0 || one.Comment != old.Comment {
		t.Fatal("single post lost the thread context or retained replies")
	}
}

func TestRevisionVoiceArtTagAndTime(t *testing.T) {
	skipLegacyContract(t)
	old := approvalPost()
	old.Title = "A better code review"
	old.Body = "How would you review code written with AI?"
	tags, _, _ := tagFixture()
	r, p := revisionFixture(t, old, func(b *Board, now time.Time) {
		b.People, b.Items = tags.People, tags.Items
		b.Items[0].Date = now.Add(-time.Hour).Format(time.RFC3339)
	})
	p.Feedback = "Go broader, sound like me talking to engineering leaders, refresh the artwork, tag a relevant contact and publish at 4 pm."
	w := &adjustmentWriter{draft: editor.Draft{
		Body: "What would you pay for a code review that nobody reads?", Alt: "An empty meeting room with a stack of reviews.",
	}}
	if err := r.revise(context.Background(), p, w); err != nil {
		t.Fatal(err)
	}
	c := updatedProposal(t, r, p)
	if w.brief.Feedback != p.Feedback || w.brief.Previous != old.Body || !slices.Equal(w.brief.Samples, []string{"Here is my LinkedIn voice."}) ||
		w.images != 1 || c.ArtRevision != old.ArtRevision+1 || c.Alt != w.draft.Alt || c.MentionURL != tags.People[0].Profile ||
		!strings.Contains(c.Body, "@Maya Chen, which AI review comment has ever changed your mind?") || !strings.HasPrefix(c.Body, w.draft.Body) || c.At != r.clock.Add(4*time.Hour).UnixMilli() {
		t.Fatal("style, art, evidence-backed tag or time lost", c, w)
	}
	p.Rev, p.Feedback = c.Rev, "Remove the mention and post on approval."
	if err := r.revise(context.Background(), p, w); err != nil {
		t.Fatal(err)
	}
	without := updatedProposal(t, r, p)
	if w.images != 1 || w.writes != 1 || without.At != 0 || without.MentionName != "" || without.MentionURL != "" || without.Body != w.draft.Body || without.ArtRevision != c.ArtRevision {
		t.Fatal("a metadata-only request overwrote other changes")
	}
}

func TestRevisionFailurePreservesDraft(t *testing.T) {
	skipLegacyContract(t)
	for _, name := range []string{"stale", "writer", "private", "past", "empty", "save", "unbound destination", "invalid thread", "newer private source"} {
		t.Run(name, func(t *testing.T) {
			old := approvalPost()
			comment, source := revisionComment()
			if name == "newer private source" {
				old = comment
			}
			r, p := revisionFixture(t, old, func(b *Board, _ time.Time) {
				if name == "newer private source" {
					changed := source
					changed.Public = false
					b.Items = []Observation{source, changed}
				}
			})
			if name == "private" {
				r, p = socialRig(t, "message")
			}
			original := r.settled(t, 0).Cards[0]
			w := &adjustmentWriter{draft: editor.Draft{Body: "What would you test first?", Alt: "An unplugged mouse."}}
			p.Feedback = "Make it warmer"
			switch name {
			case "stale":
				p.Rev++
			case "writer":
				w.err = errors.New("writer unavailable")
			case "private", "newer private source":
				p.Feedback = "Turn this into an X post"
			case "past":
				p.Feedback = "Schedule this at 11 am"
			case "empty":
				p.Feedback = "   "
			case "save":
				r.store.fail = "review"
			case "unbound destination":
				p.Feedback = "Switch to Threads"
			case "invalid thread":
				p.Feedback = "Turn this into an X thread"
				w.parts = []string{"Just the opening."}
			}
			if err := r.revise(context.Background(), p, w); err == nil {
				t.Fatal("accepted invalid revision")
			}
			after := r.settled(t, 0).Cards[0]
			if !reflect.DeepEqual(original, after) || !reflect.DeepEqual(original, r.st.Real.Cards[0]) {
				t.Fatal("failure changed the live or saved card")
			}
			if (name == "stale" || name == "empty") && w.interpretations != 0 {
				t.Fatal("contacted writer for invalid input")
			}
			if (name == "private" || name == "newer private source") && w.writes != 0 {
				t.Fatal("private source entered a public writer brief")
			}
		})
	}
}

func TestRevisionConcurrentDecisionWins(t *testing.T) {
	skipLegacyContract(t)
	r, p := newApprovalRig(t, true, approvalPost())
	p.Feedback = "Make this more pointed"
	w := &adjustmentWriter{draft: editor.Draft{Body: "How do we know the test worked?"}}
	w.duringWrite = func() { r.do(t, "deny", p) }
	if err := r.revise(context.Background(), p, w); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	c := r.settled(t, 0).Cards[0]
	if c.Status != "denied" || c.Body != approvalPost().Body || c.Feedback != "" {
		t.Fatal("late writer result overwrote a decision")
	}
}
