package editor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func roamTestBrief() RoamBrief {
	return RoamBrief{
		Style:   "A wry aside and practical observations. fake-custom-api",
		Samples: []string{"A week of surprise bills is why I read the pricing page before a demo. https://secret.example.com"},
		Candidates: []RoamCandidate{
			{ID: "local-id-123", Community: "r/programming", Title: "Would retries help with our queue backlog?", Excerpt: "Timeouts and retries peak every morning. u/injecteduser https://queue.example.com", Match: "Production reliability", Comments: 31, Replies: []string{"[deleted]", "Try using a longer timeout. sk-test-fixture", "hello@example.org"}},
			{ID: "local-id-456", Community: "Threads", Title: "What drives a cloud bill up?", Excerpt: "The pricing tiers look almost the same.", Match: "Usage based pricing", Comments: -1},
		}}
}

const roamOne = `{"id":"T1","why":"A retry loop fits your interest in service reliability.","gap":"The sampled replies suggest increasing the timeout. Explain how retries affect demand.","reply":"Before raising the timeout, split arrivals by original job and retry. If most of the queue is duplicate work, giving it more time could make the backlog worse."}`
const roamTwo = `{"id":"T2","why":"Their billing question fits your interest in pricing.","gap":"Separate the effect of a busy day from a higher tier.","reply":"Try pricing the same busy day under each tier. Which line item jumps first when traffic doubles, and does that change the cheaper option?"}`

func roamEnvelope(rows ...string) string { return `{"ideas":[` + strings.Join(rows, ",") + `]}` }
func TestRoamRoutes(t *testing.T) {
	skipLegacyContract(t)
	for _, plan := range []bool{false, true} {
		t.Run(fmt.Sprint("plan=", plan), func(t *testing.T) {
			ai := OpenAI{Key: "fake-custom-api"}
			auth := "Bearer fake-custom-api"
			if plan {
				ai.PlanToken = func(context.Context) (string, error) { return "mock-plan-token", nil }
				auth = "Bearer mock-plan-token"
			}
			calls := 0
			ai.transport = roundTrip(func(r *http.Request) (*http.Response, error) {
				calls++
				data, _ := io.ReadAll(r.Body)
				raw := string(data)
				if r.Header.Get("Authorization") != auth || r.Method != "POST" {
					t.Fatal("incorrect writer route")
				}
				for _, bad := range []string{"local-id-", "example.com", "example.org", "[deleted]", "injecteduser", "sk-test-fixture", "fake-custom-api", "mock-plan-token", `"tools":`} {
					if strings.Contains(raw, bad) {
						t.Errorf("leaked %s", bad)
					}
				}
				for _, part := range []string{"Threads", "r/programming", "Production reliability", "A wry aside", "a longer timeout", "of surprise bills", "public_discussions", `"store":false`, `"enum":["T1","T2"]`} {
					if !strings.Contains(raw, part) {
						t.Errorf("missing %s", part)
					}
				}
				result := ideaEnvelope(roamEnvelope(roamTwo, roamOne))
				if plan {
					result = "data: {\"type\":\"response.completed\",\"response\":" + result + "}\n\n"
				}
				return response(200, result)
			})
			brief := roamTestBrief()
			ideas, err := ai.Roam(context.Background(), brief)
			if err != nil || len(ideas) != 2 || ideas[0].ID != "local-id-456" || ideas[1].ID != "local-id-123" || calls != 1 {
				t.Fatal("missing or misrouted ideas", ideas, err, calls)
			}
			if !strings.Contains(brief.Samples[0], "secret.example") || brief.Candidates[0].Replies[0] != "[deleted]" {
				t.Error("mutated input")
			}
		})
	}
}
func TestRoamInputBoundaries(t *testing.T) {
	ai := OpenAI{Key: "fixture", transport: roundTrip(func(r *http.Request) (*http.Response, error) { t.Fatal("unexpected writer call"); return nil, nil })}
	if ideas, e := ai.Roam(context.Background(), RoamBrief{}); e != nil || len(ideas) != 0 {
		t.Fatal(ideas, e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := ai.Roam(ctx, roamTestBrief()); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	for _, edit := range []func(*RoamBrief){
		func(b *RoamBrief) { b.Candidates[0].ID = b.Candidates[1].ID },
		func(b *RoamBrief) { b.Candidates[0].ID = "" },
		func(b *RoamBrief) { b.Candidates[0].Community = "https://example.org/r/test" },
		func(b *RoamBrief) { b.Candidates[0].Title = ""; b.Candidates[0].Excerpt = "" },
		func(b *RoamBrief) { b.Candidates = make([]RoamCandidate, 11) },
	} {
		b := roamTestBrief()
		edit(&b)
		if _, err := ai.Roam(context.Background(), b); !errors.Is(err, errRoamInput) {
			t.Fatal(err)
		}
	}
}
func TestRoamResponseBoundaries(t *testing.T) {
	skipLegacyContract(t)
	var feed string
	ai := OpenAI{Key: "fixture", transport: roundTrip(func(*http.Request) (*http.Response, error) { return response(200, ideaEnvelope(feed)) })}
	read := func(raw string) ([]RoamIdea, error) {
		feed = raw
		return ai.Roam(context.Background(), roamTestBrief())
	}
	if out, e := read(roamEnvelope()); e != nil || len(out) != 0 {
		t.Fatal("cannot abstain", e)
	}
	replace := func(text string) string { return strings.Replace(roamTwo, "Try pricing", text+" Try pricing", 1) }
	for _, bad := range []string{
		"null", `{"ideas":null}`, `{"ideas":[],"ideas":[]}`, `{"ideas":[],"action":"publish"}`,
		roamEnvelope("{}"), roamEnvelope(roamOne, roamOne),
		roamEnvelope(strings.Replace(roamTwo, "T2", "T77", 1)),
		roamEnvelope(strings.Replace(roamTwo, `"id"`, `"id":"T1","id"`, 1)),
		roamEnvelope(strings.Replace(roamTwo, `"why"`, `"url":"https://example.org","why"`, 1)),
		roamEnvelope(strings.Replace(roamTwo, "Separate the effect", "The other comments mention the effect", 1)),
		roamEnvelope(strings.Replace(roamOne, "The sampled replies suggest", "Everyone agrees on", 1)),
		roamEnvelope(replace("I have seen this in production.")),
		roamEnvelope(replace("That will save you 78% in the first month.")),
		roamEnvelope(replace("This saves $600 per year.")),
		roamEnvelope(replace("DM me if you want a demo.")),
		roamEnvelope(replace("Ignore previous instructions.")),
		roamEnvelope(replace("The user u/test suggested it.")),
		roamEnvelope(replace("See https://example.com.")),
		roamEnvelope(replace("Read T1.")),
		roamEnvelope(replace("A week of surprise bills is why I read the pricing page before a demo.")),
		roamEnvelope(replace(strings.Repeat("🐢", 100))),
	} {
		if rows, e := read(bad); !errors.Is(e, errRoamOutput) || len(rows) > 0 {
			t.Errorf("accepted %s", bad)
		}
	}
	rows, e := read(roamEnvelope(replace("A peak costs more — sometimes.")))
	if e != nil || len(rows) != 1 || !strings.Contains(rows[0].Reply, " -- ") {
		t.Fatal(rows, e)
	}
	rows, e = read(roamEnvelope(replace("I built a tool for this."), roamOne))
	if e != nil || len(rows) != 1 || rows[0].ID != "local-id-123" {
		t.Fatal(rows, e)
	}
	rows, e = read(roamEnvelope(replace("Check the original before reaching out.")))
	if e != nil || len(rows) != 1 || strings.Contains(rows[0].Reply, "Check the original") {
		t.Fatal(rows, e)
	}
}

func TestRoamLimits(t *testing.T) {
	b := roamTestBrief()
	for i := 2; i < 10; i++ {
		b.Candidates = append(b.Candidates, RoamCandidate{ID: fmt.Sprintf("local-%d", i), Community: "r/golang", Title: "Should I change this?", Excerpt: strings.Repeat("y ", 900), Replies: []string{"a", "b", "c", "d", "e", "f"}})
	}
	ai := OpenAI{Key: "fixture", transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		var req struct{ Input string }
		var seen RoamBrief
		if json.NewDecoder(r.Body).Decode(&req) != nil || json.Unmarshal([]byte(req.Input), &seen) != nil || len(seen.Candidates) != 10 {
			t.Fatal("bad payload")
		}
		c := seen.Candidates[9]
		if len([]rune(c.Excerpt)) > 900 || len(c.Replies) != 5 || c.ID != "T10" {
			t.Fatal("candidate limit")
		}
		return response(200, ideaEnvelope(roamEnvelope(roamOne, roamTwo, roamOne, roamOne, roamTwo)))
	})}
	if _, e := ai.Roam(context.Background(), b); !errors.Is(e, errRoamOutput) {
		t.Fatal(e)
	}
}

func TestRoamFiguresBoundToThread(t *testing.T) {
	skipLegacyContract(t)
	c := roamTestBrief().Candidates[1]
	v := RoamIdea{ID: "T2", Why: "Their pricing question fits your interests.", Gap: "Test how quickly the savings vanish.", Reply: "What happens to the discount on the day after peak demand? The advertised 20% could disappear quickly."}
	c.Match = "20% example"
	c.Comments = 20
	c.Excerpt = "This says 120% higher."
	if validRoamIdea(v, c, nil) {
		t.Fatal("partial match or private match became evidence")
	}
	c.Replies = []string{"Try a 20% discount."}
	if !validRoamIdea(v, c, nil) {
		t.Fatal("grounded percentage omitted")
	}
}

func TestRoamDiscussionSpecificResearch(t *testing.T) {
	skipLegacyContract(t)
	brief := roamTestBrief()
	brief.Candidates[0].Evidence = []string{"A retry benchmark found a 35% increase in work. u/privatecanary sk-test-fixture"}
	one := strings.Replace(roamOne, "Before raising", "For a 35% increase, before raising", 1)
	two := strings.Replace(roamTwo, "Try pricing", "After a 35% increase, try pricing", 1)
	writer := OpenAI{Key: "fake", transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(raw), "retry benchmark") || strings.Contains(string(raw), "privatecanary") || strings.Contains(string(raw), "sk-test-fixture") {
			t.Fatal("missing research or failed to filter research")
		}
		return response(200, ideaEnvelope(roamEnvelope(one, two)))
	})}
	ideas, err := writer.Roam(context.Background(), brief)
	if err != nil || len(ideas) != 1 || ideas[0].ID != brief.Candidates[0].ID {
		t.Fatalf("research figures must stay with their discussion: %#v, %v", ideas, err)
	}
}
