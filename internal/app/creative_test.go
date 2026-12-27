package app

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/local/circle/internal/editor"
)

type fakeInvite func(editor.Brief, []editor.PublicVoice) editor.Invitation

func (f fakeInvite) Invite(_ context.Context, b editor.Brief, people []editor.PublicVoice) (editor.Invitation, error) {
	return f(b, people), nil
}

func TestCreativeConnectionChoiceAndStaleness(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCreativeConnectionChoiceAndStaleness")
}

func TestCreativeHistoryBoundedByAccountAndContext(t *testing.T) {
	c := approvalPost()
	b := Board{Cards: []Card{c, {Kind: "post", Account: "other", Body: "Wrong account"}, {Kind: "message", Account: c.Account, Body: "Wrong channel"}, {Kind: "post", Account: c.Account, Network: "x", Body: "Wrong network"}}}
	b.Strategy.Posts = map[string]strategyPost{"private": {Network: "", Body: "Private post"}, "public": {Network: "", Public: true, Body: "Public thought."}}
	if got := b.recentWriting(c); !slices.Equal(got, []string{c.Body, "Public thought."}) {
		t.Fatal(got)
	}
	c.Kind = "reply"
	b.Cards = append(b.Cards, Card{Kind: "reply", Account: c.Account, URL: "other", Body: "Another conversation"})
	if got := b.recentWriting(c); len(got) != 0 {
		t.Fatal(got)
	}
	c.Kind = "message"
	if got := b.recentWriting(c); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestCreativePersonalizeBeyondSix(t *testing.T) {
	r, _ := socialRig(t, "reply")
	r.st.Settings.AIKey = "fixture"
	b := &r.st.Real
	original := b.Cards[0]
	for i := 1; i < 8; i++ {
		c := original
		c.URL = fmt.Sprintf("%s?commentUrn=urn:li:comment:(activity:12345678,%d)", fixturePost, 400+i)
		c.EvidenceID = fmt.Sprint(i)
		if err := b.add(c, r.clock); err != nil {
			t.Fatal(err)
		}
	}
	calls := 0
	err := r.personalize(context.Background(), r.clock, r.st.Settings, replyTestWriter(func(brief editor.Brief) editor.Draft {
		calls++
		return editor.Draft{Body: fmt.Sprintf("Could we look at example %d together?", calls)}
	}))
	if err != nil || calls != 8 {
		t.Fatal(calls, err)
	}
	for _, c := range b.Cards {
		if c.Status != "review" || c.Rev != 2 || c.Body == original.Body {
			t.Fatal(c)
		}
	}
}

// Exercise the actual write and Studio commands through an offline writer.
// Even an intentional follow-up with the same wording should reach review,
// where only the owner can approve it.
func TestCreativeDraftAndNewVisualJourney(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCreativeDraftAndNewVisualJourney")
}
