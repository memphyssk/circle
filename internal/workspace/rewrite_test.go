package workspace

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/local/circle/internal/app"
	"github.com/local/circle/internal/bridge"
	"golang.org/x/net/websocket"
)

func TestWordingChecks(t *testing.T) {
	skipLegacyContract(t)
	r := wording{Network: "x", Kind: "post", Text: "Cold starts cost 12% more.", Feedback: "Lead with the price."}
	if !r.valid() || !r.check("A cold start adds 12% to the cost.") {
		t.Fatal("valid rewrite refused")
	}
	for _, text := range []string{"", r.Text, "They cost 21% more.", "Cold starts cost more.", "Cost increased 12%. Visit test.example", "12% extra @someone", "12% extra #cold", "<12%>", "12% \u202ecost", "12% " + strings.Repeat("a", 278)} {
		if r.check(text) {
			t.Fatal(text)
		}
	}
	r.Network = "linkedin"
	r.Kind = "comment"
	if r.check("12% " + strings.Repeat("x", 1250)) {
		t.Fatal("oversized comment accepted")
	}
	r.Kind = "message"
	if r.valid() {
		t.Fatal("private message in public copy editor")
	}
	r.Kind = "post"
	r.Samples = strings.Repeat("a", 1601)
	if r.valid() {
		t.Fatal("oversized samples accepted")
	}
	if _, err := rewriteOnMac(context.Background(), "", r); err == nil {
		t.Fatal("no helper")
	}
}

// Optional real UI -> desktop -> Apple model -> encrypted WebSocket service
// integration. The server is loopback-only and receives no Chrome connection.
func TestHostedAdjustment(t *testing.T) {
	py, model := os.Getenv("CIRCLE_TEST_PYTHON"), os.Getenv("CIRCLE_TEST_CHOICE")
	if py == "" || model == "" {
		t.Skip("requires Playwright and the Mac model helper")
	}
	t.Setenv("CIRCLE_HOME", t.TempDir())
	volume := t.TempDir()
	_, db := testServer(t, volume)
	now := time.Now()
	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	if err != nil {
		t.Fatal(err)
	}
	c := app.Card{Kind: "post", Network: "x", Account: "https://x.com/fixture", ID: strings.Repeat("a", 32), Rev: 1, Day: now.Format("2006-01-02"), Created: now.UnixMilli(),
		Name: "Your X account", GiphyID: "ManualPick", GiphyChecked: true, Status: "review", Title: "Cold starts", At: now.Add(10 * time.Minute).UnixMilli(), Image: png, Alt: "A cold cache",
		URL: "https://example.org/article", Comment: "https://example.org/article", Body: "The benchmark measured only warm starts. Cold starts are where the queue might get stuck. What do the numbers look like with an empty cache?"}
	state := app.State{Version: 1, Live: true, Settings: app.Config{XAccount: c.Account, Posts: 1, XPosts: 1, MonitorMinutes: 120},
		Real: app.Board{Cards: []app.Card{c}, Samples: "Unrelated LinkedIn sample.", XSamples: "I like benchmarks that show their work. What was running on that box?"}}
	if err := db.Save(&state); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, db := testServer(t, volume)
	h := httptest.NewServer(s)
	ws, err := websocket.NewConfig("ws"+h.URL[4:]+endpoint, origin)
	if err != nil {
		t.Fatal(err)
	}
	ws.Header.Set("Authorization", "Bearer "+testToken)
	ws.Header.Set("X-Circle-Version", bridge.TabVersion)
	conn, err := websocket.DialConfig(ws)
	if err != nil {
		t.Fatal(err)
	}
	w := newWire(conn, 65<<20)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	proc := exec.CommandContext(ctx, py, "-B", "../../tests/hosted_rewrite.py")
	proc.Stderr = os.Stderr
	in, err := proc.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := proc.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = proc.Start(); err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(in)
	var mu sync.Mutex
	cfg := Config{URL: "https://workspace.example", OnDevice: true}
	_ = cfg.run(w, out, func(v any) {
		mu.Lock()
		defer mu.Unlock()
		if enc.Encode(v) != nil {
			conn.Close()
		}
	}, model)
	in.Close()
	err = proc.Wait()
	closeTest(t, w, h, s, db)
	if err != nil {
		t.Fatal(err)
	}
	s, db = testServer(t, volume)
	h = httptest.NewServer(s)
	w = dialTest(t, h.URL)
	defer closeTest(t, w, h, s, db)
	var saved struct {
		Cards   []app.Card
		History []app.Entry
	}
	if json.Unmarshal(rpc(t, w, "state", app.Params{Live: true}), &saved) != nil || len(saved.Cards) != 1 || len(saved.History) == 0 {
		t.Fatal("no saved revision")
	}
	v := saved.Cards[0]
	if v.ID != c.ID || v.Rev != 2 || v.PreviousBody != c.Body || v.Body == "" || v.Body == c.Body || v.Feedback == "" ||
		v.Comment != c.Comment || v.URL != c.URL || v.At != c.At || v.Alt != c.Alt || v.Status != "review" || v.Approved != 0 || v.Account != c.Account {
		t.Fatal("revision or package changed")
	}
	var snapshot app.State
	if err := db.Load(&snapshot); err != nil || !bytes.Equal(snapshot.Real.Cards[0].Image, png) {
		t.Fatal("lost artwork")
	}
}
