package app

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"time"
)

const (
	xReaderSelf      = "https://x.com/circle_reader"
	xReaderPeer      = "https://x.com/reader_b"
	xReaderPost      = xReaderPeer + "/status/12345"
	xReaderPublished = xReaderSelf + "/status/28700"
)

func newXReaderFixture(t *testing.T) *approvalRig {
	t.Helper()
	r, _ := newApprovalRig(t, true)
	r.st.Settings.XInstallation = fixtureInstall
	r.st.Settings.XAccount = xReaderSelf
	r.st.Settings.XWrite = true
	r.reply(Reply{Type: "hello", Account: fixtureAccount, XAccount: xReaderSelf, Installation: fixtureInstall})
	r.transform = func(cmd Object, resp *Reply) {
		resp.Account = cmd["account"].(string)
		if cmd["type"] == "read" {
			resp.Status = "ok"
			return
		}
		if cmd["kind"] == "comment" {
			resp.URL = xReaderSelf + "/status/80000"
			resp.Receipt = cmd["url"].(string)
		} else {
			resp.URL = xReaderPublished
		}
	}
	return r
}

func readerPeerItem(kind string, now time.Time) Observation {
	item := Observation{Kind: kind, Author: "Bailey", Profile: xReaderPeer, Text: "I work on accessible design.", URL: xReaderPost, Public: true, Date: now.Add(-time.Hour).Format(time.RFC3339)}
	if kind == "profile" || kind == "following" || kind == "follower" {
		item.Public = false
		item.URL = xReaderPeer
		item.Date = ""
	}
	item.ID = kind + ":" + item.URL
	return item
}
func TestXReaderCanonicalIdentity(t *testing.T) {
	for _, s := range []string{"reader_b", "@Reader_B", " HTTPS://X.COM/Reader_b/ ", xReaderPeer} {
		if normalizeXProfile(s) != xReaderPeer {
			t.Errorf("did not normalize %q", s)
		}
	}
	for _, s := range []string{"", "/name", "@@name", "@K", "https://x.com/@name", "https://x.com/?q", "https://x.com/name/?", "https://x.com@elsewhere.com/name", "http://x.com/name", "https://www.x.com/name", "https://x.com/name//", "@home", "notifications", "@sTaTuS", "hashtag", "I", "a234567890123456", "https://x.com/name%2F", "https://x.com/../a", "a+b", xReaderPost, fixtureAccount} {
		if normalizeXProfile(s) != "" {
			t.Errorf("accepted %q", s)
		}
	}
	for _, s := range []string{xReaderPost + "/", xReaderPost + "?", xReaderPost + "/photo/1", xReaderPeer + "/status/-5", xReaderPeer + "/status/" + strings.Repeat("9", 23), xReaderSelf + "/status/12345", fixturePost} {
		if xOwnedStatus(s, xReaderPeer) {
			t.Errorf("accepted wrong status %q", s)
		}
	}
}

func TestXReaderSessionTransitions(t *testing.T) {
	skipLegacyContract(t)
	for _, mode := range []string{"profile", "installation", "unavailable", "linkedin changed"} {
		t.Run(mode, func(t *testing.T) {
			r := newXReaderFixture(t)
			r.st.Real.Cards = []Card{
				{ID: "xcard", Kind: "post", Network: "x", Account: xReaderSelf, Status: "approved", ApprovedHash: "xhash", Rev: 1},
				{ID: "licard", Kind: "post", Account: fixtureAccount, Status: "approved", ApprovedHash: "lihash", Rev: 1},
			}
			next := Reply{Type: "hello", Account: fixtureAccount, XAccount: xReaderSelf, Installation: fixtureInstall}
			switch mode {
			case "profile":
				next.XAccount = xReaderPeer
			case "installation":
				next.Installation = "another"
			case "unavailable":
				next.XAccount = ""
			case "linkedin changed":
				next.Account = li + "in/someone-else/"
			}
			r.reply(next)
			if r.xPaired() != (mode == "linkedin changed") {
				t.Fatal("X used another identity")
			}
			if r.paired() != (mode != "linkedin changed" && mode != "installation") {
				t.Fatal("LinkedIn availability changed unexpectedly")
			}
			r.reply(Reply{Type: "hello", Account: fixtureAccount, XAccount: xReaderSelf, Installation: fixtureInstall})
			if !r.paired() || !r.xPaired() {
				t.Fatal("reconnect missed")
			}
			if r.st.Real.Cards[1].ApprovedHash != "lihash" {
				t.Fatal("X cleared LinkedIn review")
			}
			card := r.st.Real.Cards[0]
			if mode == "profile" || mode == "installation" {
				if card.Status != "review" || card.ApprovedHash != "" || card.Rev != 2 {
					t.Fatal("account switch retained X approval")
				}
				var saved State
				if err := r.store.Load(&saved); err != nil || saved.Real.Cards[0].Status != "review" {
					t.Fatal("revocation was not persisted")
				}
			} else if card.Status != "approved" {
				t.Fatal("unrelated change cleared X approval")
			}
		})
	}
}

func TestXReaderProvidersDoNotShareAuthority(t *testing.T) {
	skipLegacyContract(t)
	r := newXReaderFixture(t)
	ctx := context.Background()
	for _, cmd := range []Object{
		{"type": "read", "account": xReaderSelf, "url": li + "feed/"},
		{"type": "read", "account": fixtureAccount, "url": xBase + "home"},
		{"type": "read", "account": xReaderSelf, "url": "https://x.com.evil.example/home"},
		{"type": "read", "account": xReaderPeer, "url": xBase + "home"},
	} {
		if _, err := r.exchange(ctx, cmd, nil, r.clock.Add(time.Minute).UnixMilli()); err == nil {
			t.Error("routed cross-account request")
		}
	}
	r.st.Settings.XWrite = false
	cmd := Object{"type": "execute", "kind": "post", "account": xReaderSelf, "url": xBase + "home"}
	if _, err := r.exchange(ctx, cmd, []byte("unsafe"), r.clock.Add(time.Minute).UnixMilli()); err == nil || len(r.frames) != 0 {
		t.Fatal("LinkedIn write granted X permission")
	}
	r.reply(Reply{Type: "hello", Installation: fixtureInstall, XAccount: xReaderSelf})
	if err := r.readX(ctx, "feed", ""); err != nil {
		t.Fatal(err)
	}
	if err := r.read(ctx, "feed", ""); err == nil || len(r.frames) != 1 {
		t.Fatal("X-only connection granted LinkedIn access")
	}
}

func TestXReaderFollowingFollowersAndStarChecks(t *testing.T) {
	skipLegacyContract(t)
	r := newXReaderFixture(t)
	b := &r.st.Real
	p := b.xPerson("Talk attendee", xReaderPeer)
	p.Note = "Reminder from my notes."
	r.transform = func(cmd Object, rp *Reply) {
		rp.Account, rp.Status = xReaderSelf, "ok"
		src := cmd["source"].(string)
		if src == "followers" {
			src = "follower"
		}
		it := readerPeerItem(src, r.clock)
		rp.Items = []Observation{it, it}
	}
	ctx := context.Background()
	for i, s := range []string{"following", "followers"} {
		if err := r.readX(ctx, s, ""); err != nil {
			t.Fatal(err)
		}
		if r.frames[i].Object["url"] != xReaderSelf+"/"+s || b.Last["x."+s] != r.clock.UnixMilli() {
			t.Fatal("wrong target or freshness")
		}
		if i == 0 && b.People[0].Follower {
			t.Fatal("following was mistaken for reciprocal connection")
		}
	}
	if len(b.Items) != 0 || len(b.People) != 1 || !p.Follower || !p.Following || p.Note != "Reminder from my notes." || p.Name != "Talk attendee" {
		t.Fatal("lost or duplicated observed contact")
	}
	if r.readX(ctx, "profile", xReaderPeer) == nil {
		t.Fatal("read unstarred profile")
	}
	p.Star, p.Muted = true, true
	if r.readX(ctx, "profile", xReaderPeer) == nil {
		t.Fatal("read muted profile")
	}
	p.Muted = false
	if r.readX(ctx, "profile", fixtureAccount) == nil {
		t.Fatal("read LinkedIn URL via X")
	}
	if err := r.readX(ctx, "profile", xReaderPeer); err != nil {
		t.Fatal(err)
	}
	if p.XChecked != r.clock.UnixMilli() || p.Checked != 0 || len(r.frames) != 3 || r.frames[2].Object["url"] != xReaderPeer || len(b.Items) != 1 || b.Items[0].Public {
		t.Fatal("wrong starred visit or public bio")
	}
}

func TestXReaderCoalescesStatusesAndRevokesChangedDraft(t *testing.T) {
	skipLegacyContract(t)
	r := newXReaderFixture(t)
	b := &r.st.Real
	it := readerPeerItem("post", r.clock)
	b.Items = []Observation{{ID: it.ID, URL: fixturePost, Profile: fixtureAccount, Text: "LinkedIn original."}}
	r.transform = func(cmd Object, resp *Reply) {
		resp.Account, resp.Status = xReaderSelf, "ok"
		resp.Items = []Observation{it, it}
	}
	read := func(source string) {
		t.Helper()
		if err := r.readX(context.Background(), source, ""); err != nil {
			t.Fatal(err)
		}
		if b.Items[0].URL != fixturePost || b.Items[0].Text != "LinkedIn original." || len(b.Items) != 2 || len(b.People) != 1 {
			t.Fatal("cross-network collision or duplicate evidence")
		}
	}
	read("feed")
	if b.People[0].Follower || b.People[0].Following || b.People[0].Profile != "" || b.People[0].XProfile != xReaderPeer {
		t.Fatal("misclassified feed author")
	}
	it.Kind, it.ID = "notification", "changed-renderer-id"
	read("notifications")
	it.Kind = "post"
	read("feed")
	if b.Items[1].Kind != "notification" {
		t.Fatal("feed refresh hid a reply")
	}
	b.Cards = []Card{{Network: "x", Kind: "comment", Name: it.Author, URL: it.URL, Account: xReaderSelf, Profile: it.Profile, Target: it.Text, EvidenceID: b.Items[1].ID, Status: "approved", ApprovedHash: "abc", Rev: 1}}
	it.Text = "The post changed after approval."
	read("feed")
	if b.Cards[0].ApprovedHash != "" || b.Cards[0].Status != "closed" {
		t.Fatal("replaced original retained approval")
	}
}

func TestXReaderOnlyOwnPublicSamples(t *testing.T) {
	skipLegacyContract(t)
	r := newXReaderFixture(t)
	r.st.Real.Samples = "Existing LinkedIn style"
	r.transform = func(cmd Object, resp *Reply) {
		resp.Account, resp.Status = xReaderSelf, "ok"
		peer := readerPeerItem("own", r.clock)
		own := peer
		own.URL, own.Profile, own.Text, own.Author = xReaderPublished, xReaderSelf, "This is the first public X sample.", "Alex"
		private := own
		private.URL, private.Text, private.Public = xReaderSelf+"/status/123", "Protected text.", false
		resp.Items = []Observation{peer, own, private, own}
	}
	if err := r.readX(context.Background(), "own", ""); err != nil {
		t.Fatal(err)
	}
	b := r.st.Real
	if b.XSamples != "This is the first public X sample." || b.Samples != "Existing LinkedIn style" || len(b.People) != 0 || len(b.Items) != 2 {
		t.Fatal("samples from other account or provider")
	}
	r.st.Real.XSamples = "Selected X examples only."
	if err := r.readX(context.Background(), "own", ""); err != nil {
		t.Fatal(err)
	}
	if r.st.Real.XSamples != "Selected X examples only." {
		t.Fatal("own refresh duplicated a deselected sample")
	}
}

func TestXReaderRejectsUnverifiedEvidence(t *testing.T) {
	skipLegacyContract(t)
	now := time.Now()
	good := readerPeerItem("post", now)
	for name, edit := range map[string]func(*Observation){
		"wrong author":    func(o *Observation) { o.Profile = xReaderSelf },
		"wrong parent":    func(o *Observation) { o.URL = xReaderPublished },
		"route suffix":    func(o *Observation) { o.URL += "/media" },
		"LinkedIn origin": func(o *Observation) { o.Profile = fixtureAccount; o.URL = fixturePost },
		"nonpublic":       func(o *Observation) { o.Public = false },
		"untrusted kind":  func(o *Observation) { o.Kind = "notification" },
		"empty body":      func(o *Observation) { o.Text = " " },
		"undated garbage": func(o *Observation) { o.Date = "yesterday" },
		"oversized":       func(o *Observation) { o.Text = strings.Repeat("a", 5001) },
		"counter spoof":   func(o *Observation) { n := 10; o.Reactions = &n },
	} {
		t.Run(name, func(t *testing.T) {
			o := good
			edit(&o)
			if _, ok := xEvidence(o, "feed", xBase+"home", xReaderSelf, now); ok {
				t.Fatal("malformed evidence accepted")
			}
		})
	}
}

func TestXReaderDropsMismatchedOrInterruptedResults(t *testing.T) {
	skipLegacyContract(t)
	for _, mode := range []string{"reply", "hello", "oversize", "paused", "wrong-profile"} {
		t.Run(mode, func(t *testing.T) {
			r := newXReaderFixture(t)
			r.transform = func(_ Object, resp *Reply) {
				resp.Account, resp.Status = xReaderSelf, "ok"
				resp.Items = []Observation{readerPeerItem("post", r.clock)}
				switch mode {
				case "reply":
					resp.Account = fixtureAccount
				case "hello":
					r.reply(Reply{Type: "hello", Account: fixtureAccount, XAccount: xReaderPeer, Installation: fixtureInstall})
				case "oversize":
					resp.Items = make([]Observation, 501)
				case "paused":
					resp.Status = "paused"
				case "wrong-profile":
					resp.Items[0].URL = xReaderPublished
				}
			}
			if r.readX(context.Background(), "feed", "") == nil {
				t.Fatal("invalid response succeeded")
			}
			if r.st.Real.Last["x.feed"] > 0 || r.st.Paused != (mode == "paused") {
				t.Fatal("advanced cursor or failed to pause")
			}
			if mode != "paused" && len(r.st.Real.People) > 0 {
				t.Fatal("stored unverified contacts")
			}
		})
	}
}

func TestXReaderSeparateRetention(t *testing.T) {
	b := Board{}
	for i := 0; i < 2010; i++ {
		for _, url := range []string{fixturePost, xReaderPost} {
			b.Items = append(b.Items, Observation{ID: fmt.Sprint(i), URL: url})
		}
	}
	b.trimEvidence()
	if len(b.Items) != 4000 || b.Items[0].ID != "10" || b.Items[1].ID != "10" || b.Items[3999].ID != "2009" {
		t.Fatal("networks evicted each other's history")
	}
}

// Exercise the transport with the same in-flight approval as dispatch.
func stageXReaderApproval(r *approvalRig, c *Card) {
	c.ID = id()
	c.Day = day(r.clock)
	c.Status = "sending"
	c.ApprovedHash = c.hash()
	r.st.Real.Cards = []Card{*c}
}
func TestXReaderConfirmedPostAndSourceReply(t *testing.T) {
	skipLegacyContract(t)
	r := newXReaderFixture(t)
	c := approvalPost()
	c.Network, c.Account, c.Comment = "x", xReaderSelf, "https://example.org/article"
	c.Body = "How do you test a full checkout with just the keyboard?"
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	c.Approved, c.Expires = r.clock.UnixMilli(), r.clock.Add(time.Minute).UnixMilli()
	stageXReaderApproval(r, &c)
	s, _, ref := r.sendX(context.Background(), c, false)
	if s != "confirmed" || ref != xReaderPublished || len(r.frames) != 2 {
		t.Fatal("post receipt missing")
	}
	img, post := r.frames[0].Object, r.frames[1].Object
	if img["chunk"] != base64.StdEncoding.EncodeToString(c.Image) || img["id"] != post["id"] || img["account"] != xReaderSelf || post["imageSHA256"] != digest(c.Image) || post["altText"] != c.Alt || post["url"] != xBase+"home" || post["body"] != c.Body || post["audience"] != "default" || post["approved"] != c.Approved {
		t.Fatal("image or post changed in transit")
	}
	c.Permalink = ref
	r.st.Real.Cards[0].Status, r.st.Real.Cards[0].Permalink = "linking", ref
	s, _, ref = r.sendX(context.Background(), c, true)
	if s != "confirmed" || ref == xReaderPublished || len(r.frames) != 3 {
		t.Fatal("author reply not confirmed")
	}
	comment := r.frames[2].Object
	if comment["url"] != xReaderPublished || comment["body"] != c.Comment || comment["targetText"] != c.Body || comment["author"] != xReaderSelf || comment["profile"] != xReaderSelf || comment["id"] == post["id"] {
		t.Fatal("source reply not bound to published parent")
	}
	for _, bad := range []string{"https://user@example.org/abc", "https://example.org:8443/abc", "Source https://example.org", "http://example.org/", "https://example.org/abc\nsecond line"} {
		c.Comment = bad
		if s, _, _ := r.sendX(context.Background(), c, true); s != "failed" || len(r.frames) != 3 {
			t.Fatal("invalid source released")
		}
	}
}

func TestXReaderReplyReceipts(t *testing.T) {
	skipLegacyContract(t)
	for _, mode := range []string{"confirmed", "wrong-parent", "wrong-owner", "same-status", "missing", "error"} {
		t.Run(mode, func(t *testing.T) {
			r := newXReaderFixture(t)
			c := Card{Network: "x", Kind: "comment", Account: xReaderSelf, URL: xReaderPost, Profile: xReaderPeer, Name: "Bailey", EvidenceID: "x:status:12345", Target: "Public thought.", Body: "How did you test that?", Approved: r.clock.UnixMilli(), Expires: r.clock.Add(time.Minute).UnixMilli()}
			r.transform = func(cmd Object, resp *Reply) {
				resp.URL, resp.Account, resp.Receipt = xReaderPublished, xReaderSelf, xReaderPost
				switch mode {
				case "wrong-parent":
					resp.Receipt = xReaderPost + "0"
				case "same-status":
					resp.URL = xReaderSelf + "/status/12345"
				case "wrong-owner":
					resp.URL = xReaderPost
				case "missing":
					resp.URL = ""
				case "error":
					resp.Status = "error"
				}
			}
			item := readerPeerItem("post", r.clock)
			item.ID, item.Text = c.EvidenceID, c.Target
			r.st.Real.Items = []Observation{item}
			stageXReaderApproval(r, &c)
			status, _, ref := r.sendX(context.Background(), c, false)
			want := "unknown"
			if mode == "confirmed" {
				want = "confirmed"
			}
			if mode == "error" {
				want = "failed"
			}
			if status != want || (ref == xReaderPublished) != (mode == "confirmed") || len(r.frames) != 1 {
				t.Fatal("unverified receipt used")
			}
			cmd := r.frames[0].Object
			if cmd["url"] != xReaderPost || cmd["targetText"] != c.Target || cmd["profile"] != xReaderPeer || cmd["author"] != c.Name || cmd["body"] != c.Body {
				t.Fatal("reply target changed")
			}
		})
	}
}

// One extension serves both sites. Simulate a slow read, approve a post during
// that read, and verify neither a second read nor a write can interleave.
func TestXReaderSerializesAcrossProviders(t *testing.T) {
	r := newXReaderFixture(t)
	post := approvalPost()
	post.Network, post.Account, post.Name = "x", xReaderSelf, "Your X account"
	post.Body, post.Comment = "Can you check out with just the keyboard?", post.URL
	if err := r.st.Real.add(post, r.clock); err != nil {
		t.Fatal(err)
	}
	card := r.st.Real.Cards[0]
	entered, release := make(chan struct{}), make(chan struct{})
	normal := r.transform
	r.transform = func(cmd Object, response *Reply) {
		if cmd["type"] == "read" {
			select {
			case <-entered:
			default:
				close(entered)
			}
			<-release
		}
		normal(cmd, response)
	}
	func() {
		defer close(release)
		p := Params{Live: true, Source: "feed"}
		r.do(t, "readX", p)
		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			t.Fatal("read never started")
		}
		r.reject(t, "read", p)
		r.reject(t, "readX", p)
		r.do(t, "approve", Params{Live: true, ID: card.ID, Rev: card.Rev})
		r.Tick()
		r.mu.Lock()
		defer r.mu.Unlock()
		if len(r.frames) != 1 || r.frames[0].Object["type"] != "read" || r.st.Real.Cards[0].Status != "approved" {
			t.Fatal("approval overtook active read")
		}
	}()
	deadline := time.Now().Add(3 * time.Second)
	for {
		r.mu.Lock()
		finished := !r.busy["readX"]
		r.mu.Unlock()
		if finished {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("read did not finish")
		}
		time.Sleep(time.Millisecond)
	}
	done := r.check(t, "confirmed", 4)
	if done.Permalink != xReaderPublished || r.frames[1].persisted.Status != "sending" || r.frames[3].persisted.Status != "linking" || r.frames[3].Object["url"] != done.Permalink {
		t.Fatal("published parent and approved source reply were not serialized")
	}
}
