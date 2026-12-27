package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/calendar"
)

func TestAgendaImportAndApproval(t *testing.T) {
	skipLegacyContract(t)
	r, p := newApprovalRig(t, true)
	person := r.st.Real.person("Jo Smith", "jo@example.org", "https://www.linkedin.com/in/jo-smith/")
	p.Text = "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:meeting\nDTSTART:" + r.clock.Add(-time.Hour).UTC().Format("20060102T150405Z") + "\nSUMMARY:Launch\nATTENDEE:mailto:jo@example.org\nEND:VEVENT\nEND:VCALENDAR"
	r.do(t, "agendaImport", p)
	if len(r.st.Real.Agenda.File.Events) != 1 || len(r.st.Real.Cards) != 0 {
		t.Fatal("import should not queue")
	}
	e := r.st.Real.Agenda.File.Events[0]
	p.ID, p.Data, p.Text = e.ID, eventRevision(e), "Private meeting notes"
	r.do(t, "agendaNote", p)
	r.reject(t, "agendaNote", p)
	p.Email, p.Profile, p.OtherID, p.Name, p.Body = person.Email, person.Profile, person.ID, person.Name, "Thanks for meeting today. How can I help?"
	r.do(t, "agendaFollowup", p)
	r.reject(t, "agendaFollowup", p)
	if c := r.st.Real.Cards[0]; c.Status != "review" || c.Body != p.Body || c.Profile != person.Profile {
		t.Fatal("wrong follow-up", c)
	}
	r.do(t, "agendaClearFile", p)
	if len(r.st.Real.Agenda.Notes) != 0 || r.st.Real.Cards[0].Status != "closed" {
		t.Fatal("orphaned follow-up")
	}
	r.reject(t, "agendaNote", p)
}

func TestAgendaAutoDraftAndDisconnect(t *testing.T) {
	r, p := newApprovalRig(t, true)
	b := &r.st.Real
	contact := b.person("Jo Smith", "jo@example.org", "https://www.linkedin.com/in/jo-smith/")
	contact.Star = true
	r.st.Settings.Calendar = calendar.Config{ClientID: "hidden-client", ClientSecret: "hidden-secret", RefreshToken: "hidden-refresh", Subject: "hidden-subject", Email: "me@example.org"}
	e := calendar.Event{ID: "demo", Title: "Internal", Source: "Google", Start: r.clock.Add(-2 * time.Hour).UnixMilli(), End: r.clock.Add(-time.Hour).UnixMilli(), Guests: []calendar.Guest{{Email: contact.Email}}}
	b.Agenda.Google.Events = []calendar.Event{e}
	b.applyAgenda(r.clock, r.st.Settings, true)
	b.applyAgenda(r.clock, r.st.Settings, true)
	if len(b.Cards) != 1 || b.Cards[0].Status != "review" || strings.Contains(b.Cards[0].Body, e.Title) {
		t.Fatal("wrong auto queue", b.Cards)
	}
	view, _ := json.Marshal(r.agendaView())
	if strings.Contains(string(view), "hidden-") {
		t.Fatal("credential exposure")
	}
	r.do(t, "agendaDisconnect", p)
	if r.st.Settings.Calendar.Connected() || r.st.Real.Cards[0].Status != "closed" {
		t.Fatal("did not clear")
	}
}

func TestAgendaDemoIsolated(t *testing.T) {
	r, p := newApprovalRig(t, false)
	for _, cmd := range []string{"agendaConnect", "agendaImport", "agendaRefresh", "agendaClearFile", "agendaDisconnect"} {
		r.reject(t, cmd, p)
	}
}
