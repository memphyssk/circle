package app

import (
	"encoding/json"
	"strings"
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
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, false)
	b := r.st.board()
	b.Last = map[string]int64{"day": r.clock.UnixMilli()}
	b.People = []Person{{Name: "Maya Chen", ID: id(), Email: "maya@example.test", Profile: "https://www.linkedin.com/in/maya/"}, {Name: "Alex", ID: id()}}
	b.demoTrips(r.clock)
	d := currentVisit(t, r)
	if len(d.Matches) != 1 || len(d.Slots) == 0 || len(r.tripsOffers(r.agendaView())) != 1 {
		t.Fatal("demo missing match or slot")
	}
	slot := d.Slots[0]
	p := Params{Trip: tripParams{ID: d.Plan.ID, Start: slot.Start, Kind: slot.Kind, PersonID: b.People[0].ID, Name: b.People[0].Name, Channel: "email", Destination: b.People[0].Email}}
	r.do(t, "tripsDraft", p)
	r.reject(t, "tripsDraft", p)
	b = r.st.board()
	c := b.Cards[len(b.Cards)-1]
	if c.Status != "review" || !c.newMail() || c.Trip == nil || b.allowedTrip(c, r.clock) != nil {
		t.Fatal("invalid pending card")
	}
	changed := c
	changed.Body = "Other date"
	if changed.validateTrip() == nil {
		t.Fatal("missing time accepted")
	}
	p.ID = c.ID
	p.Rev = c.Rev
	p.Trip.Reply = "accepted"
	r.reject(t, "tripsICS", p)
	r.reject(t, "tripsRSVP", p)
	r.do(t, "approve", p)
	r.do(t, "tripsRSVP", p)
	r.reject(t, "tripsRSVP", p)
	got, err := r.Handle("tripsICS", p)
	if err != nil || !strings.Contains(got.(Object)["Text"].(string), "Coffee with Maya Chen") {
		t.Fatal(got, err)
	}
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
	skipLegacyContract(t)
	for _, test := range []string{"busy", "changed", "deleted", "disconnected", "partial"} {
		t.Run(test, func(t *testing.T) {
			r, p := seedCalendarVisit(t)
			b := &r.st.Real
			c := b.Cards[0]
			b.Cards[0].Status = "approved"
			b.Cards[0].ApprovedHash = "pending"
			b.recordTrips(r.clock)
			g := &b.Agenda.Google
			switch test {
			case "busy":
				g.Events = append(g.Events, calendar.Event{ID: "clash", Source: "Google", Title: "Client call", Start: c.Trip.Start, End: c.Trip.End})
			case "changed":
				g.Events[0].Start += int64(time.Minute / time.Millisecond)
			case "deleted":
				g.Events = nil
			case "disconnected":
				r.do(t, "agendaDisconnect", p)
			case "partial":
				g.More = true
			}
			if b.allowedTrip(c, r.clock) == nil {
				t.Fatal("stale invitation could be sent")
			}
			b.applyAgenda(r.clock, r.st.Settings, false)
			if b.Cards[0].Status != "closed" || b.Cards[0].ApprovedHash != "" || b.Trips.Invites[0].held() {
				t.Fatal("pending after calendar change")
			}
			r.reject(t, "approve", p)
			r.reject(t, "tripsDraft", p)
		})
	}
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
	skipLegacyContract(t)
	r, p := newApprovalRig(t, true)
	who := r.st.Real.person("Dana", "dana@example.test", "https://www.linkedin.com/in/dana/")
	who.Note = "York"
	date := r.clock.AddDate(0, 0, 1).Format("20060102")
	p.Text = "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:conference\nDTSTART;VALUE=DATE:" + date + "\nSUMMARY:Trip to York\nTRANSP:TRANSPARENT\nEND:VEVENT\nBEGIN:VEVENT\nUID:other\nDTSTART:" + date + "T180000Z\nSUMMARY:Release party\nEND:VEVENT\nEND:VCALENDAR"
	r.do(t, "agendaImport", p)
	d := currentVisit(t, r)
	if len(d.Slots) == 0 {
		t.Fatal("missing visit slots")
	}
	p.Trip = tripParams{ID: d.Plan.ID, PersonID: who.ID, Name: who.Name, Channel: "message", Destination: who.Profile, Kind: d.Slots[0].Kind, Start: d.Slots[0].Start}
	r.do(t, "tripsDraft", p)
	p.Text = "BEGIN:VCALENDAR\nMETHOD:CANCEL\nBEGIN:VEVENT\nUID:conference\nEND:VEVENT\nEND:VCALENDAR"
	r.do(t, "agendaImport", p)
	if r.st.Real.Cards[0].Status != "closed" || len(r.tripsOffers(r.agendaView())) != 0 || len(r.st.Real.Agenda.File.Events) != 1 || r.st.Real.Agenda.File.Events[0].Title != "Release party" {
		t.Fatal("cancellation lost or wrong event removed")
	}
	r.reject(t, "agendaImport", p)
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
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, true)
	b := &r.st.Real
	manual := `{"Plans":[{"ID":"legacy","City":"Tokyo","Events":[{"Place":"Hotel"}]}],"Active":"legacy","Cities":{"contact":"Tokyo"}}`
	if err := json.Unmarshal([]byte(manual), &b.Trips); err != nil {
		t.Fatal(err)
	}
	b.Cards = []Card{{ID: id(), Status: "approved", ApprovedHash: "prior", Trip: &tripBinding{ID: "legacy"}}}
	if err := r.store.Save(&r.st); err != nil {
		t.Fatal(err)
	}
	next, err := New(r.store, func(string, any) {})
	if err != nil {
		t.Fatal(err)
	}
	if next.st.Real.Cards[0].Status != "closed" || next.st.Real.Cards[0].ApprovedHash != "" || len(next.tripsOffers(next.agendaView())) != 0 {
		t.Fatal("old itinerary still drives an action")
	}
	if !strings.Contains(string(next.st.Real.Trips.LegacyPlans), "Hotel") || !strings.Contains(string(next.st.Real.Trips.LegacyCities), "Tokyo") {
		t.Fatal("lost archived information")
	}
}
