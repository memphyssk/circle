package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func xReviewPost() Card {
	c := approvalPost()
	c.Network, c.Account, c.Comment, c.Body = "x", xReaderSelf, c.URL, "How would you check out using only a keyboard?"
	return c
}

func TestXPairingBindsOnlyXPostsAndKeepsExistingPair(t *testing.T) {
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, true)
	unpaired := xReviewPost()
	unpaired.Account = ""
	if err := r.st.Real.add(unpaired, r.clock); err != nil {
		t.Fatal(err)
	}
	r.reply(Reply{Type: "hello", Installation: fixtureInstall, Account: fixtureAccount, XAccount: xReaderSelf})
	r.reject(t, "pairX", Params{Live: true, Account: xReaderPeer, Write: true})
	r.do(t, "pairX", Params{Live: true, Account: xReaderSelf, Write: true})
	c := r.check(t, "review", 0)
	if c.Rev != 2 || c.Account != xReaderSelf || !r.paired() || !r.xPaired() || !r.st.Settings.XWrite || r.st.Settings.XPosts != 1 {
		t.Fatal("independent X pairing failed")
	}
	r.reject(t, "approve", Params{Live: true, ID: c.ID, Rev: 1})
	r.do(t, "approve", Params{Live: true, ID: c.ID, Rev: c.Rev})
	// The default test bridge impersonates LinkedIn. It cannot verify this X transaction.
	r.check(t, "unknown", 2)
	r.reject(t, "approve", Params{Live: true, ID: c.ID, Rev: c.Rev})
	r.check(t, "unknown", 2)
}

func TestXApprovalRouteCannotChange(t *testing.T) {
	skipLegacyContract(t)
	c := xReviewPost()
	before := c.hash()
	c.Network = ""
	if c.hash() == before {
		t.Fatal("changing network did not invalidate the approval")
	}
	for name, edit := range map[string]func(*Card){
		"bad link":               func(c *Card) { c.Comment = "Read " + c.URL },
		"oversize":               func(c *Card) { c.Body = "This is " + strings.Repeat("🤖", 137) },
		"no image":               func(c *Card) { c.Image = nil },
		"inline link":            func(c *Card) { c.Body += " " + c.URL },
		"direct mention":         func(c *Card) { c.Body += " @test" },
		"recipient substitution": func(c *Card) { c.Account = fixtureAccount },
		"unsupported operation":  func(c *Card) { c.Kind = "message" },
	} {
		t.Run(name, func(t *testing.T) {
			v := xReviewPost()
			edit(&v)
			if v.validate() == nil {
				t.Error("accepted invalid X package")
			}
		})
	}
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
	skipLegacyContract(t)
	r := newXReaderFixture(t)
	now := r.clock
	b := &r.st.Real
	b.News = []editor.Story{{Title: "The cost of cloud infrastructure", Published: now.Add(-time.Hour), Source: "Example", URL: "https://example.org/story"}}
	b.Last["daily"] = now.Add(-time.Hour).UnixMilli()
	b.Last["x.waiting"] = b.Last["daily"]
	b.xPerson("Bailey", xReaderPeer).Star = true
	r.st.Settings.XPosts = 1
	r.st.Settings.Auto = true
	normal := r.transform
	r.transform = func(cmd Object, out *Reply) {
		normal(cmd, out)
		kind := map[string]string{"notifications": "notification", "following": "following", "followers": "follower", "profile": "profile"}[cmd["source"].(string)]
		if kind != "" {
			out.Items = []Observation{readerPeerItem(kind, now)}
		}
	}
	r.Tick()
	done := r.settled(t, 6)
	if len(done.Cards) != 2 || done.Cards[0].Kind != "comment" || done.Cards[1].Kind != "post" || done.Cards[1].Comment != b.News[0].URL {
		t.Fatal("missed X catchup package")
	}
	for _, c := range done.Cards {
		if c.Status != "review" || c.Network != "x" || c.Account != xReaderSelf {
			t.Fatal("approval or channel mismatch")
		}
	}
	for _, f := range r.frames {
		if f.Object["type"] != "read" || f.Object["account"] != xReaderSelf {
			t.Fatal("catchup sent or refreshed a different provider")
		}
	}
	p := done.People[0]
	if p.XChecked == 0 || !p.Following || !p.Follower {
		t.Fatal("missed X profile or relationship")
	}
	r.Tick()
	r.settled(t, 6)
}

func TestXSameSourceSeparatePostsAndVoice(t *testing.T) {
	skipLegacyContract(t)
	r := newXReaderFixture(t)
	ctx := context.Background()
	p := Params{Title: "A cloud infrastructure upgrade", URL: "https://example.org/cloud", Source: "News"}
	for _, network := range []string{"", "x"} {
		p.Network = network
		if err := r.write(ctx, "generate", p); err != nil {
			t.Fatal(err)
		}
	}
	b := &r.st.Real
	if len(b.Cards) != 2 || b.Cards[0].Body == b.Cards[1].Body || b.Cards[1].Comment != p.URL || !editor.XValid(b.Cards[1].Body) {
		t.Fatal("drafts not tailored to destination")
	}
	if len(b.XVoice.Edits) != 1 || len(b.Voice.Edits) != 1 {
		t.Fatal("mixed writing profiles")
	}
}

func TestXSuggestionsPreferDistinctKnownPeople(t *testing.T) {
	skipLegacyContract(t)
	now := time.Now()
	b := Board{}
	o := readerPeerItem("post", now)
	o.Text = "How are you managing your cloud costs this year?"
	b.Items = []Observation{o}
	b.xSuggestions(xReaderSelf, now, true)
	if len(b.Cards) != 0 {
		t.Fatal("unrelated feed post")
	}
	p := b.xPerson(o.Author, o.Profile)
	p.Following = true
	p.Muted = true
	b.xSuggestions(xReaderSelf, now, true)
	if len(b.Cards) != 0 {
		t.Fatal("muted")
	}
	p.Muted = false
	b.xSuggestions(xReaderSelf, now, true)
	b.xSuggestions(xReaderSelf, now, true)
	if len(b.Cards) != 1 || b.Cards[0].URL != o.URL || !b.xTargetMatches(b.Cards[0]) {
		t.Fatal("duplicate or incorrect X suggestion")
	}
	b.Items[0].Text += " Edited."
	if b.xTargetMatches(b.Cards[0]) {
		t.Fatal("accepted edited target")
	}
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
