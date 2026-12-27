package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func radarFixture(t *testing.T) *approvalRig {
	t.Helper()
	r, _ := newApprovalRig(t, false)
	r.st.Demo = Board{Last: map[string]int64{"day": r.clock.UnixMilli()}, People: []Person{{ID: "ada", Name: "Ada Jones", Profile: li + "in/ada-jones/"}}}
	return r
}

func TestBusinessRadarDiscovery(t *testing.T) {
	skipLegacyContract(t)
	r := radarFixture(t)
	r.st.Demo = demo(r.clock)
	v := r.businessPage()
	kinds := map[string]bool{}
	publicQueries := 0
	for _, l := range v.Leads {
		if l.Private {
			continue
		}
		kinds[l.Kind] = true
		if l.Query != "" {
			publicQueries++
		}
		if l.Score <= 0 || len(l.Reasons) == 0 || l.Confidence == "" || len(l.Proof) == 0 {
			t.Fatalf("Missing rationale %+v", l)
		}
		if l.Kind == "need" && (l.Voices < 2 || l.Confidence != "Multiple voices") {
			t.Fatalf("Missing independent voices %+v", l)
		}
	}
	if len(kinds) != 9 || publicQueries == 0 || len(r.radarOffers(v)) == 0 {
		t.Fatalf("Incomplete discovery %v", kinds)
	}
}

func TestBusinessRadarPrivateEvidence(t *testing.T) {
	r := radarFixture(t)
	b := &r.st.Demo
	who := b.People[0].Profile
	b.relationEntry("Gmail", "one", who, "in", "We are raising our seed round for Private Venture", "", r.clock.Add(-time.Hour))
	b.relationEntry("Gmail", "two", who, "in", "We are not looking for a technical advisor", "", r.clock)
	b.relationEntry("Gmail", "three", who, "out", "We are seeking integration partners", "", r.clock)
	b.relationEntry("Gmail", "old", who, "in", "Call for speakers", "", r.clock.AddDate(0, 0, -32))
	v := r.businessPage()
	if len(v.Leads) != 1 || len(r.radarOffers(v)) != 0 {
		t.Fatalf("Wrong private candidates %+v", v.Leads)
	}
	l := v.Leads[0]
	if !l.Private || l.Query != "" || l.Kind != "venture" || l.Proof[0].URL != "" {
		t.Fatalf("Private primary evidence %+v", l)
	}
	p := Params{Radar: radarParams{ID: l.ID, Rev: l.Rev}}
	r.do(t, "radarWatch", p)
	r.reject(t, "radarDismiss", p)
	r.st.Demo.Relations.Entries = nil
	v = r.businessPage()
	raw, _ := json.Marshal(v)
	if len(v.Leads) != 1 || !v.Leads[0].Expired || !v.Leads[0].Watched || strings.Contains(string(raw), "Private Venture") {
		t.Fatal("Deleted source persisted in watchlist")
	}
}

func TestBusinessRadarManualReview(t *testing.T) {
	skipLegacyContract(t)
	r := radarFixture(t)
	p := Params{Radar: radarParams{Kind: "advisory", Title: "Local note", Text: "Confidential lead", PersonID: "ada", URL: "http://localhost:8888/"}}
	r.reject(t, "radarAdd", p)
	p.Radar.URL = "https://example.org/story"
	r.do(t, "radarAdd", p)
	r.reject(t, "radarAdd", p)
	lead := func() radarLead { return r.businessPage().Leads[0] }
	l := lead()
	if !l.Manual || !l.Private || !l.Watched || l.Query != "" || len(l.Fit) != 1 {
		t.Fatalf("Wrong manual lead %+v", l)
	}
	p.Radar.ID, p.Radar.Rev = l.ID, l.Rev
	r.do(t, "radarDismiss", p)
	p.Radar.Rev = lead().Rev
	p.Radar.Body = "Would you be open to a conversation?"
	r.reject(t, "radarDraft", p)
	r.do(t, "radarRestore", p)
	p.Radar.Rev = lead().Rev
	id, err := r.Handle("radarDraft", p)
	if err != nil {
		t.Fatal(err)
	}
	c := r.settled(t, 0).Cards[0]
	if c.ID != id || c.Status != "review" || c.Body != p.Radar.Body || c.Profile != r.st.Demo.People[0].Profile || c.Source != "Business Radar" {
		t.Fatalf("Unexpected draft %+v", c)
	}
	r.do(t, "radarDelete", p)
	if len(r.businessPage().Leads) != 0 {
		t.Fatal("Manual lead retained after deletion")
	}
}

func TestBusinessRadarOwnerCriteria(t *testing.T) {
	skipLegacyContract(t)
	r := radarFixture(t)
	b := &r.st.Demo
	b.relationEntry("Gmail", "1", b.People[0].Profile, "in", "We are raising a seed round for robotics", "", r.clock)
	b.Interview = InterviewLog{Profile: fixtureAccount, Text: "Ada Jones, founder of Example Research", Fingerprint: "valid", Answers: map[string]ownerAnswer{"criteria": {Text: "robotics"}}}
	first := r.businessPage()
	if first.Personalized {
		t.Fatal("Applied criteria before profile analysis")
	}
	b.Interview.Report.Samples = 1
	v := r.businessPage()
	if !v.Personalized || v.Leads[0].Score <= first.Leads[0].Score {
		t.Fatal("Did not apply profile criteria")
	}
	b.Interview.Answers["avoid"] = ownerAnswer{Text: "other, robotics"}
	v = r.businessPage()
	if v.Excluded != 1 || len(v.Leads) != 0 {
		t.Fatal("Matched explicit exclusions")
	}
}

func TestBusinessRadarRepetitionBoundaries(t *testing.T) {
	skipLegacyContract(t)
	r := radarFixture(t)
	b := &r.st.Demo
	b.People = append(b.People, Person{ID: "bo", Name: "Bo Lee", Profile: li + "in/bo-lee/"})
	post := Observation{ID: "public", Author: b.People[0].Name, URL: fixturePost, Profile: b.People[0].Profile, Kind: "post", Public: true, Text: "We’re struggling with invoice reconciliation every month.", Date: r.clock.Add(-time.Hour).Format(time.RFC3339)}
	b.Items = []Observation{post}
	b.relationEntry("Gmail", "private", b.People[1].Profile, "in", post.Text, "", r.clock)
	b.relationEntry("Gmail", "private2", b.People[1].Profile, "in", post.Text+" After every import.", "", r.clock)
	find := func(kind string) []radarLead {
		var out []radarLead
		for _, l := range r.businessPage().Leads {
			if l.Kind == kind {
				out = append(out, l)
			}
		}
		return out
	}
	if len(find("customer")) != 2 || len(find("need")) != 0 {
		t.Fatal("Private, public or same-sender posts crossed the distinct-source boundary")
	}
	post.Author, post.Profile, post.ID, post.URL = b.People[1].Name, b.People[1].Profile, "repeat", strings.Replace(fixturePost, "1234567890", "1234567891", 1)
	post.Text = "Our main pain point is invoice reconciliation in each region."
	b.Items = append(b.Items, post)
	needs := find("need")
	if len(needs) != 1 || needs[0].Voices != 2 || needs[0].Private || len(needs[0].Proof) != 2 {
		t.Fatalf("Independent sources %#v", needs)
	}
	b.People[1].Muted = true
	if len(find("need")) != 0 || len(find("customer")) != 1 {
		t.Fatal("Muted person's evidence remained")
	}
}

func TestBusinessRadarNews(t *testing.T) {
	skipLegacyContract(t)
	r := radarFixture(t)
	b := &r.st.Demo
	b.News = []editor.Story{
		{Source: "Wire One", Title: "Arcadia raises $4M for its web platform", Published: r.clock, URL: "https://example.org/one"},
		{Source: "Wire Two", Title: "Arcadia closes a seed round for infrastructure", Published: r.clock.Add(-time.Hour), URL: "https://example.org/two"},
	}
	v := r.businessPage()
	if len(v.Leads) != 1 || v.Leads[0].Kind != "venture" || v.Leads[0].Voices != 2 || v.Leads[0].Confidence != "Multiple voices" || !strings.Contains(v.Leads[0].Query, "Arcadia") {
		t.Fatalf("Expected one funding report across two publishers, got %+v", v.Leads)
	}
}
