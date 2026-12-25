package app

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// Simulate a full day with 20 manual messages before Discover finds anyone.
// The model and the profile observations are fixtures. No live network calls.
func TestDailyBudgetFullDay(t *testing.T) {
	r := growthRig(t)
	b := &r.st.Real
	r.do(t, "scoutGrowth", Params{Live: true, Scout: scoutParams{LinkedIn: "review", X: "review", LinkedInLimit: 20, XLimit: 5}})
	for i := 0; i < 20; i++ {
		p := b.person(fmt.Sprintf("Friend %d", i), "", fmt.Sprintf("%sin/friend-%d/", li, i))
		if err := b.socialDraft(Params{Kind: "message", ID: p.ID, Name: p.Name, Profile: p.Profile, Body: "How was the conference?"}, fixtureAccount, true, r.clock); err != nil {
			t.Fatal(err)
		}
	}
	if !r.growthAvailable(r.clock) || !r.growthDue(r.clock) {
		t.Fatal("regular queue stopped discovery")
	}
	liExample, xExample := b.Items[1], b.Items[2]
	b.Items = b.Items[:1]
	for i := 0; i < 25; i++ {
		o := liExample
		if i < 20 {
			o.Profile = fmt.Sprintf("%sin/member-%d/", li, i)
			o.URL = fmt.Sprintf("%sfeed/update/urn:li:activity:%d/", li, 6000000+i)
		} else {
			o = xExample
			o.Profile = fmt.Sprintf("%smember%d", xBase, i)
			o.URL = fmt.Sprintf("%s/status/%d", o.Profile, 8000000+i)
		}
		o.ID = fmt.Sprintf("bench%d", i)
		o.Author = fmt.Sprintf("Jamie West%c", 'a'+i)
		b.Items = append(b.Items, o, Observation{ID: "bio" + o.ID, URL: o.Profile, Profile: o.Profile, Author: o.Author, Kind: "profile", Text: "Kernel engineering lead", Seen: r.clock.UnixMilli()})
	}
	growthRun(t, r, growthTestMatches)
	n := b.countDay(day(r.clock))
	if n.general != 20 || n.invitations != 20 || n.follows != 5 || len(b.Cards) != 45 || r.growthAvailable(r.clock) {
		t.Fatalf("daily totals %+v, %s", n, b.Scout.GrowthStatus)
	}
	v := r.view()
	if v["Total"] != 20 || len(v["Cards"].([]Card)) != 45 {
		t.Fatal("incorrect general total or hidden growth cards")
	}
	for _, kind := range []string{"message", "connect", "invitation", "follow"} {
		if err := b.add(Card{Kind: kind}, r.clock); err == nil {
			t.Fatalf("overflow for %s", kind)
		}
	}
	var selected []cardKey
	for _, c := range b.Cards {
		selected = append(selected, cardKey{c.ID, c.Rev})
	}
	// Keep the normal dispatch loop out of this transaction test.
	r.busy["send"] = true
	r.do(t, "batch", Params{Live: true, Selected: selected})
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range b.Cards {
		if c.Status != "approved" || c.hash() != c.ApprovedHash {
			t.Fatal("entire batch must be approved atomically")
		}
	}
}

func TestDailyBudgetIndependentOrderAndReset(t *testing.T) {
	for _, first := range []string{"invites", "follows"} {
		t.Run(first, func(t *testing.T) {
			r := growthRig(t)
			b := &r.st.Real
			b.preparing = true
			b.Review.Minutes = 1
			add := func(kind string, want int) {
				t.Helper()
				c := Card{Kind: kind}
				if kind == "follow" {
					c.Network = "x"
				}
				err := b.add(c, r.clock)
				if want == 0 {
					if err == nil {
						t.Fatalf("accepted excess %s", kind)
					}
					return
				}
				if err != nil {
					t.Fatal(kind, err)
				}
				last := &b.Cards[len(b.Cards)-1]
				if last.Slot != want {
					t.Fatalf("%s slot %d want %d", kind, last.Slot, want)
				}
				last.Status = "denied"
			}
			invites := func() {
				for i := 1; i <= 20; i++ {
					if i%2 == 0 {
						add("invitation", i)
					} else {
						add("connect", i)
					}
				}
				add("invitation", 0)
				add("connect", 0)
			}
			follows := func() {
				for i := 1; i <= 5; i++ {
					add("follow", i)
				}
				add("follow", 0)
			}
			if first == "invites" {
				invites()
			} else {
				follows()
			}
			if !r.growthAvailable(r.clock) {
				t.Fatal("one full network stopped both")
			}
			if first == "invites" {
				follows()
			} else {
				invites()
			}
			if r.growthAvailable(r.clock) {
				t.Fatal("both channels full")
			}
			if n, p := b.editorialRoom(day(r.clock), "", 4); n != 4 || p != 4 || !b.hasFollowThroughRoom(r.clock) {
				t.Fatal("growth consumed regular planning time")
			}
			for i := 1; i <= 4; i++ {
				add("comment", i)
			}
			add("message", 0)
			b.preparing = false
			for i := 5; i <= 20; i++ {
				add("email", i)
			}
			add("comment", 0)
			r.clock = r.clock.AddDate(0, 0, 1)
			if !r.growthAvailable(r.clock) {
				t.Fatal("day did not reset")
			}
			add("invitation", 1)
			add("follow", 1)
			add("email", 1)
		})
	}
}

func TestDailyBudgetOldSettings(t *testing.T) {
	var b Board
	if err := json.Unmarshal([]byte(`{"Scout":{"Growth":{"LinkedIn":"review","X":"off","LinkedInLimit":3,"XLimit":5,"Note":true}}}`), &b); err != nil {
		t.Fatal(err)
	}
	v := b.growthPolicy()
	if v.LinkedInLimit != 20 || v.XLimit != 5 || v.LinkedIn != "review" || v.X != "off" || !v.Note {
		t.Fatalf("upgrade %+v", v)
	}
	q := scoutParams{LinkedIn: "auto", X: "review", LinkedInLimit: 3, XLimit: 2}
	now := time.Now()
	if err := b.setGrowth(q, now); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(b)
	var restored Board
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	if g := restored.growthPolicy(); g.LinkedInLimit != 3 || g.XLimit != 2 {
		t.Fatal("reset preferences on later launch")
	}
	q.XLimit = 6
	if restored.setGrowth(q, now) == nil {
		t.Fatal("X limit above five")
	}
}

func TestDailyBudgetRetryReservation(t *testing.T) {
	r := growthRig(t)
	c, o := profileDeliveryFixture("follow")
	b := &r.st.Real
	b.Items = []Observation{o}
	if err := b.add(c, r.clock); err != nil {
		t.Fatal(err)
	}
	prior := &b.Cards[0]
	if err := r.approveLocked(&r.st, b, prior, r.clock); err != nil {
		t.Fatal(err)
	}
	prior.Status = "failed"
	prior.rememberDelivery()
	failed := *prior
	for i := 0; i < 4; i++ {
		if err := b.add(Card{Kind: "follow", Network: "x"}, r.clock); err != nil {
			t.Fatal(err)
		}
	}
	if retry, err := r.retryCandidate(failed, r.clock); err != nil || retry.Slot != 1 {
		t.Fatalf("same-day retry %v", err)
	}
	tomorrow := r.clock.AddDate(0, 0, 1)
	for i := 0; i < 20; i++ {
		if err := b.add(Card{Kind: "message"}, tomorrow); err != nil {
			t.Fatal(err)
		}
	}
	if retry, err := r.retryCandidate(failed, tomorrow); err != nil || retry.Slot != 1 {
		t.Fatalf("regular budget blocked X retry %v", err)
	}
	for i := 0; i < 5; i++ {
		if err := b.add(Card{Kind: "follow", Network: "x"}, tomorrow); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.retryCandidate(failed, tomorrow); err == nil {
		t.Fatal("next-day retry exceeded X limit")
	}
}
