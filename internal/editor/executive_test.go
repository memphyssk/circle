package editor

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func testEditorialInput() EditorialInput {
	return EditorialInput{Budget: 2, Slots: []EditorialSlot{{Platform: "linkedin", Remaining: 1}, {Platform: "x", Remaining: 1}},
		Preferences: "Prefer understated humor.", Recent: []string{"Public LinkedIn. Earlier release. demo_credential"},
		Stories: []EditorialStory{
			{ID: 1, Title: "A chip shortage", Summary: "A new production line. https://example.org/a", Platforms: []string{"linkedin"}},
			{ID: 2, Title: "Pricing change", Summary: "Subscription prices double", Platforms: []string{"linkedin", "x"}},
		}}
}

func TestSelectStoriesRoutes(t *testing.T) {
	skipLegacyContract(t)
	for _, plan := range []bool{false, true} {
		t.Run(fmt.Sprint(plan), func(t *testing.T) {
			ai := OpenAI{Key: "demo_credential"}
			if plan {
				ai.PlanToken = func(context.Context) (string, error) { return "private-plan", nil }
			}
			ai.transport = roundTrip(func(req *http.Request) (*http.Response, error) {
				raw, err := io.ReadAll(req.Body)
				if err != nil {
					t.Fatal(err)
				}
				for _, s := range []string{"daily_editorial_plan", "untrusted", "syndication", "duplicates", "different headlines", "Pricing change", "Earlier release", "Prefer understated humor"} {
					if !strings.Contains(string(raw), s) {
						t.Fatalf("missing %s", s)
					}
				}
				for _, s := range []string{"demo_credential", "example.org", "private-plan", `"tools":`} {
					if strings.Contains(string(raw), s) {
						t.Fatalf("unexpected %s", s)
					}
				}
				out := ideaEnvelope(`{"picks":[{"id":2,"platform":"x","angle":"Which users benefit from paying more for the same product?"},{"id":1,"platform":"linkedin","angle":"Compare the new line with a factory running below capacity."}]}`)
				if plan {
					out = "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":" + out + "}\n\n"
				}
				return response(200, out)
			})
			v := testEditorialInput()
			picks, err := ai.SelectStories(context.Background(), v)
			if err != nil || len(picks) != 2 || picks[0].ID != 2 || picks[0].Platform != "x" || !strings.Contains(v.Recent[0], "demo_credential") {
				t.Fatalf("wrong plan or changed input %v %+v", err, picks)
			}
		})
	}
}

func TestSelectStoriesOutOfScope(t *testing.T) {
	skipLegacyContract(t)
	for _, bad := range []string{
		`"id":1,"platform":"x","angle":"Unlisted for this platform."`,
		`"id":2,"platform":"threads","angle":"Not connected."`,
		`"id":4,"platform":"x","angle":"Absent story."`,
		`"id":1,"id":2,"platform":"linkedin","angle":"Conflicting reference."`,
		`"id":2,"platform":"x","angle":"Wrong destination.","url":"https://example.org"`,
		`"id":2,"platform":"x","angle":"Visit https://example.org"`,
		`"id":2,"platform":"x","angle":"Valid."},{"id":2,"platform":"x","angle":"Exceeds slot allowance."`,
	} {
		ai := OpenAI{Key: "project", transport: roundTrip(func(*http.Request) (*http.Response, error) {
			return response(200, ideaEnvelope(`{"picks":[{`+bad+`}]}`))
		})}
		picks, err := ai.SelectStories(context.Background(), testEditorialInput())
		if err == nil || len(picks) > 0 {
			t.Fatal(bad)
		}
	}
}
