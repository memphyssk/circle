package app

import (
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

// Reconstruct two prior confirmed actions and an incoming comment through
// their normal ledger hooks. The next day's queue no longer contains them.
func followRig(t *testing.T) *approvalRig {
	t.Helper()
	r, _ := ideaSetup(t)
	planningOwner(t, r)
	b := &r.st.Real
	posted := r.clock.Add(-40 * time.Hour)
	reacted := posted.Add(3 * time.Hour)
	replied := reacted.Add(time.Hour)
	b.Items[0].Text = "GTA 6 release moved again. Does it change the economics of hardware upgrades?"
	b.Items = append(b.Items,
		Observation{Kind: "own", Author: "Owner", Profile: fixtureAccount, ID: "my-post", URL: fixturePost, Text: "The GTA 6 release is the wrong deadline for your hardware roadmap.", Date: posted.Format(time.RFC3339), Seen: posted.UnixMilli(), Public: true},
		Observation{Kind: "comment", Author: "Casey", Profile: b.People[0].Profile, ID: "their-reply", URL: fixturePost + "?commentUrn=urn:li:comment:(activity:1234567890,234)", Text: "How should hardware makers approach this?", Date: reacted.Format(time.RFC3339), Seen: reacted.UnixMilli(), Public: true},
	)
	b.People[0].Note = "PRIVATE contact notes"
	b.People[0].Star = true
	b.Cards = []Card{
		{ID: "mine", Status: "confirmed", Kind: "post", Account: fixtureAccount, Permalink: fixturePost, Created: posted.UnixMilli(), Day: day(posted), Body: b.Items[1].Text},
		{ID: "reply", Status: "confirmed", Kind: "reply", Profile: b.People[0].Profile, Account: fixtureAccount, Name: "Casey", Day: day(replied), Created: replied.UnixMilli(), URL: b.Items[2].URL, Permalink: fixturePost + "?commentUrn=urn:li:comment:(activity:1234567890,235)", Body: "A useful comparison is life before the change. PRIVATE detail."},
	}
	b.recordChanges(replied)
	b.Cards = nil
	return r
}

func followDraft(brief editor.IdeaBrief) []editor.Idea {
	return []editor.Idea{{PersonID: brief.People[0].ID, SourceID: brief.Sources[0].ID, Channel: "email", Subject: "Would you wait for the next release?", Body: "Hi Casey,\n\nI wonder if a moving deadline makes a hardware upgrade harder to justify. Would it change your answer?", Scenario: "A fresh release date", Reason: "Another perspective on upgrade timing."}}
}

func TestFollowThroughPostReplyAndNewStory(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFollowThroughPostReplyAndNewStory")
}

func TestFollowThroughNeedsSpecificFreshEvidenceAndRoom(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFollowThroughNeedsSpecificFreshEvidenceAndRoom")
}

func TestFollowThroughWriterCanAbstainAndCannotRedirect(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFollowThroughWriterCanAbstainAndCannotRedirect")
}

func TestFollowThroughCampaignPromotion(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFollowThroughCampaignPromotion")
}

func TestFollowThroughPrivateSourceAndNewerMail(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFollowThroughPrivateSourceAndNewerMail")
}

func TestFollowThroughHonorsHiddenIdeaAndTrackedLinks(t *testing.T) {
	r, _ := ideaSetup(t)
	b := &r.st.Real
	src := b.ideaSources(r.clock)[0]
	for _, o := range r.view()["Hub"].(hubState).Items {
		if o.Area == "ideas" && o.ID == src.ID {
			b.Hub.Marks = map[string]hubMark{o.Key: {Hidden: true, At: r.clock.UnixMilli()}}
		}
	}
	if !b.shareTaken(src, r.clock) {
		t.Fatal("hidden source eligible for automatic sharing")
	}
	b.Hub.Marks = nil
	if b.shareTaken(src, r.clock) {
		t.Fatal("restored source missing")
	}
	b.Cards = []Card{{Day: day(r.clock), Kind: "post", Status: "denied", URL: src.URL + "?utm_medium=app#tracking"}}
	if !b.shareTaken(src, r.clock) {
		t.Fatal("tracking parameters defeated duplicate detection")
	}
}
