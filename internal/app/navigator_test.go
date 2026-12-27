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

// No live account or external HTTP request is used by these tests.
type navWire chan Object

func (w navWire) Send(msg any) error { w <- msg.(Object); return nil }

func (w navWire) expect(t *testing.T, kind string) Object {
	t.Helper()
	select {
	case msg := <-w:
		if msg["type"] != kind || msg["installation"] != fixtureInstall {
			t.Fatalf("unexpected packet %v", msg)
		}
		return msg
	case <-time.After(3 * time.Second):
		t.Fatalf("missing %s", kind)
		return nil
	}
}

type navHTTP struct {
	start  chan string
	finish chan string
}

func (f navHTTP) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	body, _ := io.ReadAll(req.Body)
	if req.Method != "POST" || req.URL.String() != "https://api.openai.com/v1/responses" || !bytes.Contains(body, []byte("browser_navigation")) {
		return nil, errors.New("unexpected request")
	}
	f.start <- string(body)
	select {
	case <-req.Context().Done():
		return nil, req.Context().Err()
	case choice := <-f.finish:
		body, _ = json.Marshal(Object{"status": "completed", "output": []Object{{"type": "message", "content": []Object{{"type": "output_text", "text": choice}}}}})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body))}, nil
	}
}

func (f navHTTP) request(t *testing.T) string {
	t.Helper()
	select {
	case body := <-f.start:
		return body
	case <-time.After(3 * time.Second):
		t.Fatal("model request not started")
		return ""
	}
}

func navigationRig(t *testing.T, paired bool) (*approvalRig, navWire, navHTTP) {
	t.Helper()
	r, _ := newApprovalRig(t, true)
	if !paired {
		r.do(t, "unlink", Params{Live: true})
	}
	f := navHTTP{make(chan string, 16), make(chan string, 16)}
	prev := http.DefaultTransport
	http.DefaultTransport = f
	t.Cleanup(func() { http.DefaultTransport = prev })
	r.st.Settings.AIKey = "fixture-key"
	w := make(navWire, 20)
	r.Attach(w)
	return r, w, f
}

func navPage(site, goal string) editor.NavPage {
	p := editor.NavPage{Site: site, Goal: goal, Step: 2, Path: "/feed/", Summary: "private-observation-123", Controls: []editor.NavControl{{ID: 7, Role: "button", Label: "Me", Region: "account"}}}
	if site == "x" {
		p.Path = "/home"
	}
	return p
}
func observeFixture(r *approvalRig, key string, p editor.NavPage) {
	raw, _ := json.Marshal(Object{"type": "observePage", "installation": fixtureInstall, "id": key, "page": p})
	r.Incoming(raw)
}

func TestNavigatorAdvertisesWhenWriterBecomesAvailable(t *testing.T) {
	r, w, _ := navigationRig(t, true)
	r.st.Settings.AIKey = ""
	// The initial hello negotiates the relay without authorizing any writes.
	h := profileHello("", "")
	h.TabStatus = TabStatus{}
	r.reply(h)
	if packet := w.expect(t, "navigator"); packet["enabled"] != false || packet["linkedin"] != "" {
		t.Fatal("navigation enabled without model access")
	}
	change := func(update func(*Config)) {
		t.Helper()
		r.mu.Lock()
		defer r.mu.Unlock()
		if err := r.mutate(func(s *State, _ *Board) error { update(&s.Settings); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	change(func(cfg *Config) { cfg.AIKey = "fixture-key" })
	packet := w.expect(t, "navigator")
	if packet["enabled"] != true || packet["linkedin"] != fixtureAccount || packet["x"] != "" || len(packet) != 5 {
		t.Fatal("saved account hint not advertised on writer connection")
	}
	r.reply(profileHello("", ""))
	change(func(cfg *Config) { cfg.OpenAI.Mode = "plan"; cfg.OpenAI.Blocked = "provider unavailable" })
	if w.expect(t, "navigator")["enabled"] != false {
		t.Fatal("blocked plan still enabled")
	}
	change(func(cfg *Config) { cfg.OpenAI.Mode = "api" })
	if w.expect(t, "navigator")["enabled"] != true {
		t.Fatal("API key not restored")
	}
	r.do(t, "workspace", Params{Live: true})
	if w.expect(t, "navigator")["enabled"] != false {
		t.Fatal("demo enabled cloud navigation")
	}
	r.do(t, "workspace", Params{})
	if w.expect(t, "navigator")["enabled"] != true {
		t.Fatal("personal workspace not restored")
	}
	r.Disconnected()
	r.reply(h)
	if w.expect(t, "navigator")["enabled"] != true {
		t.Fatal("fresh relay not informed")
	}
}

func TestNavigatorBeforePairingAndNoHistory(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestNavigatorBeforePairingAndNoHistory")
}

func TestNavigatorStatusOmitsPageAndModelText(t *testing.T) {
	p := navPage("linkedin", "owner")
	p.Controls[0].Role = "link"
	p.Controls[0].Label = "Private name"
	for action, want := range map[string]string{
		"open": "Opening profile", "scrollDown": "Looking further down", "scrollUp": "Looking further up",
		"wait": "Waiting for content", "back": "Returning to the previous page",
		"home": "Returning to the feed", "self": "Opening profile", "target": "Checking the destination",
		"done": "Verifying the page", "stop": "Navigation stopped.", "arbitrary text": "Navigation stopped.",
	} {
		d := editor.NavDecision{Action: action}
		if action == "open" {
			d.Target = 7
		}
		if got := navigationStatus(p, d); got != want {
			t.Errorf("%s got %q, want %q", action, got, want)
		}
	}
}

func TestNavigatorRejectsUnpairedAndUnsafeInputs(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestNavigatorRejectsUnpairedAndUnsafeInputs")
}

func TestNavigatorConcurrentSitesAndPause(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestNavigatorConcurrentSitesAndPause")
}

func TestNavigatorCancelsAfterAccountSwitch(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestNavigatorCancelsAfterAccountSwitch")
}

func TestNavigatorSlidingLimits(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestNavigatorSlidingLimits")
}

func TestNavigatorFeedHandoff(t *testing.T) {
	r, w, f := navigationRig(t, true)
	r.reply(profileHello(fixtureAccount, ""))
	w.expect(t, "navigator")
	before := string(r.store.data)
	home := editor.NavControl{ID: 1, Role: "link", Label: "Home", Path: "/feed/", Region: "navigation"}
	sort := editor.NavControl{ID: 5, Role: "button", Label: "Sort by Top", Region: "feed"}
	option := editor.NavControl{ID: 6, Role: "menuitem", Label: "Most recent", Region: "feed"}
	for _, tc := range []struct {
		goal, path      string
		step            int
		controls        []editor.NavControl
		summary, action string
		target          int
		start, finish   string
	}{
		{"feed", "/in/pat/recent-activity/all/", 1, []editor.NavControl{home}, "Goal Most recent, viewing profile", "open", 1, "Finding network feed", "Opening page"},
		{"feed", "/feed/", 2, []editor.NavControl{sort}, "Viewing Top", "open", 5, "Choosing feed view", "Selecting feed view"},
		{"feed", "/feed/", 3, []editor.NavControl{option}, "Sort menu visible", "open", 6, "Choosing feed view", "Selecting feed view"},
		{"feed", "/feed/", 4, nil, "Viewing Most recent", "scan", 0, "Choosing feed view", "Reading network feed"},
		{"continueFeed", "/feed/", 1, nil, "34 new posts", "scan", 0, "Reviewing feed progress", "Continuing feed scan"},
		{"continueFeed", "/feed/", 2, nil, "No new posts after three attempts", "done", 0, "Reviewing feed progress", "Finishing feed scan"},
	} {
		key := id()
		p := editor.NavPage{Site: "linkedin", Goal: tc.goal, Path: tc.path, Step: tc.step, Controls: tc.controls, Summary: "Private sample " + tc.summary}
		observeFixture(r, key, p)
		body := f.request(t)
		if !strings.Contains(body, p.Summary) || !strings.Contains(body, tc.path) {
			t.Fatalf("%s observation did not reach the model", tc.goal)
		}
		r.mu.Lock()
		progress := r.view()["Config"].(Object)
		start := progress["NavigatorStatus"].(string)
		r.mu.Unlock()
		if progress["NavigatorFeedProgress"] != (tc.goal == "continueFeed") {
			t.Fatalf("incorrect step counter for %s", tc.goal)
		}
		if !strings.HasPrefix(start, tc.start+" · step ") {
			t.Fatalf("%s status %q", tc.goal, start)
		}
		raw, _ := json.Marshal(editor.NavDecision{Action: tc.action, Target: tc.target})
		f.finish <- string(raw)
		got := w.expect(t, "pageDecision")
		if got["id"] != key || got["action"] != tc.action || got["target"] != tc.target || len(got) != 5 {
			t.Fatalf("lost model choice for %s: %v", tc.goal, got)
		}
		if status := r.view()["Config"].(Object)["NavigatorStatus"]; status != tc.finish {
			t.Fatalf("wrong status %q for %s", status, tc.action)
		}
	}
	rows, _ := json.Marshal(readLiveTail(t, r, 0).Rows)
	if string(r.store.data) != before || strings.Contains(string(rows), "Private sample") || strings.Contains(string(rows), "recent-activity") {
		t.Fatal("navigation persisted observations or exported page text")
	}
}

func TestNavigatorFeedRequiresPairedSite(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestNavigatorFeedRequiresPairedSite")
}

func TestNavigatorDeliversChosenReadPathWithoutLoggingQuery(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestNavigatorDeliversChosenReadPathWithoutLoggingQuery")
}
