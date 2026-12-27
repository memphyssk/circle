package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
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
	skipLegacyContract(t)
	parent := Observation{ID: "p", Kind: "own", Profile: fixtureAccount, URL: fixturePost, Text: "GTA 6 release timing", Public: true}
	comment := Observation{ID: "c", Kind: "comment", Author: "Jamie Lee", Profile: member, URL: originalComment, Text: "How did the launch slip?"}
	c := Card{Kind: "reply", Account: fixtureAccount, EvidenceID: comment.ID, URL: comment.URL, Profile: comment.Profile, Name: comment.Author, Target: comment.Text,
		Title: "excluded prompt", Body: "excluded draft https://secret.example.com"}
	b := Board{Items: []Observation{parent, comment}}
	got, ok := b.replySeed(c)
	if !ok || got.Kind != "reply" || got.Profile != member || got.Person != comment.Author ||
		!strings.Contains(got.Context, comment.Text) || !strings.Contains(got.Context, parent.Text) || !strings.Contains(got.Topic, "GTA 6") ||
		strings.Contains(got.Context, "excluded") || len(got.Links) != 0 {
		t.Fatalf("reply seed = %+v %t", got, ok)
	}
	for _, change := range []func(*Observation){
		func(p *Observation) { p.Public = false }, func(p *Observation) { p.Profile = member },
		func(p *Observation) { p.Kind = "post" }, func(p *Observation) { p.URL = "" },
	} {
		b.Items[0] = parent
		change(&b.Items[0])
		if _, ok := b.replySeed(c); ok {
			t.Fatalf("accepted unverified root %+v", b.Items[0])
		}
	}
}

func TestResearchSeedReplyNeedsMatchedPublicStatus(t *testing.T) {
	skipLegacyContract(t)
	for _, network := range []string{"", "x"} {
		o := Observation{ID: "target", Kind: "post", Author: "Jamie", Profile: member, URL: fixturePost, Text: "GTA 6 release on consoles https://dev.example.com/article?utm_source=mail https://other.example.com/o?token=excluded", Public: true}
		owner := fixtureAccount
		if network == "x" {
			o.Profile, o.URL, o.Kind, owner = xReaderPeer, xReaderPost, "notification", xReaderSelf
		}
		c := Card{Network: network, Kind: "comment", Account: owner, EvidenceID: o.ID, URL: o.URL, Profile: o.Profile, Name: o.Author, Target: o.Text, Body: "excluded draft"}
		b := Board{Items: []Observation{o}}
		got, ok := b.replySeed(c)
		if !ok || got.Profile != o.Profile || got.Person != o.Author || !strings.Contains(got.Topic, "GTA 6") || strings.Contains(got.Context, "excluded") ||
			len(got.Links) != 1 || got.Links[0].URL != "https://dev.example.com/article" {
			t.Fatalf("public target = %+v (%t)", got, ok)
		}
		for _, change := range []func(*Observation){
			func(o *Observation) { o.ID = "stale" }, func(o *Observation) { o.Public = false }, func(o *Observation) { o.Kind = "message" },
			func(o *Observation) { o.Author = "namesake" }, func(o *Observation) { o.Text = "changed" }, func(o *Observation) { o.Profile = owner }, func(o *Observation) { o.URL = "different" },
		} {
			b.Items[0] = o
			change(&b.Items[0])
			if _, ok := b.replySeed(c); ok {
				t.Fatalf("accepted changed target %+v", b.Items[0])
			}
		}
		b.Items[0] = o
		updated := o
		updated.Public, updated.ID = false, "superseded"
		b.Items = append(b.Items, updated)
		if _, ok := b.replySeed(c); ok {
			t.Fatal("accepted superseded public target")
		}
		b.Items = b.Items[:1]
		b.People = []Person{{Profile: member, XProfile: xReaderPeer, Muted: true}}
		if _, ok := b.replySeed(c); ok {
			t.Fatal("accepted muted profile")
		}
	}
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
	skipLegacyContract(t)
	r, _ := postResearchSetup(t)
	r.st.Settings.XAccount = xReaderSelf
	ctx := context.Background()
	b := &r.st.Real
	o := readerPeerItem("post", r.clock)
	o.Text = "Orbit 2 release benchmarks look great, but are these caching the index?"
	b.Items, b.Cards = []Observation{o}, nil
	p := Person{ID: "peer", Name: o.Author, XProfile: o.Profile, Note: "PRIVATE_SENTINEL"}
	b.People = []Person{p}
	const prior = "Bailey wrote the first Orbit data loader."
	const joint = "Bailey and Lee coauthored a storage study."
	const detail = "The benchmark measured warm requests only."
	b.Research.Items = []researchItem{{Kind: "person", Profile: o.Profile, Title: p.Name, ID: p.ID, Key: "prior", At: r.clock.UnixMilli(), Status: "ready",
		Findings: []editor.Finding{{Kind: "persona", Text: prior, Sources: []int{1}}},
		Sources:  []editor.ResearchSource{{URL: "https://orbit.example/team", Title: "Orbit team", Excerpt: prior}}}}
	c := Card{Kind: "comment", Network: "x", Account: xReaderSelf, EvidenceID: o.ID, Profile: o.Profile, URL: o.URL, Name: o.Author, Target: o.Text}
	seed, ok := b.replySeed(c)
	if !ok {
		t.Fatal("no research for public X post")
	}
	it, err := r.deepPublicWith(ctx, r.st.Settings, seed, func(context.Context, Config, bool, editor.Investigation) (webReport, error) {
		return webReport{
			Sources:  []editor.ResearchSource{{URL: "https://orbit.example/results", Title: "Orbit results", Excerpt: detail + " " + joint}},
			Findings: []editor.Finding{{Kind: "detail", Text: detail, Sources: []int{1}}, {Kind: "connection", Text: joint, Sources: []int{1}}},
		}, nil
	})
	if err != nil || it.Key == "" {
		t.Fatalf("cache setup %q %v", it.Key, err)
	}
	const body = "Try a cold cache. That first index read is doing all the work."
	prev := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prev })
	calls := 0
	http.DefaultTransport = overnightHTTP(func(req *http.Request) (*http.Response, error) {
		calls++
		defer req.Body.Close()
		var packet struct{ Input string }
		var brief editor.Brief
		if req.URL.String() != "https://api.openai.com/v1/responses" || json.NewDecoder(req.Body).Decode(&packet) != nil || json.Unmarshal([]byte(packet.Input), &brief) != nil {
			return nil, errors.New("unexpected network call")
		}
		if brief.Kind != "comment" || brief.Network != "x" || !slices.Equal(brief.Evidence, []string{"detail · " + detail}) || !slices.Contains(brief.Background, prior) || !slices.Contains(brief.Background, joint) || strings.Contains(packet.Input, "PRIVATE_SENTINEL") || strings.Contains(packet.Input, it.Key) {
			t.Errorf("unexpected research sent to writer %+v", brief)
		}
		d := editor.Local(brief)
		d.Body = body
		data, _ := json.Marshal(d)
		out, _ := json.Marshal(Object{"status": "completed", "output": []Object{{"type": "message", "content": []Object{{"type": "output_text", "text": string(data)}}}}})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(out)))}, nil
	})
	if err := r.write(ctx, "suggest", Params{Network: "x", ID: o.ID}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(r.frames) != 0 || len(r.st.Real.Cards) != 1 {
		t.Fatal("expected one writer call and a single unsubmitted proposal")
	}
	got := r.st.Real.Cards[0]
	raw, _ := json.Marshal(got)
	if got.Status != "review" || got.ResearchKey != it.Key || got.Body != body || !slices.Equal(got.Findings, []string{"detail · " + detail}) || strings.Contains(string(raw), prior) || strings.Contains(string(raw), joint) || strings.Contains(string(raw), "PRIVATE_SENTINEL") {
		t.Fatalf("review mixed personal and topic findings: %s", raw)
	}
}
