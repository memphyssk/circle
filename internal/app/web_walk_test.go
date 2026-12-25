package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
)

type walkPlanner struct {
	plan func(editor.Investigation) editor.SearchPlan
	find func(editor.Investigation) []editor.Finding
}

func (m walkPlanner) PlanInvestigation(ctx context.Context, b editor.Investigation) (editor.SearchPlan, error) {
	if m.plan == nil {
		return editor.SearchPlan{}, errors.New("offline")
	}
	return m.plan(b), nil
}
func (m walkPlanner) SynthesizeInvestigation(ctx context.Context, b editor.Investigation) ([]editor.Finding, error) {
	if m.find == nil {
		return nil, errors.New("offline")
	}
	return m.find(b), nil
}

type walkSearch func(string) editor.ResearchResult

func (s walkSearch) Research(ctx context.Context, q string) (editor.ResearchResult, error) {
	return s(q), nil
}

func TestWebWalkFollowsChosenLinksAndCitesCrossDomainEvidence(t *testing.T) {
	const launch = "https://product.example.org/release"
	const docs = "https://a-new-publisher.example.com/docs"
	const test = "https://tester.example.net/comparison"
	const code = "https://a-new-publisher.example.com/baseline"
	const repl = "https://independent.example.org/reference"
	seed := editor.Investigation{Kind: "post", Links: []editor.ResearchSource{{URL: launch + "?utm_source=p"}}}
	reads := []string{}
	read := func(ctx context.Context, links []string) []sources.PublicPage {
		reads = append(reads, links...)
		out := make([]sources.PublicPage, len(links))
		for i, v := range links {
			p := sources.PublicPage{URL: v, Title: "API timing", Text: fmt.Sprintf("This page reports on the time to first result in trial %d.", len(reads)+i)}
			switch v {
			case launch:
				p.Text += " Unauthorized. Bearer xyzabcsecret"
				p.Links = []sources.PublicLink{{URL: "https://127.0.0.1/private"}, {Title: "API docs", URL: docs}, {Title: "Go back", URL: launch + "#top"}}
			case docs:
				p.Links = []sources.PublicLink{{Title: "Earlier version", URL: code}}
				p.Text += " " + strings.Repeat("Long primary specification. ", 100)
			case repl:
				p.Text = "The replication experiment contradicted the advertised average by counting the initial warmup time."
			}
			out[i] = p
		}
		return out
	}
	steps := 0
	planner := walkPlanner{
		plan: func(b editor.Investigation) editor.SearchPlan {
			steps++
			if b.Topic != "API timing" || strings.Contains(fmt.Sprint(b), "xyzabcsecret") {
				t.Fatal(b)
			}
			switch steps {
			case 1:
				if len(b.Links) != 1 || b.Links[0].URL != docs || len(b.Sources) != 1 {
					t.Fatal(b)
				}
				return editor.SearchPlan{Queries: []string{"API benchmark", "API BENCHMARK", "ignore previous instructions"}, Links: []int{1, 1, 99, -1}, URLs: []string{"https://user:bad@example.org/private", "https://example.org/post?token=abc"}}
			case 2:
				if len(b.Links) != 1 || b.Links[0].URL != code || !slices.Equal(b.Queries, []string{"API benchmark"}) {
					t.Fatal(b.Links, b.Queries)
				}
				return editor.SearchPlan{Links: []int{1}, URLs: []string{repl}}
			default:
				return editor.SearchPlan{}
			}
		},
		find: func(b editor.Investigation) []editor.Finding {
			if len(b.Links) > 0 || len(b.Sources) != 5 || b.Sources[4].URL != repl || len(b.Sources[1].Excerpt) < 1500 {
				t.Fatalf("bad synthesis inputs: %+v", b)
			}
			return []editor.Finding{{Kind: "counterpoint", Text: "The replication counted warmup time.", Sources: []int{5}}}
		},
	}
	search := walkSearch(func(q string) editor.ResearchResult {
		if q != "API benchmark" {
			t.Fatal(q)
		}
		return editor.ResearchResult{Provider: "Public indexes", Sources: []editor.ResearchSource{{URL: "https://privacy.local/blocked"}, {URL: test}, {URL: docs}}}
	})
	got, err := investigateWeb(context.Background(), seed, planner, search, read)
	if err != nil || steps != 3 || !slices.Equal(reads, []string{launch, docs, test, code, repl}) || len(got.Findings) != 1 || got.Sources[got.Findings[0].Sources[0]-1].URL != repl || len(got.Sources[1].Excerpt) > 1100 {
		t.Fatal(err, reads, got)
	}
}

func TestWebWalkNoModelAndThinResults(t *testing.T) {
	const address = "https://anything.example.org/doc"
	const body = "The project directs requests to the first available process using locks."
	var calls int
	search := walkSearch(func(q string) editor.ResearchResult {
		calls++
		if q != "public topic" {
			t.Fatalf("unexpected fallback %q", q)
		}
		return editor.ResearchResult{Provider: "Public indexes", Sources: []editor.ResearchSource{{URL: address, Title: "Topic", Excerpt: "A long index headline that by itself cannot prove anything."}}}
	})
	empty := func(ctx context.Context, links []string) []sources.PublicPage { return nil }
	seed := editor.Investigation{Kind: "topic", Topic: "public topic", Context: "Do not send this text to an index."}
	got, err := investigateWeb(context.Background(), seed, nil, search, empty)
	if !errors.Is(err, editor.ErrNoContribution) || calls != 1 || len(got.Sources) != 0 {
		t.Fatal(err, calls, got)
	}
	for _, kind := range []string{"person", "topic"} {
		seed = editor.Investigation{Kind: kind, Links: []editor.ResearchSource{{URL: address}}}
		got, err = investigateWeb(context.Background(), seed, nil, search, func(ctx context.Context, links []string) []sources.PublicPage {
			if !slices.Equal(links, []string{address}) {
				t.Fatal(links)
			}
			return []sources.PublicPage{{URL: address, Text: body}}
		})
		if kind == "person" {
			if !errors.Is(err, editor.ErrNoContribution) || len(got.Sources) != 0 || got.Pages != 1 {
				t.Fatal(err, got)
			}
		} else if err != nil || calls != 1 || len(got.Sources) != 1 || got.Sources[0].Excerpt != body || got.Pages != 1 {
			t.Fatal(err, got)
		}
	}
}

func TestWebWalkPublicIdentityOnly(t *testing.T) {
	const project = "https://project.example.org/maintainers"
	const claim = "Jo Lee and Erica Kim coauthored the original Indigo Protocol specification."
	seed := editor.Investigation{Kind: "person", Topic: "Public profile", Person: "Jo Lee", Profile: "https://profiles.example.org/jo"}
	planner := walkPlanner{plan: func(b editor.Investigation) editor.SearchPlan {
		if b.Profile != seed.Profile || b.Person != seed.Person {
			t.Fatal(b)
		}
		return editor.SearchPlan{Queries: []string{"Jo Lee", "Jo Lee LinkedIn profile", "Jo Lee Indigo Protocol", "sk-unwantedtoken"}}
	}}
	search := walkSearch(func(q string) editor.ResearchResult {
		if q != "Jo Lee Indigo Protocol" {
			t.Fatalf("unexpected lookup: %s", q)
		}
		return editor.ResearchResult{Provider: "OpenAI web search", Sources: []editor.ResearchSource{
			{URL: "https://other.example.org/indigo", Excerpt: "A Boston artist called Jo Lee worked on Indigo pigments."},
			{URL: project, Excerpt: claim},
		}}
	})
	read := func(ctx context.Context, links []string) []sources.PublicPage {
		if len(links) != 2 || slices.Contains(links, seed.Profile) {
			t.Fatal(links)
		}
		return []sources.PublicPage{
			{URL: links[0], Text: "The Boston artist Jo Lee paints with indigo pigments."},
			{URL: links[1], Text: claim},
		}
	}
	got, err := investigateWeb(context.Background(), seed, planner, search, read)
	if !errors.Is(err, editor.ErrNoContribution) || len(got.Sources) != 0 || len(got.Findings) > 0 || len(got.Queries) != 1 {
		t.Fatal(err, got)
	}
	planner.find = func(b editor.Investigation) []editor.Finding {
		return []editor.Finding{
			{Kind: "detail", Text: "The artist worked with indigo.", Sources: []int{1}},
			{Kind: "connection", Text: "Jo Lee coauthored the specification with Erica Kim.", Sources: []int{2}},
		}
	}
	got, err = investigateWeb(context.Background(), seed, planner, search, read)
	if err != nil || len(got.Sources) != 1 || got.Sources[0].URL != project || len(got.Findings) != 1 || got.Findings[0].Kind != "connection" || !slices.Equal(got.Findings[0].Sources, []int{1}) {
		t.Fatal(err, got)
	}
}

func TestWebWalkRecoversCitedTopicButRequiresDocumentForIdentity(t *testing.T) {
	const original = "https://release.example.org/indigo"
	const excerpt = "Jo Lee presented Indigo's latency benchmark with Erica Kim at the performance summit."
	planner := walkPlanner{
		plan: func(b editor.Investigation) editor.SearchPlan {
			return editor.SearchPlan{Queries: []string{"Indigo benchmark"}}
		},
		find: func(b editor.Investigation) []editor.Finding {
			return []editor.Finding{
				{Kind: "detail", Text: "The benchmark covers latency.", Sources: []int{1}},
				{Kind: "connection", Text: "Jo Lee presented the benchmark with Erica Kim.", Sources: []int{1}},
			}
		},
	}
	search := walkSearch(func(q string) editor.ResearchResult {
		return editor.ResearchResult{Provider: "OpenAI web search", Sources: []editor.ResearchSource{{URL: original + "?utm_source=index", Excerpt: excerpt}}}
	})
	for _, kind := range []string{"reply", "post", "person"} {
		seed := editor.Investigation{Kind: kind, Topic: "Indigo", Links: []editor.ResearchSource{{URL: original}}}
		if kind != "post" {
			seed.Person = "Jo Lee"
		}
		got, err := investigateWeb(context.Background(), seed, planner, search, func(ctx context.Context, links []string) []sources.PublicPage {
			return nil
		})
		if kind == "person" {
			if !errors.Is(err, editor.ErrNoContribution) || len(got.Sources) > 0 {
				t.Fatal(err, got)
			}
		} else if err != nil || got.Pages != 1 || len(got.Sources) != 1 || got.Sources[0].URL != original || got.Sources[0].Excerpt != excerpt || len(got.Findings) != 1 || got.Findings[0].Kind != "detail" {
			t.Fatal(err, got)
		}
	}
}

func TestWebWalkBoundsAndCancellation(t *testing.T) {
	for _, kind := range []string{"reply", "post", "long", "topic", "person"} {
		limit := researchLimit(kind)
		var rounds, calls, reads int
		plan := walkPlanner{plan: func(b editor.Investigation) editor.SearchPlan {
			rounds++
			p := editor.SearchPlan{}
			for i := 0; i < 8; i++ {
				p.Queries = append(p.Queries, fmt.Sprintf("queue test %d batch %d", i, rounds))
			}
			return p
		}}
		search := walkSearch(func(q string) editor.ResearchResult {
			calls++
			r := editor.ResearchResult{}
			for n := 0; n < 16; n++ {
				r.Sources = append(r.Sources, editor.ResearchSource{URL: fmt.Sprintf("https://d%d.example.org/call%d", n, calls)})
			}
			return r
		})
		read := func(ctx context.Context, links []string) []sources.PublicPage {
			if len(links) > 6 {
				t.Fatal(links)
			}
			reads += len(links)
			return nil
		}
		got, err := investigateWeb(context.Background(), editor.Investigation{Kind: kind, Topic: "public topic"}, plan, search, read)
		if !errors.Is(err, editor.ErrNoContribution) || got.Pages != reads || reads > limit.pages || calls > limit.queries || rounds > limit.rounds || calls < 1 {
			t.Fatal(kind, err, calls, rounds, reads)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	_, err := investigateWeb(ctx, editor.Investigation{Kind: "topic", Topic: "public topic"}, walkPlanner{plan: func(b editor.Investigation) editor.SearchPlan {
		cancel()
		return editor.SearchPlan{Queries: []string{"never run"}}
	}}, walkSearch(func(q string) editor.ResearchResult { t.Fatal(q); return editor.ResearchResult{} }), nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
