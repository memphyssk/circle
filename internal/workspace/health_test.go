package workspace

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/local/circle/internal/app"
	"github.com/local/circle/internal/bridge"
	"golang.org/x/net/websocket"
)

func TestIndependentWorkerSurvivesDesktopDisconnect(t *testing.T) {
	s, db := testServer(t, t.TempDir())
	defer db.Close()
	h := httptest.NewServer(s)
	defer h.Close()
	cfg, e := websocket.NewConfig("ws"+h.URL[4:]+browserPath, origin)
	if e != nil {
		t.Fatal(e)
	}
	cfg.Header.Set("Authorization", "Bearer "+workerSecret(testToken))
	cfg.Header.Set("X-Circle-Version", bridge.TabVersion)
	c, e := websocket.DialConfig(cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	w := newWire(c, 16<<20)
	hello := app.Object{"type": "hello", "version": bridge.TabVersion, "installation": "0e89faad-1a2b-4345-a9c4-000000000001", "account": "https://www.linkedin.com/in/fixture-owner/", "linkedInState": "ready", "xState": "missing"}
	if e = w.send("browser", hello); e != nil {
		t.Fatal(e)
	}
	if m, e := w.read(); e != nil || m.Kind != "welcome" {
		t.Fatal(e, m.Kind)
	}
	desktop := dialTest(t, h.URL)
	rpc(t, desktop, "state", app.Params{})
	desktop.conn.Close()
	for i := 0; i < 100 && s.connected.Load(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if v := s.health(); v.Desktop || !v.Independent || v.Bridge != bridge.TabVersion {
		t.Fatal(v)
	}
	if second, e := websocket.DialConfig(cfg); e == nil {
		second.Close()
		t.Fatal("competing browser")
	}
	for _, p := range []string{"/v1/checks", "/v1/history/board/1", endpoint} {
		req := httptest.NewRequest("GET", p, nil)
		req.Header.Set("Authorization", "Bearer "+workerSecret(testToken))
		r := httptest.NewRecorder()
		s.ServeHTTP(r, req)
		if r.Code != 401 {
			t.Fatal("scoped credentials accepted", r.Code)
		}
	}
	if e = w.send("desktop", app.Object{"method": "state"}); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 100 && s.browser.Load(); i++ {
		time.Sleep(time.Millisecond * 10)
	}
	if s.browser.Load() || s.health().Bridge != "" {
		t.Fatal("failed to detach invalid worker")
	}
}

func TestChecksPersistAndCannotSkipOutage(t *testing.T) {
	dir := t.TempDir()
	_, db := testServer(t, dir)
	at := int64(100000)
	h := app.Health{Live: true, Auto: true, Independent: true, Writer: true, PairedLinkedIn: true, PairedX: true, Version: "1", Bridge: "1"}
	for i := 0; i < 3; i++ {
		h.Scans = append([]app.ScanCheck{{At: at + int64(i)*60000, Network: "linkedin", Lane: "recent", Actual: "recent", Scheduled: true, Partial: i == 0, Batches: 1}}, h.Scans...)
		b, _ := json.Marshal(h)
		if e := db.RecordCheck(at+int64(i)*60000, i == 0, b); e != nil {
			t.Fatal(e)
		}
	}
	db.Close()
	s, db := testServer(t, dir)
	defer db.Close()
	r, e := s.report(at + 5*60000)
	if e != nil || r.Start != at || r.Samples != 3 || r.State != "stalled" || r.Recovered["linkedin/recent"] != 1 {
		t.Fatal(r, e)
	}
	b, _ := json.Marshal(h)
	for _, delta := range []int64{72 * 3600000, 73 * 3600000} {
		if e := db.RecordCheck(at+delta, false, b); e != nil {
			t.Fatal(e)
		}
	}
	r, e = s.report(at + 73*3600000)
	if e != nil || r.State != "needs review" || r.Samples != 4 || r.Start != at {
		t.Fatal(e, r)
	}
}

func TestFollowupPreservesOriginalWindow(t *testing.T) {
	dir := t.TempDir()
	s, db := testServer(t, dir)
	start := int64(100000)
	hour := int64(3600000)
	h := app.Health{Live: true, Auto: true, Independent: true, Writer: true, PairedLinkedIn: true, PairedX: true, Version: "1", Bridge: "1"}
	healthy, _ := json.Marshal(h)
	h.Unknown = 1
	impaired, _ := json.Marshal(h)
	if e := db.StartFollowup(start, healthy); e == nil {
		t.Fatal("missing initial run")
	}
	if e := db.RecordCheck(start, true, impaired); e != nil {
		t.Fatal(e)
	}
	if e := db.StartFollowup(start+hour, healthy); e != nil {
		t.Fatal(e)
	}
	if e := db.StartFollowup(start+2*hour, healthy); e != nil {
		t.Fatal(e)
	}
	r, e := s.windowReport(start+hour, true)
	if e != nil || r.Start != start+hour || r.Impaired != 0 || r.Samples != 1 {
		t.Fatal(e, r)
	}
	db.Close()
	s, db = testServer(t, dir)
	defer db.Close()
	for _, delta := range []int64{72*hour - 20000, 72 * hour, 72*hour + 100000, 73 * hour, 74 * hour} {
		if e := db.RecordCheck(start+delta, false, healthy); e != nil {
			t.Fatal(e)
		}
	}
	r, e = s.report(start + 74*hour)
	if e != nil || r.Start != start || r.Impaired != 1 || r.Last != start+72*hour || r.Samples != 4 || r.State != "needs review" {
		t.Fatal(e, r)
	}
	r, e = s.windowReport(start+74*hour, true)
	if e != nil || r.Start != start+hour || r.Impaired != 0 || r.Last != start+73*hour || r.Samples != 5 || r.State != "needs review" {
		t.Fatal(e, r)
	}
}

func TestSeparateOwnerWorkspaces(t *testing.T) {
	a, adb := testServer(t, t.TempDir())
	defer adb.Close()
	b, bdb := testServer(t, t.TempDir())
	defer bdb.Close()
	b.token = "b" + testToken[1:]
	data, _ := json.Marshal(app.Health{Posts: 87})
	if e := adb.RecordCheck(96000, true, data); e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{"/v1/checks", "/v1/checks/followup", "/v1/history/board/1", "/v1/history/rehearsal", "/v1/desktop", "/v1/browser"} {
		for _, token := range []string{a.token, workerSecret(a.token)} {
			req := httptest.NewRequest("GET", p, nil)
			if p == "/v1/desktop" || p == "/v1/browser" {
				req.Header.Set("Origin", origin)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("X-Circle-Version", bridge.TabVersion)
			response := httptest.NewRecorder()
			b.ServeHTTP(response, req)
			if response.Code != 401 {
				t.Fatal("incorrect isolation for", p, response.Code)
			}
		}
	}
	if r, e := b.report(96000); e != nil || r.Start != 0 || r.Samples != 0 {
		t.Fatal(e, r)
	}
}
