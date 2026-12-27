package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func retryView(t *testing.T, r *approvalRig, key string) Card {
	t.Helper()
	raw, e := r.Handle("state", Params{})
	if e != nil {
		t.Fatal(e)
	}
	var state struct{ Cards []Card }
	if err := json.Unmarshal(raw.(json.RawMessage), &state); err != nil {
		t.Fatal(err)
	}
	for _, c := range state.Cards {
		if c.ID == key {
			if c.RetrySeal != "" || c.RetryFrom != "" || c.ApprovedHash != "" {
				t.Fatal("internal delivery authority projected")
			}
			return c
		}
	}
	t.Fatal("delivery disappeared from Review")
	return Card{}
}

func failedXReply(t *testing.T) (*approvalRig, Params) {
	t.Helper()
	r := newXReaderFixture(t)
	item := readerPeerItem("post", r.clock)
	r.st.Real.Items = []Observation{item}
	c := Card{Kind: "comment", Network: "x", Profile: item.Profile, Target: item.Text, Name: item.Author, Account: xReaderSelf, URL: item.URL, EvidenceID: item.ID, Body: "Which step surprised you?"}
	if e := r.st.Real.add(c, r.clock); e != nil {
		t.Fatal(e)
	}
	p := Params{Live: true, ID: r.st.Real.Cards[0].ID, Rev: 1}
	normal := r.transform
	r.transform = func(cmd Object, resp *Reply) {
		normal(cmd, resp)
		resp.Status, resp.URL, resp.Receipt, resp.Reason = "error", "", "", oldXAudienceError
	}
	r.do(t, "approve", p)
	r.check(t, "failed", 1)
	r.transform = normal
	return r, p
}

func TestRetryFailedXReply(t *testing.T) {
	skipLegacyContract(t)
	for _, test := range []string{"same day", "midnight", "evidence rotated", "legacy"} {
		t.Run(test, func(t *testing.T) {
			r, p := failedXReply(t)
			r.mu.Lock()
			c := r.st.Real.Cards[0]
			r.clock = r.clock.Add(48 * time.Minute)
			if test != "same day" {
				r.clock = r.clock.AddDate(0, 0, 1)
			}
			if test == "evidence rotated" {
				r.st.Real.Items = nil
			}
			if test == "legacy" {
				r.st.Real.Cards[0].RetrySeal = ""
			}
			r.mu.Unlock()
			card := retryView(t, r, p.ID)
			if !card.CanRetry || card.RetryNeedsCheck || card.Status != "failed" || card.Result != oldXAudienceError {
				t.Fatalf("bad retry %v", card.RetryBlocked)
			}
			r.reject(t, "approve", p)
			r.reject(t, "retryDelivery", Params{Live: true, ID: p.ID, Rev: p.Rev + 1})
			r.do(t, "retryDelivery", p)
			r.reject(t, "retryDelivery", p)
			done := r.check(t, "confirmed", 2)
			if done.ID != c.ID || done.Day != day(r.clock) || done.Slot != 1 || done.At != 0 || done.Rev != 2 || done.Body != c.Body || done.Approved <= c.Approved || done.ApprovedHash == c.ApprovedHash || done.ApprovedHash != done.hash() {
				t.Fatal("changed card or missing fresh approval")
			}
			last := r.frames[1]
			if last.persisted.Status != "sending" || last.persisted.ApprovedHash != done.ApprovedHash || last.Object["retry"] != true || last.Object["agentic"] != true || last.Object["kind"] != "comment" || last.Object["url"] != c.URL || last.Object["body"] != c.Body || last.Object["targetText"] != c.Target || last.Object["id"] == r.frames[0].Object["id"] {
				t.Fatal("retry not bound to prior approved target")
			}
			if retryView(t, r, p.ID).CanRetry {
				t.Fatal("successful delivery offered again")
			}
			p.Rev = done.Rev
			r.reject(t, "retryDelivery", p)
			r.check(t, "confirmed", 2)
		})
	}
}

func TestRetryDeliveryRejectsInvalidOrStale(t *testing.T) {
	skipLegacyContract(t)
	for _, mode := range []string{"author", "changed body", "changed target", "muted", "identity", "permission", "paused", "approval missing", "daily cap", "duplicate", "save"} {
		t.Run(mode, func(t *testing.T) {
			r, p := failedXReply(t)
			r.mu.Lock()
			b := &r.st.Real
			c := &b.Cards[0]
			switch mode {
			case "author":
				b.Items[0].Author = "Different"
			case "changed body":
				c.Body = "Changed"
			case "changed target":
				b.Items[0].Text = "Changed"
			case "muted":
				b.People = []Person{{XProfile: xReaderPeer, Muted: true}}
			case "identity":
				r.Hello.XAccount = xReaderPeer
			case "permission":
				r.st.Settings.XWrite = false
			case "paused":
				r.st.Paused = true
			case "approval missing":
				c.ApprovedHash, c.RetrySeal = "", ""
			case "daily cap", "duplicate":
				r.clock = r.clock.AddDate(0, 0, 1)
				if mode == "duplicate" {
					if e := b.add(*c, r.clock); e != nil {
						t.Fatal(e)
					}
				} else {
					for i := 0; i < 20; i++ {
						if e := b.add(Card{Kind: "email"}, r.clock); e != nil {
							t.Fatal(e)
						}
					}
				}
			case "save":
				r.store.fail = "retrying"
			}
			r.mu.Unlock()
			if mode != "save" {
				v := retryView(t, r, p.ID)
				if v.CanRetry || v.RetryBlocked == "" {
					t.Fatal("offered stale retry")
				}
			}
			p.Allow = true
			r.reject(t, "retryDelivery", p)
			r.mu.Lock()
			defer r.mu.Unlock()
			if len(r.frames) != 1 || r.st.Real.card(p.ID).Status != "failed" {
				t.Fatal("retry leaked on rejection")
			}
		})
	}
}

func TestRetryVerifiedParentOnly(t *testing.T) {
	for _, site := range []string{"x", "linkedin"} {
		for _, outcome := range []string{"error", "unknown"} {
			t.Run(site+"/"+outcome, func(t *testing.T) {
				var r *approvalRig
				var p Params
				original := approvalPost()
				ref := fixturePost
				if site == "x" {
					original = xReviewPost()
					r, p = reviewRig(t, original)
					ref = xReaderPublished
				} else {
					r, p = newApprovalRig(t, true, original)
				}
				base := r.transform
				r.transform = func(cmd Object, res *Reply) {
					if base != nil {
						base(cmd, res)
					}
					if cmd["kind"] == "comment" {
						res.Status, res.Receipt, res.URL, res.Reason = outcome, "", "", "test"
					}
				}
				r.do(t, "approve", p)
				initial := "partial"
				if outcome == "unknown" {
					initial = "unknown"
				}
				r.check(t, initial, 3)
				v := retryView(t, r, p.ID)
				if !v.CanRetry || v.Permalink != ref || v.RetryNeedsCheck {
					t.Fatalf("unexpected recovery %s", v.RetryBlocked)
				}

				r.transform = base
				r.do(t, "retryDelivery", p)
				done := r.check(t, "confirmed", 4)
				f := r.frames[3]
				if done.Permalink != ref || f.persisted.Status != "linking" || f.Object["kind"] != "comment" || f.Object["url"] != ref || f.Object["body"] != original.Comment || f.Object["targetText"] != original.Body || (f.Object["retry"] == true) != (site == "x") {
					t.Fatal("retry tried to recreate the original or lost its URL")
				}
			})
		}
	}
}

func TestRetryResumeThread(t *testing.T) {
	skipLegacyContract(t)
	for at := 0; at < 3; at++ {
		for _, mode := range []string{"failed", "uncertain", "swapped receipt"} {
			t.Run(fmt.Sprint(at)+"/"+mode, func(t *testing.T) {
				r, p := reviewRig(t, threadPreview())
				base := r.transform
				replied := 0
				r.transform = func(cmd Object, res *Reply) {
					base(cmd, res)
					if cmd["kind"] != "comment" {
						return
					}
					if replied == at {
						res.Status, res.URL, res.Receipt = "error", "", ""
						if mode == "uncertain" {
							res.Status = "unknown"
						}
						return
					}
					res.URL = threadReceipt(replied)
					replied++
				}
				r.do(t, "approve", p)
				initial := r.check(t, "partial", 3+at)
				if len(initial.ThreadReceipts) != at {
					t.Fatal("lost receipts")
				}
				if mode == "swapped receipt" {
					r.mu.Lock()
					if at == 0 {
						r.st.Real.Cards[0].Permalink = threadReceipt(55)
					} else {
						r.st.Real.Cards[0].ThreadReceipts[0] = threadReceipt(55)
					}
					r.mu.Unlock()
					p.Allow = true
					r.reject(t, "retryDelivery", p)
					return
				}
				c := retryView(t, r, p.ID)
				if !c.CanRetry || c.RetryNeedsCheck {
					t.Fatalf("unexpected thread retry decision %s", c.RetryBlocked)
				}

				r.transform = func(cmd Object, res *Reply) { base(cmd, res); res.URL = threadReceipt(replied); replied++ }
				r.do(t, "retryDelivery", p)
				done := r.check(t, "confirmed", 6)
				if !slices.Equal(done.ThreadReceipts, []string{threadReceipt(0), threadReceipt(1), threadReceipt(2)}) || done.Permalink != xReaderPublished {
					t.Fatal("incorrect final receipt chain")
				}
				next := append(slices.Clone(done.Thread), done.Comment)
				for i, f := range r.frames[3+at:] {
					index := at + i
					parent := xReaderPublished
					if index > 0 {
						parent = threadReceipt(index - 1)
					}
					if f.Object["url"] != parent || f.Object["body"] != next[index] || f.Object["kind"] != "comment" || (f.Object["retry"] == true) != (i == 0) {
						t.Fatal("duplicated a verified entry or changed the approved continuation")
					}
				}
			})
		}
	}
}

func TestRetryQueuedCancelAndRollover(t *testing.T) {
	for _, mode := range []string{"cancel", "permission", "expired", "midnight"} {
		t.Run(mode, func(t *testing.T) {
			r, p := reviewRig(t, xReviewPost())
			base := r.transform
			r.transform = func(cmd Object, res *Reply) {
				base(cmd, res)
				if cmd["kind"] == "comment" {
					res.Status = "error"
					res.URL = ""
					res.Receipt = ""
				}
			}
			r.do(t, "approve", p)
			r.check(t, "partial", 3)
			r.mu.Lock()
			r.busy["read"] = true
			r.mu.Unlock()
			r.do(t, "retryDelivery", p)
			v := retryView(t, r, p.ID)
			if v.Status != "approved" || v.Rev != 2 {
				t.Fatal("missing queued retry")
			}
			p.Rev = v.Rev
			switch mode {
			case "cancel":
				r.do(t, "cancel", p)
			case "permission":
				r.do(t, "options", Params{Live: true, Posts: 1})
			default:
				r.mu.Lock()
				r.clock = r.clock.Add(time.Hour)
				if mode == "midnight" {
					r.clock = r.clock.AddDate(0, 0, 1)
				}
				r.mu.Unlock()
			}
			r.mu.Lock()
			delete(r.busy, "read")
			r.mu.Unlock()
			after := r.check(t, "partial", 3)
			if after.Permalink != xReaderPublished || after.Approved != 0 || after.ApprovedHash != "" || after.Rev != 3 {
				t.Fatal("exposed a confirmed post as a fresh draft")
			}
			if mode == "permission" {
				return
			}
			v = retryView(t, r, p.ID)
			if !v.CanRetry {
				t.Fatal(v.RetryBlocked)
			}
			p.Rev = v.Rev
			r.transform = base
			r.do(t, "retryDelivery", p)
			done := r.check(t, "confirmed", 4)
			if done.Permalink != xReaderPublished || r.frames[3].Object["kind"] != "comment" {
				t.Fatal("repeated confirmed original")
			}
		})
	}
}

func TestRetryUnknownRequiresMissingConfirmation(t *testing.T) {
	r, p := reviewRig(t, xReviewPost())
	base := r.transform
	r.transform = func(cmd Object, res *Reply) {
		base(cmd, res)
		res.Status = "unknown"
		res.URL = ""
		res.Reason = "No receipt"
	}
	r.do(t, "approve", p)
	r.check(t, "unknown", 2)
	v := retryView(t, r, p.ID)
	if !v.CanRetry || v.RetryNeedsCheck {
		t.Fatal("unverified action did not return to Review")
	}
	r.transform = base
	r.do(t, "retryDelivery", p)
	c := r.check(t, "confirmed", 5)
	for _, frame := range r.frames {
		if frame.Object["retry"] != nil {
			t.Fatal("fresh source-link reply was marked as reusing a draft")
		}
	}
	failed := false
	for _, h := range r.st.Real.History {
		failed = failed || strings.Contains(h.Title, "unknown")
	}
	if !failed || c.Rev != 2 {
		t.Fatal("prior attempt history was lost")
	}
}

func TestRetryLinkedInRequiresNewCommentReceipt(t *testing.T) {
	skipLegacyContract(t)
	c := Card{Kind: "comment", Account: fixtureAccount, Profile: member, Name: "Jamie", Target: "Public product release and its cost.", Body: "What does that mean for small teams?", URL: fixturePost}
	r := beginApproved(t, c)
	r.verifyBrief(t, c.Kind, c.URL, c.Target, c.Body)
	r.reply(Reply{Type: "result", Status: "confirmed", ID: r.job, Account: r.account, URL: c.URL})
	missing := r.settled(t, 0).Cards[0]
	if missing.Status != "unknown" || missing.retryNeedsCheck() {
		t.Fatal("the parent URL alone incorrectly proved a new comment")
	}
	r.do(t, "retryDelivery", Params{Live: true, ID: missing.ID, Rev: missing.Rev, Allow: true})
	cmd := r.wire.expect(t, "execute")
	if cmd["agentic"] != true || cmd["kind"] != "comment" || cmd["url"] != c.URL || cmd["retry"] != nil {
		t.Fatal("unexpected comment command")
	}
	r.job = cmd["id"].(string)
	if cmd["reconcile"] != true {
		t.Fatal("missing verification pass before retry")
	}
	r.verifyAgent(t, "reconcile", "proceed", "", "")
	r.verifyBrief(t, c.Kind, c.URL, c.Target, c.Body)
	r.verifyAgent(t, "verify", "confirm", c.URL, postedReply)
	r.reply(Reply{Type: "result", Status: "confirmed", ID: r.job, Account: r.account, URL: c.URL, Receipt: postedReply})
	done := r.settled(t, 0).Cards[0]
	if done.Status != "confirmed" || done.Permalink != postedReply {
		t.Fatal("missing verified comment after retry")
	}
}

func TestRetryRestartWithThreadReceipts(t *testing.T) {
	skipLegacyContract(t)
	for _, mode := range []string{"complete", "missing", "duplicate", "other account", "source omitted"} {
		t.Run(mode, func(t *testing.T) {
			post := threadPreview()
			if mode == "source omitted" {
				post.Comment, post.URL = "", ""
			}
			r, p := reviewRig(t, post)
			c := r.st.Real.card(p.ID)
			c.Status, c.Permalink, c.Approved = "linking", xReaderPublished, r.clock.UnixMilli()
			c.ApprovedHash = c.hash()
			c.ThreadReceipts = []string{threadReceipt(0), threadReceipt(1), threadReceipt(2)}
			switch mode {
			case "missing":
				c.ThreadReceipts = c.ThreadReceipts[:1]
			case "source omitted":
				c.ThreadReceipts = c.ThreadReceipts[:2]
			case "other account":
				c.ThreadReceipts[1] = xReaderPost
			case "duplicate":
				c.ThreadReceipts[1] = threadReceipt(0)
			}
			if err := r.store.Save(&r.st); err != nil {
				t.Fatal(err)
			}
			restored, err := New(r.store, func(string, any) {})
			if err != nil {
				t.Fatal(err)
			}
			got := restored.st.Real.card(p.ID)
			if mode == "complete" || mode == "source omitted" {
				if got.Status != "confirmed" || got.needsDeliveryCheck() {
					t.Fatal("fully verified thread offered again")
				}
			} else if got.Status != "unknown" || got.retryNeedsCheck() {
				t.Fatal("unverified thread counted as done")
			}
		})
	}
}
