package editor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestLocalFormatCoverage(t *testing.T) {
	for _, net := range []string{"", "x"} {
		for _, f := range Formats {
			b := FormatBrief{Format: f.ID, Network: net, Topic: "AI code review", Evidence: []string{"Interview on testing", "Build a better release"}}
			d := LocalFormat(b)
			if err := d.Validate(f.ID, net); err != nil {
				t.Errorf("%s %s %v", net, f.ID, err)
			}
		}
	}
}
func TestFormatWriter(t *testing.T) {
	skipLegacyContract(t)
	b := FormatBrief{Format: "poll", Topic: "AI code review"}
	d := LocalFormat(b)
	ai := OpenAI{Key: "fake", transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		var req map[string]any
		if json.NewDecoder(r.Body).Decode(&req) != nil || req["model"] != DefaultTextModel {
			t.Fatal("wrong model")
		}
		body, _ := json.Marshal(d)
		return response(200, ideaEnvelope(string(body)))
	})}
	if got, err := ai.Format(context.Background(), b); err != nil || got.Question != d.Question {
		t.Fatal(err)
	}
	d.Options[0] = d.Options[1]
	if _, err := ai.Format(context.Background(), b); err == nil {
		t.Fatal("duplicate poll choices")
	}
	d = LocalFormat(FormatBrief{Format: "carousel", Topic: "cloud costs"})
	d.Slides[0].Body = "Follow me at https://example.org"
	if d.Validate("carousel", "") == nil {
		t.Fatal("linked slide")
	}
}

var testStory = storyBeats{"A clerk feeds an approval form into an automatic stamp.", "A tiny hatch opens for a supervisor.", "The supervisor stamps the machine itself."}

func TestMuseSceneInstructions(t *testing.T) {
	skipLegacyContract(t)
	for _, spec := range Formats {
		for _, revision := range []bool{false, true} {
			b := FormatBrief{Format: spec.ID, Topic: "Duplicate approvals", Network: "x", Revision: revision, Evidence: []string{"Two reviewers get the same request."}}
			d := LocalFormat(b)
			wantsScene := slices.Contains([]string{"meme", "video", "case", "roundup", "experiment", "prediction", "debate"}, spec.ID)
			if wantsScene {
				d.Scene = "Two clerks in a narrow office.\nFlat light on a battered desk."
				d.Reaction = "slow blink"
				d.Meme, d.MemeWhy = "office", "They automate the approval and end up stamping the machine."
			}
			ai := OpenAI{Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
				var r struct{ Instructions string }
				if err := json.NewDecoder(req.Body).Decode(&r); err != nil {
					t.Fatal(err)
				}
				if r.Instructions == viewerInstructions {
					if !wantsScene {
						t.Error("reviewed a format without a scene")
					}
					return clearJoke()
				}
				for _, rule := range []string{"live-action meme", "dry sarcasm", "deadpan", "on mute", "cartoons", "CGI", "wardrobe", "foreground", "0–2s.", "4–6s.", "Cover every face", "third", "physical result", "never seen the post", "both choices visible", "single shot"} {
					if strings.Contains(r.Instructions, rule) != wantsScene {
						t.Errorf("%s revision %t, unexpected handling of %q", spec.ID, revision, rule)
					}
				}
				payload := struct {
					FormatDraft
					storyBeats
				}{FormatDraft: d}
				if wantsScene {
					payload.storyBeats = testStory
				}
				raw, _ := json.Marshal(payload)
				return response(200, ideaEnvelope(string(raw)))
			})}
			got, err := ai.Format(context.Background(), b)
			expected := ""
			if wantsScene {
				expected = "Setup. " + testStory.Setup + " Turn. " + testStory.Turn + " Payoff. " + testStory.Payoff + " Staging. " + strings.ReplaceAll(d.Scene, "\n", " ")
			}
			if err != nil || got.Scene != expected || got.Reaction != d.Reaction || got.Meme != d.Meme || got.MemeWhy != d.MemeWhy {
				t.Fatalf("%s revision %t, scene %q, reaction %q, err %v", spec.ID, revision, got.Scene, got.Reaction, err)
			}
		}
	}
}

func TestPublicFormatVoiceAndPunctuation(t *testing.T) {
	skipLegacyContract(t)
	for name, instructions := range map[string]string{
		"formats": formatInstructions, "thread": threadGuide, "campaign": campaignGuide,
		"public discussion": roamGuide, "newsletter": editionGuide,
	} {
		if publicVoice == "" || !strings.Contains(instructions, publicVoice) {
			t.Errorf("missing author voice in %s", name)
		}
	}
	b := FormatBrief{Format: "poll", Topic: "Queue retries", Evidence: []string{"The first retry is immediate. https://example.org"}}
	d := FormatDraft{Body: "Retries are instant — queues are not.", Title: "Queues — revisited", Caption: "Again — and again", Question: "What breaks first — the worker or the queue?", Options: []string{"CPU — peak", "Worker backlog"}}
	ai := OpenAI{Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		var input struct{ Input string }
		if json.NewDecoder(req.Body).Decode(&input) != nil || !strings.Contains(input.Input, "first retry") || strings.Contains(input.Input, "example.org") {
			t.Fatal("missing or unfiltered evidence", input.Input)
		}
		raw, _ := json.Marshal(d)
		return response(200, ideaEnvelope(string(raw)))
	})}
	ctx := context.Background()
	got, err := ai.Format(ctx, b)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{got.Body, got.Title, got.Caption, got.Question, got.Options[0]} {
		if !strings.Contains(s, " -- ") {
			t.Fatalf("missing house punctuation in %q", s)
		}
	}
	d.Options[1] = "CPU -- peak"
	if _, err := ai.Format(ctx, b); err == nil {
		t.Fatal("duplicate options after punctuation normalization")
	}
	b.Format = "carousel"
	d = LocalFormat(b)
	d.Slides[0] = FormatSlide{Title: "Retries — again", Body: "The queue grows — twice."}
	if got, err := ai.Format(ctx, b); err != nil || got.Slides[0].Title != "Retries -- again" || got.Slides[0].Body != "The queue grows -- twice." {
		t.Fatal(got, err)
	}
	d.Body = ""
	if _, err := ai.Format(ctx, b); !errors.Is(err, ErrNoContribution) {
		t.Fatal("missing abstention", err)
	}
}

func TestPlanMemeChoiceAndRejection(t *testing.T) {
	skipLegacyContract(t)
	choice := ""
	direction := MemePlan{Meme: "buttons", MemeWhy: "The reviewer must choose between two bad options.", Scene: "A worker hesitates between two buttons."}
	writer := OpenAI{Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		var r struct{ Instructions, Input string }
		if err := json.NewDecoder(req.Body).Decode(&r); err != nil {
			t.Fatal(err)
		}
		if r.Instructions == viewerInstructions {
			return clearJoke()
		}
		if !strings.Contains(r.Input, "approval") || !strings.Contains(r.Instructions, "Workplace mockumentary") || strings.Contains(r.Instructions, "Two Buttons") != (choice == "") {
			t.Fatal("meme menu or content does not match the request")
		}
		raw, _ := json.Marshal(struct {
			MemePlan
			storyBeats
		}{direction, testStory})
		return response(200, ideaEnvelope(string(raw)))
	})}
	check := func(valid bool) {
		t.Helper()
		p, err := writer.PlanMeme(context.Background(), "automation", "A duplicate approval", choice, "")
		expected, _ := testStory.assemble(direction)
		if (err == nil) != valid || valid && p != expected {
			t.Fatalf("choice=%s valid=%v result=%+v err=%v", choice, valid, p, err)
		}
	}
	check(true)
	choice = "office"
	check(false)
	direction = MemePlan{Meme: "office", MemeWhy: "Approval now requires approving the machine.", Scene: "Two clerks work side by side under fluorescent lights."}
	check(true)
	direction.Scene = "Check https://example.com"
	check(false)
	choice = "missing"
	check(false)
}

func TestDetailedMemeDirection(t *testing.T) {
	skipLegacyContract(t)
	p := MemePlan{Meme: "office", MemeWhy: "Extra reviewers force a second approval.", Scene: strings.Repeat("A clerk hesitates. ", 60)}
	plan, ok := p.clean()
	if !ok || plan.Scene != strings.TrimSpace(p.Scene) {
		t.Fatal("detailed scene dropped or truncated")
	}
	p.Scene = strings.Repeat("x", 1201)
	if _, ok := p.clean(); ok {
		t.Fatal("overlong scene accepted")
	}
}

func TestJokeRequiresPhysicalPayoff(t *testing.T) {
	skipLegacyContract(t)
	p := MemePlan{Meme: "office", MemeWhy: "The automation needs approval.", Scene: "Two clerks sit at adjoining desks."}
	for _, bad := range []string{"", "A clerk stares at the camera.", "She sighs.", "The camera zooms in.", testStory.Turn, "Check https://example.com"} {
		b := testStory
		b.Payoff = bad
		if _, ok := b.assemble(p); ok {
			t.Errorf("accepted %q", bad)
		}
	}
	n := 0
	w := OpenAI{Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		var r struct {
			Instructions, Input string
			Text                struct {
				Format struct{ Schema struct{ Required []string } }
			}
		}
		if err := json.NewDecoder(req.Body).Decode(&r); err != nil {
			t.Fatal(err)
		}
		if r.Instructions == viewerInstructions {
			return clearJoke()
		}
		n++
		for _, k := range []string{"Setup", "Turn", "Payoff"} {
			if !slices.Contains(r.Text.Format.Schema.Required, k) {
				t.Errorf("missing required %s", k)
			}
		}
		if !strings.Contains(r.Input, "old gag") {
			t.Error("previous joke missing")
		}
		b := testStory
		if n == 1 {
			b.Payoff = "He blinks."
		}
		raw, _ := json.Marshal(struct {
			MemePlan
			storyBeats
		}{p, b})
		return response(200, ideaEnvelope(string(raw)))
	})}
	got, err := w.PlanMeme(context.Background(), "approval", "Automation", "office", "old gag")
	if err != nil || n != 2 || !strings.Contains(got.Scene, testStory.Payoff) {
		t.Fatal(n, got, err)
	}
	if _, ok := got.ForDraft(); !ok {
		t.Fatal("valid pitch lost")
	}
}
