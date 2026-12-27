package editor

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func creativeFixture(t *testing.T, body string, required ...string) OpenAI {
	t.Helper()
	return OpenAI{Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(req.Body)
		text := string(raw)
		for _, s := range required {
			if !strings.Contains(text, s) {
				t.Fatalf("missing %q in creative writer request", s)
			}
		}
		for _, s := range []string{"SECRET_LEAK", "hidden.example.org", "private@example.org", "\"tools\""} {
			if strings.Contains(text, s) {
				t.Fatal("private content in brief", s)
			}
		}
		return response(200, ideaEnvelope(body))
	})}
}

func TestCreativeInvitationChoice(t *testing.T) {
	skipLegacyContract(t)
	b := Brief{Previous: "Why are benchmarks slow to catch drift? sk-SECRET_LEAK", Style: "Short sentences.", Samples: []string{"What might we fix today? https://hidden.example.org"}}
	people := []PublicVoice{{Name: "Lee", Evidence: "A short note about benchmarks."}, {Name: "Ari", Evidence: "We test for drift weekly. private@example.org"}}
	for _, tc := range []struct {
		out    string
		choice int
	}{
		{`{"choice":2,"question":"how often do you retest after the baseline shifts?"}`, 2},
		{`{"choice":0,"question":""}`, 0},
		{`{"choice":3,"question":"which test wins?"}`, -1},
		{`{"choice":1,"question":"what do you make of this @friend?"}`, -1},
		{`{"choice":2,"question":"what about https://example.com?"}`, -1},
	} {
		ai := creativeFixture(t, tc.out, "linkedin_invitation_question", "benchmarks slow", "drift weekly", "Short sentences", "List order is irrelevant")
		v, err := ai.Invite(context.Background(), b, people)
		if tc.choice < 0 && err == nil || tc.choice >= 0 && (err != nil || v.Choice != tc.choice) {
			t.Fatal(tc, v, err)
		}
	}
}
func TestCreativeFreshVisual(t *testing.T) {
	skipLegacyContract(t)
	b := Brief{Kind: "post", Previous: "Our GPU bill doubled. sk-SECRET_LEAK", Style: "Deadpan."}
	alt := "A dollar hides under the table."
	d := Draft{Body: "This field must be ignored.", Title: "Metered parking", Punchline: "The GPU bought the garage.", ImagePrompt: "A GPU meter devours a car.", Alt: "A parking meter eats the car next to it."}
	for i, s := range []string{d.Alt, alt, "Write me at private@example.org."} {
		d.Alt = s
		data, _ := json.Marshal(d)
		ai := creativeFixture(t, string(data), "new_visual", alt, b.Style, "GPU bill doubled")
		got, err := ai.NewVisual(context.Background(), b, alt)
		if i == 0 && (err != nil || got.Title != d.Title || got.Body != "" || got.Alt != s) || i > 0 && err == nil {
			t.Fatal(i, got, err)
		}
	}
}
func TestCreativeAvoidRepeatedThoughts(t *testing.T) {
	skipLegacyContract(t)
	b := Brief{Kind: "post", Title: "GPU rental", Recent: []string{"We used yesterday to compare costs. https://hidden.example.org"}}
	d := Local(b)
	data, _ := json.Marshal(d)
	ai := creativeFixture(t, string(data), "recent", "yesterday to compare costs", "Decide whether this would repeat")
	if _, err := ai.Write(context.Background(), b); err != nil {
		t.Fatal(err)
	}
}

func TestCreativeReactionChoice(t *testing.T) {
	skipLegacyContract(t)
	posts := []string{"What would a public test look like? sk-SECRET_LEAK", "The team finally shipped today."}
	for _, tc := range []struct {
		out   string
		count int
	}{
		{`{"choices":[]}`, 0},
		{`{"choices":[{"post":2,"reaction":"Celebrate","reason":"The launch marks a real milestone."}]}`, 1},
		{`{"choices":[{"post":3,"reaction":"Celebrate","reason":"The launch marks a real milestone."}]}`, -1},
		{`{"choices":[{"post":2,"reaction":"Dislike","reason":"The launch marks a real milestone."}]}`, -1},
		{`{"choices":[{"post":1,"reaction":"Like","reason":"The example is useful."},{"post":1,"reaction":"Funny","reason":"The joke lands."}]}`, -1},
	} {
		ai := creativeFixture(t, tc.out, "linkedin_reactions", "finally shipped", "No quota")
		choices, err := ai.Reactions(context.Background(), posts, "Short sentences.", 2)
		if tc.count < 0 && err == nil || tc.count >= 0 && (err != nil || len(choices) != tc.count) {
			t.Fatal(tc, choices, err)
		}
	}
}
