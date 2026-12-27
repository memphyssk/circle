package editor

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestThreadsTextOnly(t *testing.T) {
	skipLegacyContract(t)
	text := "Are we measuring the right thing? "
	edge := text + strings.Repeat("x", 496-len(text)) + "🎉"
	if ThreadsWeight(edge) != 500 || !ThreadsValid(edge) || ThreadsValid(edge+"?") || ThreadsValid(text+"https://example.org") || ThreadsValid(text+"@user") {
		t.Fatal("invalid Threads text rules")
	}
	if err := checkDraft(Draft{Body: text + "Which signal would you keep?", Reason: "A question for readers."}, Brief{Network: "threads", Kind: "post"}); err != nil {
		t.Fatal(err)
	}
}

func TestThreadsWriterHasNoImageOrPublicLink(t *testing.T) {
	ai := OpenAI{Key: "fake", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(req.Body)
		if !strings.Contains(string(raw), "Threads text-only") || strings.Contains(string(raw), "example.org") {
			t.Fatal("wrong Threads writer input")
		}
		return response(200, success(Draft{Body: "Which part of onboarding would you delete first?", Reason: "A concrete design question.", ImagePrompt: "Unused", Alt: "Unused", Comment: "https://example.org"}))
	})}
	d, err := ai.Write(context.Background(), Brief{Kind: "post", Network: "threads", Title: "Design choices", URL: "https://example.org"})
	if err != nil || d.ImagePrompt != "" || d.Alt != "" || d.Comment != "" || !ThreadsValid(d.Body) {
		t.Fatalf("wrong text-only draft %+v %v", d, err)
	}
}
