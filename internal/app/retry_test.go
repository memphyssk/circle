package app

import (
	"encoding/json"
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRetryFailedXReply")
}

func TestRetryDeliveryRejectsInvalidOrStale(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRetryDeliveryRejectsInvalidOrStale")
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRetryResumeThread")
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRetryLinkedInRequiresNewCommentReceipt")
}

func TestRetryRestartWithThreadReceipts(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRetryRestartWithThreadReceipts")
}
