package app

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func cdpLogPacket(t *testing.T, overrides Object) []byte {
	t.Helper()
	packet := Object{"type": "cdpLog", "installation": fixtureInstall, "event": "sample", "site": "x", "errors": 1, "failed": 2, "requests": 20, "editors": 3, "nodes": 98765}
	for k, v := range overrides {
		packet[k] = v
	}
	data, err := json.Marshal(packet)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCDPLocalSummary(t *testing.T) {
	skipLegacyContract(t)
	r := liveLogRig(t)
	prev := bytes.Clone(r.store.data)
	for _, tc := range []struct{ site, event, source, status, action string }{
		{"web", "start", "chrome", "start", "Inspection started"},
		{"x", "sample", "x", "info", "Tab snapshot"},
		{"linkedin", "sample", "linkedin", "info", "Tab snapshot"},
		{"reddit", "end", "reddit", "done", "Inspection ended"},
	} {
		cursor := readLiveTail(t, r, 0).Last
		r.Incoming(cdpLogPacket(t, Object{"site": tc.site, "event": tc.event, "url": xReaderPost, "message": "private message", "id": "private ID", "detail": "private text"}))
		tail := readLiveTail(t, r, cursor)
		want := liveRow{cursor + 1, r.clock.UnixMilli(), tc.source, "CDP", "Tab", tc.action, tc.status, "Requests 20 · Failed 2 · Errors 1 · Editors 3 · DOM nodes 98765"}
		if len(tail.Rows) != 1 || tail.Rows[0] != want {
			t.Fatalf("expected %+v, got %+v", want, tail.Rows)
		}
	}
	if !bytes.Equal(prev, r.store.data) || len(r.frames) != 0 {
		t.Fatal("diagnostics persisted or caused a browser command")
	}
	r.do(t, "pause", Params{Live: true})
	state, err := r.Handle("state", Params{})
	if err != nil || bytes.Contains(state.(json.RawMessage), []byte("DOM nodes 98765")) || bytes.Contains(r.store.data, []byte("DOM nodes 98765")) {
		t.Fatal("diagnostics escaped the local tail")
	}
}

func TestCDPRejectsInvalidSummaries(t *testing.T) {
	r := liveLogRig(t)
	for _, fields := range []Object{
		{"installation": ""}, {"installation": "other"}, {"event": "execute"}, {"site": "chrome"}, {"site": xReaderPost},
		{"errors": -1}, {"errors": 10001}, {"failed": -1}, {"failed": 10001}, {"requests": -1}, {"requests": 10001},
		{"editors": -1}, {"editors": 7}, {"nodes": -1}, {"nodes": 10000001}, {"nodes": 1.1}, {"errors": true}, {"failed": "1"},
		{"editors": nil}, {"errors": nil}, {"requests": nil}, {"nodes": nil}, {"failed": nil},
	} {
		r.Incoming(cdpLogPacket(t, fields))
	}
	packet := cdpLogPacket(t, nil)
	r.Incoming(bytes.Replace(packet, []byte(`"editors":3,`), nil, 1))
	r.Incoming(append([]byte(strings.Repeat(" ", 1024)), packet...))
	r.Incoming(append(packet, []byte(" {}")...))
	if got := readLiveTail(t, r, 0).Rows; len(got) != 0 {
		t.Fatal(got)
	}
	r.Incoming(cdpLogPacket(t, Object{"errors": 0, "failed": 0, "requests": 0, "editors": 0, "nodes": 0}))
	r.Incoming(cdpLogPacket(t, Object{"errors": 10000, "failed": 10000, "requests": 10000, "editors": 6, "nodes": 10000000}))
	if len(readLiveTail(t, r, 0).Rows) != 2 {
		t.Fatal("valid boundary counts rejected")
	}
}

func TestCDPBridgeBinding(t *testing.T) {
	r := liveLogRig(t)
	packet := cdpLogPacket(t, nil)
	old := profileHello(fixtureAccount, xReaderSelf)
	old.Version = "0.1.0"
	r.reply(old)
	r.Incoming(packet)
	replaced := profileHello(fixtureAccount, xReaderSelf)
	replaced.Installation = "00000000-0000-4000-8000-000000000002"
	r.reply(replaced)
	for _, site := range []string{"x", "linkedin"} {
		r.Incoming(cdpLogPacket(t, Object{"site": site, "installation": replaced.Installation}))
	}
	r.reply(profileHello(fixtureAccount, xReaderSelf))
	r.Attach(nil)
	r.Incoming(packet)
	if got := readLiveTail(t, r, 0).Rows; len(got) != 0 {
		t.Fatal(got)
	}
	r.Attach(r)
	r.Incoming(packet)
	if len(readLiveTail(t, r, 0).Rows) != 1 {
		t.Fatal("current session rejected")
	}
	r.do(t, "workspace", Params{Live: true})
	r.Incoming(packet)
	if r.liveLog.size != 0 {
		t.Fatal("diagnostic in demo")
	}
}

func TestCDPHasIndependentBurstLimit(t *testing.T) {
	r := liveLogRig(t)
	packet := cdpLogPacket(t, nil)
	for range 100 {
		r.Incoming(packet)
	}
	if n := len(readLiveTail(t, r, 0).Rows); n != 4 {
		t.Fatal(n)
	}
	click := logPacket(t, Object{"event": "click", "action": "submit", "page": "composer"})
	for range 80 {
		r.Incoming(click)
	}
	tail := readLiveTail(t, r, 0)
	if len(tail.Rows) != 84 || tail.Rows[83].Action != "Submit clicked" {
		t.Fatal("CDP samples crowded out browser progress")
	}
	r.clock = r.clock.Add(time.Second)
	r.Incoming(packet)
	if len(readLiveTail(t, r, tail.Last).Rows) != 1 {
		t.Fatal("CDP rate limit never cleared")
	}
}

func TestCDPDoesNotCompletePendingPublication(t *testing.T) {
	skipLegacyContract(t)
	r := beginPublish(t, "x")
	r.Incoming(cdpLogPacket(t, Object{"event": "end", "id": r.job, "status": "confirmed", "url": xReaderPublished}))
	r.mu.Lock()
	active := r.publisher != nil && r.publisher.id == r.job && r.active == r.job && len(r.awaiting[r.job]) == 0 && r.st.Real.Cards[0].Status == "sending"
	r.mu.Unlock()
	if !active {
		t.Fatal("CDP data changed a pending publication")
	}
	r.confirm(t, "unknown")
}
