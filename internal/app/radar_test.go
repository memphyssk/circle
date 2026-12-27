package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func radarFixture(t *testing.T) *approvalRig {
	t.Helper()
	r, _ := newApprovalRig(t, false)
	r.st.Demo = Board{Last: map[string]int64{"day": r.clock.UnixMilli()}, People: []Person{{ID: "ada", Name: "Ada Jones", Profile: li + "in/ada-jones/"}}}
	return r
}

func TestBusinessRadarDiscovery(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestBusinessRadarDiscovery")
}

func TestBusinessRadarPrivateEvidence(t *testing.T) {
	r := radarFixture(t)
	b := &r.st.Demo
	who := b.People[0].Profile
	b.relationEntry("Gmail", "one", who, "in", "We are raising our seed round for Private Venture", "", r.clock.Add(-time.Hour))
	b.relationEntry("Gmail", "two", who, "in", "We are not looking for a technical advisor", "", r.clock)
	b.relationEntry("Gmail", "three", who, "out", "We are seeking integration partners", "", r.clock)
	b.relationEntry("Gmail", "old", who, "in", "Call for speakers", "", r.clock.AddDate(0, 0, -32))
	v := r.businessPage()
	if len(v.Leads) != 1 || len(r.radarOffers(v)) != 0 {
		t.Fatalf("Wrong private candidates %+v", v.Leads)
	}
	l := v.Leads[0]
	if !l.Private || l.Query != "" || l.Kind != "venture" || l.Proof[0].URL != "" {
		t.Fatalf("Private primary evidence %+v", l)
	}
	p := Params{Radar: radarParams{ID: l.ID, Rev: l.Rev}}
	r.do(t, "radarWatch", p)
	r.reject(t, "radarDismiss", p)
	r.st.Demo.Relations.Entries = nil
	v = r.businessPage()
	raw, _ := json.Marshal(v)
	if len(v.Leads) != 1 || !v.Leads[0].Expired || !v.Leads[0].Watched || strings.Contains(string(raw), "Private Venture") {
		t.Fatal("Deleted source persisted in watchlist")
	}
}

func TestBusinessRadarManualReview(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestBusinessRadarManualReview")
}

func TestBusinessRadarOwnerCriteria(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestBusinessRadarOwnerCriteria")
}

func TestBusinessRadarRepetitionBoundaries(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestBusinessRadarRepetitionBoundaries")
}

func TestBusinessRadarNews(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestBusinessRadarNews")
}
