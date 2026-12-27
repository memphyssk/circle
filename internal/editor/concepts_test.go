package editor

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestCreativeSelection(t *testing.T) {
	skipLegacyContract(t)
	ideas := []Concept{
		{Kind: "chat", Title: "Team chat", Setup: "Any free time?", Turn: "Tuesday", Payoff: "Booked it."},
		{Kind: "alert", Title: "Notifications", Setup: "Saved once", Turn: "Saving again", Payoff: "Try again."},
		{Kind: "film", Title: "Office", Setup: "He looks at the camera", Turn: "A pause", Payoff: "The audience laughs"},
		{Kind: "checkout", Title: "Cart", Setup: "Gloves", Turn: "Socks", Payoff: "Free", Prices: []int{100, 300, 800, 400}},
		{Kind: "text", Title: "Update", Setup: "My calendar is empty.", Turn: "I work alone.", Payoff: "Bliss."},
	}
	tests := []struct {
		name              string
		pick, count, want int
		fail              bool
	}{
		{"pick", 1, 5, 1, false}, {"none", 0, 5, 0, false}, {"disliked", 2, 5, 0, false}, {"stock", 3, 5, 0, false}, {"bad fee", 4, 5, 0, false}, {"outside", 6, 5, 0, true}, {"missing", 1, 4, 0, true}, {"decline", 5, 5, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			w := OpenAI{Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
				calls++
				var q struct {
					Input, Instructions string
					Text                struct{ Format struct{ Name string } }
				}
				if json.NewDecoder(req.Body).Decode(&q) != nil || !strings.Contains(q.Input, "taste fixture") {
					t.Fatal("missing input")
				}
				if calls == 1 {
					if q.Text.Format.Name != "creative_options" {
						t.Fatal("wrong planning pass")
					}
					raw, _ := json.Marshal(CreativeRound{Tension: "writer rationale", Ideas: ideas[:tt.count], Pick: 5})
					return response(200, ideaEnvelope(string(raw)))
				}
				if q.Text.Format.Name != "creative_critic" || strings.Contains(q.Input, "writer rationale") || strings.Contains(q.Input, "Pick") || !strings.Contains(q.Input, "Booked it.") {
					t.Fatal("critic received a biased brief")
				}
				v := CreativeRound{Pick: tt.pick}
				for i := range ideas {
					j := Judgment{"keep", "Concrete and relevant."}
					if i == 4 {
						j.Decision = "generic"
					}
					v.Reviews = append(v.Reviews, j)
				}
				raw, _ := json.Marshal(v)
				return response(200, ideaEnvelope(string(raw)))
			})}
			got, e := w.Concepts(context.Background(), CreativeInput{Topic: "meeting", Taste: []Rating{{Idea: ideas[1], Like: false, Note: "taste fixture"}}})
			if (e != nil) != tt.fail || got.Pick != tt.want || calls != min(2, tt.count-3) {
				t.Fatal(calls, got.Pick, e)
			}
		})
	}
}
func TestFilmCriticVeto(t *testing.T) {
	skipLegacyContract(t)
	w := OpenAI{Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		var q struct{ Input string }
		if json.NewDecoder(req.Body).Decode(&q) != nil || !strings.Contains(q.Input, "proposed hand edit") {
			t.Fatal("wrong scene")
		}
		return response(200, ideaEnvelope(`{"Keep":false,"Reason":"Cut the staged glance."}`))
	})}
	if err := w.CheckFilm(context.Background(), "approval", "post", "proposed hand edit", nil); err == nil || !strings.Contains(err.Error(), "staged glance") {
		t.Fatal(err)
	}
}

func TestFilmPreviewChecksBlindThenExact(t *testing.T) {
	skipLegacyContract(t)
	for _, mode := range []string{"silent veto", "critic veto", "keep"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			w := OpenAI{Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
				calls++
				var q struct{ Input, Instructions string }
				if json.NewDecoder(req.Body).Decode(&q) != nil {
					t.Fatal("request")
				}
				if calls == 1 {
					if strings.Contains(q.Input, "private") || !strings.Contains(q.Input, "subtitled verbatim") || q.Instructions != viewerInstructions {
						t.Fatal(q.Input)
					}
					if mode == "silent veto" {
						return response(200, ideaEnvelope(`{"Reading":"unclear","Problem":"contrast"}`))
					}
					return clearJoke()
				}
				if !strings.Contains(q.Input, "private topic") || !strings.Contains(q.Input, "Leave all subtitles") || strings.Contains(q.Input, "subtitled verbatim") {
					t.Fatal(q.Input)
				}
				if mode == "critic veto" {
					return response(200, ideaEnvelope(`{"Keep":false,"Reason":"Staged."}`))
				}
				return response(200, ideaEnvelope(`{"Keep":true,"Reason":"Clear."}`))
			})}
			p, e := w.PreviewFilm(context.Background(), CreativeInput{FilmOnly: true, Topic: "private topic"}, Concept{Kind: "film", Title: "private title", Setup: "He closes his planner.", Turn: "She asks “Friday?”", Payoff: "He opens it again."})
			if (mode == "keep") != (e == nil) || (mode == "keep") != (p.Meme == "observed") || (calls == 1) != (mode == "silent veto") {
				t.Fatal(calls, p, e)
			}
		})
	}
}

func TestFilmOnlyRejectsWrongMedium(t *testing.T) {
	skipLegacyContract(t)
	w := OpenAI{Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		var q struct {
			Instructions string
			Text         struct {
				Format struct{ Schema json.RawMessage }
			}
		}
		if json.NewDecoder(req.Body).Decode(&q) != nil || q.Instructions != filmWriter || !strings.Contains(string(q.Text.Format.Schema), `"enum":["film"]`) {
			t.Fatal("missing film restriction")
		}
		return response(200, ideaEnvelope(`{"Tension":"Office","Ideas":[{"Kind":"chat"},{},{},{},{}]}`))
	})}
	if _, e := w.Concepts(context.Background(), CreativeInput{FilmOnly: true}); e == nil {
		t.Fatal("accepted chat")
	}
}

func TestGiphyOnlyWriter(t *testing.T) {
	skipLegacyContract(t)
	ctx := context.Background()
	calls := 0
	w := OpenAI{GiphyOnly: true, Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		var q struct {
			Instructions string
			Text         struct {
				Format struct {
					Name   string
					Schema json.RawMessage
				}
			}
		}
		if json.NewDecoder(req.Body).Decode(&q) != nil {
			t.Fatal("request")
		}
		schema := string(q.Text.Format.Schema)
		if calls == 1 {
			if strings.Contains(schema, "imagePrompt") || strings.Contains(q.Instructions, "one-panel") {
				t.Fatal("art brief requested")
			}
			return response(200, ideaEnvelope(`{"body":"We spent an hour yesterday checking the work that the automation finished in seconds.","reason":"The example shows the hidden review cost."}`))
		}
		if q.Text.Format.Name != "creative_options" || !strings.Contains(schema, `"enum":["gif"]`) {
			t.Fatal("unexpected media type")
		}
		// A stray non-GIPHY answer must fail before the critic can select it.
		raw, _ := json.Marshal(CreativeRound{Tension: "One more step", Ideas: []Concept{{Kind: "still"}, {}, {}, {}, {}}})
		return response(200, ideaEnvelope(string(raw)))
	})}
	d, e := w.Write(ctx, Brief{Kind: "post", Title: "When automation creates more work"})
	if e != nil || d.Body == "" || d.ImagePrompt != "" {
		t.Fatal(e)
	}
	if _, e = w.Image(ctx, d); e == nil {
		t.Fatal("generated art")
	}
	if _, e = w.Concepts(ctx, CreativeInput{FilmOnly: true}); e == nil {
		t.Fatal("film allowed")
	}
	if _, e = w.Concepts(ctx, CreativeInput{Topic: "Manual review"}); e == nil || calls != 2 {
		t.Fatal("non-GIPHY option")
	}
}

func TestGiphyFrameChoice(t *testing.T) {
	skipLegacyContract(t)
	for _, raw := range []string{`{"Pick":2,"Alt":"A person raises an eyebrow."}`, `{"Pick":3,"Alt":"Invalid."}`, `{"Pick":1,"Alt":"https://example.org"}`} {
		w := OpenAI{Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
			var q struct {
				Input []struct {
					Content []struct {
						Type string
						URL  string `json:"image_url"`
					}
				}
			}
			if json.NewDecoder(req.Body).Decode(&q) != nil || len(q.Input) != 1 || len(q.Input[0].Content) != 3 {
				t.Fatal("missing previews")
			}
			for _, v := range q.Input[0].Content[1:] {
				if v.Type != "input_image" || !strings.HasPrefix(v.URL, "data:image/png;base64,") {
					t.Fatal("expected inline PNG")
				}
			}
			return response(200, ideaEnvelope(raw))
		})}
		got, err := w.ChooseGiphy(context.Background(), CreativeInput{Topic: "Unexpected costs"}, true, []ReactionPreview{{Label: "One", Frame: []byte{1}}, {Label: "Two", Frame: []byte{2}}})
		if strings.Contains(raw, "eyebrow") {
			if err != nil || got.Pick != 2 {
				t.Fatal(err)
			}
		} else if err == nil {
			t.Fatal("invalid index or external link accepted")
		}
	}
}
