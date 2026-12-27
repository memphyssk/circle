package editor

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestThreadsTextOnly(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestThreadsTextOnly")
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
