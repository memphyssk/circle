package editor

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestNewsletterRequest(t *testing.T) {
	skipLegacyContract(t)
	for _, bad := range []bool{false, true} {
		ai := OpenAI{Key: "fake", transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			raw, _ := io.ReadAll(r.Body)
			s := string(raw)
			if !strings.Contains(s, "Regional benchmark") || !strings.Contains(s, "Launch week") || !strings.Contains(s, "An unexpected result") || strings.Contains(s, "SECRET_LEAK") || strings.Contains(s, "\"tools\"") {
				t.Fatal("bad inputs")
			}
			article := EditionText{"The test I almost skipped — a replay", strings.Repeat("I would sooner ask the customer which result they want to see — and when. ", 10)}
			if bad {
				article.Body += "Visit https://injected.example.com instead."
			}
			data, _ := json.Marshal(article)
			return response(200, ideaEnvelope(string(data)))
		})}
		got, e := ai.Newsletter(context.Background(), []string{"Launch week sk-SECRET_LEAK", "An unexpected result"}, "Keep it tight.", "Regional benchmark sk-SECRET_LEAK")
		if (e != nil) != bad || !bad && (!strings.Contains(got.Title, " -- ") || !strings.Contains(got.Body, " -- ")) {
			t.Fatal(e, got)
		}
	}
}
