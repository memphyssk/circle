package app

import (
	"context"
	"fmt"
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestReviewThreadDurableParentChain")
}

func TestReviewThreadStopsAtUnverifiedDelivery(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestReviewThreadStopsAtUnverifiedDelivery")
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestReviewThreadValidationAndApprovalHash")
}

func TestReviewBatchAtomic(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestReviewBatchAtomic")
}
func TestReviewStudioTools(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestReviewStudioTools")
}

func TestReviewMonitorScheduleAndProviderIsolation(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestReviewMonitorScheduleAndProviderIsolation")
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestReviewConnectionProposalIsLimitedAndGrounded")
}
