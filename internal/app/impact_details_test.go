package app

import (
	"testing"
	"time"
)

func TestVerifiedDetailViewsStayInsideTheirOwnWindow(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestVerifiedDetailViewsStayInsideTheirOwnWindow")
}

func TestRecentActivityCountsDoNotInventDatesOrReactions(t *testing.T) {
	now := time.Now()
	n, z := 90, 0
	owner := "https://www.linkedin.com/in/example/"
	o := Observation{Profile: owner, URL: "https://www.linkedin.com/feed/update/urn:li:activity:654321/", Kind: "own", Seen: now.UnixMilli(), Impressions: &n}
	other := o
	other.Profile = "https://www.linkedin.com/in/other/"
	other.URL = "https://www.linkedin.com/feed/update/urn:li:activity:654322/"
	b := Board{Items: []Observation{o, o, other}}
	b.recordImpact(now)
	r := b.impactReport(now, owner)
	if r.RecentLinkedInPosts != 1 || r.RecentLinkedInImpressions != 90 || r.RecentLinkedInReactionPosts != 0 || r.Current.PostCount != 0 || len(b.Impact.Posts) > 0 {
		t.Fatal("undated post entered the comparison or counted twice")
	}
	b.Items[0].Reactions = &z
	if b.impactReport(now, owner).RecentLinkedInReactionPosts != 1 || b.impactReport(now.Add(25*time.Hour), owner).RecentLinkedInPosts != 0 {
		t.Fatal("zero reactions or expiry mishandled")
	}
}
