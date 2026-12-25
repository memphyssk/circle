package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/local/circle/internal/editor"
)

func TestResearchPublicPageAndManualTopic(t *testing.T) {
	r, v := postResearchSetup(t)
	ctx := context.Background()
	for _, url := range []string{"file:///notes", "http://example.org", "https://127.0.0.1/foo", "https://intranet.local/team", "https://papers.example/abstract?access_token=abc"} {
		if _, err := researchRequest(researchParams{URL: url}); err == nil {
			t.Fatal("accepted", url)
		}
	}
	const start = "https://new-lab.example/papers/design"
	item, err := researchRequest(researchParams{URL: start + "?utm_source=letter#figure"})
	if err != nil || item.Query != "" || item.Title != "new-lab.example" || item.URL != start {
		t.Fatal(item, err)
	}
	second, err := researchRequest(researchParams{URL: start, Query: "Orbit 2 release"})
	if err != nil || second.Key == item.Key {
		t.Fatal("lost question")
	}
	count := 0
	walk := func(_ context.Context, _ Config, paid bool, seed editor.Investigation) (webReport, error) {
		count++
		payload, _ := json.Marshal(seed)
		if paid || len(seed.Links) != 1 || seed.Links[0].URL != start || strings.Contains(string(payload), "PRIVATE") {
			t.Fatalf("mixed public and private context %s", payload)
		}
		return webReport{Pages: 2, Queries: []string{"Orbit performance tests"}, Sources: []editor.ResearchSource{{Title: "Results", URL: "https://unrelated-research.example/bench", Excerpt: postArticle}}, Findings: []editor.Finding{{Kind: "counterpoint", Text: "The benchmark used warm requests only.", Sources: []int{1}}}}, nil
	}
	r.st.Real.Research.Off = true
	if err := r.lookupWith(ctx, item, false, nil, walk); err != nil {
		t.Fatal(err)
	}
	saved := r.st.Real.researchItem(item.Key)
	if saved == nil || saved.Status != "ready" || saved.Pages != 2 || len(saved.Queries) != 1 || len(saved.Findings) != 1 || !strings.Contains(saved.Summary, "[1]") {
		t.Fatalf("%+v", saved)
	}
	r.reject(t, "researchWatch", Params{Live: true, ID: item.Key})
	v.Source, v.URL, v.PublicTopic = "Your brief", start, true
	if err := r.researchStory(ctx, &v, r.st.Settings, walk); err != nil || count != 1 {
		t.Fatal("automatic lookup when disabled", err)
	}
	r.st.Real.Research.Off = false
	if err := r.researchStory(ctx, &v, r.st.Settings, walk); err != nil || count != 2 || len(v.Evidence) != 1 || v.ResearchKey == "" {
		t.Fatal("no topical research", err)
	}
	if strings.Contains(v.Evidence[0], "https") || strings.Contains(v.Evidence[0], "[1]") {
		t.Fatal("leaked citation into text")
	}
}

func TestResearchPersonRoundTrip(t *testing.T) {
	r, _ := postResearchSetup(t)
	ctx := context.Background()
	b := &r.st.Real
	b.Items = nil
	b.People = []Person{{ID: "contact", Name: "Jamie Lee", Profile: member, Note: "PRIVATE_NOTES"}}
	for _, p := range []researchParams{{Area: "person", ID: "bad"}, {Area: "person", ID: "contact", Title: "Other"}, {Area: "person", ID: "contact", URL: "https://unrelated.example"}, {Area: "person", ID: "contact", Query: "unrelated"}} {
		if _, err := b.researchSubject(p); !errors.Is(err, ErrStale) {
			t.Fatal("spoofed subject", p)
		}
	}
	it, err := b.researchSubject(researchParams{Area: "person", ID: "contact"})
	if err != nil {
		t.Fatal(err)
	}
	const work = "Jamie Lee and Sam Taylor coauthored the Orbit indexing study."
	check := func(change func()) error {
		return r.lookupWith(ctx, it, false, nil, func(_ context.Context, _ Config, paid bool, seed editor.Investigation) (webReport, error) {
			if seed.Kind != "person" || seed.Person != "Jamie Lee" || seed.Profile != member || strings.Contains(seed.Context, "PRIVATE") || paid {
				t.Fatal(seed)
			}
			if change != nil {
				r.mu.Lock()
				change()
				r.mu.Unlock()
			}
			return webReport{Sources: []editor.ResearchSource{{Title: "Study", URL: "https://publication.example/authors", Excerpt: work}}, Findings: []editor.Finding{{Kind: "connection", Text: work, Sources: []int{1}}}}, nil
		})
	}
	if err := check(func() { b.People[0].Muted = true }); !errors.Is(err, ErrStale) || len(b.Research.Items) > 0 {
		t.Fatal("stale profile used", err)
	}
	b.People[0].Muted = false
	if err := check(nil); err != nil {
		t.Fatal(err)
	}
	saved := b.researchItem(it.Key)
	if saved == nil || saved.Profile != member || len(saved.personContext()) != 1 || len(saved.writingEvidence()) > 0 {
		t.Fatalf("person history %+v", saved)
	}
	if s, _ := b.postLead(editor.Brief{Source: "Research", Title: "Study", URL: saved.Sources[0].URL}, r.clock); s.URL != "" {
		t.Fatal("professional sources used as leads")
	}
	r.reject(t, "researchWatch", Params{Live: true, ID: it.Key})
	if len(r.frames) > 0 || b.Research.Last != 0 {
		t.Fatal("manual research affected scheduling")
	}
}

func TestResearchInvalidReferenceNeverSaved(t *testing.T) {
	r, _ := postResearchSetup(t)
	_, err := r.deepPublicWith(context.Background(), r.st.Settings, editor.Investigation{Kind: "post", Topic: "Orbit"}, func(context.Context, Config, bool, editor.Investigation) (webReport, error) {
		return webReport{Sources: []editor.ResearchSource{{Title: "Study", URL: "https://publication.example/orbit", Excerpt: postArticle}}, Findings: []editor.Finding{{Kind: "detail", Text: "Unverified", Sources: []int{2}}}}, nil
	})
	if !errors.Is(err, editor.ErrNoContribution) || len(r.st.Real.Research.Items) != 0 {
		t.Fatal("invalid source persisted", err)
	}
}
