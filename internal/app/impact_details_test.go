package app

import (
	"testing"
	"time"
)

func TestVerifiedDetailViewsStayInsideTheirOwnWindow(t *testing.T) {
	skipLegacyContract(t)
	now := time.Now().Truncate(time.Second)
	for _, hours := range []int{9, 27, 51} {
		zero, n := 0, 9
		original := Observation{ID: "x:status:28700", Kind: "own", Author: "Owner", Text: "Example", Public: true, Profile: xReaderSelf, URL: xReaderPublished,
			Date: now.Add(-time.Duration(hours) * time.Hour).Format(time.RFC3339), Seen: now.UnixMilli(), Reactions: &zero}
		b := Board{Items: []Observation{original}, Last: map[string]int64{"x.own": now.UnixMilli()}}
		b.recordImpact(now)
		detail := original
		detail.ID = original.URL
		detail.Impressions = &n
		if hours > 48 {
			if len(b.missingViews(xReaderSelf, now)) != 0 || b.saveViews(original, detail, now) {
				t.Fatal("late detail accepted")
			}
			continue
		}
		if len(b.missingViews(xReaderSelf, now)) != 1 || len(b.missingViews(xReaderSelf, now.Add(3*time.Minute))) > 0 || len(b.missingViews(xReaderPeer, now)) > 0 {
			t.Fatal("profile scope lost")
		}
		for _, change := range []func(*Observation){
			func(o *Observation) { o.Profile = xReaderPeer }, func(o *Observation) { o.Date = now.Format(time.RFC3339) },
			func(o *Observation) { o.Public = false }, func(o *Observation) { o.ID = "other" }, func(o *Observation) { o.Impressions = nil },
			func(o *Observation) { o.URL = xReaderSelf + "/status/77777" },
		} {
			bad := detail
			change(&bad)
			if b.saveViews(original, bad, now) {
				t.Fatal("accepted conflicting detail")
			}
		}
		if !b.saveViews(original, detail, now.Add(time.Second)) || len(b.missingViews(xReaderSelf, now.Add(time.Second))) > 0 {
			t.Fatal("view evidence not stored")
		}
		b.Items[0].Seen = now.Add(2 * time.Second).UnixMilli()
		b.recordImpact(now.Add(2 * time.Second))
		v := b.Impact.X[impactID(original.URL)]
		if v.LastViews == nil || *v.LastViews != n || (v.Views != nil) != (hours == 27) || v.Latest.Likes == nil || *v.Latest.Likes != 0 {
			t.Fatal("latest and fixed counts mixed")
		}
		if hours == 27 && (v.ViewsSampled != now.Add(time.Second).UnixMilli() || v.Sampled != now.UnixMilli()) {
			t.Fatal("changed measurement time")
		}
	}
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
