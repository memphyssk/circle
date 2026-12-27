package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/bridge"
)

func TestMaintenanceKeptTabRecovery(t *testing.T) {
	r := newFeedRig(t)
	recorder := &tabRecorder{}
	r.Attach(recorder)
	r.st.Settings.Auto = true
	h := r.Hello
	h.LinkedInState, h.LinkedInKeep = "missing", true
	h.XState, h.XKeep = "missing", false
	r.reply(h)
	check := func(wait time.Duration, want bool) {
		t.Helper()
		r.clock = r.clock.Add(wait)
		r.mu.Lock()
		got := r.maintain(r.clock)
		r.mu.Unlock()
		if got != want {
			t.Fatalf("repair after %s: %t, want %t", wait, got, want)
		}
	}
	check(0, false)
	check(time.Minute, false)
	check(time.Minute, true)
	check(time.Minute, false)
	// Loading is not a successful repair and must not reset the attempt cap.
	h.LinkedInState = "loading"
	r.reply(h)
	check(time.Minute, false)
	h.LinkedInState = "missing"
	r.reply(h)
	check(3*time.Minute, true)
	check(2*time.Minute, false)
	check(30*time.Minute, false)
	if len(recorder.sent) != 2 {
		t.Fatalf("expected two checks: %+v", recorder.sent)
	}
	for _, cmd := range recorder.sent {
		if len(cmd) != 4 || cmd["type"] != "tabs" || cmd["site"] != "linkedin" || cmd["action"] != "check" || cmd["installation"] != fixtureInstall {
			t.Fatal(cmd)
		}
	}
	if v := r.maintenanceView(); len(v) != 1 || v[0]["ID"] != "tabs" {
		t.Fatal(v)
	}
	h.LinkedInState, h.Account = "ready", fixtureAccount
	r.reply(h)
	check(0, false)
	if len(r.maintenanceView()) != 0 {
		t.Fatal("resolved issue remained visible")
	}
}

func TestMaintenanceWaitsForIdleAndSameSession(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	recorder := &tabRecorder{}
	r.Attach(recorder)
	h := r.Hello
	h.LinkedInState, h.XState, h.LinkedInKeep = "ready", "ready", true
	r.reply(h)
	r.clock = r.clock.Add(6 * time.Minute)
	if r.maintain(r.clock) {
		t.Fatal("automatic checks disabled")
	}
	r.st.Settings.Auto = true
	r.active = "job"
	if r.maintain(r.clock) {
		t.Fatal("busy Chrome")
	}
	r.active = ""
	r.st.Paused = true
	if r.maintain(r.clock) {
		t.Fatal("paused")
	}
	r.st.Paused = false
	r.st.Real.Cards = []Card{{Status: "approved", At: r.clock.Add(time.Minute).UnixMilli()}}
	if r.maintain(r.clock) {
		t.Fatal("near scheduled send")
	}
	r.st.Real.Cards = nil
	r.st.Settings.Installation = "other"
	if r.maintain(r.clock) {
		t.Fatal("wrong installation")
	}
	r.st.Settings.Installation = fixtureInstall
	if !r.maintain(r.clock) || len(recorder.sent) != 1 || recorder.sent[0]["action"] != "check" {
		t.Fatal("stale verified account did not request a fresh check")
	}
	for _, s := range []string{"signedOut", "conflict", "noAccess", "unavailable"} {
		h.LinkedInState = s
		r.reply(h)
		r.clock = r.clock.Add(20 * time.Minute)
		if r.maintain(r.clock) {
			t.Fatalf("tried to navigate %s", s)
		}
	}
}

func TestMaintenanceAttentionGroupAndRedaction(t *testing.T) {
	r := newFeedRig(t)
	h := r.Hello
	h.LinkedInState, h.XState = "signedOut", "signedOut"
	r.reply(h)
	const private = "private-sentinel"
	r.st.Real.Cards = []Card{{Status: "unknown", Body: private}, {Status: "partial", Result: private}, {Status: "confirmed"}}
	r.st.Settings.OpenAI.Mode = "plan"
	r.st.Settings.OpenAI.Blocked = private
	r.st.Backup.Conflict = true
	r.st.Backup.Secret = private
	summary := r.maintenanceView()
	raw, _ := json.Marshal(summary)
	if len(summary) != 4 || summary[0]["ID"] != "delivery" || summary[0]["Count"] != 2 || summary[3]["ID"] != "login" || summary[3]["Count"] != 2 || strings.Contains(string(raw), private) {
		t.Fatal(string(raw))
	}
	r.st.Settings.Auto = true
	r.maintain(r.clock)
	if len(r.frames) > 0 || r.st.Real.Cards[0].Status != "unknown" || r.st.Real.Cards[1].Status != "partial" {
		t.Fatal("retried uncertain delivery")
	}
	r.st.Live = false
	if len(r.maintenanceView()) > 0 {
		t.Fatal("demo leaked account state")
	}
}

func TestMaintenanceDraftExpiryPreservesEditsAndDeliveries(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	r.st.Settings.Auto = true
	b := &r.st.Real
	now := r.clock
	b.Items = []Observation{readerPeerItem("post", now)}
	src := b.ideaSources(now)[0]
	valid := &ideaBinding{SourceID: src.ID, URL: src.URL, Fingerprint: src.fingerprint()}
	trip := &tripBinding{}
	trip.Start = now.Add(8 * time.Minute).UnixMilli()
	b.Cards = []Card{
		{ID: "fresh", Kind: "email", Status: "review", Idea: valid},
		{ID: "source", Status: "approved", ApprovedHash: "old", Campaign: &campaignBinding{}, At: now.Add(time.Hour).UnixMilli()},
		{ID: "trip", Status: "review", Trip: trip},
		{ID: "manual", Status: "review", Manual: true},
		{ID: "old", Status: "partial", Trip: trip},
		{ID: "unknown", Status: "unknown", Campaign: &campaignBinding{}},
	}
	for i := range b.Cards {
		b.Cards[i].Day = day(now)
		b.Cards[i].Rev = 1
	}
	r.maintain(now)
	if b.Cards[0].Status != "review" || b.Cards[3].Status != "review" || b.Cards[4].Status != "partial" || b.Cards[5].Status != "unknown" {
		t.Fatal("maintenance closed valid or unresolved work")
	}
	for _, c := range b.Cards[1:3] {
		if c.Status != "closed" || c.Rev != 2 || c.ApprovedHash != "" || c.At != 0 {
			t.Fatalf("stale card not retired: %+v", c)
		}
	}
	b.Items[0].Text = "Updated by author"
	r.clock = now.Add(5 * time.Minute)
	r.maintain(r.clock)
	if b.Cards[0].Status != "closed" || len(r.frames) != 0 {
		t.Fatal("corrected source remained eligible")
	}
}

func TestMaintenanceRecoversOnlyFailedTimeline(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	original := r.transform
	r.transform = func(cmd Object, rp *Reply) {
		original(cmd, rp)
		if rp.Scan.Lane == "following" {
			rp.Status, rp.Reason, rp.Items = "error", "[feed.timeout] did not return", nil
		}
	}
	ctx := context.Background()
	if err := r.scanFeeds(ctx, true); err == nil {
		t.Fatal("manual scan should report failure")
	}
	if len(r.frames) != 4 {
		t.Fatal(len(r.frames))
	}
	for _, wait := range []time.Duration{3 * time.Minute, 10 * time.Minute} {
		r.clock = r.clock.Add(wait)
		if due, _ := r.feedDue(r.clock.Add(-time.Millisecond)); due {
			t.Fatalf("backoff shorter than %v", wait)
		}
		if due, deep := r.feedDue(r.clock); !due || !deep {
			t.Fatalf("did not preserve failed deep lane after %v", wait)
		}
		n := len(r.frames)
		if err := r.scanFeedsFor(ctx, true, "", true); err != nil {
			t.Fatal(err)
		}
		if len(r.frames) != n+1 || r.frames[n].Object["feed"].(Object)["lane"] != "following" || r.frames[n].Object["type"] != "read" {
			t.Fatal("retried an unrelated timeline")
		}
	}
	if due, _ := r.feedDue(r.clock.Add(11 * time.Minute)); due {
		t.Fatal("unbounded fast retry")
	}
	if due, _ := r.feedDue(r.clock.Add(30 * time.Minute)); !due {
		t.Fatal("regular schedule lost")
	}
}

func TestMaintenanceDeepContinuationOnce(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	original := r.transform
	r.transform = func(cmd Object, rp *Reply) {
		original(cmd, rp)
		if rp.Scan.Lane == "relevant" {
			rp.Scan.Seen, rp.Scan.Stop, rp.Scan.Partial = 391, "item limit", true
		}
	}
	ctx := context.Background()
	if err := r.scanFeeds(ctx, true); err != nil {
		t.Fatal(err)
	}
	if due, _ := r.feedDue(r.clock.Add(7 * time.Minute)); due {
		t.Fatal("continued too early")
	}
	r.clock = r.clock.Add(8 * time.Minute)
	if err := r.scanFeedsFor(ctx, true, "", true); err != nil {
		t.Fatal(err)
	}
	if len(r.frames) != 5 {
		t.Fatal("expected exactly one resumed read", len(r.frames))
	}
	cmd := r.frames[4].Object["feed"].(Object)
	if cmd["lane"] != "relevant" || cmd["resumeSeen"] != 391 || cmd["resume"] != true || cmd["deep"] != true {
		t.Fatal(cmd)
	}
	if due, _ := r.feedDue(r.clock.Add(9 * time.Minute)); due {
		t.Fatal("unbounded continuation")
	}
}

func TestMaintenanceResumesShortDeepSampleWithSavedLinks(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	original := r.transform
	r.transform = func(cmd Object, rp *Reply) {
		original(cmd, rp)
		if rp.Scan.Lane == "recent" {
			rp.Scan.Stop = "Missing post links. agent finished"
			rp.Scan.Partial, rp.Scan.Unlinked = true, 1
			rp.Previews = []feedPreview{{Profile: li + "in/another/", Author: "Another", Text: "No permalink"}}
		}
	}
	ctx := context.WithValue(context.Background(), feedCtxKey{}, feedRequest{Lane: "recent", Deep: true})
	if err := r.read(ctx, "feed", ""); err != nil {
		t.Fatal(err)
	}
	due := r.clock.Add(8 * time.Minute)
	check := func(at time.Time, want bool) {
		t.Helper()
		p := r.timelinePlan("linkedin", at)
		if p.due != want || (want && (!p.deep || len(p.retry) != 1 || !p.retry["recent"])) {
			t.Fatalf("unexpected schedule %+v, wanted retry %v", p, want)
		}
	}
	check(due.Add(-time.Millisecond), false)
	check(due, true)
	s := r.feed.scans[0]
	for _, change := range []func(*feedScan){
		func(v *feedScan) { v.Version = "old" }, func(v *feedScan) { v.Eligible = 0 },
		func(v *feedScan) { v.Deep = false }, func(v *feedScan) { v.Seen = v.Window },
		func(v *feedScan) { v.Actual = "relevant" }, func(v *feedScan) { v.Unlinked = 0 },
	} {
		change(&r.feed.scans[0])
		check(due, false)
		r.feed.scans[0] = s
	}
	r.clock = due
	if err := r.scanFeedsFor(context.Background(), true, "linkedin", true); err != nil {
		t.Fatal(err)
	}
	if len(r.frames) != 2 {
		t.Fatal("expected one additional read", len(r.frames))
	}
	plan := r.frames[1].Object["feed"].(Object)
	prior, _ := plan["prior"].([]string)
	if plan["lane"] != "recent" || plan["resume"] != true || len(prior) != 1 || prior[0] != fixturePost {
		t.Fatal(plan)
	}
	check(due.Add(9*time.Minute), false)
}

func TestMaintenanceNoAcceleratedRetryAfterTakeoverOrLogin(t *testing.T) {
	r := newFeedRig(t)
	for _, code := range []string{"takeover", "account", "identity", "storage", "login", "paused", "unverified"} {
		r.feed.scans = []feedScan{
			{Owner: fixtureAccount, Site: "linkedin", Lane: "recent", When: r.clock.UnixMilli(), Failed: true, Code: code},
			{Owner: fixtureAccount, Site: "linkedin", Lane: "relevant", When: r.clock.Add(-time.Minute).UnixMilli(), Failed: true, Code: "loading"},
		}
		if due, _ := r.siteFeedDue("linkedin", r.clock.Add(5*time.Minute)); due {
			t.Fatal(code)
		}
	}
}

func TestMaintenanceLoginNoticeClearsOnVerification(t *testing.T) {
	r := newFeedRig(t)
	h := r.Hello
	h.LinkedInState, h.XState = "ready", "ready"
	r.reply(h)
	r.clock = r.clock.Add(2 * time.Minute)
	r.feed.scans = []feedScan{{Owner: fixtureAccount, Site: "linkedin", Lane: "relevant", When: r.clock.UnixMilli(), Failed: true, Code: "login"}}
	if notices := r.maintenanceView(); len(notices) != 1 || notices[0]["ID"] != "login" {
		t.Fatal(notices)
	}
	r.clock = r.clock.Add(time.Minute)
	r.reply(h)
	if notices := r.maintenanceView(); len(notices) != 0 {
		t.Fatal(notices)
	}
}

func TestScheduledIdentityRetryRequiresFreshPairAndStopsAfterOne(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	s := feedScan{Site: "linkedin", Owner: fixtureAccount, Lane: "recent", When: r.clock.UnixMilli(), Version: bridge.TabVersion, Failed: true, Scheduled: true, Tab: "ready", Code: "identity"}
	r.feed.scans = []feedScan{s}
	if r.timelinePlan("linkedin", r.clock.Add(2*time.Minute)).due || !r.timelinePlan("linkedin", r.clock.Add(3*time.Minute)).due {
		t.Fatal("missing bounded retry")
	}
	prev := s
	prev.When -= 60000
	for _, c := range []string{"identity", "account", "takeover", "login"} {
		prev.Code = c
		r.feed.scans = []feedScan{s, prev}
		if r.timelinePlan("linkedin", r.clock.Add(4*time.Minute)).due {
			t.Fatal("unexpected retry", c)
		}
	}
}

func TestAutomaticReceiptChecksOnlyInspectUnknownPublicPosts(t *testing.T) {
	skipLegacyContract(t)
	for _, site := range []string{"x", "linkedin"} {
		t.Run(site, func(t *testing.T) {
			r := beginPublish(t, site)
			r.st.Settings.Auto = true
			check := func() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.scheduleReceiptCheck(r.clock) }
			for attempt := 0; attempt <= 2; attempt++ {
				r.reply(Reply{Type: "result", Status: "unknown", ID: r.job, Account: r.account, Reason: "Could not inspect the signed-in account after navigation."})
				c := r.settled(t, 0).Cards[0]
				if c.Status != "unknown" || c.ReceiptChecks != attempt {
					t.Fatal("missing durable check budget", c.Status, c.ReceiptChecks)
				}
				r.clock = r.clock.Add(4 * time.Minute)
				if check() {
					t.Fatal("early receipt check")
				}
				r.clock = r.clock.Add(9 * time.Minute)
				if attempt == 2 {
					if check() {
						t.Fatal("unbounded receipt check")
					}
					break
				}
				r.st.Paused = true
				if check() {
					t.Fatal("receipt check while paused")
				}
				r.st.Paused = false
				if !check() {
					t.Fatal("missing check", attempt, c.Result, r.feedTabState(site))
				}
				if check() {
					t.Fatal("same check scheduled twice")
				}
				r.Tick()
				r.wire.expect(t, "attachment")
				cmd := r.wire.expect(t, "execute")
				r.job = cmd["id"].(string)
				if cmd["verifyOnly"] != true || cmd["reconcile"] != true || cmd["account"] != r.account || cmd["body"] != c.Body {
					t.Fatal("check was not bound read-only")
				}
			}
		})
	}
}

func TestAutomaticReceiptCheckRepairsLegacyUnknownFollow(t *testing.T) {
	skipLegacyContract(t)
	c, o := profileDeliveryFixture("follow")
	r := beginApproved(t, c, o)
	r.st.Settings.Auto = true
	r.reply(Reply{Type: "result", Status: "unknown", ID: r.job, Account: r.account, Reason: "Invalid receipt check."})
	unknown := r.settled(t, 0).Cards[0]
	if unknown.Status != "unknown" || unknown.RetrySeal == "" {
		t.Fatalf("legacy follow was not sealed for recovery: %+v", unknown)
	}
	r.clock = r.clock.Add(2 * time.Minute)
	r.mu.Lock()
	queued := r.scheduleReceiptCheck(r.clock)
	r.mu.Unlock()
	if !queued {
		t.Fatal("legacy follow receipt check was not queued")
	}
	r.Tick()
	cmd := r.wire.expect(t, "execute")
	if cmd["verifyOnly"] != true || cmd["reconcile"] != true || cmd["kind"] != "follow" || cmd["profile"] != c.Profile {
		t.Fatalf("follow recovery was not read-only: %+v", cmd)
	}
}
