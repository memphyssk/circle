package app

import (
	"strings"
	"testing"
	"time"
)

func xReviewPost() Card {
	c := approvalPost()
	c.Network, c.Account, c.Comment, c.Body = "x", xReaderSelf, c.URL, "How would you check out using only a keyboard?"
	return c
}

func TestXPairingBindsOnlyXPostsAndKeepsExistingPair(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXPairingBindsOnlyXPostsAndKeepsExistingPair")
}

func TestXApprovalRouteCannotChange(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXApprovalRouteCannotChange")
}

func TestXSharedCapacityWithIndependentOriginals(t *testing.T) {
	b := Board{}
	now := time.Now()
	for _, network := range []string{"", "x"} {
		for i := 0; i < 4; i++ {
			if err := b.add(Card{Kind: "post", Network: network}, now); err != nil {
				t.Fatal(err)
			}
		}
		if b.add(Card{Kind: "post", Network: network}, now) == nil {
			t.Fatal("fifth original")
		}
	}
	for i := 0; i < 12; i++ {
		if err := b.add(Card{Kind: "comment"}, now); err != nil {
			t.Fatal(err)
		}
	}
	b.Cards[0].Status = "denied"
	if b.add(Card{Network: "x", Kind: "comment"}, now) == nil || len(b.Cards) != 20 {
		t.Fatal("exceeded the shared daily budget")
	}
}

func TestXUnpairAndRevokeDoNotTouchOtherProviders(t *testing.T) {
	for _, net := range []string{"x", "linkedin"} {
		t.Run(net, func(t *testing.T) {
			r := newXReaderFixture(t)
			b := &r.st.Real
			b.Items = []Observation{readerPeerItem("post", r.clock), {URL: fixturePost, Kind: "post", Profile: member}}
			b.XSamples, b.Samples = "X writing", "LinkedIn writing"
			b.People = []Person{{Star: true, Profile: member, XProfile: xReaderPeer, Following: true, Follower: true}}
			for _, v := range []Card{xReviewPost(), approvalPost()} {
				if err := b.add(v, r.clock); err != nil {
					t.Fatal(err)
				}
				c := &b.Cards[len(b.Cards)-1]
				c.At = r.clock.Add(time.Hour).UnixMilli()
				c.Status = "approved"
				c.Expires = c.At + 600000
				c.ApprovedHash = c.hash()
			}
			b.Cards = append(b.Cards, Card{Kind: "email", Status: "approved", Day: day(r.clock), At: r.clock.Add(time.Hour).UnixMilli()})
			r.do(t, "options", Params{Live: true, Write: net == "x", XWrite: net != "x", Posts: 1, XPosts: 1})
			if net == "x" {
				r.do(t, "unlinkX", Params{Live: true})
			} else {
				r.do(t, "unlink", Params{Live: true})
			}
			for _, c := range b.Cards {
				if c.channel() == net && c.Status != "closed" || c.channel() != net && c.Status != "approved" {
					t.Fatal("revoked wrong approval")
				}
			}
			if len(b.Items) != 1 || strings.HasPrefix(b.Items[0].URL, xBase) == (net == "x") || (b.XSamples == "") != (net == "x") || (b.Samples == "") != (net == "linkedin") {
				t.Fatal("cleared wrong evidence")
			}
			if len(b.People) != 1 || !b.People[0].Star || b.People[0].Following != (net == "linkedin") {
				t.Fatal("bad contact cleanup")
			}
		})
	}
}

func TestXCatchUpReadsOnlyMissedNetworkAndDraftsOnce(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXCatchUpReadsOnlyMissedNetworkAndDraftsOnce")
}

func TestXSameSourceSeparatePostsAndVoice(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXSameSourceSeparatePostsAndVoice")
}

func TestXSuggestionsPreferDistinctKnownPeople(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXSuggestionsPreferDistinctKnownPeople")
}

func TestXMergedTopicsRetainOriginalEvidence(t *testing.T) {
	now := time.Now()
	x := readerPeerItem("post", now)
	x.Text = "I work on WCAG 2.2."
	li := x
	li.URL, li.Profile, li.ID, li.Date = fixturePost, member, "linkedin", now.Add(-4*time.Hour).Format(time.RFC3339)
	b := Board{Items: []Observation{li, x}}
	count := func(want int) {
		t.Helper()
		for _, v := range b.networkTopics(b.Items, now) {
			if v.Name == "WCAG 2.2" {
				if v.Now != want {
					t.Fatalf("people %d", v.Now)
				}
				if want == 1 && v.Evidence[0].URL != x.URL {
					t.Fatal("target route lost")
				}
				return
			}
		}
		t.Fatal("missing topic")
	}
	count(2)
	b.People = []Person{{Profile: li.Profile, XProfile: x.Profile}}
	count(1)
}

func TestXImpactPreservesVisibleZerosAndFirstReading(t *testing.T) {
	now := time.Now()
	published := now.Add(-60 * time.Hour)
	views, zero, later := 818, 0, 999
	o := Observation{Kind: "own", Profile: xReaderSelf, URL: xReaderPublished, Date: published.Format(time.RFC3339), Seen: published.Add(27 * time.Hour).UnixMilli(), Impressions: &views, Reactions: &zero}
	b := Board{Items: []Observation{o}}
	b.recordImpact(now)
	b.Items[0].Impressions = &later
	b.recordImpact(now)
	p := b.impactReport(now, "").Current
	if p.XObserved != 1 || p.XMeasured != 1 || p.XViews != 818 || p.XLikes != 0 || p.XLikeCount != 1 || p.XResponseCount != 0 || p.Measured != 0 {
		t.Fatal("changed snapshot or mixed counters")
	}
}

func TestXSeparateLatestReadingAndComparablePerformance(t *testing.T) {
	now := time.Now()
	post := now.Add(-80 * time.Hour).Truncate(time.Second)
	views, zero := 120, 0
	b := Board{Items: []Observation{{Kind: "own", Profile: xReaderSelf, URL: xReaderPublished, Date: post.Format(time.RFC3339), Seen: now.UnixMilli(), Impressions: &views, Reactions: &zero}}}
	b.recordImpact(now)
	p := b.impactReport(now, "").Current
	if p.XMeasured != 0 || p.XLatestViews != 120 || p.XLatestLikeCount != 1 || p.XLatestReplyCount != 0 || p.XLate != 1 {
		t.Fatal(p)
	}
	b.Items[0].Seen = post.Add(26 * time.Hour).UnixMilli()
	first := 15
	b.Items[0].Impressions = &first
	b.recordImpact(now)
	p = b.impactReport(now, "").Current
	if p.XViews != 15 || p.XLatestViews != 120 || p.XLate != 0 {
		t.Fatal(p)
	}
}
