package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

// Reuse the normal writer and approval code. No request leaves this fixture.
// The first pass has no personal names or private conversation excerpts.
// The second sees only the chosen contact, public item and shared topic.
func TestRelationshipAgentSelection(t *testing.T) {
	skipLegacyContract(t)
	for _, mode := range []string{"choose", "abstain", "channel", "changed", "stale", "redirect", "bad alias", "invalid output", "draft abstain", "capacity"} {
		t.Run(mode, func(t *testing.T) {
			r := followRig(t)
			b := &r.st.Real
			r.st.Settings.AIKey = "fixture-key"
			b.People = append(b.People, Person{ID: "contact-two", Name: "Dana", Profile: li + "in/dana/", Email: "dana@example.org", Note: "PRIVATE contact note"})
			b.relationEntry("Gmail", "dana-thread", "dana@example.org", "out", "The Nobel Prize decision could change hiring. PRIVATE project details.", "", r.clock.Add(-30*time.Hour))
			b.News = []editor.Story{
				{Title: "Nobel Prize selection and lab hiring", Summary: "A long-term analysis of lab hiring patterns.", Source: "Journal", Published: r.clock.Add(-5 * time.Hour), URL: "https://example.org/hiring"},
				{Title: "Nobel Prize medal design", Summary: "A new section on design.", Source: "Journal", Published: r.clock.Add(-6 * time.Hour), URL: "https://example.org/medal"},
			}
			calls := 0
			before := http.DefaultTransport
			t.Cleanup(func() { http.DefaultTransport = before })
			http.DefaultTransport = editorialTransport(func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				calls++
				var body struct {
					Input string
					Text  struct{ Format struct{ Name string } }
				}
				if req.URL.String() != "https://api.openai.com/v1/responses" || json.NewDecoder(req.Body).Decode(&body) != nil {
					t.Fatal("unexpected service")
				}
				for _, hidden := range []string{"PRIVATE", "contact-two", "@example.org", "https://", "Casey", "their-reply"} {
					if strings.Contains(body.Input, hidden) {
						t.Fatalf("unrelated identity or private material in prompt %s", hidden)
					}
				}
				var result string
				switch body.Text.Format.Name {
				case "relationship_match":
					if calls != 1 || strings.Contains(body.Input, "Dana") {
						t.Fatal("ranking should be anonymous")
					}
					var options []struct {
						Number int
						editor.FollowupOption
					}
					if json.Unmarshal([]byte(body.Input), &options) != nil || len(options) != 3 || !options[0].Starred || options[1].Contact == options[0].Contact ||
						options[1].Contact != options[2].Contact || !strings.Contains(options[1].PublicExcerpt, "lab hiring") || len(options[1].Channels) != 2 {
						t.Fatalf("%+v", options)
					}
					result = `{"option":2}`
					switch mode {
					case "abstain":
						result = `{"option":0}`
					case "changed":
						b.News[0].Summary = "Source corrected."
					case "capacity":
						b.Review.Minutes = 1
						for i := 0; i < 4; i++ {
							b.Cards = append(b.Cards, Card{Day: day(r.clock), Kind: "post"})
						}
					case "invalid output":
						result = `{"option":2,"body":"from another source"}`
					case "bad alias":
						result = `{"option":4}`
					}
				case "outreach_proposals":
					if calls != 2 || !strings.Contains(body.Input, "Dana") || !strings.Contains(body.Input, "lab hiring") || strings.Contains(body.Input, "medal design") || strings.Contains(body.Input, "GTA") {
						t.Fatal(body.Input)
					}
					idea := editor.Idea{SourceID: "S1", PersonID: "P1", Channel: "email", Subject: "Would you hire differently?", Scenario: "A research hiring tradeoff", Reason: "The study raises a useful question about lab hiring.", Body: "Hi Dana,\n\nWould you take a bet on a less famous lab if it gave you more freedom to hire?"}
					switch mode {
					case "channel":
						idea.Channel = "message"
						idea.Subject = ""
					case "stale":
						b.relationEntry("Gmail", "new", "dana@example.org", "in", "I just answered.", "", r.clock)
					case "redirect":
						b.People[len(b.People)-1].Email = "other@example.org"
					}
					raw, _ := json.Marshal(Object{"ideas": []editor.Idea{idea}})
					result = string(raw)
					if mode == "draft abstain" {
						result = `{"ideas":[]}`
					}
				default:
					t.Fatal("unexpected route", body.Text.Format.Name)
				}
				envelope, _ := json.Marshal(Object{"status": "completed", "output": []Object{{"type": "message", "content": []Object{{"type": "output_text", "text": result}}}}})
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(envelope)))}, nil
			})
			err := r.continueConversation(context.Background(), r.clock, nil)
			if (err != nil) != (mode == "bad alias" || mode == "invalid output") {
				t.Fatal(mode, err)
			}
			if err = r.continueConversation(context.Background(), r.clock, nil); err != nil {
				t.Fatal(err)
			}
			if calls == 0 || calls > 2 || len(r.frames) > 0 {
				t.Fatal("unexpected retry or send", calls)
			}
			if mode == "choose" || mode == "channel" {
				if len(b.Cards) != 1 {
					t.Fatal(mode, calls, len(b.Cards))
				}
				c := b.Cards[0]
				if c.Status != "review" || c.Approved != 0 || c.Idea == nil || c.Idea.PersonID != "contact-two" || c.Idea.Exchange == "" ||
					!strings.HasSuffix(c.Body, b.News[0].URL) || r.allowed(c) != nil ||
					mode == "choose" && (c.Kind != "email" || c.Name != "dana@example.org") || mode == "channel" && (c.Kind != "message" || c.Profile != li+"in/dana/") {
					t.Fatal(mode, c, r.allowed(c))
				}
			} else if mode != "capacity" && len(b.Cards) > 0 {
				t.Fatal(mode, "unexpected draft")
			}
		})
	}
}
