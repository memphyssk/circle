package workspace

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/app"
	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/storage"
	"golang.org/x/net/websocket"
)

var testToken = strings.Repeat("a", 64)

func testServer(t *testing.T, dir string) (*Server, *storage.Store) {
	t.Helper()
	db, err := storage.OpenService(dir, bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(db, testToken)
	if err != nil {
		t.Fatal(err)
	}
	return s, db
}
func dialTest(t *testing.T, host string) *wire {
	t.Helper()
	cfg, err := websocket.NewConfig("ws"+host[4:]+endpoint, origin)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Header.Set("Authorization", "Bearer "+testToken)
	cfg.Header.Set("X-Circle-Version", bridge.TabVersion)
	c, err := websocket.DialConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	w := newWire(c, 16<<20)
	if m, e := w.read(); e != nil || m.Kind != "ready" {
		t.Fatal("handshake", e)
	}
	return w
}
func rpc(t *testing.T, w *wire, op string, p app.Params) json.RawMessage {
	t.Helper()
	if err := w.send("desktop", app.Object{"id": op, "method": op, "params": p}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		m, e := w.read()
		if e != nil {
			t.Fatal(e)
		}
		if m.Kind != "desktop" {
			continue
		}
		var reply struct {
			ID, Error string
			Result    json.RawMessage
		}
		if json.Unmarshal(m.Body, &reply) != nil {
			t.Fatal("invalid reply")
		}
		if reply.ID != op {
			continue
		}
		if reply.Error != "" {
			t.Fatal(reply.Error)
		}
		return reply.Result
	}
	t.Fatal("no reply")
	return nil
}
func closeTest(t *testing.T, w *wire, h *httptest.Server, s *Server, db *storage.Store) {
	t.Helper()
	w.conn.Close()
	h.Close()
	until := time.Now().Add(2 * time.Second)
	for s.connected.Load() && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	if s.connected.Load() {
		t.Fatal("session leak")
	}
	db.Close()
}

func TestWorkspaceRoundTripAcrossProcessRestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "workspace")
	key := strings.Repeat("b", 64)
	s, db := testServer(t, dir)
	h := httptest.NewServer(s)
	w := dialTest(t, h.URL)
	p := app.Params{Live: true, Name: "Private fixture contact", Profile: "https://www.linkedin.com/in/test-fixture/"}
	rpc(t, w, "person", p)
	var state struct {
		People  []app.Person
		Cards   []app.Card
		History []json.RawMessage
		Config  struct {
			Bridge   bool
			Observed string
		}
	}
	read := func() {
		t.Helper()
		if err := json.Unmarshal(rpc(t, w, "state", app.Params{Live: true}), &state); err != nil {
			t.Fatal(err)
		}
	}
	read()
	if len(state.People) != 1 {
		t.Fatal("missing contact")
	}
	p.ID = state.People[0].ID
	p.Body = "A private fixture draft"
	p.Kind = "message"
	// Preserve a paired account and a review card across restarts without a live browser.
	hello, _ := json.Marshal(app.Object{"type": "hello", "version": bridge.TabVersion, "installation": "0e89faad-1a2b-4345-a9c4-000000000001", "account": "https://www.linkedin.com/in/fixture-owner/", "linkedInState": "ready", "xState": "missing"})
	if err := w.send("browser", browserMessage{1, hello}); err != nil {
		t.Fatal(err)
	}
	read()
	if !state.Config.Bridge || state.Config.Observed == "" {
		t.Fatal("missing session")
	}
	rpc(t, w, "pair", app.Params{Live: true, Account: state.Config.Observed})
	if err := w.send("disconnect", nil); err != nil {
		t.Fatal(err)
	}
	read()
	if state.Config.Bridge {
		t.Fatal("session survived disconnect")
	}
	rpc(t, w, "social", p)
	read()
	if len(state.Cards) != 1 || len(state.History) == 0 {
		t.Fatal("no history or draft")
	}
	if err := db.FeedPut(map[string][]byte{key: []byte("parsed fixture")}, map[string]int64{key: time.Now().UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	closeTest(t, w, h, s, db)
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		data, _ := os.ReadFile(filepath.Join(dir, f.Name()))
		for _, str := range []string{p.Name, p.Body, "parsed fixture"} {
			if bytes.Contains(data, []byte(str)) {
				t.Fatal("plaintext workspace record")
			}
		}
	}
	bad, err := storage.OpenService(dir, bytes.Repeat([]byte{8}, 32))
	if err == nil {
		if _, err = New(bad, testToken); err == nil {
			t.Fatal("wrong key accepted")
		}
		bad.Close()
	}
	s, db = testServer(t, dir)
	h = httptest.NewServer(s)
	w = dialTest(t, h.URL)
	defer closeTest(t, w, h, s, db)
	raw := rpc(t, w, "state", app.Params{Live: true})
	if !bytes.Contains(raw, []byte(p.Name)) || !bytes.Contains(raw, []byte(p.Body)) || !bytes.Contains(raw, []byte("Ready for review")) {
		t.Fatal("workspace not restored")
	}
	data, e := db.FeedGet(key)
	if e != nil || string(data) != "parsed fixture" {
		t.Fatal("feed not restored", e)
	}
}
func TestWorkspaceAuthenticationAndIsolation(t *testing.T) {
	s, db := testServer(t, t.TempDir())
	defer db.Close()
	for _, tc := range []struct {
		path, token, version, from string
		code                       int
	}{
		{"/healthz", "", "", "", 200}, {endpoint, "", bridge.TabVersion, origin, 401}, {endpoint, testToken, "old", origin, 426},
		{endpoint, testToken, bridge.TabVersion, "https://other.invalid", 401}, {endpoint + "?id=other", testToken, bridge.TabVersion, origin, 404},
		{endpoint, testToken, bridge.TabVersion, origin, 400},
	} {
		r := httptest.NewRequest("GET", tc.path, nil)
		r.Header.Set("Origin", tc.from)
		r.Header.Set("X-Circle-Version", tc.version)
		r.Header.Set("Authorization", "Bearer "+tc.token)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, r)
		if rec.Code != tc.code || strings.Contains(rec.Body.String(), testToken) {
			t.Fatal(rec.Code, tc.code)
		}
	}
	host := httptest.NewServer(s)
	defer host.Close()
	w := dialTest(t, host.URL)
	defer w.conn.Close()
	cfg, _ := websocket.NewConfig("ws"+host.URL[4:]+endpoint, origin)
	cfg.Header.Set("X-Circle-Version", bridge.TabVersion)
	cfg.Header.Set("Authorization", "Bearer "+testToken)
	if conn, err := websocket.DialConfig(cfg); err == nil {
		conn.Close()
		t.Fatal("second desktop accepted")
	}
	if err := w.send("browser", browserMessage{1, json.RawMessage(`{"type":"result"}`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.read(); err == nil {
		t.Fatal("browser session without hello")
	}
}
func TestReconnectCannotSwitchWorkspaces(t *testing.T) {
	d := t.TempDir()
	t.Setenv("CIRCLE_HOME", d)
	t.Setenv("CIRCLE_RECONNECT_ORIGIN", "https://workspace.example")
	if cfg, err := DesktopConfig(); err == nil || cfg != nil {
		t.Fatal("reconnected to an empty local board")
	}
	for _, url := range []string{"https://other.example", "https://workspace.example"} {
		data, _ := json.Marshal(Config{URL: url, Token: testToken})
		if err := os.WriteFile(filepath.Join(d, "workspace.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := DesktopConfig()
		if (err == nil && cfg != nil) != (url == os.Getenv("CIRCLE_RECONNECT_ORIGIN")) {
			t.Fatal(url, err)
		}
	}
}
func TestPrivateDesktopConfigAndReply(t *testing.T) {
	d := t.TempDir()
	t.Setenv("CIRCLE_HOME", d)
	if cfg, e := DesktopConfig(); e != nil || cfg != nil {
		t.Fatal("unexpected override")
	}
	name := filepath.Join(d, "workspace.json")
	val, _ := json.Marshal(Config{URL: "https://workspace.example", Token: testToken})
	if os.WriteFile(name, val, 0600) != nil {
		t.Fatal("config write")
	}
	if cfg, e := DesktopConfig(); e != nil || cfg.Token != testToken {
		t.Fatal(e)
	}
	if os.Chmod(name, 0644) != nil {
		t.Fatal("chmod")
	}
	if _, e := DesktopConfig(); e == nil {
		t.Fatal("insecure file accepted")
	}
	for _, host := range []string{"http://example.org", "https://example.org/other", "https://user@example.org", "https://example.org?token=q"} {
		if (Config{URL: host, Token: testToken}).validate() == nil {
			t.Fatal(host)
		}
	}
	reply, e := desktopReply(json.RawMessage(`{"id":"1","result":{"Live":true,"Config":{},"Id":9007199254740993}}`), "https://workspace.example", true, true, nil)
	if e != nil || !bytes.Contains(reply, []byte("9007199254740993")) || !bytes.Contains(reply, []byte(`"BridgeUnavailable":true`)) || !bytes.Contains(reply, []byte(`"DeviceWriter":true`)) {
		t.Fatal("desktop changed state")
	}
}
