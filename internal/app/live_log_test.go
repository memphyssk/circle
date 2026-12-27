package app

import (
	"bytes"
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
	skipLegacyContract(t)
	r := liveLogRig(t)
	before := bytes.Clone(r.store.data)
	r.Incoming(logPacket(t, Object{"event": "scroll", "action": "scrollDown", "pixels": 76543}))
	tail := readLiveTail(t, r, 0)
	if len(tail.Rows) != 1 || tail.Rows[0].Detail != "76543 px" {
		t.Fatal("missing live progress")
	}
	for _, cmd := range []string{"logTail", "clearLog"} {
		r.reject(t, cmd, Params{})
		r.reject(t, cmd, Params{Live: true, phone: &phoneSession{}})
		r.reject(t, cmd, Params{Live: true, telegram: &telegramPermit{}})
	}
	if !bytes.Equal(before, r.store.data) || len(r.frames) != 0 || len(readLiveTail(t, r, 0).Rows) != 1 {
		t.Fatal("log traffic persisted state, contacted Chrome or allowed remote clear")
	}
	r.do(t, "pause", Params{Live: true}) // force a durable save while rows exist
	v, err := r.Handle("state", Params{})
	if err != nil || bytes.Contains(v.(json.RawMessage), []byte("76543 px")) || bytes.Contains(r.store.data, []byte("76543 px")) {
		t.Fatal("live trace escaped into desktop state or durable storage")
	}
	r.do(t, "workspace", Params{Live: true})
	r.Incoming(logPacket(t, nil))
	r.reject(t, "clearLog", Params{})
	r.reject(t, "logTail", Params{Live: true})
	demo, err := r.Handle("logTail", Params{After: tail.Last})
	if err != nil {
		t.Fatal(err)
	}
	if d := demo.(liveTail); d.Live || !d.Reset || d.Last != 0 || len(d.Rows) != 0 || r.liveLog.size != 0 {
		t.Fatalf("demo exposed personal log %+v", d)
	}
	r.do(t, "workspace", Params{})
	if d := readLiveTail(t, r, tail.Last); !d.Reset || len(d.Rows) != 1 || d.Rows[0].Action != "Personal workspace opened" {
		t.Fatalf("old rows survived a workspace change %+v", d)
	}
}

func TestLiveLogPublishPhases(t *testing.T) {
	skipLegacyContract(t)
	// Both OpenAI and Chrome terminate in local fixtures. The agent's choice,
	// the single-use grant and even a reported click do not confirm delivery.
	r := beginPublish(t, "x")
	key, page := id(), r.page(1, "submit")
	r.observe(key, r.job, page)
	r.model.request(t)
	r.model.finish <- `{"action":"submit","target":7}`
	r.decision(t, key, "submit")
	r.Incoming(logPacket(t, Object{"event": "click", "action": "permit", "page": "composer"}))
	r.Incoming(logPacket(t, Object{"event": "click", "action": "submit", "page": "composer"}))
	r.Incoming(logPacket(t, Object{"event": "result", "action": "execute", "page": "home"}))
	before := readLiveTail(t, r.approvalRig, 0)
	var phases []string
	for _, row := range before.Rows {
		if row.Site == "x" {
			phases = append(phases, row.Action)
		}
	}
	want := []string{"Approved", "Dispatch started", "Choosing an action", "Selected · Submit approved post", "Click authorized", "Submit clicked", "Browser response"}
	if !slices.Equal(phases, want) {
		t.Fatalf("unexpected publication timeline: %v", phases)
	}
	r.verifyAgent(t, "verify", "confirm", xReaderPublished, "")
	verified := readLiveTail(t, r.approvalRig, before.Last)
	if len(verified.Rows) != 2 || verified.Rows[1].Tool != "Verification agent" {
		t.Fatalf("missing agent verification %v", verified.Rows)
	}
	r.confirm(t, "confirmed")
	after := readLiveTail(t, r.approvalRig, verified.Last)
	if len(after.Rows) != 1 || after.Rows[0].Action != "Delivery confirmed" || after.Rows[0].Status != "done" {
		t.Fatalf("confirmation missing after verified receipt %+v", after)
	}
	log, err := json.Marshal(readLiveTail(t, r.approvalRig, 0))
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{fixtureInstall, xReaderSelf, xReaderPublished, xReviewPost().Body, r.job, key, page.Summary, page.Options[0].Label} {
		if bytes.Contains(log, []byte(private)) {
			t.Fatal("account, post, observation or job identifier leaked into the log")
		}
	}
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
	skipLegacyContract(t)
	for _, tc := range []struct {
		result, action, status string
		frames                 int
	}{
		{"failed", "Delivery failed", "failed", 2},
		{"unknown", "Delivery unverified", "unknown", 2},
		{"partial", "Partial delivery", "unknown", 3},
		{"confirmed", "Delivery confirmed", "done", 3},
	} {
		t.Run(tc.result, func(t *testing.T) {
			r, p := xRecoveryRig(t)
			normal := r.transform
			r.transform = func(cmd Object, resp *Reply) {
				normal(cmd, resp)
				switch {
				case tc.result == "failed", tc.result == "partial" && cmd["kind"] == "comment":
					resp.Status, resp.URL, resp.Reason = "error", "", oldXAudienceError+" private-error-text"
				case tc.result == "unknown":
					resp.URL, resp.Reason = "", "private-error-text"
				}
			}
			r.do(t, "approve", p)
			r.check(t, tc.result, tc.frames)
			tail := readLiveTail(t, r, 0)
			var delivery []liveRow
			for _, row := range tail.Rows {
				if strings.Contains(fmt.Sprint(row), "private-error-text") {
					t.Fatal("raw failure reason leaked into live log")
				}
				if row.Tool == "Delivery" {
					delivery = append(delivery, row)
				}
			}
			if len(delivery) != tc.frames+1 || delivery[0].Action != "Approved" || delivery[1].Action != "Dispatch started" {
				t.Fatalf("unexpected delivery lifecycle %+v", delivery)
			}
			if tc.frames == 3 && (delivery[2].Action != "Post confirmed" || delivery[2].Detail != "Preparing follow-up") {
				t.Fatalf("missing intermediate link step %+v", delivery)
			}
			last := delivery[len(delivery)-1]
			if last.Action != tc.action || last.Status != tc.status || tc.result == "failed" && last.Detail != "Audience verification failed" {
				t.Fatalf("wrong terminal delivery row %+v", last)
			}
		})
	}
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
	skipLegacyContract(t)
	r := liveLogRig(t)
	r.mu.Lock()
	r.st.Real.Cards = []Card{{ID: "due", Status: "approved", Network: "x"}, {ID: "future", Status: "approved", At: r.clock.Add(time.Hour).UnixMilli()}}
	r.busy["feedScan"] = true
	for range 3 {
		r.traceJobsChanged()
		r.traceBusyDelivery()
	}
	r.clock = r.clock.Add(145 * time.Millisecond)
	r.traceScan(&feedScan{Site: "linkedin", Lane: "recent", Seen: 43, New: 7, Batches: 4, Deep: true, Partial: true, Code: "loading", Owner: fixtureAccount})
	delete(r.busy, "feedScan")
	r.finishLogJob("feedScan", "done")
	r.traceJobsChanged()
	r.st.Paused = true
	r.traceBusyDelivery()
	r.mu.Unlock()
	got := readLiveTail(t, r, 0).Rows
	if len(got) != 5 || got[0].Status != "start" || got[1].Detail != "Reading feeds" || got[1].Site != "x" || got[4].Detail != "Agent paused" {
		t.Fatalf("duplicate task, duplicate wait, or missing change of cause %+v", got)
	}
	if scan := got[2]; scan.Action != "Deep scan" || scan.Page != "Feed · Most recent" || scan.Status != "info" || scan.Detail != "43 seen · 7 new · 4 batches · "+feedReasonText("loading") {
		t.Fatalf("unexpected partial feed summary %+v", scan)
	}
	if got[3].Status != "done" || got[3].Detail != "145 ms" {
		t.Fatalf("incorrect job completion %+v", got[3])
	}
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
