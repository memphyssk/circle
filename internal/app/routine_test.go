package app

import (
	"testing"
	"time"
)

func TestPlanSpacing(t *testing.T) {
	now := time.Date(2026, 12, 16, 8, 0, 0, 0, time.FixedZone("Example", 3*3600))
	b := Board{}
	if b.suggestedTime(now, Config{Posts: 1}) != 0 {
		t.Fatal("unexpected schedule without baseline")
	}
	var prev time.Time
	for i := 0; i < 4; i++ {
		s := b.suggestedTime(now, Config{Posts: 4})
		when := time.UnixMilli(s).In(now.Location())
		if when.Before(now.Add(15*time.Minute)) || when.Sub(prev) < 90*time.Minute || day(when) != day(now) {
			t.Fatal("bad time", when)
		}
		if e := b.add(Card{Kind: "post", At: s}, now); e != nil {
			t.Fatal(e)
		}
		prev = when
	}
	if b.suggestedTime(now.Add(15*time.Hour+55*time.Minute), Config{Posts: 4}) != 0 {
		t.Fatal("scheduled past midnight")
	}
}
func TestRoutineCatchupAndReplies(t *testing.T) {
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, true)
	now := r.clock
	r.st.Real.Last["daily"] = now.Add(-time.Hour).UnixMilli()
	r.st.Real.Last["waitingLinkedIn"] = r.st.Real.Last["daily"]
	r.st.Settings.Auto = true
	r.transform = func(cmd Object, x *Reply) {
		x.Status = "ok"
		switch cmd["source"] {
		case "feed":
			x.Items = []Observation{{ID: "c1", Profile: member, Author: "Jamie", Kind: "comment", URL: originalComment, Text: "Which privacy checks would you run?", Date: now.Add(-time.Hour).Format(time.RFC3339)}}
		case "own":
			x.Items = []Observation{{ID: "o1", Profile: fixtureAccount, Author: "Person", Kind: "own", URL: fixturePost, Text: "Let's talk about privacy.", Date: now.Add(-2 * time.Hour).Format(time.RFC3339)}}
		}
	}
	r.Tick()
	b := r.settled(t, 3)
	if b.Last["catchup"] == 0 || len(b.Cards) != 1 || b.Cards[0].Kind != "reply" || b.Cards[0].Status != "review" {
		t.Fatal("missed reply or catchup")
	}
	for _, f := range r.frames {
		if f.Object["type"] != "read" {
			t.Fatal("unexpected write on reconnect")
		}
	}
	r.Tick()
	r.settled(t, 3)
}
func TestEditedSourceClearsApproval(t *testing.T) {
	skipLegacyContract(t)
	r, p := socialRig(t, "reaction")
	r.do(t, "edit", Params{Live: true, ID: p.ID, Rev: p.Rev, Body: "Like", At: r.clock.Add(30 * time.Minute).UnixMilli()})
	p.Rev++
	r.do(t, "approve", p)
	r.check(t, "approved", 0)
	r.transform = func(cmd Object, x *Reply) {
		x.Status = "ok"
		x.Items = []Observation{{ID: "observed", Profile: member, Author: "Jamie", Kind: "post", URL: fixturePost, Text: "Edited content"}}
	}
	r.do(t, "read", Params{Live: true, Source: "feed"})
	b := r.settled(t, 1)
	if b.Cards[0].Status != "closed" || b.Cards[0].ApprovedHash != "" {
		t.Fatal("old approval survived")
	}
}
func TestLivePairingChoices(t *testing.T) {
	post := approvalPost()
	post.Account = ""
	r, _ := newApprovalRig(t, true, post)
	r.do(t, "pair", Params{Live: true, Account: fixtureAccount, Write: true, Auto: true})
	if !r.st.Settings.Auto || !r.st.Settings.Write || !r.paired() {
		t.Fatal("profile choices lost")
	}
	if r.st.Real.Cards[0].Status != "review" || len(r.frames) > 0 {
		t.Fatal("pairing authorized existing drafts")
	}
}
