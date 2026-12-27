package app

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func TestResearchSeedPersonUsesOnlyExactPublicIdentities(t *testing.T) {
	p := Person{ID: "peer", Name: "Jamie", Profile: member, XProfile: xReaderPeer,
		Note: "excluded note", Email: "excluded@example.org", LinkedOrigin: &ContactOrigins{MailName: "excluded alias"},
		Export: &exportContact{Company: "excluded archive"}}
	const second = li + "in/second/"
	b := Board{People: []Person{p, {ID: "another", Profile: second, Name: "Jamie"}}, Items: []Observation{
		{ID: "profile", Profile: member, Author: "Jamie Lee", Kind: "profile", URL: member, Text: "Research engineer", Public: true},
		{ID: "other", Profile: second, Author: "Jamie", Kind: "post", URL: li + "feed/update/urn:li:activity:123450001/", Text: "excluded namesake", Public: true},
		{ID: "public", Profile: member, Author: "Jamie Lee", Kind: "post", URL: fixturePost, Text: "I work on sparse attention.\n> excluded quotation", Public: true},
		{ID: "x", Profile: xReaderPeer, Author: "Jamie", Kind: "post", URL: xReaderPost, Text: "FlashAttention benchmarks", Public: true},
		{ID: "old", Profile: member, Author: "Jamie", Kind: "post", URL: li + "feed/update/urn:li:activity:8675309/", Text: "excluded stale", Public: true},
		{ID: "new", Profile: member, Author: "Jamie", Kind: "post", URL: li + "feed/update/urn:li:activity:8675309/", Text: "excluded private"},
		{ID: "wrong", Profile: xReaderPeer, Author: "Jamie", Kind: "post", URL: xReaderPublished, Text: "excluded mismatch", Public: true},
		{ID: "rt", Profile: xReaderPeer, Author: "Jamie", Kind: "post", URL: xReaderPost + "1", Text: "RT @someone excluded repost", Public: true},
		{ID: "message", Profile: member, Kind: "message", Text: "excluded message", Public: true},
	}}
	got, err := b.personSeed(p.ID)
	if err != nil || got.Kind != "person" || got.Profile != member || got.Person != "Jamie Lee" || got.Topic != got.Person ||
		len(got.Links) != 2 || got.Links[0].URL != member || got.Links[1].URL != xReaderPeer ||
		!strings.Contains(got.Context, "sparse attention") || !strings.Contains(got.Context, "FlashAttention") || !strings.Contains(got.Context, "Research engineer") {
		t.Fatalf("profile seed = %+v (%v)", got, err)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "excluded") || len(got.Queries) != 0 || len(got.Sources) != 0 {
		t.Fatalf("private, unrelated or unconfirmed evidence left the board: %s", raw)
	}
}

func TestResearchSeedPersonRejectsUnlinkedMutedOrAmbiguous(t *testing.T) {
	p := Person{ID: "id", Profile: member, Name: "Jamie"}
	for _, people := range [][]Person{
		nil, {{ID: p.ID, Name: p.Name, Email: "peer@example.com"}},
		{{ID: p.ID, Name: p.Name, Muted: true, Profile: member}},
		{{ID: p.ID, Name: p.Name, Profile: li + "in/me/"}}, {{ID: p.ID, Name: p.Name, XProfile: xBase + "home"}},
		{p, {ID: p.ID, XProfile: xReaderPeer}}, {p, {ID: "duplicate", Profile: member}},
	} {
		b := Board{People: people}
		if _, err := b.personSeed(p.ID); !errors.Is(err, ErrStale) {
			t.Fatalf("expected ErrStale for %#v, got %v", people, err)
		}
	}
}

func TestResearchSeedLinkedInCommentInheritsOwnerVisibility(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestResearchSeedLinkedInCommentInheritsOwnerVisibility")
}

func TestResearchSeedReplyNeedsMatchedPublicStatus(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestResearchSeedReplyNeedsMatchedPublicStatus")
}

func TestResearchSeedPublicXHandleOnly(t *testing.T) {
	b := Board{People: []Person{{ID: "id", Name: "@reader_b", XProfile: xReaderPeer}}}
	seed, err := b.personSeed("id")
	if err != nil || seed.Person != "reader_b" || seed.Profile != xReaderPeer || len(seed.Queries) > 0 {
		t.Fatalf("public handle = %+v (%v)", seed, err)
	}
}

func TestResearchRecentPersonRequiresCurrentLinkedContact(t *testing.T) {
	r := newTestAgent(t)
	b := &r.st.Real
	p := Person{ID: "peer", Profile: member, XProfile: xReaderPeer, Name: "Bailey"}
	c := Card{Network: "x", Profile: xReaderPeer, Name: p.Name, Kind: "comment"}
	b.Items = nil
	b.People = []Person{p}
	const persona = "Bailey built the Orbit query optimizer."
	const connection = "Bailey and Lee published the Orbit test suite together."
	report := researchItem{ID: p.ID, Kind: "person", Title: p.Name, Profile: p.Profile, At: r.clock.UnixMilli(), Status: "ready",
		Findings: []editor.Finding{
			{Kind: "persona", Text: persona, Sources: []int{1}},
			{Kind: "connection", Text: connection, Sources: []int{1}},
			{Kind: "connection", Text: "Uncited guess"},
			{Kind: "detail", Text: "Topic evidence", Sources: []int{1}},
		},
		Sources: []editor.ResearchSource{{Title: "Orbit", URL: "https://orbit.example/team", Excerpt: persona + " " + connection}},
	}
	b.Research.Items = []researchItem{report}
	if got := b.recentPerson(c, r.clock); !slices.Equal(got, []string{persona, connection}) {
		t.Fatalf("linked contact context = %q", got)
	}
	for name, change := range map[string]func(*Person, *researchItem){
		"muted":         func(p *Person, _ *researchItem) { p.Muted = true },
		"namesake":      func(p *Person, _ *researchItem) { p.XProfile = xBase + "different" },
		"split":         func(p *Person, _ *researchItem) { p.Profile = "" },
		"expired":       func(_ *Person, it *researchItem) { it.At = r.clock.Add(-8 * 24 * time.Hour).UnixMilli() },
		"future":        func(_ *Person, it *researchItem) { it.At = r.clock.Add(time.Hour).UnixMilli() },
		"changed name":  func(p *Person, _ *researchItem) { p.Name = "Different name" },
		"stale contact": func(_ *Person, it *researchItem) { it.ID = "removed" },
		"wrong kind":    func(_ *Person, it *researchItem) { it.Kind = "reply" },
		"unready":       func(_ *Person, it *researchItem) { it.Status = "failed" },
	} {
		b.People[0], b.Research.Items[0] = p, report
		change(&b.People[0], &b.Research.Items[0])
		if got := b.recentPerson(c, r.clock); len(got) != 0 {
			t.Errorf("%s reused background: %q", name, got)
		}
	}
}

func TestResearchXReplyKeepsProfessionalContextOutOfReview(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestResearchXReplyKeepsProfessionalContextOutOfReview")
}
