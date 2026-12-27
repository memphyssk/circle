package app

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func threadPreview() Card {
	p := xReviewPost()
	p.Thread = []string{"Start with a checkout and try to use it without a mouse.", "Which step would you change first?"}
	return p
}

// The fixture is an in-process Sender. The live branch is exercised without
// an installed extension, a signed-in session, or any calls to a provider.
func reviewRig(t *testing.T, cards ...Card) (*approvalRig, Params) {
	t.Helper()
	r := newXReaderFixture(t)
	if err := r.mutate(func(_ *State, b *Board) error {
		for _, c := range cards {
			if err := b.add(c, r.clock); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	c := r.st.Real.Cards[0]
	return r, Params{Live: true, ID: c.ID, Rev: c.Rev}
}

func threadReceipt(n int) string { return fmt.Sprintf("%s/status/%d", xReaderSelf, 82000+n) }

func TestReviewThreadDurableParentChain(t *testing.T) {
	skipLegacyContract(t)
	for _, link := range []bool{true, false} {
		t.Run(fmt.Sprintf("source=%v", link), func(t *testing.T) {
			c := threadPreview()
			if !link {
				c.URL, c.Comment = "", ""
			}
			r, p := reviewRig(t, c)
			next := 0
			normal := r.transform
			r.transform = func(cmd Object, res *Reply) {
				normal(cmd, res)
				if cmd["kind"] == "comment" {
					res.URL = threadReceipt(next)
					next++
				}
			}
			r.do(t, "approve", p)
			parts := slices.Clone(c.Thread)
			if link {
				parts = append(parts, c.Comment)
			}
			done := r.check(t, "confirmed", 2+len(parts))
			if done.Permalink != xReaderPublished || done.ApprovedHash == "" || done.hash() != done.ApprovedHash || len(done.ThreadReceipts) != len(parts) {
				t.Fatal("approval or receipts lost")
			}
			if r.frames[0].Object["type"] != "attachment" || r.frames[1].Object["body"] != c.Body || r.frames[1].Object["kind"] != "post" {
				t.Fatal("wrong parent frame")
			}
			parent, text := xReaderPublished, c.Body
			for i, body := range parts {
				f := r.frames[i+2]
				cmd, v := f.Object, f.persisted
				thread, _ := cmd["thread"].(bool)
				if v.Status != "linking" || v.Permalink != xReaderPublished || v.ApprovedHash != done.ApprovedHash || v.hash() != done.ApprovedHash || !slices.Equal(v.ThreadReceipts, done.ThreadReceipts[:i]) {
					t.Fatalf("entry %d dispatched before previous receipt was durable", i)
				}
				if cmd["account"] != xReaderSelf || cmd["installation"] != fixtureInstall || cmd["kind"] != "comment" || cmd["author"] != xReaderSelf || cmd["url"] != parent || cmd["targetText"] != text || cmd["body"] != body || thread != (i < len(c.Thread)) || done.ThreadReceipts[i] != threadReceipt(i) {
					t.Fatalf("entry %d differs from the approved chain: %v", i, cmd)
				}
				parent, text = threadReceipt(i), body
			}
			r.reject(t, "approve", p)
			r.check(t, "confirmed", 2+len(parts))
		})
	}
}

func TestReviewThreadStopsAtUnverifiedDelivery(t *testing.T) {
	skipLegacyContract(t)
	for _, tc := range []struct {
		name, expected        string
		failAt, frames, saved int
		change                func(*Reply)
	}{
		{"rejected parent", "failed", 0, 2, 0, func(x *Reply) { x.Status = "error" }},
		{"unverified parent", "unknown", 0, 2, 0, func(x *Reply) { x.Status = "unknown" }},
		{"missing receipt", "partial", 1, 3, 0, func(x *Reply) { x.Receipt = "" }},
		{"wrong owner", "partial", 1, 3, 0, func(x *Reply) { x.URL = xReaderPost }},
		{"account changed", "partial", 1, 3, 0, func(x *Reply) { x.Account = xReaderPeer }},
		{"rejected child", "partial", 2, 4, 1, func(x *Reply) { x.Status = "error" }},
		{"unknown child", "partial", 2, 4, 1, func(x *Reply) { x.Status = "unknown" }},
		{"stale parent", "partial", 2, 4, 1, func(x *Reply) { x.Receipt = xReaderPublished }},
		{"parent replay", "partial", 2, 4, 1, func(x *Reply) { x.URL = xReaderPublished }},
		{"child replay", "partial", 2, 4, 1, func(x *Reply) { x.URL = threadReceipt(0) }},
		{"unknown source link", "partial", 3, 5, 2, func(x *Reply) { x.Status = "unknown" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, p := reviewRig(t, threadPreview())
			i := 0
			normal := r.transform
			r.transform = func(cmd Object, res *Reply) {
				normal(cmd, res)
				if i > 0 {
					res.URL = threadReceipt(i - 1)
				}
				if i == tc.failAt {
					tc.change(res)
				}
				i++
			}
			r.do(t, "approve", p)
			done := r.check(t, tc.expected, tc.frames)
			if len(done.ThreadReceipts) != tc.saved || tc.failAt > 0 && done.Permalink != xReaderPublished {
				t.Fatal("verified parent or partial receipt history lost")
			}
			for j, ref := range done.ThreadReceipts {
				if ref != threadReceipt(j) {
					t.Fatal("unexpected receipt")
				}
			}
			r.reject(t, "approve", p)
			r.check(t, tc.expected, tc.frames)
		})
	}
}

func TestReviewThreadReceiptStoreFailure(t *testing.T) {
	r, p := reviewRig(t, threadPreview())
	normal := r.transform
	r.transform = func(cmd Object, res *Reply) {
		normal(cmd, res)
		if cmd["kind"] == "comment" {
			r.store.mu.Lock()
			r.store.fail = "linking"
			r.store.mu.Unlock()
		}
	}
	r.do(t, "approve", p)
	done := r.check(t, "partial", 3)
	if done.Permalink != xReaderPublished || len(done.ThreadReceipts) != 0 || r.store.failures != 1 {
		t.Fatal("delivery continued after receipt persistence failed")
	}
	r.check(t, "partial", 3)
}

func TestReviewThreadValidationAndApprovalHash(t *testing.T) {
	skipLegacyContract(t)
	c := threadPreview()
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]string{
		{c.Body}, {""}, {c.Thread[0], c.Thread[0]}, {"Visit https://example.org/"}, {"A question for @person."}, {"We like " + strings.Repeat("🐦", 137)},
		{"This is one.", "This is two.", "This is three.", "This is four.", "This is five."},
	} {
		v := c
		v.Thread = bad
		if v.validate() == nil {
			t.Fatalf("invalid thread accepted %v", bad)
		}
	}
	liPost := approvalPost()
	liPost.Thread = c.Thread
	if liPost.validate() == nil {
		t.Fatal("thread on LinkedIn")
	}
	changed := threadPreview()
	slices.Reverse(changed.Thread)
	if changed.hash() == c.hash() {
		t.Fatal("thread order not bound to approval")
	}
	c.ThreadReceipts = []string{threadReceipt(0)}
	if c.hash() != threadPreview().hash() {
		t.Fatal("receipt invalidated the approval")
	}
	c = threadPreview()
	r, p := reviewRig(t, c)
	r.mu.Lock()
	r.busy["read"] = true
	r.mu.Unlock()
	r.do(t, "approve", p)
	r.mu.Lock()
	r.st.Real.Cards[0].Thread[1] = "This was never approved."
	delete(r.busy, "read")
	r.mu.Unlock()
	v := r.check(t, "review", 0)
	if v.ApprovedHash != "" || v.Rev != 2 {
		t.Fatal("changed approval was not revoked")
	}
}

func TestReviewBatchAtomic(t *testing.T) {
	skipLegacyContract(t)
	c := threadPreview()
	liPost := approvalPost()
	r, _ := reviewRig(t, liPost, c)
	first, second := r.st.Real.Cards[0], r.st.Real.Cards[1]
	a, b := cardKey{first.ID, 1}, cardKey{second.ID, 1}
	good := Params{Live: true, Selected: []cardKey{a, b}}
	for _, bad := range [][]cardKey{nil, {a, a}, {a, {ID: "missing", Rev: 1}}, make([]cardKey, 21)} {
		r.reject(t, "batch", Params{Live: true, Selected: bad})
	}
	edit := Params{Live: true, ID: b.ID, Rev: 1, Body: c.Body, Thread: []string{"Which part will the customer need to repeat?"}, Alt: c.Alt, Comment: c.Comment}
	r.do(t, "edit", edit)
	r.reject(t, "batch", good)
	check := func() {
		t.Helper()
		stored := r.settled(t, 0)
		for _, cards := range [][]Card{stored.Cards, r.st.Real.Cards} {
			if cards[1].Rev != 2 || !slices.Equal(cards[1].Thread, edit.Thread) {
				t.Fatal("thread edit lost in rollback")
			}
			for _, v := range cards {
				if v.ApprovedHash != "" || v.Approved != 0 || v.Status != "review" {
					t.Fatal("partial batch approval persisted")
				}
			}
		}
	}
	check()
	good.Selected[1].Rev++
	r.store.fail = "approved"
	r.reject(t, "batch", good)
	check()
	if r.store.failures != 1 {
		t.Fatal("did not reach durable commit")
	}
	r.store.fail = ""
	r.mu.Lock()
	r.busy["read"] = true
	r.mu.Unlock()
	r.do(t, "batch", good)
	r.reject(t, "batch", good)
	r.mu.Lock()
	var st State
	err := r.store.Load(&st)
	delete(r.busy, "read")
	// The background Tick cannot start a delivery after we release the lock.
	r.st.Paused = true
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range st.Real.Cards {
		if v.Status != "approved" || v.ApprovedHash != v.hash() || v.Approved == 0 {
			t.Fatal("batch missing an approval")
		}
	}
	r.settled(t, 0)
}
func TestReviewStudioTools(t *testing.T) {
	skipLegacyContract(t)
	c := xReviewPost()
	r, p := reviewRig(t, c)
	for _, entry := range []struct {
		method string
		count  int
	}{{"alternatives", 3}, {"thread", 2}} {
		result, err := r.Handle(entry.method, p)
		if err != nil {
			t.Fatal(err)
		}
		choices := result.(Object)["Bodies"].([]string)
		if len(choices) != entry.count {
			t.Fatal(choices)
		}
		seen := map[string]bool{c.Body: true}
		for _, s := range choices {
			if !editor.XValid(s) || seen[s] {
				t.Fatalf("invalid option %q", s)
			}
			seen[s] = true
		}
		current := r.check(t, "review", 0)
		if current.Body != c.Body || current.Rev != 1 || len(current.Thread) > 0 {
			t.Fatal("preview changed the active draft")
		}
		if entry.method == "thread" {
			edit := p
			edit.Body, edit.Comment, edit.Alt, edit.Thread = c.Body, c.Comment, c.Alt, choices
			r.do(t, "edit", edit)
			r.reject(t, "newArt", p)
			p.Rev++
		}
	}
	r.do(t, "newArt", p)
	revised := r.check(t, "review", 0)
	if revised.Rev != 3 || revised.ArtRevision != 1 || bytes.Equal(revised.Image, c.Image) || revised.Alt == c.Alt || revised.Body != c.Body || revised.Comment != c.Comment || len(revised.Thread) != 2 {
		t.Fatal("image regeneration changed the wrong fields")
	}
	r.reject(t, "approve", p)
	p.Rev++
	r.do(t, "adapt", p)
	both := r.settled(t, 0)
	if len(both.Cards) != 2 {
		t.Fatal("adaptation did not create a distinct approval card")
	}
	liPost := both.Cards[1]
	if both.Cards[0].hash() != revised.hash() || liPost.Network != "" || liPost.Kind != "post" || liPost.Status != "review" || liPost.Account != fixtureAccount || liPost.validate() != nil || liPost.URL != c.URL || !strings.Contains(liPost.Target, revised.Thread[0]) {
		t.Fatal("adaptation lost source context or changed the original")
	}
	r.reject(t, "thread", Params{Live: true, ID: liPost.ID, Rev: liPost.Rev})
}

func TestReviewMonitorScheduleAndProviderIsolation(t *testing.T) {
	skipLegacyContract(t)
	for _, degraded := range []bool{false, true} {
		t.Run(fmt.Sprintf("linkedinOffline=%v", degraded), func(t *testing.T) {
			r := newXReaderFixture(t)
			opts := Params{Live: true, Posts: 1, XPosts: 1, Write: true, XWrite: true, Auto: true, MonitorMinutes: 13}
			r.reject(t, "options", opts)
			opts.MonitorMinutes = 60
			r.do(t, "options", opts)
			r.st.Real.Last["daily"] = r.clock.Add(-time.Hour + time.Second).UnixMilli()
			r.Tick()
			r.settled(t, 0)
			r.clock = r.clock.Add(time.Second)
			normal := r.transform
			r.transform = func(cmd Object, res *Reply) {
				normal(cmd, res)
				if degraded && cmd["account"] == fixtureAccount {
					res.Status = "error"
				}
				if cmd["account"] == xReaderSelf && cmd["source"] == "notifications" {
					res.Items = []Observation{readerPeerItem("notification", r.clock)}
				}
			}
			want := 6
			if degraded {
				want = 4
			}
			r.Tick()
			done := r.settled(t, want)
			if done.Last["monitor"] != r.clock.UnixMilli() || len(done.Cards) != 1 || done.Cards[0].Status != "review" || done.Cards[0].Network != "x" || done.Cards[0].Kind != "comment" {
				t.Fatal("monitor missed a reply or acted without approval")
			}
			byAccount := map[string][]string{}
			for _, f := range r.frames {
				if f.Object["type"] != "read" {
					t.Fatal("monitor executed a write")
				}
				account := f.Object["account"].(string)
				byAccount[account] = append(byAccount[account], f.Object["source"].(string))
			}
			all := []string{"notifications", "own", "feed"}
			liSources := all
			if degraded {
				liSources = all[:1]
			}
			if !slices.Equal(byAccount[fixtureAccount], liSources) || !slices.Equal(byAccount[xReaderSelf], all) {
				t.Fatal(byAccount)
			}
			r.Tick()
			r.settled(t, want)
			r.clock = time.Date(r.clock.Year(), r.clock.Month(), r.clock.Day(), 21, 0, 0, 0, r.clock.Location())
			r.Tick()
			r.settled(t, want)
		})
	}
}

func TestReviewMonitorYieldsForApproval(t *testing.T) {
	r, _ := reviewRig(t, threadPreview())
	if err := r.monitor(context.Background()); err == nil {
		t.Fatal("monitor ran with automation disabled")
	}
	r.st.Settings.Auto = true
	r.st.Real.Cards[0].Status = "approved"
	r.st.Real.Cards[0].At = r.clock.Add(time.Minute).UnixMilli()
	if err := r.monitor(context.Background()); err != nil {
		t.Fatal(err)
	}
	r.settled(t, 0)
}

func TestReviewMergeNews(t *testing.T) {
	first := []editor.Story{{Title: "A", URL: "https://example.org/a#1"}, {Title: "No link"}}
	extra := []editor.Story{{Title: "Duplicate", URL: "https://example.org/a#2"}, {Title: "No link"}, {Title: "B", URL: "https://example.org/b"}}
	got := mergeNews(first, extra)
	if len(got) != 3 || got[0].Title != "A" || got[1].Title != "No link" || got[2].Title != "B" {
		t.Fatal(got)
	}
}

func TestReviewConnectionProposalIsLimitedAndGrounded(t *testing.T) {
	skipLegacyContract(t)
	now := time.Now()
	b := Board{}
	for i := 0; i < 3; i++ {
		author := fmt.Sprintf("Author %d", i)
		profile := fmt.Sprintf("https://www.linkedin.com/in/reviewer-%d/", i)
		b.person(author, "", profile)
		b.Items = append(b.Items, Observation{ID: fmt.Sprint(i), Kind: "post", Degree: 2, Profile: profile, Author: author, URL: fmt.Sprintf("https://www.linkedin.com/feed/update/urn:li:activity:9282382%d/", i), Text: "I learned something from this Orbit 2 code review.", Date: now.Add(-time.Hour).Format(time.RFC3339), Public: true})
	}
	b.People[0].Muted = true
	b.Items[1].Degree = 1
	b.proposeConnections(fixtureAccount, now)
	b.proposeConnections(fixtureAccount, now)
	if len(b.Cards) != 1 || b.Cards[0].Kind != "invitation" || b.Cards[0].Status != "review" || b.Cards[0].Profile != b.Items[2].Profile || !strings.Contains(b.Cards[0].Reason, b.Items[2].Text) {
		t.Fatalf("unexpected proposals %+v", b.Cards)
	}
	b.Cards[0].Status = "denied"
	b.proposeConnections(fixtureAccount, now.AddDate(0, 0, 1))
	if len(b.Cards) != 1 {
		t.Fatal("declined invitation proposed again")
	}
}
