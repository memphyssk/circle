package app

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestThreadsApproval")
}

func TestThreadsAmbiguousAndChangedAccount(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestThreadsAmbiguousAndChangedAccount")
}

func TestThreadsAdaptiveDraftAndDailyLimit(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestThreadsAdaptiveDraftAndDailyLimit")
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
