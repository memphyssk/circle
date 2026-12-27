package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

// Unlike the storage and delivery fixtures this exercises the actual planner
// request path. Both transports terminate locally in the test.
type publishHTTP struct{ navHTTP }

func (f publishHTTP) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	raw, _ := io.ReadAll(req.Body)
	if req.Method != "POST" || req.URL.String() != "https://api.openai.com/v1/responses" || !bytes.Contains(raw, []byte("browser_publish")) {
		return nil, errors.New("unexpected request")
	}
	f.start <- string(raw)
	select {
	case <-req.Context().Done():
		return nil, req.Context().Err()
	case choice := <-f.finish:
		data, _ := json.Marshal(Object{"status": "completed", "output": []Object{{"type": "message", "content": []Object{{"type": "output_text", "text": choice}}}}})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(data))}, nil
	}
}

type publishRig struct {
	*approvalRig
	wire               navWire
	model              publishHTTP
	site, account, job string
}

func beginPublish(t *testing.T, site string) *publishRig {
	t.Helper()
	c := approvalPost()
	if site == "x" {
		c = xReviewPost()
	}
	c.Comment, c.URL = "", ""
	return beginApproved(t, c)
}

func beginApproved(t *testing.T, c Card, items ...Observation) *publishRig {
	t.Helper()
	r := newXReaderFixture(t)
	w := make(navWire, 32)
	f := publishHTTP{navHTTP{make(chan string, 20), make(chan string, 20)}}
	prev := http.DefaultTransport
	http.DefaultTransport = f
	t.Cleanup(func() { r.Disconnected(); r.settled(t, 0); http.DefaultTransport = prev })
	r.st.Settings.AIKey = "fixture-key"
	r.st.Real.Items = items
	if c.Kind == "message" || c.Kind == "invitation" {
		r.st.Real.People = []Person{{Name: c.Name, Profile: c.Profile}}
	}
	site := "linkedin"
	if c.Network == "x" {
		site = "x"
	}
	if err := r.st.Real.add(c, r.clock); err != nil {
		t.Fatal(err)
	}
	c = r.st.Real.Cards[0]
	r.Attach(w)
	r.reply(profileHello(fixtureAccount, xReaderSelf))
	w.expect(t, "navigator")
	r.do(t, "approve", Params{Live: true, ID: c.ID, Rev: c.Rev})
	var frame Object
	if c.Kind == "post" {
		frame = w.expect(t, "attachment")
	}
	cmd := w.expect(t, "execute")
	if cmd["agentic"] != true || cmd["judgment"] != true || (frame != nil && frame["id"] != cmd["id"]) || cmd["account"] != c.Account || cmd["approved"] != r.clock.UnixMilli() || cmd["body"] != c.Body {
		t.Fatal("missing or changed approved publication")
	}
	return &publishRig{approvalRig: r, wire: w, model: f, site: site, account: c.Account, job: cmd["id"].(string)}
}

func TestAgenticExchangeDeadlineLeavesTimeForReceiptVerification(t *testing.T) {
	now := time.UnixMilli(1_000_000)
	expires := now.Add(10 * time.Minute).UnixMilli()
	if got := exchangeDeadline(now, expires, Object{}); got != now.Add(2*time.Minute).UnixMilli() {
		t.Fatalf("legacy exchange window changed: %d", got)
	}
	if got := exchangeDeadline(now, expires, Object{"agentic": true}); got != now.Add(5*time.Minute).UnixMilli() {
		t.Fatalf("agentic exchange window does not cover receipt verification: %d", got)
	}
	if got := exchangeDeadline(now, expires, Object{"type": "execute", "kind": "post"}); got != now.Add(5*time.Minute).UnixMilli() {
		t.Fatalf("execute publication did not receive agent window before annotation: %d", got)
	}
	if got := exchangeDeadline(now, now.Add(time.Minute).UnixMilli(), Object{"agentic": true}); got != now.Add(time.Minute).UnixMilli() {
		t.Fatalf("approval expiry was extended: %d", got)
	}
}
func (r *publishRig) page(step int, action string) editor.PublishPage {
	p := editor.PublishPage{Evidence: `{"draft":"The observed draft","enteredByCircle":true,"own":[]}`, Site: r.site, Format: "image", Step: step, Summary: "private composer example", Options: []editor.PublishOption{{ID: 7, Action: action, Label: "private control example"}}}
	for i := 1; i < step; i++ {
		p.History = append(p.History, "prior step")
	}
	return p
}
func (r *publishRig) observe(key, job string, p editor.PublishPage) {
	raw, _ := json.Marshal(Object{"type": "observePublish", "id": key, "installation": fixtureInstall, "job": job, "page": p})
	r.Incoming(raw)
}
func (r *publishRig) decision(t *testing.T, key, action string) {
	t.Helper()
	limit := time.After(4 * time.Second)
	for {
		select {
		case msg := <-r.wire:
			if msg["type"] == "pause" || msg["type"] == "navigator" {
				continue
			}
			if msg["type"] != "publishDecision" || msg["id"] != key || msg["action"] != action || msg["installation"] != fixtureInstall || msg["job"] != r.job {
				t.Fatalf("unexpected decision %v", msg)
			}
			if action == "stop" && msg["target"] != 0 || action != "stop" && msg["target"] != 7 {
				t.Fatal("unbound selection")
			}
			return
		case <-limit:
			t.Fatal("missing response")
		}
	}
}
func (r *publishRig) confirm(t *testing.T, want string) {
	ref := fixturePost
	if r.site == "x" {
		ref = xReaderPublished
	}
	r.reply(Reply{Type: "result", ID: r.job, Account: r.account, URL: ref, Status: "confirmed"})
	b := r.settled(t, 0)
	if b.Cards[0].Status != want {
		t.Fatalf("unexpected state %s", b.Cards[0].Status)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.publisher != nil || r.navigator.progress.publishing {
		t.Fatal("publication survived exchange")
	}
}
func TestPublisherApprovalBoundLoop(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublisherApprovalBoundLoop")
}
func TestPublisherRejectsWrongScopeAndUnplannedReceipt(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublisherRejectsWrongScopeAndUnplannedReceipt")
}
func TestPublisherStopsAfterStateChange(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublisherStopsAfterStateChange")
}
func TestPublisherModelFailureTerminatesJob(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublisherModelFailureTerminatesJob")
}
func TestPublisherRequiresCurrentBridgeAndWriter(t *testing.T) {
	r, p := xRecoveryRig(t)
	r.mu.Lock()
	r.st.Settings.AIKey = ""
	r.mu.Unlock()
	if _, err := r.Handle("approve", p); err == nil || !strings.Contains(err.Error(), "OpenAI") {
		t.Fatal("missing writer explanation")
	}
	r.mu.Lock()
	r.st.Settings.AIKey = "fixture-key"
	r.Hello.Version = "0.14.0"
	r.mu.Unlock()
	if _, err := r.Handle("approve", p); err == nil || !strings.Contains(err.Error(), "Circle Bridge") {
		t.Fatal("outdated browser could publish")
	}
	r.settled(t, 0)
}
