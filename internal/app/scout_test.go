package app

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func scoutRig(t *testing.T) *approvalRig {
	r, _ := newApprovalRig(t, false)
	r.st.Demo = demo(r.clock)
	return r
}
func scoutFind(t *testing.T, r *approvalRig, name string) scoutRow {
	t.Helper()
	for _, v := range r.scoutView().(scoutPage).Rows {
		if v.Name == name {
			return v
		}
	}
	t.Fatalf("missing %s", name)
	return scoutRow{}
}
func scoutRequest(v scoutRow, action string) Params {
	return Params{Scout: scoutParams{ID: v.ID, Rev: v.Rev, Action: action, Fingerprint: v.Fingerprint}}
}
func TestScoutRankingAndEvidence(t *testing.T) {
	skipLegacyContract(t)
	r := scoutRig(t)
	v := r.scoutView().(scoutPage)
	if len(v.Rows) < 4 || len(r.scoutOffers(v)) == 0 {
		t.Fatal("missing growth offers")
	}
	for i, lane := range scoutLanes {
		if v.Rows[i].Lane != lane {
			t.Fatal("unbalanced first page", v.Rows[i].Lane)
		}
	}
	x := scoutFind(t, r, "Inez Bloom")
	if !x.Second || x.BridgeName == "" || x.News == nil || slices.Contains(x.Choices, "connect") {
		t.Fatalf("bad source details %+v", x)
	}
	r.reject(t, "scoutDraft", scoutRequest(x, "connect"))
	r.do(t, "scoutDraft", scoutRequest(x, "introduce"))
	b := &r.st.Demo
	c := b.Cards[len(b.Cards)-1]
	if c.Status != "review" || c.Profile != x.mutual.Profile || c.Kind != "message" || !strings.Contains(c.Body, "open to an introduction") || b.allowedScout(c, r.clock) != nil {
		t.Fatal("introduction destination or missing approval")
	}
	for i, o := range b.Items {
		if o.URL == x.source.URL {
			b.Items[i].Public = false
		}
	}
	if b.allowedScout(c, r.clock) == nil {
		t.Fatal("draft retained eligibility after loss of public status")
	}
	if len(r.frames) != 0 {
		t.Fatal("browser invoked")
	}
}
func TestScoutWatchHoldAndStages(t *testing.T) {
	skipLegacyContract(t)
	r := scoutRig(t)
	x := scoutFind(t, r, "Dev Shah")
	r.do(t, "scoutUpdate", scoutRequest(x, "watch"))
	r.reject(t, "scoutUpdate", scoutRequest(x, "skip"))
	x = scoutFind(t, r, x.Name)
	r.do(t, "scoutDraft", scoutRequest(x, "discuss"))
	x = scoutFind(t, r, x.Name)
	c := r.st.Demo.card(x.CardID)
	if c == nil || c.Kind != "comment" || c.Status != "review" || x.Stage != "new" {
		t.Fatal("draft treated as sent")
	}
	r.do(t, "approve", Params{ID: c.ID, Rev: c.Rev})
	x = scoutFind(t, r, x.Name)
	if x.Stage != "discussed" || x.LastContact == 0 {
		t.Fatal("missing discussion record")
	}
	r.clock = r.clock.AddDate(0, 0, 1)
	r.st.Demo.Last["day"] = r.clock.UnixMilli()
	x = scoutFind(t, r, x.Name)
	if !slices.Contains(x.Choices, "connect") {
		t.Fatal("invitation unavailable after discussion")
	}
	r.do(t, "scoutDraft", scoutRequest(x, "connect"))
	x = scoutFind(t, r, x.Name)
	c = r.st.Demo.card(x.CardID)
	if c == nil || c.Kind != "invitation" || c.Status != "review" {
		t.Fatal("wrong invitation flow")
	}
	r.do(t, "scoutUpdate", scoutRequest(x, "hold"))
	x = scoutFind(t, r, x.Name)
	if c.Status != "closed" || len(x.Choices) > 0 || x.Held <= r.clock.UnixMilli() {
		t.Fatal("held candidate still active")
	}
	r.do(t, "scoutUpdate", scoutRequest(x, "restore"))
	x = scoutFind(t, r, x.Name)
	p := scoutRequest(x, "connected")
	r.reject(t, "scoutUpdate", p)
	p.Allow = true
	r.do(t, "scoutUpdate", p)
	r.clock = r.clock.AddDate(0, 0, 1)
	x = scoutFind(t, r, x.Name)
	if !slices.Contains(x.Choices, "welcome") {
		t.Fatal("missing new connection follow-up")
	}
}
func TestScoutDailyLimits(t *testing.T) {
	skipLegacyContract(t)
	now := time.Now()
	b := demo(now)
	cfg := Config{Account: fixtureAccount, Write: true, XAccount: xReaderSelf, XWrite: true}
	before := len(b.Cards)
	b.Scout.Mode = "monitor"
	b.scoutDaily(cfg, now)
	if len(b.Cards) != before {
		t.Fatal("passive mode created a card")
	}
	b.Scout.Mode = "daily"
	b.scoutDaily(cfg, now)
	b.scoutDaily(cfg, now)
	if len(b.Cards) != before+1 {
		t.Fatalf("expected one daily card, got %d", len(b.Cards)-before)
	}
	c := b.Cards[before]
	if c.Scout == nil || c.Status != "review" || c.Kind != "comment" || b.allowedScout(c, now) != nil {
		t.Fatal("daily proposal skipped review or discussion")
	}
	if b.allowedScout(c, now.AddDate(0, 0, 31)) == nil {
		t.Fatal("expired evidence accepted")
	}
	b = demo(now)
	for len(b.Cards) < 16 {
		if err := b.add(Card{Kind: "message"}, now); err != nil {
			t.Fatal(err)
		}
	}
	b.scoutDaily(cfg, now)
	if len(b.Cards) != 16 {
		t.Fatal("failed to reserve normal review space")
	}
}
func TestScoutXAndAmbiguousIdentity(t *testing.T) {
	skipLegacyContract(t)
	r := scoutRig(t)
	x := scoutFind(t, r, "Tess Park")
	r.reject(t, "scoutDraft", scoutRequest(x, "connect"))
	r.do(t, "scoutDraft", scoutRequest(x, "discuss"))
	b := &r.st.Demo
	c := b.Cards[len(b.Cards)-1]
	if c.Kind != "comment" || c.Network != "x" || !b.xTargetMatches(c) || c.Account != demoXAccount {
		t.Fatal("bad X reply")
	}
	b.People = append(b.People, Person{ID: id(), Name: x.Name, XProfile: x.Profile})
	if b.allowedScout(c, r.clock) == nil {
		t.Fatal("ambiguous target accepted")
	}
}

func TestScoutSingleNetworkAndApprovalRecheck(t *testing.T) {
	skipLegacyContract(t)
	for _, net := range []string{"linkedin", "x"} {
		t.Run(net, func(t *testing.T) {
			r := newXReaderFixture(t)
			if net == "x" {
				r.st.Settings.Account = ""
				r.st.Settings.Write = false
			} else {
				r.st.Settings.XAccount = ""
				r.st.Settings.XWrite = false
			}
			b := demo(r.clock)
			b.Cards = nil
			b.scoutDaily(r.st.Settings, r.clock)
			if len(b.Cards) != 1 {
				t.Fatalf("%s created %d cards", net, len(b.Cards))
			}
			b.recordScout(r.clock)
			r.st.Real = b
			c := b.Cards[0]
			if c.channel() != net || c.Status != "review" || c.Scout == nil || !c.directEditOnly() {
				t.Fatal("wrong delivery or edit route")
			}
			if err := r.allowed(c); err != nil {
				t.Fatal(err)
			}
			p := Params{Live: true, ID: c.ID, Rev: c.Rev}
			r.reject(t, "revise", p)
			for i, x := range r.st.Real.Items {
				if x.URL == c.URL {
					r.st.Real.Items[i].Public = false
				}
			}
			r.reject(t, "approve", p)
			r.reject(t, "batch", Params{Live: true, Selected: []cardKey{{ID: c.ID, Rev: c.Rev}}})
			if len(r.frames) != 0 {
				t.Fatal("an action escaped the review gate")
			}
		})
	}
}
