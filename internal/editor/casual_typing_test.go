package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestCasualTypingOpportunity(t *testing.T) {
	chosen := 0
	for i := 0; i < 10000; i++ {
		title := fmt.Sprintf("Queue latency in build %d", i)
		got := casualTyping("x", "post", title, "")
		if got != casualTyping("x", "post", title, "") {
			t.Fatal("a retry changed eligibility")
		}
		if got != "" {
			chosen++
		}
	}
	if chosen < 400 || chosen > 600 {
		t.Fatalf("expected roughly 5 percent, got %d out of 10000", chosen)
	}
}

func TestCasualTypingScopeAndPreservation(t *testing.T) {
	for _, test := range []struct {
		label, network, kind, body   string
		eligible, priority, revision bool
	}{
		{"post", "", "post", "the queue grew while the worker was idle.", true, false, false},
		{"comment", "x", "comment", "What happened  after the cache filled?", true, false, false},
		{"reply", "", "reply", "What would the second request cost ?", true, false, false},
		{"threads", "threads", "post", "The cold start is mising from the chart.", true, false, false},
		{"X post", "x", "post", "The test ended before the queue drained", true, false, false},
		{"priority", "", "reply", "I would check the cold start first.", false, true, false},
		{"X priority", "x", "comment", "I would test the next request too.", false, true, false},
		{"adjust", "x", "post", "The worker was idle.", false, false, true},
		{"private", "", "message", "I can look into the issue.", false, false, false},
		{"mail", "", "email", "I would check the first read.", false, false, false},
	} {
		t.Run(test.label, func(t *testing.T) {
			b := Brief{Network: test.network, Kind: test.kind, Tier1: test.priority, Summary: "The first batch ran on an empty queue."}
			// Start in the eligible bucket even for excluded contexts.
			for i := 0; i < 1000; i++ {
				b.Title = fmt.Sprintf("Worker latency %d", i)
				if casualTyping(b.Network, b.Kind, b.Title, b.Summary) != "" {
					break
				}
			}
			if casualTyping(b.Network, b.Kind, b.Title, b.Summary) == "" {
				t.Fatal("no sample")
			}
			if test.revision {
				b.Previous = "I would check the CPU."
				b.Feedback = "Tighten this up."
			}
			d := Draft{Body: test.body, Reason: "Uses the supplied timing."}
			if b.post() && b.Network != "threads" {
				d.Title = "No work today"
				d.Punchline = "The CPU took the day off."
				d.Alt = "The worker sleeps under a clock."
				d.ImagePrompt = "A clock with a sleeping worker."
			}
			api := OpenAI{Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
				var data struct{ Instructions, Input string }
				if err := json.NewDecoder(req.Body).Decode(&data); err != nil {
					t.Fatal(err)
				}
				if strings.Contains(data.Instructions, "ONE tiny typing slip") != test.eligible || strings.Contains(data.Input, "ONE tiny typing slip") {
					t.Fatal("wrong writing prompt")
				}
				return response(200, success(d))
			})}
			got, err := api.Write(context.Background(), b)
			if err != nil || got != d {
				t.Fatalf("writer output changed: %+v, %v", got, err)
			}
		})
	}
}
