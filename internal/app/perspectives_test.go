package app

import (
	"context"
	"github.com/local/circle/internal/editor"
	"strings"
	"testing"
)

type perspectiveStub func(editor.PerspectiveBrief)

func (f perspectiveStub) Perspectives(_ context.Context, b editor.PerspectiveBrief) (editor.Perspectives, error) {
	f(b)
	return editor.Perspectives{Counterpoint: "What if the review queue is our real product?", Creative: "I would test the review on a Friday afternoon."}, nil
}

func TestPerspectiveInterviewAuthorScope(t *testing.T) {
	skipLegacyContract(t)
	r, _ := interviewFixture(t)
	r.do(t, "interviewAnswer", pickOwnerQuestion(t, r, "goals", "PRIVATE BUSINESS GOAL", "private"))
	r.do(t, "interviewAnswer", pickOwnerQuestion(t, r, "voice", "Keep my quick asides.", "public"))
	b := &r.st.Real
	b.XSamples = "Why did the bird stop writing tweets?"
	p := pickOwnerQuestion(t, r, "opinions", "", "private")
	p.Kind = "interview"
	r.st.Settings.AIKey = "fixture"
	r.st.Settings.Style = "Use a dry tone."
	var called bool
	writer := perspectiveStub(func(req editor.PerspectiveBrief) {
		called = true
		if req.Subject != p.Interview.Question || !strings.Contains(req.Style, "dry tone") || !strings.Contains(req.Style, "quick asides") || strings.Contains(req.Style+req.Evidence, "PRIVATE") || len(req.Samples) != 1 || req.Samples[0] != ownerSampleFixture {
			t.Errorf("wrong scope %#v", req)
		}
	})
	r.mu.Lock()
	defer r.mu.Unlock()
	pair, err := r.perspectives(p, writer)
	if !called || err != nil || pair.Creative == "" || pair.Counterpoint == "" || b.Interview.Rev != p.Rev || len(b.Interview.Answers) != 2 || len(b.Cards) != 0 {
		t.Fatal("proposal changed the interview", err)
	}
	p.Rev--
	called = false
	if _, err = r.perspectives(p, writer); err == nil || called {
		t.Fatal("accepted stale question")
	}
	p.Rev++
	r.st.Paused = true
	if _, err = r.perspectives(p, writer); err == nil || called {
		t.Fatal("sent while paused")
	}
}

func TestPerspectiveAmplifyNetworkAndPermission(t *testing.T) {
	skipLegacyContract(t)
	r, post, _ := amplifyRig(t)
	b := &r.st.Demo
	cfg := Config{Account: fixtureAccount, XAccount: demoXAccount}
	b.Samples = "What will you focus on for LinkedIn?"
	b.XSamples = "How can we test the answer on X?"
	p := Params{Kind: "amplify", Network: "x", Amplify: amplifyParams{Mode: "quote", Sources: []string{post.ID}, Quote: post.Text}}
	if _, err := b.perspectiveBrief(p, cfg, r.now()); err == nil {
		t.Fatal("private permission not recorded")
	}
	b.Amplify.Decisions = map[string]amplifyDecision{ampPermission(post.ID, p.Amplify.Mode, cfg.XAccount): {Status: "granted"}}
	out, err := b.perspectiveBrief(p, cfg, r.now())
	if err != nil || !strings.Contains(out.Evidence, post.Text) || !strings.Contains(out.Evidence, "Selected passage") || out.Limit > 120 || len(out.Samples) != 1 || out.Samples[0] != b.XSamples {
		t.Fatal("wrong network or context", out, err)
	}
	p.Amplify.Mode = "recommendation"
	if _, err := b.perspectiveBrief(p, cfg, r.now()); err == nil {
		t.Fatal("personal experience supplied by model")
	}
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
