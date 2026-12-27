package app

import (
	"testing"
	"time"
)

func TestRelationsEvidence(t *testing.T) {
	now := time.Now()
	b := Board{People: []Person{{ID: "p", Name: "A", Email: "one@example.org"}}}
	for i := 0; i < 2; i++ {
		b.relationEntry("Gmail", "i", "ONE@example.org", "in", "I’ll send the deck tomorrow.", "", now)
	}
	b.relationEntry("Gmail", "o", "one@example.org", "out", "Sounds great.", "", now.Add(-time.Hour))
	b.relationEntry("Calendar", "e", "one@example.org", "event", "We're hiring", "", now)
	b.relationEntry("Gmail", "x", "else@example.org", "in", "We're hiring", "", now)
	s := b.relationsView(now)
	if s.Incoming != 1 || s.Outgoing != 1 || s.Open != 1 || s.Mutual != 1 || s.Opportunities > 0 || len(s.People[0].Timeline) != 3 || s.Signals[0].Due != day(now.AddDate(0, 0, 1)) {
		t.Fatalf("wrong evidence %+v", s)
	}
	if b.relationsView(now.AddDate(0, 0, 65)).Quiet != 1 {
		t.Fatal("missing dormant contact")
	}
	b.People[0].Muted = true
	if len(b.relationsView(now.AddDate(0, 0, 65)).Signals) > 0 {
		t.Fatal("muted signals")
	}
	b.forgetRelations("Gmail")
	if len(b.relationsView(now).People[0].Timeline) != 1 {
		t.Fatal("kept mail after disconnect")
	}
}

func TestRelationsConsent(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestRelationsConsent")
}
func TestRelationsFollowUp(t *testing.T) {
	r, _ := newApprovalRig(t, false)
	r.st.Demo = demo(r.clock)
	v := r.st.Demo.relationsView(r.clock)
	if v.Open < 1 || v.Quiet < 1 || v.Opportunities < 1 {
		t.Fatalf("missing demo cues %+v", v)
	}
	q := v.Signals[0]
	person := r.st.Demo.People[r.st.Demo.contactIndex(q.Person)]
	p := Params{ID: q.ID, OtherID: q.Person, Profile: person.Profile, Name: person.Name, Allow: true}
	r.do(t, "relationsResolve", p)
	r.reject(t, "relationsFollow", p)
	p.Allow = false
	r.do(t, "relationsResolve", p)
	r.do(t, "relationsFollow", p)
	cs := r.st.Demo.Cards
	if c := cs[len(cs)-1]; c.Status != "review" || c.Profile != person.Profile || c.Kind != "message" {
		t.Fatal("bad follow-up draft")
	}
}

func TestRelationsDailyLimitRollsBackBothDrafts(t *testing.T) {
	r, _ := newApprovalRig(t, false)
	r.st.Demo = demo(r.clock)
	v := r.st.Demo.relationsView(r.clock).Pairs[0]
	for _, person := range []introParty{v.A, v.B} {
		r.do(t, "relationsConsent", Params{ID: v.ID, OtherID: person.ID, Rev: v.Rev, At: v.Touched, Allow: true})
		v = r.st.Demo.Relations.Pairs[v.ID]
	}
	for len(r.st.Demo.Cards) < 19 {
		if err := r.st.Demo.add(Card{Kind: "message"}, r.clock); err != nil {
			t.Fatal(err)
		}
	}
	r.reject(t, "relationsJoin", Params{ID: v.ID, OtherID: v.A.ID, Rev: v.Rev, At: v.Touched})
	if len(r.st.Demo.Cards) != 19 || r.st.Demo.Relations.Pairs[v.ID].A.Introduction != "" {
		t.Fatal("half-created introduction hit the daily limit")
	}
}

func TestOpenQuestionClosedByNewerExchangeAndAmbiguousContact(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestOpenQuestionClosedByNewerExchangeAndAmbiguousContact")
}
