package app

import (
	"context"
	"testing"
)

func planningRig(t *testing.T) *approvalRig {
	t.Helper()
	r, _ := newApprovalRig(t, true)
	r.st.Settings.Auto = true
	r.st.Settings.MonitorMinutes = 0
	b := &r.st.Real
	b.Last["daily"] = r.now().UnixMilli()
	b.Research.Off = true
	return r
}

func planningOwner(t *testing.T, r *approvalRig) {
	t.Helper()
	b := &r.st.Real
	b.Samples = "Finding the right question is usually harder than finding a clever answer."
	b.ingestOwner(fixtureAccount, "Name: Casey Gray\nHeadline: Building better collaboration tools for designers.", r.now())
	if !b.ownerReady() {
		t.Fatal("invalid profile fixture")
	}
}

func TestDailyPlanningResumesAfterDelivery(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDailyPlanningResumesAfterDelivery")
}

func TestDailyPlanningWaitsForProfileAndAuto(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDailyPlanningWaitsForProfileAndAuto")
}

func TestDailyPlanningAttemptsAndOptOut(t *testing.T) {
	r := planningRig(t)
	planningOwner(t, r)
	b := &r.st.Real
	b.Mission.Rev, b.Mission.Enabled = 1, false
	b.Agent.Off = true
	r.st.Settings.AIKey = "offline-test"
	if stage := r.planningStageLocked(r.now()); stage != "" {
		t.Fatal(stage)
	}
	b.Hub.Daily = true
	b.Research.Off = false
	b.Agent.Off = false
	for _, stage := range []string{"hub", "research", "agent"} {
		if got := r.planningStageLocked(r.now()); got != stage {
			t.Fatalf("got %s, want %s", got, stage)
		}
		// Model an interrupted provider call before the success timestamp.
		b.Last["planning."+stage] = r.now().UnixMilli()
	}
	if got := r.planningStageLocked(r.now()); got != "" {
		t.Fatal("retried an attempted stage", got)
	}
	r.clock = r.clock.AddDate(0, 0, 1)
	if got := r.planningStageLocked(r.now()); got != "" {
		t.Fatal("resumed yesterday's pass", got)
	}
	b.Last["daily"] = r.now().UnixMilli()
	if got := r.planningStageLocked(r.now()); got != "hub" {
		t.Fatal("did not reset", got)
	}
}

func TestDailyPlanningRequiresDurableClaim(t *testing.T) {
	r, _ := newApprovalRig(t, true, approvalPost())
	r.st.Settings.Auto = true
	b := &r.st.Real
	b.Last["daily"] = r.now().UnixMilli()
	planningOwner(t, r)
	b.Research.Off = true
	b.Mission.Rev, b.Mission.Enabled = 1, false
	r.store.fail = "review"
	if err := r.runPlanning(context.Background(), r.now(), true); err == nil {
		t.Fatal("ignored failed storage")
	}
	if b.Agent.Last != 0 || b.Last["planning.agent"] != 0 {
		t.Fatal("work dispatched without durable intent")
	}
	r.store.fail = ""
	if err := r.mutate(func(_ *State, b *Board) error { b.Last["planning.agent"] = r.now().UnixMilli(); return nil }); err != nil {
		t.Fatal(err)
	}
	restarted, err := New(r.store, func(string, any) {})
	if err != nil {
		t.Fatal(err)
	}
	restarted.now = r.now
	if stage := restarted.planningStageLocked(r.now()); stage != "" {
		t.Fatal("retried interrupted stage on restart", stage)
	}
}
