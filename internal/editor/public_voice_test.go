package editor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestPublicVoiceAtWriterBoundary(t *testing.T) {
	skipLegacyContract(t)
	for _, tc := range []struct {
		name, kind, network string
		priority            bool
	}{
		{"network story", "post", "", false},
		{"X post", "post", "x", false},
		{"LinkedIn reply", "reply", "", true},
		{"X comment", "comment", "x", false},
		{"Private email", "email", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := Brief{Kind: tc.kind, Network: tc.network, Title: "Cold starts", Summary: "Which part of the benchmark includes the cold start?", Source: "Public network discussion", Tier1: tc.priority,
				Thread:     []string{"My original post: The clock starts after initialization. https://hide.example.com/a"},
				Background: []string{"Published a paper on cold start timing. https://hide.example.com/profile"},
				Evidence:   []string{"Public test results: The benchmark omits initialization time. https://hide.example.com/b"},
				Samples:    []string{"A graph is only as good as the clock."}}
			api := OpenAI{Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
				var data struct{ Input, Instructions string }
				if err := json.NewDecoder(req.Body).Decode(&data); err != nil {
					t.Fatal(err)
				}
				var sent Brief
				if err := json.Unmarshal([]byte(data.Input), &sent); err != nil {
					t.Fatal(err)
				}
				isPost := tc.kind == "post"
				reply := tc.kind == "reply" || tc.kind == "comment"
				if (isPost || reply) != strings.Contains(data.Instructions, "Provocation 10/10") || strings.Contains(data.Instructions, "write an original question") || strings.Contains(data.Input, "hide.example.com") {
					t.Fatal(data.Instructions, data.Input)
				}
				if strings.Contains(data.Instructions, "Answer a direct question first") != reply || (len(sent.Thread) > 0) != reply || (len(sent.Evidence) > 0) != (isPost || reply) || (len(sent.Background) > 0) != reply || strings.Contains(data.Instructions, "private editorial context") != reply {
					t.Fatal("wrong context", sent)
				}
				if want := reply && tc.priority; sent.Tier1 != want || strings.Contains(data.Instructions, "Tier 1 relationship") != want {
					t.Fatal("tier applied to wrong channel", data.Input)
				}
				d := Draft{Body: "The stopwatch starts late—convenient for the stopwatch.", Reason: "Questions the clock boundary."}
				if isPost {
					d.Title = "Fast -- eventually"
					d.Punchline = "Just reboot the clock."
					d.ImagePrompt = "A stopwatch hides under a blanket."
					d.Alt = "The sleeping stopwatch missed the start."
				}
				return response(200, success(d))
			})}
			out, err := api.Write(context.Background(), input)
			if err != nil || strings.Contains(out.Body, " -- ") != (tc.kind != "email") {
				t.Fatal(out, err)
			}
		})
	}
}

func TestWriterCanPassAndCannotCopyEvidence(t *testing.T) {
	skipLegacyContract(t)
	b := Brief{Kind: "reply", Summary: "Could you explain the clock?", Thread: []string{"When we ran the first test nobody counted the startup time for that job."}}
	for _, v := range []string{"", b.Thread[0], "Here is why nobody counted the startup time for that job."} {
		d := Draft{Body: v, Reason: "Clock boundaries."}
		obj, _ := json.Marshal(d)
		_, err := creativeFixture(t, string(obj)).Write(context.Background(), b)
		if v == "" && !errors.Is(err, ErrNoContribution) || v == b.Thread[0] && err == nil || v != "" && v != b.Thread[0] && err != nil {
			t.Fatalf("%q: %v", v, err)
		}
	}
}

func TestPublicPunctuation(t *testing.T) {
	skipLegacyContract(t)
	for _, v := range []string{"A useful test—pull the plug.", "A useful test – pull the plug.", "A useful test - pull the plug.", "A useful test -- pull the plug."} {
		if got := publicPunctuation(v); got != "A useful test -- pull the plug." {
			t.Fatal(got)
		}
	}
	for _, s := range []string{"GPT-4o, HTTP/2, -8°C, 2026-01-02", "The price is 3.2e-8.", "The input flag is --dry-run."} {
		if got := publicPunctuation(s); got != s {
			t.Fatalf("damaged literal: %s", got)
		}
	}
}
