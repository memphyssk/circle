package editor

import (
	"strings"
	"testing"
)

func TestXWeightLimitsAndBoundaries(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXWeightLimitsAndBoundaries")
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXCloudBoundToDestinationAndSource")
}
