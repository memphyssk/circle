package editor

import (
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCreativeInvitationChoice")
}
func TestCreativeFreshVisual(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCreativeFreshVisual")
}
func TestCreativeAvoidRepeatedThoughts(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCreativeAvoidRepeatedThoughts")
}

func TestCreativeReactionChoice(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCreativeReactionChoice")
}
