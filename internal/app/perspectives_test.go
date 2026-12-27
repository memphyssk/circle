package app

import (
	"context"
	"testing"

	"github.com/local/circle/internal/editor"
)

type perspectiveStub func(editor.PerspectiveBrief)

func (f perspectiveStub) Perspectives(_ context.Context, b editor.PerspectiveBrief) (editor.Perspectives, error) {
	f(b)
	return editor.Perspectives{Counterpoint: "What if the review queue is our real product?", Creative: "I would test the review on a Friday afternoon."}, nil
}

func TestPerspectiveInterviewAuthorScope(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPerspectiveInterviewAuthorScope")
}

func TestPerspectiveAmplifyNetworkAndPermission(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPerspectiveAmplifyNetworkAndPermission")
}

func TestPerspectiveStaleResult(t *testing.T) {
	r, _ := newApprovalRig(t, true)
	r.st.Settings.AIKey = "fixture"
	p := Params{Live: true, Kind: "angle", Title: "The new release"}
	r.mu.Lock()
	defer r.mu.Unlock()
	_, err := r.perspectives(p, perspectiveStub(func(req editor.PerspectiveBrief) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.st.Settings.Account = "new"
	}))
	if err != ErrStale {
		t.Fatal("owner changed", err)
	}
	r.st.Live = false
	if _, err := r.perspectives(p, perspectiveStub(func(editor.PerspectiveBrief) { t.Error("called in demo") })); err == nil {
		t.Fatal("demo")
	}
}

func TestPerspectiveScopes(t *testing.T) {
	r, _ := newApprovalRig(t, true)
	for _, kind := range []string{"style", "backlog", "benefit", "opinion", "headline", "angle", "rewrite", "audience", "goal", "focus", "conversation", "question", "followup"} {
		req, err := r.st.Real.perspectiveBrief(Params{Kind: kind, Title: "Conference", Summary: "No demos this year."}, r.st.Settings, r.now())
		if err != nil || req.Subject != "Conference" || req.Evidence != "No demos this year." || req.Limit > 320 || req.Purpose == "" {
			t.Error(kind, req, err)
		}
	}
	for _, kind := range []string{"secret", "feedback", "approve", "contact", "reply", "outreach", "adjust"} {
		_, err := r.st.Real.perspectiveBrief(Params{Kind: kind}, r.st.Settings, r.now())
		if err == nil {
			t.Fatal("unbound source", kind)
		}
	}
}
