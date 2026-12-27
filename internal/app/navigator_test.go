package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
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
	skipLegacyContract(t)
	r, w, f := navigationRig(t, false)
	r.reply(profileHello("", ""))
	if w.expect(t, "navigator")["enabled"] != true {
		t.Fatal("pre-pair discovery unavailable")
	}
	p := navPage("linkedin", "identity")
	var data bytes.Buffer
	if err := jpeg.Encode(&data, image.NewGray(image.Rect(0, 0, 20, 20)), nil); err != nil {
		t.Fatal(err)
	}
	p.Image = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data.Bytes())
	key := id()
	before := string(r.store.data)
	observeFixture(r, key, p)
	if body := f.request(t); !strings.Contains(body, p.Summary) || !strings.Contains(body, p.Image) {
		t.Fatal("model did not receive page with screenshot")
	}
	// The engine and UI remain responsive while the model is waiting.
	r.mu.Lock()
	cfg := r.view()["Config"].(Object)
	r.mu.Unlock()
	if cfg["NavigatorEnabled"] != true || cfg["NavigatorStep"] != 2 || cfg["NavigatorSite"] != "linkedin" || cfg["NavigatorVision"] != true || cfg["NavigatorStatus"] != "Finding profile · step 2" {
		t.Fatal("missing or inaccurate navigation progress")
	}
	f.finish <- `{"action":"open","target":7}`
	answer := w.expect(t, "pageDecision")
	if answer["id"] != key || answer["action"] != "open" || answer["target"] != 7 || len(answer) != 5 {
		t.Fatal(answer)
	}
	if got := r.view()["Config"].(Object)["NavigatorStatus"]; got != "Opening account menu" {
		t.Fatal("account menu action was not reflected in navigation progress")
	}
	if string(r.store.data) != before {
		t.Fatal("navigation modified persistent state")
	}
	view, err := r.Handle("state", Params{})
	if err != nil {
		t.Fatal(err)
	}
	if state := string(view.(json.RawMessage)); strings.Contains(state, p.Summary) || strings.Contains(state, p.Image) {
		t.Fatal("raw page escaped into UI")
	}
	observeFixture(r, key, p)
	if w.expect(t, "pageDecision")["action"] != "stop" || len(f.start) != 0 {
		t.Fatal("duplicate observation incurred spend")
	}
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
	skipLegacyContract(t)
	r, w, f := navigationRig(t, true)
	r.reply(profileHello(fixtureAccount, ""))
	w.expect(t, "navigator")
	inputs := []editor.NavPage{navPage("x", "own"), navPage("linkedin", "execute"), navPage("linkedin", "identity"), navPage("linkedin", "identity"), navPage("linkedin", "identity"), navPage("linkedin", "owner")}
	inputs[2].Image = "data:image/jpeg;base64,invalid"
	inputs[3].Path = "/%6cogin"
	inputs[4].Goal, inputs[4].Step = "continueFeed", 7
	inputs[5].Path = "/messaging/abc"
	for _, p := range inputs {
		observeFixture(r, id(), p)
		if a := w.expect(t, "pageDecision"); a["action"] != "stop" || a["target"] != 0 || a["error"] == nil {
			t.Fatal("unverified account or invalid observation accepted")
		}
	}
	if len(f.start) != 0 {
		t.Fatal("invalid observations reached the model")
	}
	observeFixture(r, id(), navPage("linkedin", "owner"))
	f.request(t)
	f.finish <- `{"action":"target","target":0}`
	if w.expect(t, "pageDecision")["action"] != "target" {
		t.Fatal("read target lost")
	}
	observeFixture(r, id(), navPage("linkedin", "own"))
	f.request(t)
	f.finish <- `{"action":"unknown-model-output","target":7}`
	result := w.expect(t, "pageDecision")
	if result["action"] != "stop" || strings.Contains(result["error"].(string), "unknown-model-output") {
		t.Fatal("model output leaked")
	}
}

func TestNavigatorConcurrentSitesAndPause(t *testing.T) {
	skipLegacyContract(t)
	r, w, f := navigationRig(t, false)
	r.reply(profileHello("", ""))
	w.expect(t, "navigator")
	for _, site := range []string{"x", "linkedin"} {
		observeFixture(r, id(), navPage(site, "identity"))
		f.request(t)
		observeFixture(r, id(), navPage(site, "identity"))
		if w.expect(t, "pageDecision")["action"] != "stop" {
			t.Fatal("second simultaneous call on same site")
		}
	}
	r.do(t, "pause", Params{Live: true})
	disabled, stopped := false, 0
	for i := 0; i < 3; i++ {
		select {
		case msg := <-w:
			if msg["type"] == "navigator" && msg["enabled"] == false {
				disabled = true
			}
			if msg["type"] == "pageDecision" && msg["action"] == "stop" {
				stopped++
			}
		case <-time.After(3 * time.Second):
			t.Fatal("pause did not stop pending navigation")
		}
	}
	if !disabled || stopped != 2 {
		t.Fatal("stale decisions not cancelled")
	}
	observeFixture(r, id(), navPage("linkedin", "identity"))
	if w.expect(t, "pageDecision")["action"] != "stop" || len(f.start) != 0 {
		t.Fatal("paused navigation called model")
	}
}

func TestNavigatorCancelsAfterAccountSwitch(t *testing.T) {
	skipLegacyContract(t)
	r, w, f := navigationRig(t, true)
	r.reply(profileHello(fixtureAccount, ""))
	w.expect(t, "navigator")
	observeFixture(r, id(), navPage("linkedin", "owner"))
	f.request(t)
	r.reply(profileHello(li+"in/other/", ""))
	if w.expect(t, "pageDecision")["action"] != "stop" {
		t.Fatal("a stale read continued")
	}
}

func TestNavigatorSlidingLimits(t *testing.T) {
	skipLegacyContract(t)
	n := navigatorState{}
	now := time.Now()
	for i := 0; i < 120; i++ {
		if !n.admit("linkedin", id(), now) {
			t.Fatal("blocked request", i)
		}
		if (i+1)%18 == 0 {
			if n.admit("linkedin", id(), now) {
				t.Fatal("minute limit missing")
			}
			now = now.Add(time.Minute)
		}
	}
	if n.admit("linkedin", id(), now) || !n.admit("x", id(), now) {
		t.Fatal("hourly site isolation failed")
	}
	if !n.admit("linkedin", id(), now.Add(time.Hour)) {
		t.Fatal("limit persisted past expiry")
	}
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
	skipLegacyContract(t)
	r, w, f := navigationRig(t, false)
	r.reply(profileHello("", ""))
	w.expect(t, "navigator")
	for _, goal := range []string{"feed", "continueFeed"} {
		p := navPage("linkedin", goal)
		p.Controls = nil
		observeFixture(r, id(), p)
		if d := w.expect(t, "pageDecision"); d["action"] != "stop" || d["error"] == nil || len(f.start) != 0 {
			t.Fatalf("unpaired site permitted %s", goal)
		}
	}
}

func TestNavigatorDeliversChosenReadPathWithoutLoggingQuery(t *testing.T) {
	skipLegacyContract(t)
	r, w, f := navigationRig(t, true)
	r.reply(profileHello(fixtureAccount, ""))
	w.expect(t, "navigator")
	p := navPage("linkedin", "own")
	p.Step, p.History = 8, make([]string, 7)
	p.Controls = nil
	key := id()
	observeFixture(r, key, p)
	f.request(t)
	f.finish <- `{"action":"navigate","target":0,"path":"/search/results/content/?keywords=an%20unlogged%20query&sortBy=date"}`
	got := w.expect(t, "pageDecision")
	if got["id"] != key || got["action"] != "navigate" || got["target"] != 0 || got["path"] != "/search/results/content/?keywords=an%20unlogged%20query&sortBy=date" {
		t.Fatalf("changed navigation choice %v", got)
	}
	rows, _ := json.Marshal(readLiveTail(t, r, 0).Rows)
	if !strings.Contains(string(rows), "Open page") || strings.Contains(string(rows), "unlogged") || strings.Contains(string(r.store.data), "unlogged") {
		t.Fatal("live progress should name the action without storing the query")
	}
	observeFixture(r, id(), p)
	f.request(t)
	f.finish <- `{"action":"navigate","target":0,"path":"//other.test"}`
	blocked := w.expect(t, "pageDecision")
	if blocked["action"] != "stop" || blocked["path"] != nil || blocked["error"] == nil {
		t.Fatal("malformed navigation reached Chrome", blocked)
	}
}
