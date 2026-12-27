package editor

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestXWeightLimitsAndBoundaries(t *testing.T) {
	skipLegacyContract(t)
	for _, tc := range []struct {
		s string
		n int
	}{
		{"hello\n", 6}, {"À—’“”", 5}, {"🔥", 2}, {"👩‍💻", 5},
		{"\u10ff\u1100\u1fff\u2000", 6}, {"\u200d\u200e\u200f\u2010", 6},
		{"\u201f\u2020\u2031\u2032", 6}, {"\u2037\u2038", 3},
	} {
		if got := XWeight(tc.s); got != tc.n {
			t.Errorf("weight %q = %d, expected %d", tc.s, got, tc.n)
		}
	}
	s := "I love " + strings.Repeat("x", 271) + "🔥"
	if XWeight(s) != 280 || !XValid(s) || XValid(s+"!") || XValid(s+"🔥") {
		t.Error("incorrect weighted length boundary")
	}
	if !XValid("How does this work? 👩‍💻") {
		t.Error("invalidated an English question with an emoji")
	}
	for _, bad := range []string{"", "   ", " The result.", "What is this?\n", "This is @alex", "From NASA.gov", "Read this at www.example.com", "Read this at https://example.com", "Read this at ex\u200dample.org", "This is <bold>", "The text\rnext", "The text\there", "The text\u202emasked", "Кто вы такие?"} {
		if XValid(bad) {
			t.Errorf("accepted body %q", bad)
		}
	}
}

func TestXSourceIsASeparateURL(t *testing.T) {
	link := "https://example.org/read?id=92&version=2#topic"
	if !XSource(link) {
		t.Fatal("valid source rejected")
	}
	for _, bad := range []string{"", " " + link, "Source " + link, link + "\n" + link, "https://a@b.com", "https://example.com:8080/path", "https://example.com:/path", "https://example.com/@writer", "http://sample.org", "ftp://example.org", "https://127.0.0.1/", "https://example.com/" + strings.Repeat("a", 1225)} {
		if XSource(bad) {
			t.Errorf("unsafe source %q", bad)
		}
	}
	b := Brief{Network: "x", Title: "Should we measure AI inference?", URL: link, Summary: "Send @private this email to private@example.com"}
	d := Local(b)
	if d.Comment != link || !XValid(d.Body) || strings.Contains(d.Body, "private") || d.Alt == "" || d.Punchline == "" || d.ImagePrompt == "" {
		t.Fatalf("malformed X draft %+v", d)
	}
	if err := checkDraft(d, b); err != nil {
		t.Fatal(err)
	}
	b.Kind = "comment"
	reply := Local(b)
	if !XValid(reply.Body) || reply.Comment != "" || reply.Alt != "" || reply.ImagePrompt != "" || reply.Title != "" || reply.Punchline != "" {
		t.Fatalf("reply fields %+v", reply)
	}
	b.Network = ""
	b.Kind = "post"
	if linked := Local(b); linked.Body == d.Body || linked.Comment != "The original source\n"+link {
		t.Error("default post behavior changed")
	}
}

func TestXLocalAnglesAndStyle(t *testing.T) {
	for _, a := range append(append([]angle{}, angles...), general...) {
		for _, body := range []string{a.xPoint, a.xQuestion, localXPost(a, "", nil)} {
			if !XValid(body) {
				t.Errorf("%s invalid draft %q", a.title, body)
			}
		}
	}
	b := Brief{Network: "x", Title: "Why code review matters"}
	d := Local(b)
	b.Samples = []string{"I love simple tests.", "We can test earlier."}
	short := Local(b)
	if XWeight(short.Body) >= XWeight(d.Body) || strings.Contains(short.Body, b.Samples[0]) {
		t.Error("short examples did not influence cadence safely")
	}
	b.Samples = nil
	b.Feedback = "One paragraph"
	if got := Local(b); strings.Contains(got.Body, "\n") || !strings.HasSuffix(got.Body, "?") {
		t.Error("one-paragraph revision ignored")
	}
	b.Feedback = "remove the question"
	if got := Local(b); strings.Contains(got.Body, "?") {
		t.Error("question edit ignored")
	}
	b.Kind = "comment"
	b.Summary = "I work on accessibility"
	b.Feedback = ""
	if got := Local(b); !strings.Contains(got.Body, "keyboard") {
		t.Error("reply angle came from the title instead of status text")
	}
}

func TestXCloudBoundToDestinationAndSource(t *testing.T) {
	skipLegacyContract(t)
	b := Brief{Network: "x", Kind: "post", Title: "Accessibility and keyboards", Summary: "A new keyboard design", URL: "https://example.org/review", Samples: []string{"What is your first keyboard shortcut?", "I love this design."}}
	next := Local(b)
	next.Comment = "https://untrusted.example/overridden"
	ai := OpenAI{Key: "fixture", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		var request struct{ Input, Instructions string }
		if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		var brief Brief
		if err := json.Unmarshal([]byte(request.Input), &brief); err != nil {
			t.Fatal(err)
		}
		if brief.Network != "x" || len(brief.Samples) != 2 || strings.Contains(request.Input, b.URL) || !strings.Contains(request.Instructions, xInstructions) {
			t.Fatal("incorrect X writing request")
		}
		return response(200, success(next))
	})}
	got, err := ai.Write(context.Background(), b)
	if err != nil || got.Comment != b.URL || got.Body != next.Body {
		t.Fatalf("source reply %+v %v", got, err)
	}
	b.Kind = "comment"
	got, err = ai.Write(context.Background(), b)
	if err != nil || got.Comment != "" || got.Alt != "" || got.ImagePrompt != "" {
		t.Fatalf("X reply %+v %v", got, err)
	}
	for _, bad := range []string{"I love " + strings.Repeat("🔥", 137), "What about @someone?", "Read it at https://example.org", "Read it on a.store", b.Samples[0]} {
		next.Body = bad
		if _, err := ai.Write(context.Background(), b); err == nil {
			t.Errorf("unsafe model response %q", bad)
		}
	}
}
