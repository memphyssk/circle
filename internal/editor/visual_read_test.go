package editor

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func clearJoke() (*http.Response, error) {
	return response(200, ideaEnvelope(`{"Reading":"They automated approval and now someone approves the machine.","Problem":"clear"}`))
}

func TestViewerGetsOnlyActionsAndTriggersBoundedRewrite(t *testing.T) {
	skipLegacyContract(t)
	for _, pass := range []bool{false, true} {
		drafts, reads := 0, 0
		beats := testStory
		ai := OpenAI{Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
			var r struct{ Instructions, Input string }
			if json.NewDecoder(req.Body).Decode(&r) != nil {
				t.Fatal("bad request")
			}
			if r.Instructions == viewerInstructions {
				reads++
				var got map[string]string
				if json.Unmarshal([]byte(r.Input), &got) != nil || len(got) != 3 || got["Setup"] != beats.Setup || got["Turn"] != beats.Turn || got["Payoff"] != beats.Payoff {
					t.Fatalf("viewer should see only physical actions: %s", r.Input)
				}
				if pass && reads == 2 {
					return clearJoke()
				}
				return response(200, ideaEnvelope(`{"Reading":"untrusted commentary","Problem":"cause"}`))
			}
			drafts++
			if drafts == 2 {
				if !strings.Contains(r.Input, "rejectedBeats") || !strings.Contains(r.Instructions, "missing cause") || strings.Contains(r.Instructions+r.Input, "untrusted commentary") {
					t.Fatal("incorrect feedback on retry")
				}
				beats.Turn = "The machine locks its stamp behind a supervisor's approval hatch."
			}
			raw, _ := json.Marshal(struct {
				MemePlan
				storyBeats
			}{MemePlan{"office", "private pitch", "private staging"}, beats})
			return response(200, ideaEnvelope(string(raw)))
		})}
		out, err := ai.PlanMeme(context.Background(), "private topic", "private body", "office", "previous")
		if (err == nil) != pass || drafts != 2 || reads != 2 || pass && !strings.Contains(out.Scene, beats.Turn) || !pass && out.Scene != "" {
			t.Fatal(out, err, drafts, reads)
		}
	}
}

func TestUnclearFilmKeepsPublicCopy(t *testing.T) {
	skipLegacyContract(t)
	b := FormatBrief{Format: "meme", Network: "x", Topic: "Automation"}
	d := LocalFormat(b)
	d.Scene, d.Meme, d.MemeWhy, d.Reaction = "A crowded open office.", "office", "private explanation", "slow blink"
	for _, problem := range []string{"goal", "cause", "detail", "contrast", "unexpected", ""} {
		checked := false
		ai := OpenAI{Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
			var r struct{ Instructions string }
			if json.NewDecoder(req.Body).Decode(&r) != nil {
				t.Fatal("bad request")
			}
			if r.Instructions == viewerInstructions {
				checked = true
				raw, _ := json.Marshal(map[string]string{"Reading": "unclear", "Problem": problem})
				return response(200, ideaEnvelope(string(raw)))
			}
			raw, _ := json.Marshal(struct {
				FormatDraft
				storyBeats
			}{d, testStory})
			return response(200, ideaEnvelope(string(raw)))
		})}
		got, err := ai.Format(context.Background(), b)
		if !checked || err != nil || got.Scene+got.MemeWhy+got.Meme != "" || got.Body != publicPunctuation(d.Body) || got.Reaction != d.Reaction {
			t.Fatal(got, err)
		}
	}
}
