package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/calendar"
)

func TestAgendaImportAndApproval(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestAgendaImportAndApproval")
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
