package app

import (
	"strings"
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
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, false)
	r.st.Demo.Last["day"] = r.clock.UnixMilli()
	b := &r.st.Demo
	p := Person{ID: "p", Name: "Ada", Email: "ada@example.test", Profile: fixtureAccount}
	b.People = []Person{p}
	b.relationEntry("Gmail", "mail", p.Email, "in", "My goal is to grow the team.", "", r.clock)
	v := r.memoryView().(memoryPage)
	if len(v.Candidates) != 1 || len(v.Facts) > 0 || len(r.memoryOffers(v)) != 0 {
		t.Fatal("unconfirmed signal became a fact")
	}
	m := memoryParams{ID: v.Candidates[0].ID, Person: p.ID, Identity: memoryIdentity(p), Kind: "interest", Text: "Very private detail", Topic: "developer tools", Date: day(r.clock)}
	key, err := r.Handle("memorySave", Params{Memory: m})
	if err != nil {
		t.Fatal(err)
	}
	r.reject(t, "memorySave", Params{Memory: m})
	v = r.memoryView().(memoryPage)
	if len(v.Candidates) != 0 || len(v.Facts) != 1 || len(r.memoryOffers(v)) != 1 {
		t.Fatal("confirmation did not replace suggestion")
	}
	if got := r.st.Demo.memoryContext("p"); !strings.Contains(got, "developer tools") || strings.Contains(got, "private") {
		t.Fatal("unexpected writer context", got)
	}
	m.ID = key.(string)
	m.Rev = 1
	m.Channel = "email"
	r.do(t, "memoryDraft", Params{Memory: m})
	c := r.st.Demo.Cards[0]
	if c.Memory == nil || c.Status != "review" || c.Name != p.Email || strings.Contains(c.Body, "private") || !strings.Contains(c.Body, m.Topic) {
		t.Fatalf("destination or privacy problem %+v", c)
	}
	r.reject(t, "memoryDraft", Params{Memory: m})
	m.Text = "Changed"
	r.do(t, "memorySave", Params{Memory: m})
	if r.st.Demo.allowedMemory(c, r.clock) == nil || r.st.Demo.Cards[0].Status != "closed" {
		t.Fatal("outdated draft still valid")
	}
	m.Rev = 2
	r.do(t, "memoryDelete", Params{Memory: m})
	if len(r.st.Demo.Memory.Facts) > 0 || len(r.memoryView().(memoryPage).Candidates) > 0 {
		t.Fatal("deleted fact reappeared")
	}
}

func TestMemoryAnnualAndRecipient(t *testing.T) {
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, false)
	r.st.Demo.Last["day"] = r.clock.UnixMilli()
	p := Person{ID: "p", Name: "Ada", Profile: fixtureAccount}
	r.st.Demo.People = []Person{p}
	f := memoryFact{ID: "f", Person: p.ID, Rev: 1, Kind: "birthday", Date: day(r.clock), Annual: true, Text: "secret"}
	r.st.Demo.Memory.Facts = map[string]memoryFact{"f": f}
	m := memoryParams{ID: "f", Rev: 1, Person: p.ID, Identity: memoryIdentity(p), Date: day(r.clock), Channel: "message"}
	r.do(t, "memoryDraft", Params{Memory: m})
	c := r.st.Demo.Cards[0]
	if !strings.Contains(c.Body, "Happy birthday") || c.Profile != p.Profile || r.st.Demo.allowedMemory(c, r.clock) != nil {
		t.Fatal("bad private birthday draft")
	}
	if r.st.Demo.allowedMemory(c, r.clock.AddDate(0, 0, 1)) == nil {
		t.Fatal("stale birthday draft valid")
	}
	r.do(t, "memoryDone", Params{Memory: m, Allow: true})
	next := r.st.Demo.Memory.Facts["f"].next(r.clock)
	if next <= day(r.clock) {
		t.Fatal("annual reminder did not advance")
	}
	m.Rev = 2
	r.do(t, "memoryDone", Params{Memory: m, Allow: false})
	if r.st.Demo.Memory.Facts["f"].next(r.clock) != day(r.clock) {
		t.Fatal("could not undo completion")
	}
	f.Date = "2000-02-29"
	if d := f.next(time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)); d != "2028-02-29" {
		t.Fatal(d)
	}
}
