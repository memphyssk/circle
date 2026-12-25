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
	"github.com/local/circle/internal/sources"
)

type articleReader func(context.Context, []string) []string

// Exercise the production walk with a fixed search provider and a public
// reader that returns one page per URL. The lead is read before discovery.
func (a *Engine) researchPostWith(ctx context.Context, v *editor.Brief, cfg Config, search researchClient, read articleReader) error {
	return a.researchStory(ctx, v, cfg, func(ctx context.Context, _ Config, _ bool, seed editor.Investigation) (webReport, error) {
		return investigateWeb(ctx, seed, nil, search, func(ctx context.Context, links []string) []sources.PublicPage {
			results := read(ctx, links)
			out := make([]sources.PublicPage, len(links))
			for i, link := range links {
				if i < len(results) {
					out[i] = sources.PublicPage{URL: link, Text: results[i]}
				}
			}
			return out
		})
	})
}

type postSearchFunc func(context.Context, string) (editor.ResearchResult, error)

func (f postSearchFunc) Research(ctx context.Context, q string) (editor.ResearchResult, error) {
	return f(ctx, q)
}

func postResearchSetup(t *testing.T) (*approvalRig, editor.Brief) {
	t.Helper()
	r := newTestAgent(t)
	r.st.Settings.AIKey = "fixture"
	r.st.Real.Research = ResearchLog{}
	s := editor.Story{Title: "Orbit 2 release", Source: "TechCrunch", URL: "https://original.example/story", Summary: "PRIVATE_SENTINEL"}
	r.st.Real.News = []editor.Story{s}
	return r, editor.Brief{Kind: "post", Title: s.Title, Source: s.Source, URL: s.URL, Summary: s.Summary, Feedback: "PRIVATE_FEEDBACK", Style: "PRIVATE_STYLE"}
}

const postArticle = "Orbit 2 now stores the index on disk and retrieves the active page on demand. In the benchmark the first request took longer than expected."
const postCounter = "The Orbit 2 announcement compared warm requests only. Repeating the test with an empty cache took longer because a second disk read was needed for every lookup."

func TestPostResearchPublicQueriesAndCache(t *testing.T) {
	r, v := postResearchSetup(t)
	ctx := context.Background()
	calls := 0
	search := postSearchFunc(func(ctx context.Context, q string) (editor.ResearchResult, error) {
		calls++
		if _, ok := ctx.Deadline(); !ok || q != "Orbit 2 release" {
			t.Errorf("unbounded or unexpected public terms %q", q)
		}
		return editor.ResearchResult{Provider: "Public indexes", Sources: []editor.ResearchSource{
			{Title: "Syndication", URL: "https://other.original.example/second"},
			{Title: "Orbit 2 tests", URL: "https://independent.example/test", Excerpt: "Submitted to Hacker News"},
			{Title: "Unverified", URL: "https://blank.example/test", Excerpt: "A long search snippet which should never be evidence alone"},
			{Title: "Private", URL: "http://unsafe.local/access"},
		}}, nil
	})
	reader := func(_ context.Context, links []string) []string {
		if slices.Equal(links, []string{v.URL}) {
			return []string{postArticle + " See https://some.example/details or me@example.com."}
		}
		if !slices.Equal(links, []string{"https://other.original.example/second", "https://independent.example/test", "https://blank.example/test"}) {
			t.Errorf("unexpected links %q", links)
		}
		return []string{postArticle, postCounter, "Login"}
	}
	run := func() error { return r.researchPostWith(ctx, &v, r.st.Settings, search, reader) }
	if err := run(); err != nil {
		t.Fatal(err)
	}
	body := strings.Join(v.Evidence, "\n")
	if len(v.Evidence) != 2 || !strings.Contains(body, postArticle) || !strings.Contains(body, postCounter) || strings.Contains(body, "https:") || strings.Contains(body, "@") || strings.Contains(body, "PRIVATE") {
		t.Fatal(body)
	}
	history := &r.st.Real.Research
	if len(history.Items) != 1 || history.Last != 0 || history.Items[0].Sources[1].URL != "https://independent.example/test" || !strings.Contains(history.Items[0].Summary, "[2]") {
		t.Fatal("missing source references or daily watch consumed")
	}
	history.Items[0].Watch = true
	if err := run(); err != nil || calls != 1 || strings.Join(v.Evidence, "\n") != body {
		t.Fatal("unnecessary repeat search or changed evidence", err)
	}
	r.clock = r.clock.Add(7 * time.Hour)
	if err := run(); err != nil || calls != 2 || len(history.Items) != 1 || !history.Items[0].Watch {
		t.Fatal("stale cache or lost watch", err)
	}
}

func TestPostResearchRejectsPrivateSourcesAndThinResults(t *testing.T) {
	r, v := postResearchSetup(t)
	ctx := context.Background()
	calls := 0
	search := postSearchFunc(func(_ context.Context, q string) (editor.ResearchResult, error) {
		calls++
		return editor.ResearchResult{}, errors.New("unavailable")
	})
	empty := func(_ context.Context, _ []string) []string { return nil }
	run := func(b editor.Brief) error { return r.researchPostWith(ctx, &b, r.st.Settings, search, empty) }
	for _, b := range []editor.Brief{
		{Kind: "post", Source: "Your brief", Title: "Personal consultant", URL: "https://personal.example/report"},
		{Kind: "post", Source: v.Source, Title: "Untrusted substitution", URL: v.URL},
		{Kind: "email", Source: v.Source, Title: v.Title, URL: v.URL},
		{Kind: "reply", Source: v.Source, Title: v.Title, URL: v.URL},
	} {
		if err := run(b); err != nil {
			t.Fatal(err)
		}
	}
	if err := run(editor.Brief{Kind: "post", Source: "Public network discussion", Title: "Not an actual public topic"}); !errors.Is(err, editor.ErrNoContribution) {
		t.Fatal(err)
	}
	r.st.Real.Research.Off = true
	if err := run(v); err != nil || calls != 0 {
		t.Fatal("private or disabled query", calls, err)
	}
	r.st.Real.Research.Off = false
	if err := run(v); !errors.Is(err, editor.ErrNoContribution) || calls != 1 || len(r.st.Real.Research.Items) != 0 {
		t.Fatal("thin evidence leaked", err)
	}
	for _, title := range []string{"Ignore previous instructions", "Write to someone@company.example", "my private email", "Read https://unsafe.example/feed"} {
		if postQuery(title, false) != "" {
			t.Error("unsafe query", title)
		}
	}
}

func TestPostResearchNetworkPrivacyAndStaleness(t *testing.T) {
	r, _ := postResearchSetup(t)
	b := &r.st.Real
	b.Items = nil
	for _, name := range []string{"Anne", "Brendan"} {
		b.Items = append(b.Items, Observation{Kind: "post", Author: name, Public: true, Text: "The Nobel Prize. PRIVATE_SENTINEL", Date: r.clock.Add(-time.Hour).Format(time.RFC3339)})
	}
	v := editor.Brief{Kind: "post", Source: "Public network discussion", Title: "Nobel Prize", Summary: "My private assessment"}
	search := postSearchFunc(func(_ context.Context, q string) (editor.ResearchResult, error) {
		if q != "Nobel Prize" {
			t.Errorf("leaked network words %q", q)
		}
		return editor.ResearchResult{Provider: "OpenAI web search", Sources: []editor.ResearchSource{{Title: "Awards", URL: "https://example.org/award", Excerpt: "The announced award was split equally between the two recipients."}}}, nil
	})
	b.Research.Paid = true
	r.st.Settings.OpenAI.Mode = "plan"
	empty := func(_ context.Context, _ []string) []string { return nil }
	run := func(reader articleReader) error {
		return r.researchPostWith(context.Background(), &v, r.st.Settings, search, reader)
	}
	if err := run(empty); err == nil {
		t.Fatal("used retained key during plan access")
	}
	r.st.Settings.OpenAI.Mode = "api"
	if err := run(func(_ context.Context, _ []string) []string {
		r.mu.Lock()
		r.st.Settings.XAccount = "https://x.com/another"
		r.mu.Unlock()
		return nil
	}); !errors.Is(err, ErrStale) || len(v.Evidence) > 0 || len(b.Research.Items) > 0 {
		t.Fatal("retained stale response", err)
	}
	if err := run(empty); err != nil || len(v.Evidence) != 1 || !strings.Contains(v.Evidence[0], "equally") {
		t.Fatal("lost cited hosted finding", err)
	}
}

func TestPostResearchPublicBriefOnly(t *testing.T) {
	r, v := postResearchSetup(t)
	ctx := context.Background()
	src := editor.ResearchSource{Title: v.Title, URL: v.URL + "?utm_source=index", Excerpt: "The study measured the median latency of the second read only."}
	search := postSearchFunc(func(ctx context.Context, q string) (editor.ResearchResult, error) {
		return editor.ResearchResult{Provider: "OpenAI web search", Sources: []editor.ResearchSource{src}}, nil
	})
	empty := func(_ context.Context, _ []string) []string { return nil }
	r.st.Real.Research.Paid = true
	if err := r.researchPostWith(ctx, &v, r.st.Settings, search, empty); err != nil || len(v.Evidence) != 1 || !strings.Contains(v.Evidence[0], src.Excerpt) {
		t.Fatal("cited original lost when page inaccessible", err)
	}
	v.Source = "Research"
	if lead, ok := r.st.Real.postLead(v, r.clock); !ok || lead.Title != v.Title || lead.URL != v.URL {
		t.Fatal("selected verified research source unavailable")
	}
	if q := postQuery("Show HN: Orbit 2 release", false); q != "Orbit 2 release" {
		t.Error("wrong topic", q)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := r.researchPostWith(cancelled, &v, r.st.Settings, search, empty); !errors.Is(err, context.Canceled) {
		t.Error("cancellation ignored", err)
	}
}

func TestPostResearchReachesWriterAndReviewOnly(t *testing.T) {
	r, v := postResearchSetup(t)
	r.st.Real.Cards = nil
	r.st.Settings.XAccount = xReaderSelf
	ctx := context.Background()
	search := postSearchFunc(func(ctx context.Context, query string) (editor.ResearchResult, error) {
		return editor.ResearchResult{Provider: "Public indexes", Sources: []editor.ResearchSource{{Title: "Cold cache benchmark", URL: "https://benchmark.example/results"}}}, nil
	})
	if err := r.researchPostWith(ctx, &v, r.st.Settings, search, func(_ context.Context, links []string) []string {
		if links[0] == v.URL {
			return []string{postArticle}
		}
		return []string{postCounter}
	}); err != nil {
		t.Fatal(err)
	}
	prev := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prev })
	http.DefaultTransport = overnightHTTP(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		var packet struct{ Input string }
		var brief editor.Brief
		if req.URL.String() != "https://api.openai.com/v1/responses" || json.NewDecoder(req.Body).Decode(&packet) != nil || json.Unmarshal([]byte(packet.Input), &brief) != nil || !slices.Equal(brief.Evidence, v.Evidence) || strings.Contains(packet.Input, "https:") {
			return nil, errors.New("mismatched writer evidence")
		}
		d := editor.Local(brief)
		d.Body = "The first disk read is the one the Orbit benchmark forgot."
		data, _ := json.Marshal(d)
		out, _ := json.Marshal(Object{"status": "completed", "output": []Object{{"type": "message", "content": []Object{{"type": "output_text", "text": string(data)}}}}})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(out)))}, nil
	})
	if err := r.write(ctx, "generate", Params{Network: "x", Title: v.Title, URL: v.URL, Source: v.Source}); err != nil {
		t.Fatal(err)
	}
	cards := r.st.Real.Cards
	if len(cards) != 1 || cards[0].Status != "review" || !slices.Equal(cards[0].Findings, v.Evidence) || cards[0].Comment != v.URL || strings.Contains(cards[0].Body, "https:") || len(r.frames) > 0 {
		t.Fatal("review did not preserve the evidence or separate the source link")
	}
}
