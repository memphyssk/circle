package app

import (
	"testing"
	"time"

	"github.com/local/circle/internal/bridge"
)

func TestRecoveryCheckUsesRealScheduler(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	r.clock = time.Now().UTC().Truncate(24 * time.Hour).Add(29 * time.Hour)
	r.st.Settings.Auto = true
	for _, site := range managedSites {
		id := r.st.Settings.ownerID(site)
		run := r.st.Real.profileRun(site)
		run.Account, run.Installation = id.profile, id.installation
		run.Attempt, run.Scanned, run.Built = r.clock.UnixMilli(), r.clock.UnixMilli(), r.clock.UnixMilli()
	}
	original := r.transform
	r.transform = func(cmd Object, rp *Reply) {
		original(cmd, rp)
		plan := cmd["feed"].(Object)
		if plan["deep"] != true {
			t.Error("not a deep read")
		}
		limit := cmd["limit"].(int)
		site := "x"
		if rp.Account == fixtureAccount {
			site = "linkedin"
		}
		if plan["resume"] == true {
			if limit != 500 {
				t.Error("retry inherited diagnostic limit")
			}
		} else if plan["lane"] == "relevant" || plan["lane"] == "following" {
			if limit != feedWindow(site, true)/2 {
				t.Error("missing initial diagnostic limit")
			}
			rp.Scan.Stop, rp.Scan.Partial = "item limit", true
		} else if limit != 500 {
			t.Error("ordinary pass shortened")
		}
	}
	r.do(t, "feedScan", Params{Action: "verifyRecovery", Live: true, Allow: true})
	r.settled(t, 4)
	for _, s := range r.feed.scans {
		if !s.RecoveryCheck || s.Scheduled || s.Resumed || s.Partial != (s.Lane == "relevant" || s.Lane == "following") {
			t.Fatalf("unexpected first read %+v", s)
		}
	}
	r.clock = r.clock.Add(8*time.Minute - time.Millisecond)
	r.Tick()
	r.settled(t, 4)
	r.clock = r.clock.Add(time.Millisecond)
	r.Tick()
	r.settled(t, 6)
	for i, lane := range []string{"following", "relevant"} {
		s := r.feed.scans[i]
		if s.Lane != lane || !s.Scheduled || !s.Resumed || s.RecoveryCheck || s.Failed || s.Partial {
			t.Fatalf("unexpected continuation %+v", s)
		}
	}
	for _, delay := range []time.Duration{8 * time.Minute, 31 * time.Minute} {
		r.clock = r.clock.Add(delay)
		r.Tick()
		r.settled(t, 6)
	}
}

func TestRecoveryCheckCannotExpandOvernightSchedule(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	at := r.clock.UTC().Truncate(24 * time.Hour).Add(29 * time.Hour)
	check := feedScan{Site: "linkedin", Owner: fixtureAccount, When: at.UnixMilli(), Version: bridge.TabVersion,
		Deep: true, Partial: true, RecoveryCheck: true, Stop: "Missing post links. item limit", Code: "item_limit",
		Lane: "relevant", Actual: "relevant", Window: 24, Seen: 13, Eligible: 12}
	other := check
	other.RecoveryCheck = false
	other.Lane, other.Actual = "recent", "recent"
	r.feed.posts["one"] = &feedPost{Site: "linkedin", Owner: fixtureAccount}
	r.feed.scans = []feedScan{check, other}
	assertPlan := func(delay time.Duration, want bool) {
		t.Helper()
		p := r.timelinePlan("linkedin", at.Add(delay))
		if p.due != want || (want && (len(p.retry) != 1 || !p.retry["relevant"])) {
			t.Fatalf("unexpected overnight retry after %s: %+v", delay, p)
		}
		if r.timelinePlan("x", at.Add(delay)).due {
			t.Fatal("check leaked across networks")
		}
	}
	assertPlan(8*time.Minute, true)
	assertPlan(30*time.Minute, false)
	for _, modify := range []func(*feedScan){
		func(s *feedScan) { s.Owner = "another" },
		func(s *feedScan) { s.Deep = false },
		func(s *feedScan) { s.Version = "older" },
		func(s *feedScan) { s.Scheduled = true },
		func(s *feedScan) { s.Resumed = true },
		func(s *feedScan) { s.RecoveryCheck = false },
		func(s *feedScan) { s.Partial = false },
		func(s *feedScan) { s.Actual = "recent" },
	} {
		modify(&r.feed.scans[0])
		assertPlan(8*time.Minute, false)
		r.feed.scans[0] = check
	}
	newer := other
	newer.When = at.Add(time.Minute).UnixMilli()
	newer.Code = "takeover"
	newer.Failed = true
	r.feed.scans = []feedScan{newer, check}
	assertPlan(8*time.Minute, false)
	newer = check
	newer.RecoveryCheck = false
	newer.When = at.Add(time.Minute).UnixMilli()
	newer.Partial = false
	r.feed.scans = []feedScan{newer, check}
	assertPlan(9*time.Minute, false)
	if !r.timelinePlan("linkedin", at.Add(2*time.Hour)).due {
		t.Fatal("regular schedule lost")
	}
}

func TestRecoveryCheckRequiresPairedDeepReadsAndAuto(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	p := Params{Action: "verifyRecovery", Live: true, Allow: true}
	r.st.Settings.Auto = false
	r.reject(t, "feedScan", p)
	r.st.Settings.Auto = true
	p.Site = "linkedin"
	r.reject(t, "feedScan", p)
	p.Site, p.Allow = "", false
	r.reject(t, "feedScan", p)
	if len(r.frames) > 0 {
		t.Fatal("unexpected browser call")
	}
}

func TestRecoveryCheckSecondPassNeedsStoredProgress(t *testing.T) {
	skipLegacyContract(t)
	r := newFeedRig(t)
	now := r.clock.UTC().Truncate(24 * time.Hour).Add(29 * time.Hour)
	check := feedScan{Site: "linkedin", Owner: fixtureAccount, Lane: "relevant", Actual: "relevant", When: now.Add(-15 * time.Minute).UnixMilli(), Deep: true, Partial: true, Code: "item_limit", Stop: "item limit", RecoveryCheck: true, Seen: 13, Eligible: 12, Window: 24, Version: bridge.TabVersion}
	retry := check
	retry.When = now.Add(-3 * time.Minute).UnixMilli()
	retry.Scheduled, retry.Resumed, retry.RecoveryCheck = true, true, false
	retry.Code, retry.Stop = "decision", "Missing post links. agent unavailable"
	retry.Seen, retry.New, retry.Eligible = 23, 11, 14
	r.feed.scans = []feedScan{retry, check}
	for i := 0; i < 23; i++ {
		when := retry.When
		if i >= 14 {
			when = check.When
		}
		key := string(rune('a' + i))
		r.feed.posts[key] = &feedPost{Site: "linkedin", Owner: fixtureAccount, Updated: when, Observation: Observation{URL: key}}
	}
	verify := func(at time.Time, want bool) {
		t.Helper()
		p := r.timelinePlan("linkedin", at)
		if p.due != want || want && (len(p.retry) != 1 || !p.retry["relevant"]) {
			t.Fatalf("unexpected second retry %+v, want %v", p, want)
		}
	}
	verify(now.Add(-time.Millisecond), false)
	verify(now, true)
	verify(now.Add(15*time.Minute), false)
	if len(r.feed.priorWindow("linkedin", fixtureAccount, feedRequest{"relevant", true}, now)) != 23 {
		t.Fatal("lost distinct links")
	}
	for _, modify := range []func([]feedScan){
		func(rows []feedScan) { rows[1].Resumed = true },
		func(rows []feedScan) { rows[1].RecoveryCheck = false },
		func(rows []feedScan) { rows[1].Owner = "another" },
		func(rows []feedScan) { rows[0].New = 0 },
		func(rows []feedScan) { rows[0].Eligible++ },
		func(rows []feedScan) { rows[0].Scheduled = false },
		func(rows []feedScan) { rows[0].Failed = true },
		func(rows []feedScan) { rows[0].Code, rows[0].Stop = "stopped", "agent stopped" },
		func(rows []feedScan) { rows[0].Actual = "recent" },
		func(rows []feedScan) { rows[0].Version = "older" },
	} {
		r.feed.scans = []feedScan{retry, check}
		modify(r.feed.scans)
		verify(now, false)
	}
}
