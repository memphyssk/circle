package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/local/circle/internal/calendar"
)

func currentVisit(t *testing.T, r *approvalRig) *tripDay {
	t.Helper()
	for _, row := range r.agendaView().(Object)["Items"].([]agendaItem) {
		if row.Visit != nil {
			return row.Visit
		}
	}
	t.Fatal("missing calendar visit")
	return nil
}

func TestTripsDemoReservationAcceptanceAndExport(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestTripsDemoReservationAcceptanceAndExport")
}

func seedCalendarVisit(t *testing.T) (*approvalRig, Params) {
	t.Helper()
	r, p := newApprovalRig(t, true)
	b := &r.st.Real
	who := b.person("Jo", "jo@example.test", "https://www.linkedin.com/in/jo-smith/")
	start := r.clock.AddDate(0, 0, 1)
	b.Agenda.Google.Events = []calendar.Event{{ID: "meet", Source: "Google", Title: "Conference in York", Location: "York, UK", Start: start.UnixMilli(), End: start.Add(time.Hour).UnixMilli(), Guests: []calendar.Guest{{Email: who.Email}}}}
	b.applyAgenda(r.clock, r.st.Settings, false)
	d := currentVisit(t, r)
	offers := r.tripsOffers(r.agendaView())
	if d.Plan.City != "York" || len(d.Matches) != 1 || len(d.Slots) == 0 || len(offers) != 1 || offers[0].ID != d.Matches[0].OfferID {
		t.Fatal("incomplete meeting opportunity", d)
	}
	p.Trip = tripParams{ID: d.Plan.ID, PersonID: who.ID, Name: who.Name, Channel: "message", Destination: who.Profile, Kind: d.Slots[0].Kind, Start: d.Slots[0].Start}
	r.do(t, "tripsDraft", p)
	c := r.st.Real.Cards[0]
	if c.Status != "review" || c.Source != "Calendar" || c.Profile != who.Profile || c.Name != who.Name || b.allowedTrip(c, r.clock) != nil {
		t.Fatal("wrong draft", c)
	}
	p.ID, p.Rev = c.ID, c.Rev
	return r, p
}

func TestCalendarVisitConflictsAndRefresh(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCalendarVisitConflictsAndRefresh")
}

func TestCalendarVisitsOnlyFromRealTravelEvidence(t *testing.T) {
	r, p := newApprovalRig(t, true)
	b := &r.st.Real
	who := b.person("Jo", "jo@example.test", "https://www.linkedin.com/in/jo-smith/")
	who.Note = "I live in London."
	b.Items = []Observation{{Kind: "post", Text: "Trip to London"}}
	b.Trips.LegacyPlans = json.RawMessage(`[{"ID":"old","City":"London","Zone":"Europe/London"}]`)
	b.Trips.LegacyCities = json.RawMessage(`{"test":"London"}`)
	b.Trips.LegacyActive = "old"
	for _, method := range []string{"tripsAdd", "tripsCity", "tripsSelect", "tripsEvent", "tripsRemove", "tripsRemoveEvent", "tripsDraft"} {
		p.Trip.ID = "old"
		r.reject(t, method, p)
	}
	for i, v := range [][2]string{{"Regular meeting", "London, UK"}, {"Conference in London", "https://zoom.us/example"}, {"Flight to London (cancelled)", "London"}, {"Remote conference in London", ""}, {"Trip to Room A", ""}, {"Business trip", "123 New Street, London"}, {"Travel to https://untrusted.invalid", ""}, {"Trip to London", "Online"}} {
		e := calendar.Event{ID: id(), Title: v[0], Location: v[1], Source: "Google", Start: r.clock.Add(time.Hour).UnixMilli(), End: r.clock.Add(2 * time.Hour).UnixMilli()}
		if _, ok := b.Agenda.visit(e, r.clock); ok {
			t.Fatalf("unexpected trip %d", i)
		}
	}
	if _, exists := r.view()["Trips"]; exists || len(r.tripsOffers(r.agendaView())) != 0 {
		t.Fatal("non-calendar trip visible")
	}
}

func TestCalendarArrivalClockAndBusyDays(t *testing.T) {
	now := time.Date(2026, 1, 1, 11, 0, 0, 0, time.UTC)
	start := now.Add(8 * time.Hour)
	end := start.Add(8 * time.Hour)
	e := calendar.Event{ID: id(), Title: "Flight from New York to London (LHR)", Location: "New York, NY", Source: "Google", Start: start.UnixMilli(), End: end.UnixMilli(), StartZone: "America/New_York", EndZone: "Europe/London"}
	b := &Board{}
	who := b.person("Dana", "dana@example.test", "")
	who.Note = "London"
	b.Agenda.Google.Events = []calendar.Event{e}
	plan, ok := b.Agenda.visit(e, now)
	if !ok || plan.City != "London" || plan.Zone != "Europe/London" || !plan.window.Start.Equal(end) {
		t.Fatal(plan)
	}
	d := b.tripDetails(plan, now, Config{}, false)
	if len(d.Matches) != 1 || len(d.Slots) == 0 {
		t.Fatal(d)
	}
	for _, s := range d.Slots {
		if s.Start < end.UnixMilli() || time.UnixMilli(s.Start).UTC().Day() != 2 {
			t.Fatal("wrong day", s)
		}
	}
	e.Title = "Business trip"
	e.Location = "London, UK"
	e.Start = now.Add(13 * time.Hour).UnixMilli()
	e.End = now.Add(37 * time.Hour).UnixMilli()
	e.StartZone = "Europe/London"
	e.AllDay = true
	b.Agenda.Google.Events = []calendar.Event{e}
	plan, ok = b.Agenda.visit(e, now)
	if !ok || len(b.tripDetails(plan, now, Config{}, false).Slots) != 0 {
		t.Fatal("all-day busy event ignored")
	}
	e.Free = true
	b.Agenda.Google.Events = []calendar.Event{e}
	plan, ok = b.Agenda.visit(e, now)
	if !ok || len(b.tripDetails(plan, now, Config{}, false).Slots) == 0 {
		t.Fatal("all-day free marker blocked")
	}
}

func TestFileVisitCancellationOnly(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFileVisitCancellationOnly")
}

func TestTripsAcceptedReservationSurvivesDailyPrune(t *testing.T) {
	r, p := newApprovalRig(t, true)
	v := tripInvite{CardID: id(), Status: "confirmed", Reply: "accepted", tripBinding: tripBinding{ID: id(), Name: "Guest", Kind: "Coffee", City: "London"}}
	r.st.Real.Trips.Invites = []tripInvite{v}
	r.clock = r.clock.AddDate(0, 0, 1)
	p.ID = v.CardID
	r.do(t, "tripsICS", p)
}

func TestLegacyVisitUpgradePreservesOldDataWithoutActing(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestLegacyVisitUpgradePreservesOldDataWithoutActing")
}
