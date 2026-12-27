package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

const (
	testThreadsSecret = "fake-threads-token"
	testThreadsText   = "What changed when you cut the last step from onboarding?"
)

type threadsTransport struct {
	t            *testing.T
	db           *approvalDB
	profile      string
	outcome      string
	before       func()
	reads, posts int
}

func (rt *threadsTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host != "graph.threads.net" || req.URL.Scheme != "https" || req.Header.Get("Authorization") != "Bearer "+testThreadsSecret || strings.Contains(req.URL.String(), testThreadsSecret) {
		rt.t.Error("unexpected token handling")
	}
	status, body := 200, ""
	switch req.Method + " " + req.URL.RequestURI() {
	case "GET /v1.0/me?fields=id,username":
		rt.reads++
		if rt.before != nil {
			rt.before()
		}
		body = rt.profile
	case "POST /v1.0/12345/threads":
		var saved State
		if err := rt.db.Load(&saved); err != nil || len(saved.Real.Cards) == 0 {
			rt.t.Error("no durable approval")
			return nil, errors.New("missing intent")
		}
		c := saved.Real.Cards[0]
		if c.Status != "sending" || c.ApprovedHash == "" || c.ApprovedHash != c.hash() || c.Network != "threads" {
			rt.t.Error("posted without recorded matching intent")
		}
		if req.ParseForm() != nil || req.PostForm.Get("text") != c.Body || req.PostForm.Get("media_type") != "TEXT" || len(req.PostForm) != 2 {
			rt.t.Error("posted something other than the approved body")
		}
		body = `{"id":"98765"}`
	case "GET /v1.0/98765?fields=status,error_message":
		body = `{"id":"98765","status":"FINISHED"}`
		if rt.outcome == "invalidDraft" {
			body = `{"status":"ERROR"}`
		}
	case "POST /v1.0/12345/threads_publish":
		rt.posts++
		if req.ParseForm() != nil || len(req.PostForm) != 1 || req.PostForm.Get("creation_id") != "98765" {
			rt.t.Error("wrong creation ID")
		}
		switch rt.outcome {
		case "timeout":
			return nil, errors.New("simulated timeout " + testThreadsSecret)
		case "unknown":
			status, body = 503, `{"error":{"message":"fake-threads-token"}}`
		case "failed":
			status, body = 403, `{"error":{"message":"fake-threads-token","code":10}}`
		case "missing":
			body = `{}`
		default:
			body = `{"id":"778899"}`
		}
	case "GET /v1.0/778899?fields=id,username,permalink":
		body = `{"id":"778899","username":"circle.test","permalink":"https://www.threads.com/@circle.test/post/xy-12"}`
		if rt.outcome == "badLink" {
			body = strings.Replace(body, "www.threads.com", "bad.invalid", 1)
		}
	default:
		rt.t.Error("unexpected API operation")
		return nil, errors.New("unexpected request")
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
}

func threadsRig(t *testing.T, cards ...Card) (*approvalRig, *threadsTransport) {
	r, _ := newApprovalRig(t, true, cards...)
	rt := &threadsTransport{t: t, db: r.store, profile: `{"id":"12345","username":"circle.test"}`}
	r.threadsClient.Transport = rt
	r.do(t, "threadsConnect", Params{Live: true, Secret: testThreadsSecret, Auto: true})
	if rt.posts != 0 || rt.reads != 1 || !r.st.Settings.Threads.connected() {
		t.Fatal("invalid connection")
	}
	return r, rt
}

func TestThreadsApproval(t *testing.T) {
	skipLegacyContract(t)
	r, rt := threadsRig(t)
	r.do(t, "threadsCompose", Params{Live: true, Name: "circle.test", Body: testThreadsText})
	c := r.check(t, "review", 0)
	if c.channel() != "threads" || c.Name != "@circle.test" || rt.posts != 0 || c.Account != "12345" {
		t.Fatal(c)
	}
	p := Params{Live: true, ID: c.ID, Rev: 1}
	bad := p
	bad.Body = testThreadsText
	bad.Alt = "Should not attach an image."
	r.reject(t, "edit", bad)
	bad.Alt = ""
	for _, body := range []string{"", "Visit https://example.org", "Mention @circle", "A long text " + strings.Repeat("A", 500)} {
		bad.Body = body
		r.reject(t, "edit", bad)
	}
	p.Body = "Did you gain or lose customers when you cut that screen?"
	r.do(t, "edit", p)
	r.reject(t, "approve", p)
	p.Rev = 2
	r.do(t, "approve", p)
	c = r.check(t, "confirmed", 0)
	if c.Body != p.Body || rt.reads != 2 || rt.posts != 1 || !strings.Contains(c.Result, "778899") || !strings.HasPrefix(c.Permalink, "https://www.threads.com/") {
		t.Fatalf("unexpected receipt %+v", c)
	}
	r.reject(t, "approve", p)
	r.check(t, "confirmed", 0)
	if rt.posts != 1 {
		t.Fatal("repeat send")
	}
	if strategyNetwork("threads") != "Threads" || r.st.Real.Strategy.Posts[impactID(c.Permalink)].Network != "threads" {
		t.Error("incorrect strategy account")
	}
	tomorrow := r.clock.AddDate(0, 0, 1)
	weekly := r.st.Real.objectives(tomorrow, r.st.Real.missionEvidence(tomorrow))
	if weekly.Last.ThreadsPublished != 1 || weekly.Last.LinkedInMeasured != 0 || weekly.Last.XMeasured != 0 {
		t.Error("weekly report lost or misattributed the delivery")
	}
	period := r.st.Real.impactReport(tomorrow, fixtureAccount).Current
	if period.ThreadsDrafts != 1 || period.ThreadsPublished != 1 || period.XDrafts != 0 || period.PostCount != 0 {
		t.Error("Threads delivery attributed to another account")
	}
	view := r.view()
	raw, _ := json.Marshal(view)
	if view["Posts"] != 0 || view["XPosts"] != 0 || view["Threads"].(Object)["Posts"] != 1 || strings.Contains(string(raw), testThreadsSecret) {
		t.Fatal("wrong surface projection")
	}
}

func TestThreadsAmbiguousAndChangedAccount(t *testing.T) {
	skipLegacyContract(t)
	for outcome, want := range map[string]string{"timeout": "unknown", "unknown": "unknown", "missing": "unknown", "failed": "failed", "swapped": "failed", "invalidDraft": "failed", "expired": "failed", "badLink": "confirmed"} {
		t.Run(outcome, func(t *testing.T) {
			r, rt := threadsRig(t)
			rt.outcome = outcome
			r.do(t, "threadsCompose", Params{Live: true, Name: "circle.test", Body: testThreadsText})
			c := r.check(t, "review", 0)
			expected := 1
			if outcome == "invalidDraft" {
				expected = 0
			}
			if outcome == "swapped" {
				rt.profile = `{"id":"23456","username":"another"}`
				r.reject(t, "threadsConnect", Params{Live: true, Secret: testThreadsSecret})
				expected = 0
			}
			if outcome == "expired" {
				rt.before = func() { r.mu.Lock(); r.clock = r.clock.Add(12 * time.Minute); r.mu.Unlock() }
				expected = 0
			}
			r.do(t, "approve", Params{Live: true, ID: c.ID, Rev: c.Rev})
			c = r.check(t, want, 0)
			r.check(t, want, 0)
			if rt.posts != expected || strings.Contains(c.Result, testThreadsSecret) || c.Permalink != "" {
				t.Fatalf("unexpected result %s %+v", outcome, c)
			}
		})
	}
}

func TestThreadsAdaptiveDraftAndDailyLimit(t *testing.T) {
	skipLegacyContract(t)
	r, rt := threadsRig(t, approvalPost())
	p := Params{Live: true, Network: "threads", ID: r.st.Real.Cards[0].ID, Rev: 1}
	r.do(t, "adapt", p)
	b := r.settled(t, 0)
	if len(b.Cards) != 2 || b.Cards[0].Status != "review" {
		t.Fatalf("no adaptation, history %+v", b.History)
	}
	c := b.Cards[1]
	if c.Network != "threads" || c.Status != "review" || c.Kind != "post" || c.Comment != "" || c.Alt != "" || len(c.Image) > 0 || c.URL != b.Cards[0].URL || c.Account != "12345" || !editor.ThreadsValid(c.Body) {
		t.Fatal(c)
	}
	r.do(t, "deny", Params{Live: true, ID: c.ID, Rev: c.Rev})
	r.clock = r.clock.Add(24 * time.Hour)
	r.st.Real.News = []editor.Story{{Title: "Keyboard-only product design", Source: "A source", Summary: "Design releases and accessibility", URL: "https://example.org/design", Published: r.clock.Add(-time.Hour)}}
	for i := 0; i < 2; i++ {
		if err := r.prepareNetwork(context.Background(), r.clock, r.st.Settings, "threads", 1); err != nil {
			t.Fatal(err)
		}
	}
	b = r.settled(t, 0)
	if len(b.Cards) != 3 || b.Cards[2].Network != "threads" || b.Cards[2].Status != "review" || rt.posts != 0 {
		t.Fatalf("daily duplicates or missing draft %+v", b.History)
	}
	for j := 0; j < 19; j++ {
		if err := r.st.Real.add(Card{Kind: "comment"}, r.clock); err != nil {
			t.Fatal(err)
		}
	}
	r.reject(t, "threadsCompose", Params{Live: true, Name: "circle.test", Body: testThreadsText})
}

func TestThreadsDisconnectRevokesApproval(t *testing.T) {
	r, rt := threadsRig(t)
	r.do(t, "threadsCompose", Params{Live: true, Name: "circle.test", Body: testThreadsText})
	c := r.check(t, "review", 0)
	p := Params{Live: true, ID: c.ID, Body: c.Body, Rev: c.Rev, At: r.clock.Add(time.Hour).UnixMilli()}
	r.do(t, "edit", p)
	p.Rev++
	r.do(t, "approve", p)
	r.check(t, "approved", 0)
	r.do(t, "threadsDisconnect", Params{Live: true, Name: "circle.test"})
	r.mu.Lock()
	r.clock = r.clock.Add(time.Hour)
	r.mu.Unlock()
	c = r.check(t, "closed", 0)
	if c.ApprovedHash != "" || r.st.Settings.Threads.Token != "" || rt.posts != 0 {
		t.Fatal("disconnect retained approval")
	}
}
