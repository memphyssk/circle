package app

import (
	"testing"
	"time"
)

func TestMemoryCandidateEvidence(t *testing.T) {
	now := time.Date(2026, time.December, 16, 12, 0, 0, 0, time.Local)
	p := Person{ID: "p", Name: "Ada", Email: "ada@example.test", Profile: fixtureAccount}
	b := Board{People: []Person{p}}
	b.relationEntry("Gmail", "a", p.Email, "in", "My birthday is January 2.", "", now)
	b.relationEntry("Gmail", "b", p.Email, "out", "My birthday is March 3.", "", now)
	b.relationEntry("Gmail", "c", p.Email, "in", "OK.\n> My birthday is June 10.", "", now)
	b.Items = []Observation{{ID: "post", Kind: "post", Public: false, Text: "I am interested in game engines.", Date: now.Format(time.RFC3339), Profile: p.Profile, URL: fixturePost}}
	rows := b.memoryCandidates(now, nil)
	if len(rows) != 1 || rows[0].Date != "2027-01-02" || !rows[0].Annual || rows[0].Kind != "birthday" {
		t.Fatalf("bad birthday evidence %+v", rows)
	}
	b.Items[0].Public = true
	if len(b.memoryCandidates(now, nil)) != 2 {
		t.Fatal("missing explicitly public evidence")
	}
	b.Items[0].Date = ""
	b.forgetRelations("Gmail")
	if len(b.memoryCandidates(now, nil)) != 0 {
		t.Fatal("kept removed, quoted or undated evidence")
	}
	for text, want := range map[string]string{"I am curious about infra": "interest", "My biggest challenge is cash flow": "challenge", "We just finished the migration": "win", "We're launching tomorrow": "launch", "I prefer short emails": "style", "I want to learn French": "ambition", "We last met at a conference": "history", "I will share the slides by Friday": "commitment", "I could use your advice": "advice"} {
		if got := memoryKind(text, "in"); got != want {
			t.Errorf("%s: %s, want %s", text, got, want)
		}
	}
}

func TestMemoryConfirmDismissPrivacy(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestMemoryConfirmDismissPrivacy")
}

func TestMemoryAnnualAndRecipient(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestMemoryAnnualAndRecipient")
}
