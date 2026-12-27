package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

type editorialFunc func(editor.EditorialInput) ([]editor.EditorialPick, error)

func (f editorialFunc) SelectStories(ctx context.Context, v editor.EditorialInput) ([]editor.EditorialPick, error) {
	return f(v)
}

func executiveFixture(t *testing.T) *approvalRig {
	r := planningRig(t)
	r.st.Settings.AIKey = "fixture"
	r.st.Settings.XAccount = "https://x.com/fixture"
	r.st.Settings.XPosts = 1
	r.st.Real.News = []editor.Story{
		{Title: "Cloud storage costs have doubled", URL: "https://example.org/cloud", Published: r.clock.Add(-time.Hour)},
		{Title: "Hardware prices stay flat", URL: "https://example.org/chips", Published: r.clock.Add(-2 * time.Hour)},
		{Title: "Old headline", URL: "https://example.org/old", Published: r.clock.Add(-50 * time.Hour)},
	}
	r.st.Real.Strategy.Posts = map[string]strategyPost{
		"prior":  {Public: true, Body: "An earlier public point", Published: r.clock.Add(-time.Hour).UnixMilli()},
		"hidden": {Body: "Hidden", Published: r.clock.Add(-time.Hour).UnixMilli()},
	}
	return r
}
func TestDailyExecutiveGrounding(t *testing.T) {
	r := executiveFixture(t)
	c := r.st.Settings
	r.st.Real.Cards = []Card{{Day: day(r.clock), Kind: "email", Title: "Private subject", Body: "Private note"}}
	var got []Params
	pick := editorialFunc(func(v editor.EditorialInput) ([]editor.EditorialPick, error) {
		if len(v.Stories) != 2 || v.Budget != 2 || len(v.Slots) != 2 || len(v.Recent) != 1 || !strings.Contains(v.Recent[0], "An earlier public point") {
			t.Fatalf("%+v", v)
		}
		var cloud, chips int
		for _, s := range v.Stories {
			if strings.Contains(s.Title, "Hardware") {
				chips = s.ID
			} else if strings.Contains(s.Title, "Cloud") {
				cloud = s.ID
			}
		}
		return []editor.EditorialPick{{ID: chips, Platform: "x", Angle: "Compare the price with the resale value."}, {ID: cloud, Platform: "linkedin", Angle: "Test the economics of deleting data."}}, nil
	})
	write := func(ctx context.Context, method string, p Params) error {
		if method != "generate" || r.checkEditorialDraft(ctx, p) != nil {
			t.Fatal(method, p)
		}
		got = append(got, p)
		return nil
	}
	err := r.executiveDrafts(context.Background(), r.clock, c, dailyDestinations(c, false, true, true), pick, write)
	if err != nil || len(got) != 2 || got[0].Network != "x" || got[0].URL != "https://example.org/chips" || !strings.Contains(got[0].Feedback, "resale value") ||
		got[1].Network != "" || got[1].URL != "https://example.org/cloud" || !strings.Contains(got[1].Feedback, "deleting data") {
		t.Fatal(err, got)
	}
	if len(r.st.Real.Cards) != 1 {
		t.Fatal("planner directly issued a card")
	}
}

func TestDailyExecutiveRechecks(t *testing.T) {
	skipLegacyContract(t)
	for _, kind := range []string{"budget", "no response", "account", "preference", "quota", "pause", "decline", "day", "invalid", "slots"} {
		t.Run(kind, func(t *testing.T) {
			r := executiveFixture(t)
			cfg := r.st.Settings
			jobs := dailyDestinations(cfg, true, false, true)
			if len(jobs) != 1 || jobs[0].network != "x" {
				t.Fatal("catch-up destinations", jobs)
			}
			if kind == "slots" {
				r.st.Real.Cards = []Card{{Day: day(r.clock), Network: "x", Kind: "post", Status: "denied"}}
			}
			pick := editorialFunc(func(v editor.EditorialInput) ([]editor.EditorialPick, error) {
				if len(v.Slots) != 1 || v.Slots[0].Platform != "x" || v.Budget != 1 {
					t.Fatal(v.Slots, v.Budget)
				}
				switch kind {
				case "slots":
					t.Fatal("unexpected planner call")
				case "budget":
					r.st.Real.Review.Minutes = 1
					for i := 0; i < 4; i++ {
						r.st.Real.Cards = append(r.st.Real.Cards, Card{Day: day(r.clock), Kind: "email"})
					}
				case "day":
					r.clock = r.clock.Add(24 * time.Hour)
				case "quota":
					r.st.Settings.XPosts = 0
				case "account":
					r.st.Settings.XAccount = "https://x.com/changed"
				case "preference":
					r.st.Real.Interview.Rev++
				case "pause":
					r.st.Paused = true
				case "decline":
					return nil, nil
				case "no response":
					return nil, errors.New("offline")
				case "invalid":
					return []editor.EditorialPick{{ID: 1, Platform: "linkedin", Angle: "Unexpected channel."}}, nil
				}
				return []editor.EditorialPick{{ID: 1, Platform: "x", Angle: "Which costs are actually changing?"}}, nil
			})
			err := r.executiveDrafts(context.Background(), r.clock, cfg, jobs, pick, func(context.Context, string, Params) error { t.Fatal("unexpected fallback or stale draft"); return nil })
			if (err == nil) != (kind == "slots" || kind == "decline" || kind == "budget") {
				t.Fatal(kind, err)
			}
		})
	}
}

type editorialTransport func(*http.Request) (*http.Response, error)

func (h editorialTransport) RoundTrip(req *http.Request) (*http.Response, error) { return h(req) }

// Exercise the normal daily entry point, transport, selected writer and
// persistent review queue. All HTTP and all account state are fixtures.
func TestDailyExecutiveToReview(t *testing.T) {
	r := executiveFixture(t)
	r.st.Real.News = r.st.Real.News[:1]
	before := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = before })
	calls := 0
	http.DefaultTransport = editorialTransport(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		var body struct {
			Input string
			Text  struct{ Format struct{ Name string } }
		}
		if req.URL.String() != "https://api.openai.com/v1/responses" || json.NewDecoder(req.Body).Decode(&body) != nil {
			t.Fatal("unexpected network operation")
		}
		calls++
		var result string
		switch body.Text.Format.Name {
		case "daily_editorial_plan":
			if calls != 1 || !strings.Contains(body.Input, "Cloud storage") || strings.Contains(body.Input, "example.org") {
				t.Fatal("wrong planning input", body.Input)
			}
			result = `{"picks":[{"id":1,"platform":"x","angle":"Compare the cost of deleting data with the price of keeping it."}]}`
		case "editorial_draft":
			var brief editor.Brief
			if calls != 2 || json.Unmarshal([]byte(body.Input), &brief) != nil || brief.Network != "x" || !strings.Contains(brief.Feedback, "cost of deleting") || brief.URL != "" {
				t.Fatal("writer missed the executive choice", body.Input)
			}
			result = `{"body":"If deleting the data costs more than keeping it, which budget should pay for the delete key?","title":"Delete key","punchline":"Subscription required","imagePrompt":"A cartoon office keyboard with a coin slot on the delete key.","alt":"A keyboard with a tiny coin slot on the delete key.","reason":"The price increase puts forgotten data on the agenda."}`
		default:
			t.Fatal("unexpected route", body.Text.Format.Name)
		}
		envelope, _ := json.Marshal(Object{"status": "completed", "output": []Object{{"type": "message", "content": []Object{{"type": "output_text", "text": result}}}}})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(envelope)))}, nil
	})
	if err := r.prepareDailyPosts(context.Background(), r.clock, r.st.Settings, false, true, true); err != nil {
		t.Fatal(err)
	}
	var saved State
	if err := r.store.Load(&saved); err != nil || len(saved.Real.Cards) != 1 || calls != 2 {
		t.Fatal("wrong number of drafts or calls", err, calls)
	}
	c := saved.Real.Cards[0]
	if c.Status != "review" || c.Approved != 0 || c.Kind != "post" || c.Network != "x" || c.Account != r.st.Settings.XAccount || c.Comment != "https://example.org/cloud" || len(c.Image) == 0 || strings.Contains(c.Body, "https:") {
		t.Fatal("unexpected card", c.Status, c.Network, c.Comment)
	}
}

func TestDailyExecutivePublicNetworkTrends(t *testing.T) {
	r := executiveFixture(t)
	for _, author := range []string{"a", "b"} {
		o := aggregateFixture(r.clock, author, xBase+author, time.Hour).Observation
		o.Text = "I wonder if the GTA 6 release is slipping."
		r.st.Real.Items = append(r.st.Real.Items, o)
		o.Text = "The Nobel Prize decision matters."
		o.Public = false
		o.URL += "0"
		r.st.Real.Items = append(r.st.Real.Items, o)
	}
	cfg := r.st.Settings
	v := r.executiveSnapshot(r.clock, cfg, dailyDestinations(cfg, false, true, true)).input
	raw, _ := json.Marshal(v)
	if !strings.Contains(string(raw), "GTA 6 release") || !strings.Contains(string(raw), "past 24 hours 2") || strings.Contains(string(raw), "Nobel Prize") || strings.Contains(string(raw), "is slipping") {
		t.Fatalf("trend counts or private data in brief %s", raw)
	}
}
