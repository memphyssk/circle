package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/bridge"
)

func TestFeedIndependentNetworksAndRecovery(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	r.Hello.XState = "ready"
	r.Hello.LinkedInState = "ready"
	original := r.transform
	r.transform = func(cmd Object, rp *Reply) {
		original(cmd, rp)
		if rp.Account == fixtureAccount {
			rp.Status = "error"
			rp.Items = nil
			rp.Reason = "[feed.li.layout] No verifiable LinkedIn posts. root=1 cards=7 bylines=0 links=0 posts=0"
			rp.Scan = &feedScan{Lane: "relevant", Seen: 0, Batches: 13, ElapsedMs: 5021, Partial: true}
		}
	}
	err := r.scanFeeds(context.Background(), true)
	if err == nil || strings.Count(err.Error(), "LinkedIn") != 1 || strings.Contains(err.Error(), "X ·") {
		t.Fatal(err)
	}
	if len(r.frames) != 4 || len(r.feed.scans) != 4 || len(r.feed.posts) != 1 {
		t.Fatal("did not preserve X on LI failure")
	}
	stats := r.feedView()["Networks"].(map[string]*feedNetwork)
	if stats["linkedin"].Total != 0 || !stats["linkedin"].Partial || !strings.Contains(stats["linkedin"].Status, "authors") || stats["x"].Total != 1 {
		t.Fatalf("%+v %+v", stats["linkedin"], stats["x"])
	}
	s := r.feed.scans[0]
	if !s.Failed || s.Code != "layout_bylines" || s.ReadMs != 5021 || s.Tab != "ready" {
		t.Fatalf("missing stage: %+v", s)
	}
	r.transform = original
	r.clock = r.clock.Add(31 * time.Minute)
	if ok, deep := r.siteFeedDue("linkedin", r.clock); !ok || !deep {
		t.Fatal("X success suppressed LinkedIn deep retry")
	}
	if ok, deep := r.siteFeedDue("x", r.clock); !ok || deep {
		t.Fatal("X deep run unnecessarily repeated")
	}
	r.do(t, "feedScan", Params{Live: true, Allow: true, Site: "linkedin"})
	r.settled(t, 6)
	for _, cmd := range r.frames[4:] {
		if cmd.Object["account"] != fixtureAccount || cmd.Object["type"] != "read" {
			t.Fatal("targeted scan used wrong account")
		}
	}
	if ok, _ := r.siteFeedDue("x", r.clock); !ok {
		t.Fatal("LI-only scan changed X cadence")
	}
	r.reject(t, "feedScan", Params{Live: true, Allow: true, Site: "unknown"})
	r.Hello.XAccount = ""
	r.reject(t, "feedScan", Params{Live: true, Allow: true, Site: "x"})
}

func TestScheduledFeedRetriesAgentUnavailableWithoutSavingIntermediateScan(t *testing.T) {
	r := newFeedRig(t)
	base := r.transform
	attempts := 0
	r.transform = func(cmd Object, rp *Reply) {
		base(cmd, rp)
		if cmd["account"] != fixtureAccount {
			return
		}
		attempts++
		if attempts == 1 {
			rp.Scan.Partial = true
			rp.Scan.Stop = "agent unavailable"
		}
	}
	if err := r.scanFeedsFor(context.Background(), true, "linkedin", true); err != nil {
		t.Fatal(err)
	}
	if attempts != 2 {
		t.Fatalf("attempts %d", attempts)
	}
	if len(r.feed.scans) != 1 || r.feed.scans[0].Partial || r.feed.scans[0].Failed {
		t.Fatalf("scans %+v", r.feed.scans)
	}
}

func TestScheduledFeedRecordsFinalAgentUnavailableOnce(t *testing.T) {
	r := newFeedRig(t)
	base := r.transform
	r.transform = func(cmd Object, rp *Reply) {
		base(cmd, rp)
		if cmd["account"] == fixtureAccount {
			rp.Scan.Partial = true
			rp.Scan.Stop = "agent unavailable"
		}
	}
	if err := r.scanFeedsFor(context.Background(), true, "linkedin", true); err != nil {
		t.Fatal(err)
	}
	if len(r.feed.scans) != 1 || !r.feed.scans[0].Partial || !r.feed.scans[0].Failed {
		t.Fatalf("scans %+v", r.feed.scans)
	}
}
func TestFeedResumeHints(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	start := r.clock
	existing := readerPeerItem("post", r.clock)
	key := feedKey("x", xReaderSelf, existing.URL)
	r.feed.posts[key] = &feedPost{Observation: existing, Owner: xReaderSelf, Site: "x", Extra: &feedExtra{}, Updated: start.UnixMilli()}
	r.feed.scans = []feedScan{
		{Site: "x", Owner: xReaderSelf, Lane: "following", When: start.UnixMilli(), Deep: true, Partial: true, Stop: "X check stopped. Browser navigation stopped. Check sign-in or account verification."},
		{Site: "x", Owner: xReaderSelf, Lane: "following", When: start.Add(-5 * time.Minute).UnixMilli(), Deep: false, Partial: true, Seen: 391, Stop: "time limit"},
	}
	if err := r.scanFeedsFor(context.Background(), true, "x", false); err != nil {
		t.Fatal(err)
	}
	if len(r.frames) != 2 {
		t.Fatal("ran unrelated jobs")
	}
	plan := r.frames[0].Object["feed"].(Object)
	if plan["resume"] != true || plan["resumeSeen"] != 391 || r.frames[1].Object["feed"].(Object)["resume"] != nil {
		t.Fatal("resume crossed timelines", plan)
	}
	if !r.feed.scans[1].Resumed {
		t.Fatal("resume was not recorded")
	}
	if err := r.scanFeedsFor(context.Background(), true, "x", false); err != nil {
		t.Fatal(err)
	}
	if r.frames[2].Object["feed"].(Object)["resume"] != nil {
		t.Fatal("resume persisted after success")
	}
}
func TestFeedAccountLossSuppressesRepeatedChecks(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	original := r.transform
	r.transform = func(cmd Object, rp *Reply) {
		original(cmd, rp)
		if rp.Account == xReaderSelf {
			rp.Status = "error"
			rp.Reason = "[feed.account] The active account differs."
			rp.Items = nil
		}
	}
	err := r.scanFeeds(context.Background(), true)
	if err == nil || len(r.frames) != 3 || strings.Count(err.Error(), "X ·") != 1 {
		t.Fatal(err, len(r.frames))
	}
	if r.frames[2].Object["account"] != fixtureAccount {
		t.Fatal("wrong network was suppressed")
	}
}
func TestFeedBalancedView(t *testing.T) {
	r := newFeedRig(t)
	for i := 0; i < 502; i++ {
		o := readerPeerItem("post", r.clock)
		o.ID = fmt.Sprintf("id%d", i)
		o.Seen = r.clock.Add(time.Duration(i-502) * time.Minute).UnixMilli()
		o.URL = fmt.Sprintf("%s/status/%d", xReaderPeer, i+1)
		site := "x"
		if i == 0 {
			site = "linkedin"
			o.Profile = li + "in/peer/"
			o.URL = fixturePost
		}
		r.feed.posts[o.ID] = &feedPost{Observation: o, Site: site, Extra: &feedExtra{}}
	}
	next := r.clock.Add(time.Hour).UnixMilli()
	r.feed.posts["id1"].Retry = next
	r.feed.posts["id2"].Retry = next + 1
	v := r.feedView()
	posts := v["Posts"].([]Object)
	stats := v["Networks"].(map[string]*feedNetwork)
	if stats["x"].Retrying != 2 || stats["x"].NextRetry != next || stats["linkedin"].Retrying != 0 {
		t.Fatal("retry summary omitted older posts")
	}
	if len(posts) != 401 || posts[400]["Site"] != "linkedin" || stats["linkedin"].Total != 1 || stats["x"].Total != 501 {
		t.Fatal("LinkedIn missing after X burst")
	}
}
func TestFeedDiagnosticProjection(t *testing.T) {
	r := newFeedRig(t)
	const secret = "private-marker"
	r.Hello.Version = secret
	r.Hello.LinkedInState = secret
	r.feed.scans = []feedScan{
		{Owner: secret, Site: "linkedin", Stop: "LinkedIn check stopped. The agent page changed. " + secret, Partial: true, Lane: "relevant", Version: secret, Actual: secret, Tab: secret, Code: secret},
		{Owner: secret, Site: "x", Lane: "following", Stop: "X check stopped. Browser navigation stopped. Check sign-in or account verification.", Partial: true},
		{Owner: secret, Site: "x", Lane: secret, Stop: secret, Actual: secret},
		{Owner: secret, Site: secret, Lane: secret, Stop: secret, Actual: secret},
	}
	report := r.feedView()["Diagnostics"].(string)
	if strings.Contains(report, secret) || strings.Contains(report, xReaderSelf) || strings.Contains(report, fixtureAccount) || strings.Contains(report, "sign-in") || !strings.Contains(report, "unverified") || !strings.Contains(report, "changed") {
		t.Fatal(report)
	}
	if !json.Valid([]byte(report)) {
		t.Fatal("malformed report")
	}
}

type feedReportProbe struct {
	started chan []byte
	wait    chan struct{}
	stopped chan bool
}

func (p *feedReportProbe) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	data, _ := io.ReadAll(req.Body)
	if req.URL.String() != "https://test-reports.up.railway.app/v1/feed" || req.Method != "POST" || req.Header.Get("Authorization") != "Bearer "+strings.Repeat("Z", 36) || req.Header.Get("Cookie") != "" {
		p.started <- nil
		return nil, fmt.Errorf("bad target")
	}
	p.started <- data
	select {
	case <-req.Context().Done():
		p.stopped <- true
		return nil, req.Context().Err()
	case <-p.wait:
	}
	return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
}
func TestFeedReportingOptInIsolation(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	probe := &feedReportProbe{started: make(chan []byte, 10), wait: make(chan struct{}, 1), stopped: make(chan bool, 1)}
	old := http.DefaultTransport
	http.DefaultTransport = probe
	t.Cleanup(func() { http.DefaultTransport = old })
	setup := Params{Live: true, URL: "https://test-reports.up.railway.app", Secret: strings.Repeat("Z", 36)}
	for _, url := range []string{"http://test-reports.up.railway.app", "https://other.invalid", "https://test-reports.up.railway.app/a", "https://a@b.up.railway.app", "https://a.up.railway.app?x", "https://a.up.railway.app:7777", "https://test-reports.up.railway.app.example.com"} {
		invalid := setup
		invalid.URL = url
		r.reject(t, "feedReporting", invalid)
	}
	bad := setup
	bad.Secret = "sk-" + setup.Secret
	r.reject(t, "feedReporting", bad)
	if e := r.readX(context.Background(), "feed", ""); e != nil {
		t.Fatal(e)
	}
	if len(r.reporting.pending) > 0 || len(probe.started) > 0 {
		t.Fatal("sent without opt in")
	}
	r.do(t, "feedReporting", setup)
	if len(r.reporting.pending) > 0 {
		t.Fatal("uploaded history")
	}
	v, _ := r.Handle("state", Params{})
	if strings.Contains(string(v.(json.RawMessage)), setup.Secret) {
		t.Fatal("leaked credential to state")
	}
	if e := r.readX(context.Background(), "feed", ""); e != nil {
		t.Fatal(e)
	}
	select {
	case raw := <-probe.started:
		var report Object
		if json.Unmarshal(raw, &report) != nil || len(report) != 20 || report["code"] != "end" || report["site"] != "x" || report["version"] != bridge.TabVersion || strings.Contains(string(raw), "https:") || strings.Contains(string(raw), "Bailey") || strings.Contains(string(raw), setup.Secret) {
			t.Fatal("bad projection", string(raw))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing report")
	}
	r.do(t, "feedReporting", Params{Live: true, Clear: true})
	select {
	case <-probe.stopped:
	case <-time.After(time.Second):
		t.Fatal("request not cancelled")
	}
	var saved State
	if err := r.store.Load(&saved); err != nil || saved.Reporting.Secret != "" || r.reportingView()["Enabled"] != false {
		t.Fatal("failed to remove token")
	}
}

func TestPartialLinkedInScanWithExcerpts(t *testing.T) {
	skipLegacyContract(t)
	for _, tc := range []struct {
		stop, code string
		resume     bool
	}{
		{"time limit", "time_limit", true},
		{"scroll stalled", "stall", true},
		{"agent stopped", "stopped", true},
		{"agent finished", "layout_permalinks", false},
		{"end of feed", "layout_permalinks", false},
		{"lane fallback, time limit", "fallback", false},
	} {
		reason := "Missing post links. " + tc.stop
		if got := feedReasonCode(reason); got != tc.code || resumableFeed(reason) != tc.resume {
			t.Errorf("wrong status %q code %s resume %v", reason, got, resumableFeed(reason))
		}
	}
}

func TestVerifiedWindowWithReadOnlyExcerpts(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	original := r.transform
	r.transform = func(cmd Object, rp *Reply) {
		original(cmd, rp)
		rp.Scan.Stop = "post window reached"
		rp.Scan.Seen = 12
		rp.Scan.Unlinked = 1
		rp.Previews = []feedPreview{{Profile: li + "in/another/", Author: "Another", Text: "Unlinked example"}}
	}
	scan := func() {
		t.Helper()
		if err := r.scanFeedsFor(context.Background(), false, "linkedin", false); err != nil {
			t.Fatal(err)
		}
	}
	scan()
	s := r.feed.scans[0]
	if s.Partial || s.Code != "ok" || s.Window != 12 || s.Unlinked != 1 || s.Eligible != 1 || len(r.st.Real.FeedPreviews) != 1 {
		t.Fatalf("window %+v", s)
	}
	r.clock = r.clock.Add(time.Hour)
	scan()
	if got := r.frames[1].Object["since"]; got != r.clock.Add(-7*24*time.Hour).UnixMilli() {
		t.Fatal("sample skipped older posts", got)
	}
	for _, change := range []func(*feedScan){func(s *feedScan) { s.Seen = 11 }, func(s *feedScan) { s.Lane = "home" }, func(s *feedScan) { s.Partial = true }, func(s *feedScan) { s.Stop = "time limit" }} {
		bad := s
		change(&bad)
		if bad.reachedWindow(feedRequest{Lane: "relevant"}, "linkedin") {
			t.Fatal("accepted incomplete sample", bad)
		}
	}
	if s.reachedWindow(feedRequest{Lane: "relevant", Deep: true}, "linkedin") {
		t.Fatal("quick pass counted as deep")
	}
}

func TestDeepFeedRetryKeepsSuccessfulView(t *testing.T) {
	skipLegacyContract(t)
	for _, site := range []string{"x", "linkedin"} {
		t.Run(site, func(t *testing.T) {
			r := newFeedRig(t)
			run := func() {
				t.Helper()
				if err := r.scanFeedsFor(context.Background(), true, site, false); err != nil {
					t.Fatal(err)
				}
			}
			run()
			if len(r.frames) != 2 {
				t.Fatal("missing initial views")
			}
			first := r.feed.scans[0]
			r.feed.scans[0].Partial = true
			r.feed.scans[0].Stop = "Missing post links. agent finished"
			r.feed.scans[0].Unlinked = 5
			r.feed.scans[0].Seen = 10
			if r.unfinishedViews(site, r.clock.Add(31*time.Minute)) != nil {
				t.Fatal("reused old result")
			}
			r.feed.scans[1].Owner = "another"
			if r.unfinishedViews(site, r.clock) != nil {
				t.Fatal("reused another owner's view")
			}
			r.feed.scans[1].Owner = first.Owner
			r.clock = r.clock.Add(time.Minute)
			run()
			if len(r.frames) != 3 || r.frames[2].Object["feed"].(Object)["lane"] != first.Lane || r.frames[2].Object["feed"].(Object)["resume"] != true {
				t.Fatal("wrong continuation", len(r.frames))
			}
			r.clock = r.clock.Add(time.Minute)
			run()
			if len(r.frames) != 5 {
				t.Fatal("skipped healthy view after recovery")
			}
		})
	}
}

func TestDeepFeedRecoveryUsesDistinctSavedPosts(t *testing.T) {
	skipLegacyContract(t)
	for _, extra := range []int{7, 8} {
		r := newFeedRig(t)
		original := r.transform
		second := false
		r.transform = func(cmd Object, rp *Reply) {
			original(cmd, rp)
			rp.Scan.Stop = "Missing post links. time limit"
			rp.Scan.Partial = true
			rp.Scan.Seen = 16
			rp.Scan.Unlinked = 1
			rp.Previews = []feedPreview{{Profile: li + "in/another/", Author: "Another", Text: "No permalink"}}
			start := 0
			if second {
				prior, _ := cmd["feed"].(Object)["prior"].([]string)
				if len(prior) != 16 {
					t.Errorf("prior %d", len(prior))
				}
				rp.Scan.Stop = "continued window reached"
				rp.Scan.Partial = false
				rp.Scan.Seen = extra + 3
				start = 13
			}
			template := rp.Items[0]
			rp.Items = nil
			for i := 0; i < rp.Scan.Seen; i++ {
				o := template
				o.URL = fmt.Sprintf("%sfeed/update/urn:li:activity:%d/", li, 1000000000+start+i)
				o.ID = o.URL
				rp.Items = append(rp.Items, o)
			}
		}
		ctx := context.WithValue(context.Background(), feedCtxKey{}, feedRequest{Lane: "recent", Deep: true})
		run := func() {
			t.Helper()
			if err := r.read(ctx, "feed", ""); err != nil {
				t.Fatal(err)
			}
		}
		run()
		if got := r.feed.scans[0].Eligible; got != 16 {
			t.Fatalf("archived %d", got)
		}
		req := feedRequest{"recent", true}
		if r.feed.priorWindow("linkedin", fixtureAccount, req, r.clock.Add(31*time.Minute)) != nil ||
			r.feed.priorWindow("linkedin", fixtureAccount, feedRequest{"relevant", true}, r.clock) != nil {
			t.Fatal("crossed view or time")
		}
		second = true
		r.clock = r.clock.Add(5 * time.Minute)
		run()
		s := r.feed.scans[0]
		if s.Partial != (extra < 8) || (extra == 8 && (s.Covered != 24 || s.Carried != 16 || s.Eligible != 11)) {
			t.Fatalf("combined partial %d %+v", extra, s)
		}
	}
}

func TestDeepFeedRecoveryKeepsOlderNonOverlappingRows(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	req := feedRequest{"recent", true}
	links := func() map[string]bool { return r.feed.priorWindow("linkedin", fixtureAccount, req, r.clock) }
	r.feed.scans = nil
	for i, n := range []int{13, 16, 19} {
		s := feedScan{When: r.clock.Add(-time.Duration(i+1) * time.Minute).UnixMilli(), Owner: fixtureAccount, Site: "linkedin", Version: bridge.TabVersion, Lane: "recent", Actual: "recent", Deep: true, Partial: true, Code: "time_limit", Seen: n, Eligible: n}
		r.feed.scans = append(r.feed.scans, s)
		for j := 0; j < n; j++ {
			key := fmt.Sprintf("%sfeed/update/urn:li:activity:%d/", li, 1000000000+7*i+j)
			if r.feed.posts[key] == nil {
				r.feed.posts[key] = &feedPost{Site: "linkedin", Owner: fixtureAccount, Updated: s.When, Observation: Observation{URL: key}}
			}
		}
	}
	if got := links(); len(got) != 23 {
		t.Fatal("lost progress", len(got))
	}
	r.feed.scans[1].Partial = false
	if len(links()) != 13 {
		t.Fatal("carried past a successful scan")
	}
	r.feed.scans[1].When = r.feed.scans[0].When
	if links() != nil {
		t.Fatal("ambiguous timestamp")
	}
}

func TestDeepXAdaptiveReadRequiresClearOwnerQueue(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	r.st.Settings.AIKey = "fixture"
	ctx := context.WithValue(context.Background(), feedCtxKey{}, feedRequest{Deep: true, Lane: "forYou"})
	plan := func(ctx context.Context) bool {
		cmd := Object{"source": "feed", "account": xReaderSelf}
		r.prepareFeed(ctx, cmd, "x", r.clock)
		return cmd["feed"].(Object)["adaptive"] == true
	}
	if !plan(ctx) {
		t.Fatal("clear X should allow adaptive depth")
	}
	r.feed.posts["other"] = &feedPost{Site: "x", Owner: "another"}
	if !plan(ctx) {
		t.Fatal("unrelated owner blocked scan")
	}
	r.feed.posts["mine"] = &feedPost{Site: "x", Owner: xReaderSelf, Observation: readerPeerItem("post", r.clock)}
	if plan(ctx) {
		t.Fatal("pending analysis should block adaptive depth")
	}
	r.feed.posts["mine"].Analyzed = r.clock.UnixMilli()
	if !plan(ctx) {
		t.Fatal("completed analysis should release adaptive depth")
	}
	if plan(context.WithValue(ctx, feedCtxKey{}, feedRequest{Lane: "following"})) {
		t.Fatal("extended a quick scan")
	}
	r.feed.scans = []feedScan{{Owner: xReaderSelf, Site: "x", Lane: "forYou", Seen: 12, Deep: true, Partial: true, Stop: "time limit", When: r.clock.UnixMilli()}}
	if plan(ctx) {
		t.Fatal("extended recovery")
	}
}

func TestDeepXAdaptiveBothViewsUseSameQueueSnapshot(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	r.st.Settings.AIKey = "fixture"
	ctx := context.WithValue(context.Background(), feedCtxKey{}, feedRequest{Deep: true, Lane: "forYou"})
	ctx = context.WithValue(ctx, feedRunKey{}, feedRunMode{xChecked: true, xClear: r.xQueueClear(xReaderSelf)})
	r.feed.posts["from-first-view"] = &feedPost{Site: "x", Owner: xReaderSelf, Observation: readerPeerItem("post", r.clock)}
	cmd := Object{"source": "feed", "account": xReaderSelf}
	r.prepareFeed(ctx, cmd, "x", r.clock)
	if cmd["feed"].(Object)["adaptive"] != true {
		t.Fatal("the first view starved the second")
	}
	r.feed.backoff = r.clock.Add(time.Minute).UnixMilli()
	cmd = Object{"source": "feed", "account": xReaderSelf}
	r.prepareFeed(ctx, cmd, "x", r.clock)
	if cmd["feed"].(Object)["adaptive"] == true {
		t.Fatal("ignored backoff")
	}
}

func TestXHomeRecoveryRequiresScheduledRouteMiss(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	r.Hello.XState = "ready"
	failure := feedScan{Site: "x", Lane: "following", Owner: xReaderSelf, Version: bridge.TabVersion, When: r.clock.Add(-4 * time.Minute).UnixMilli(), Scheduled: true, Failed: true, Tab: "ready", Code: "route"}
	plan := func(scheduled bool) bool {
		ctx := context.WithValue(context.Background(), feedCtxKey{}, feedRequest{Deep: true, Lane: "following"})
		ctx = context.WithValue(ctx, feedRunKey{}, feedRunMode{scheduled: scheduled})
		cmd := Object{"source": "feed", "account": xReaderSelf}
		r.prepareFeed(ctx, cmd, "x", r.clock)
		return cmd["feed"].(Object)["freshHome"] == true
	}
	r.feed.scans = []feedScan{failure}
	if plan(false) || !plan(true) || !r.timelinePlan("x", r.clock).due {
		t.Fatal("missing scheduled X recovery")
	}
	prior := failure
	prior.When -= 60000
	r.feed.scans = append(r.feed.scans, prior)
	if r.timelinePlan("x", r.clock).due {
		t.Fatal("repeated X route repair")
	}
	for _, code := range []string{"account", "identity", "takeover", "paused", "login", "stopped", "storage"} {
		v := failure
		v.Code = code
		v.Lane = "forYou"
		v.When += 1000
		r.feed.scans = []feedScan{v, failure}
		if plan(true) || r.timelinePlan("x", r.clock).due {
			t.Fatal("unsafe or early repair", code)
		}
		if code == "stopped" {
			r.clock = r.clock.Add(31 * time.Minute)
			if !plan(true) {
				t.Fatal("missing independent next scheduled start")
			}
			r.clock = r.clock.Add(-31 * time.Minute)
		}
	}
}

func TestSharedXFeedRecoveryPausesBothLanes(t *testing.T) {
	skipLegacyContract(t)
	for _, code := range []string{"route", "dialog"} {
		r := newFeedRig(t)
		r.Hello.XState = "ready"
		r.Hello.LinkedInState = "ready"
		original := r.transform
		runs := 0
		r.transform = func(cmd Object, rp *Reply) {
			original(cmd, rp)
			if rp.Account == xReaderSelf {
				runs++
				rp.Status = "error"
				rp.Items = nil
				rp.Scan = nil
				rp.Reason = "[feed." + code + "] interrupted"
			}
		}
		if r.scanFeeds(context.Background(), true) == nil || runs != 1 {
			t.Fatal("attempted second lane on blocked tab", runs)
		}
		var row feedScan
		for _, s := range r.feed.scans {
			if s.Site == "x" {
				row = s
				break
			}
		}
		if row.Code != code || row.Lane != "following" || !row.Failed {
			t.Fatal(row)
		}
		row.Scheduled = true
		r.feed.scans = []feedScan{row}
		if r.timelinePlan("x", r.clock.Add(2*time.Minute)).due {
			t.Fatal("immediate retry")
		}
		p := r.timelinePlan("x", r.clock.Add(3*time.Minute))
		if !p.due || len(p.retry) != 2 || !p.retry["following"] || !p.retry["forYou"] {
			t.Fatal(p)
		}
	}
}

func TestScheduledDecisionRetry(t *testing.T) {
	skipLegacyContract(t)
	for _, site := range []string{"linkedin", "x"} {
		t.Run(site, func(t *testing.T) {
			r := newFeedRig(t)
			r.Hello.XState = "ready"
			r.Hello.LinkedInState = "ready"
			at := time.Date(2026, 12, 21, 22, 45, 46, 0, r.clock.Location())
			lane, other := "relevant", "recent"
			if site == "x" {
				lane, other = "following", "forYou"
			}
			failure := feedScan{Site: site, Lane: lane, Owner: r.st.Settings.ownerID(site).profile, Version: bridge.TabVersion, When: at.UnixMilli(),
				Failed: true, Partial: true, Tab: "ready", Scheduled: true, Code: "decision"}
			for _, deep := range []bool{false, true} {
				failure.Deep = deep
				r.feed.scans = []feedScan{failure}
				plan := r.timelinePlan(site, at.Add(3*time.Minute))
				_, first := plan.retry[lane]
				_, second := plan.retry[other]
				if !plan.due || !first || second != (site == "x" || deep) || plan.deep != deep || r.timelinePlan(site, at.Add(179*time.Second)).due {
					t.Fatal("wrong schedule", plan)
				}
			}
			for _, variation := range []func(*feedScan){
				func(f *feedScan) { f.Code = "stopped" }, func(f *feedScan) { f.Scheduled = false },
				func(f *feedScan) { f.Version = "obsolete" }, func(f *feedScan) { f.Batches = 1 },
				func(f *feedScan) { f.Seen = 1 }, func(f *feedScan) { f.Tab = "unidentified" },
			} {
				row := failure
				variation(&row)
				r.feed.scans = []feedScan{row}
				if r.timelinePlan(site, at.Add(3*time.Minute)).due {
					t.Fatal("unsafe retry", row)
				}
			}
			previous := failure
			previous.When -= 4 * 60000
			r.feed.scans = []feedScan{failure, previous}
			if r.timelinePlan(site, at.Add(3*time.Minute)).due {
				t.Fatal("retry loop")
			}
			r.feed.scans = []feedScan{failure}
			if r.timelinePlan(site, at.Add(15*time.Minute)).due {
				t.Fatal("retry out of hours")
			}
			r.st.Settings.OpenAI.Mode = "plan"
			r.st.Settings.OpenAI.Blocked = "check plan"
			if r.timelinePlan(site, at.Add(3*time.Minute)).due {
				t.Fatal("retried a blocked account")
			}
		})
	}
}
