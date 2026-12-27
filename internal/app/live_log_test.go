package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func liveLogRig(t *testing.T) *approvalRig {
	t.Helper()
	r := newXReaderFixture(t)
	r.reply(profileHello(fixtureAccount, xReaderSelf))
	r.do(t, "clearLog", Params{Live: true})
	return r
}

func readLiveTail(t *testing.T, r *approvalRig, after int64) liveTail {
	t.Helper()
	v, err := r.Handle("logTail", Params{Live: true, After: after})
	if err != nil {
		t.Fatal(err)
	}
	tail, ok := v.(liveTail)
	if !ok || !tail.Live || tail.Rows == nil {
		t.Fatalf("invalid desktop log response: %+v", v)
	}
	return tail
}

// Use the actual, lower-camel-case Chrome envelope, not a marshaled bridgeEvent.
func logPacket(t *testing.T, overrides Object) []byte {
	t.Helper()
	p := Object{"type": "liveLog", "installation": fixtureInstall, "site": "x", "event": "page", "page": "home", "action": "ready", "status": "done"}
	for k, v := range overrides {
		p[k] = v
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestLiveLogTailWrapAndClear(t *testing.T) {
	r := liveLogRig(t)
	start := readLiveTail(t, r, 0)
	if !start.Reset || len(start.Rows) != 0 || start.Last <= 0 {
		t.Fatalf("expected cleared session with a nonzero cursor: %+v", start)
	}
	// Clearing advances the sequence without writing a row. This also exercises
	// wraparound with the ring's first entry at a nonzero offset.
	write := func(n int) {
		r.mu.Lock()
		defer r.mu.Unlock()
		for i := 0; i < n; i++ {
			r.trace("circle", "Reader", "", "Reading", "info", fmt.Sprint(r.liveLog.last+1))
		}
	}
	check := func(after, last int64, count int, reset bool) liveTail {
		t.Helper()
		out := readLiveTail(t, r, after)
		if out.Last != last || len(out.Rows) != count || out.Reset != reset {
			t.Fatalf("after %d got last=%d count=%d reset=%t, want %d/%d/%t", after, out.Last, len(out.Rows), out.Reset, last, count, reset)
		}
		for i, row := range out.Rows {
			if want := last - int64(count) + 1 + int64(i); row.ID != want || row.Detail != fmt.Sprint(want) {
				t.Fatalf("row %d: %+v, want sequence %d", i, row, want)
			}
		}
		return out
	}
	write(2)
	first := check(start.Last, start.Last+2, 2, false)
	check(first.Last, first.Last, 0, false)
	write(2*liveLogLimit + 5)
	last := first.Last + 2*liveLogLimit + 5
	floor := last - liveLogLimit
	for _, cursor := range []int64{0, -1, first.Last, floor - 1, last + 1} {
		check(cursor, last, liveLogLimit, true)
	}
	check(floor, last, liveLogLimit, false)
	check(last-1, last, 1, false)
	if first.Rows[0].ID != start.Last+1 || len(r.liveLog.rows) != liveLogLimit {
		t.Fatal("returned tail aliased the live ring or ring grew past capacity")
	}
	r.do(t, "clearLog", Params{Live: true})
	check(last, last+1, 0, true)
	write(1)
	check(last, last+2, 1, true)
	check(last+1, last+2, 1, false)
}

func TestLiveLogBrowserProjection(t *testing.T) {
	r := liveLogRig(t)
	cursor := readLiveTail(t, r, 0).Last
	for _, tc := range []struct {
		fields                           Object
		site, tool, page, action, detail string
	}{
		{nil, "x", "Page", "Home", "Page ready", ""},
		{Object{"event": "tab", "action": "inspect", "site": "linkedin", "page": "feed"}, "linkedin", "Tab", "Network feed", "Verify tab", ""},
		{Object{"event": "scroll", "action": "scrollTo", "pixels": -624, "step": 16}, "x", "Scroll", "Home", "Scroll up", "Step 16 · 624 px"},
		{Object{"event": "scroll", "action": "scrollDown", "pixels": 0}, "x", "Scroll", "Home", "Scroll down", "No movement"},
		{Object{"event": "scroll", "action": "scrollDown", "pixels": 1000000}, "x", "Scroll", "Home", "Scroll down", "1000000 px"},
		{Object{"event": "batch", "action": "read", "count": 1}, "x", "Reader", "Home", "Read batch", "1 new item"},
		{Object{"event": "batch", "action": "read", "count": 0}, "x", "Reader", "Home", "Read batch", "0 new items"},
		{Object{"event": "result", "action": "read", "count": 23}, "x", "Browser", "Home", "Read result", "23 items"},
	} {
		r.Incoming(logPacket(t, tc.fields))
		got := readLiveTail(t, r, cursor)
		want := liveRow{cursor + 1, r.clock.UnixMilli(), tc.site, tc.tool, tc.page, tc.action, "done", tc.detail}
		if got.Reset || got.Last != cursor+1 || !slices.Equal(got.Rows, []liveRow{want}) {
			t.Fatalf("unexpected projection %+v, want %+v", got, want)
		}
		cursor = got.Last
	}
}

func TestLiveLogRejectsUntrustedBrowserPackets(t *testing.T) {
	r := liveLogRig(t)
	cursor := readLiveTail(t, r, 0).Last
	for _, fields := range []Object{
		{"installation": ""}, {"installation": "foreign"}, {"site": "openai"}, {"site": xReaderSelf},
		{"event": "post body"}, {"page": xReaderPost}, {"action": "@private"}, {"status": "token"},
		{"account": fixtureAccount}, {"url": xReaderPost}, {"detail": "raw text"}, {"reason": "secret"},
		{"count": -1}, {"count": 1000001}, {"count": "123"}, {"pixels": 1000001}, {"pixels": -1000001},
		{"pixels": 1.5}, {"step": 0}, {"step": 1000001}, {"step": true},
	} {
		r.Incoming(logPacket(t, fields))
		if got := readLiveTail(t, r, cursor); got.Last != cursor || len(got.Rows) != 0 {
			t.Fatalf("accepted invalid field %+v", fields)
		}
	}
	valid := logPacket(t, nil)
	r.Incoming(append([]byte(strings.Repeat(" ", 1024)), valid...))
	r.Incoming(append(valid, []byte(" {}")...))
	r.Incoming(valid[:len(valid)-1])
	hello := profileHello(fixtureAccount, xReaderSelf)
	hello.Version = "0.1.0"
	r.reply(hello)
	r.Incoming(valid)
	r.reply(profileHello(fixtureAccount, xReaderSelf))
	r.Attach(nil)
	r.Incoming(valid)
	if got := readLiveTail(t, r, cursor); got.Last != cursor || len(got.Rows) != 0 {
		t.Fatalf("accepted invalid packet, outdated bridge, or detached sender: %+v", got)
	}
	r.Attach(r)
	r.Incoming(valid)
	if len(readLiveTail(t, r, cursor).Rows) != 1 {
		t.Fatal("rejected a valid packet after reattachment")
	}
}

func TestLiveLogRejectsUnpairedReplacementBridge(t *testing.T) {
	r := liveLogRig(t)
	hello := profileHello(fixtureAccount, xReaderSelf)
	hello.Installation = "00000000-0000-4000-8000-000000000002"
	r.reply(hello)
	cursor := readLiveTail(t, r, 0).Last
	for _, site := range []string{"x", "linkedin"} {
		r.Incoming(logPacket(t, Object{"site": site, "installation": hello.Installation}))
	}
	if got := readLiveTail(t, r, cursor); len(got.Rows) != 0 {
		t.Fatalf("accepted progress from a replacement bridge: %+v", got.Rows)
	}
}

func TestLiveLogBrowserBurstLimit(t *testing.T) {
	r := liveLogRig(t)
	packet := logPacket(t, nil)
	for range 100 {
		r.Incoming(packet)
	}
	if n := len(readLiveTail(t, r, 0).Rows); n != 80 {
		t.Fatalf("expected a burst of 80, got %d", n)
	}
	r.clock = r.clock.Add(time.Second)
	r.Incoming(packet)
	r.clock = r.clock.Add(-time.Hour)
	r.Incoming(packet)
	if n := len(readLiveTail(t, r, 0).Rows); n != 82 {
		t.Fatalf("logging did not recover after clock change: %d", n)
	}
}

func TestLiveLogLocalSessionOnly(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestLiveLogLocalSessionOnly")
}

func TestLiveLogPublishPhases(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestLiveLogPublishPhases")
}

func TestLiveLogBlockedClick(t *testing.T) {
	r := liveLogRig(t)
	r.Incoming(logPacket(t, Object{"event": "click", "action": "permit", "status": "blocked", "page": "composer"}))
	got := readLiveTail(t, r, 0)
	if len(got.Rows) != 1 || got.Rows[0].Status != "blocked" || got.Rows[0].Action != "Click refused" || got.Rows[0].Detail != "" {
		t.Fatalf("denied click reported as an authorization %+v", got)
	}
}

func TestLiveLogDeliveryResults(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestLiveLogDeliveryResults")
}

func TestLiveLogFailureToPersistReceipt(t *testing.T) {
	r, p := xRecoveryRig(t)
	r.store.fail = "confirmed"
	r.do(t, "approve", p)
	r.check(t, "linking", 3)
	var unsaved bool
	for _, row := range readLiveTail(t, r, 0).Rows {
		if row.Action == "Delivery confirmed" {
			t.Fatal("a rolled-back transition was shown as confirmed")
		}
		if row.Action == "Result could not be saved" && row.Status == "unknown" {
			unsaved = true
		}
	}
	if !unsaved || r.store.failures != 1 {
		t.Fatal("missing failed-save indication")
	}
}

func TestLiveLogScanAndWaitingTransitions(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestLiveLogScanAndWaitingTransitions")
}

func TestProfileReadLogUsesOnlyKnownIssues(t *testing.T) {
	r := liveLogRig(t)
	fields := Object{"site": "linkedin", "event": "result", "page": "owner", "action": "read", "status": "failed", "issue": "script"}
	r.Incoming(logPacket(t, fields))
	fields["issue"] = fixtureAccount
	r.Incoming(logPacket(t, fields))
	fields["issue"] = "login"
	fields["site"] = "x"
	r.Incoming(logPacket(t, fields))
	fields["site"] = "linkedin"
	fields["page"] = "own"
	fields["status"] = "info"
	fields["issue"] = "empty"
	r.Incoming(logPacket(t, fields))
	rows := readLiveTail(t, r, 0).Rows
	if len(rows) != 2 || rows[0].Detail != "LinkedIn reader did not respond" || rows[0].Page != "My profile" ||
		rows[1].Detail != profileIssue["empty"] || rows[1].Page != "My posts" {
		t.Fatal("profile detail needs a known issue, a dedicated page and a scoped read result", rows)
	}
}

func TestCommentScrollIsNotAStop(t *testing.T) {
	r := liveLogRig(t)
	r.logDecision("linkedin", "Publishing agent", "Comment", 1, "scroll", "")
	rows := readLiveTail(t, r, 0).Rows
	last := rows[len(rows)-1]
	if last.Status != "info" || last.Action != "Selected · Scroll to control" {
		t.Fatal(last)
	}
}
