package editor

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPerspectivesRequest(t *testing.T) {
	skipLegacyContract(t)
	valid := Perspectives{"Could the oldest unresolved ticket be the most honest benchmark?", "I would give the next demo to a frustrated user."}
	for _, plan := range []bool{false, true} {
		ai := OpenAI{Key: "fake"}
		if plan {
			ai.PlanToken = func(context.Context) (string, error) { return "plan", nil }
		}
		ai.transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			raw, _ := io.ReadAll(req.Body)
			text := string(raw)
			for _, needle := range []string{"perspective_choices", "counterpoint", "creative", "A short aside", "sales demo", "first bug", "Something new"} {
				if !strings.Contains(text, needle) {
					t.Errorf("missing %s", needle)
				}
			}
			if strings.Contains(text, "secret.example.org") || strings.Contains(text, "SECRET_LEAK") || strings.Contains(text, "\"tools\"") || !strings.Contains(text, "\"store\":false") {
				t.Error("invalid provider request")
			}
			body, _ := json.Marshal(valid)
			envelope := ideaEnvelope(string(body))
			if plan {
				envelope = "data: {\"type\":\"response.completed\",\"response\":" + envelope + "}\n\n"
			}
			return response(200, envelope)
		})
		b := PerspectiveBrief{Purpose: "Give a contrarian view.", Subject: "The sales demo", Evidence: "We fixed the first bug. sk-SECRET_LEAK", Samples: []string{"What is the point of a test? https://secret.example.org"}, Style: "A short aside.", Avoid: "Something new", Limit: 180}
		got, err := ai.Perspectives(context.Background(), b)
		if err != nil || got != valid {
			t.Fatal(got, err)
		}
	}
}
func TestPerspectivesInvalid(t *testing.T) {
	skipLegacyContract(t)
	for _, pair := range []Perspectives{{"", ""}, {"An idea for the launch.", "An idea for the launch."}, {"What's on the page?", "Open https://example.com for the story."}, {"A fake token sk-SECRET_LEAK for the launch.", "This might work better."}, {strings.Repeat("Shorter is better. ", 50), "We need a second opinion."}} {
		ai := OpenAI{Key: "fixture", transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			raw, _ := json.Marshal(pair)
			return response(200, ideaEnvelope(string(raw)))
		})}
		if _, err := ai.Perspectives(context.Background(), PerspectiveBrief{Purpose: "Try an angle", Limit: 120}); err == nil {
			t.Fatal("accepted invalid options", pair)
		}
	}
}

func TestPerspectiveShortHeadline(t *testing.T) {
	skipLegacyContract(t)
	ai := OpenAI{Key: "fixture", transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		return response(200, ideaEnvelope(`{"creative":"Nobel Prize, everyday science.","counterpoint":"GTA 6 release delays. Check the original before reaching out."}`))
	})}
	pair, err := ai.Perspectives(context.Background(), PerspectiveBrief{Purpose: "Give a headline", Limit: 100, Fragment: true})
	if err != nil || pair.Counterpoint != "GTA 6 release delays." {
		t.Fatal("headline or editorial aside", pair, err)
	}
}
