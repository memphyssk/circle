package editor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func referralResult(choice int, body, why string) string {
	raw, _ := json.Marshal(Recommendation{Choice: choice, Body: body, Why: why})
	return string(raw)
}

const (
	referralRequest = "We still lose a few writes every time we promote a replica."
	referralAnswer  = "I'd compare the commit positions first. [person] traced the same gap to a lagging replica."
	referralReason  = "The write loss during promotion matches their public account of replication lag."
)

func TestRecommendVoiceEvidenceAndPrivacy(t *testing.T) {
	skipLegacyContract(t)
	b := Brief{
		Kind: "comment", Summary: referralRequest + " private@example.org", Tier1: true,
		Previous: "I'd compare the commit positions first.", Style: "Dry technical wit. sk-SECRET_LEAK",
		Feedback:   "Keep it short and mention the replication gap.",
		Samples:    []string{"What exactly did the replica acknowledge? https://hidden.example.org"},
		Thread:     []string{"Author says the dashboard shows zero lag."},
		Evidence:   []string{"A synchronous commit can wait for remote flush."},
		Activity:   []string{"Reply about replay delay during weekend operations."},
		Background: []string{"SECRET_LEAK"}, URL: "https://hidden.example.org",
		ResearchKey: "SECRET_LEAK", Source: "SECRET_LEAK", Title: "SECRET_LEAK",
	}
	people := []PublicVoice{
		{Name: "Redacted", Evidence: "private@example.org"},
		{Name: "Ada Lee", Evidence: "I traced missing writes during promotion to replica lag. sk-SECRET_LEAK",
			Activity: []string{"Discussed WAL replay in another thread. https://hidden.example.org"}},
	}
	ai := creativeFixture(t, referralResult(2, strings.Replace(referralAnswer, " first.", " first —", 1), referralReason),
		"public_recommendation", `"strict":true`, `"additionalProperties":false`, `"enum":[0,2]`,
		"implicit requests", "who to hire", "engagement bait", "sensitive or private", "public evidence",
		"availability", "literal [person]", "Tier 1 relationship", "smart, witty friend", "Dry technical wit",
		referralRequest, b.Previous, b.Feedback, "want the tag removed", "What exactly did the replica acknowledge?", "dashboard shows zero lag",
		"remote flush", "weekend operations", "Ada Lee", "missing writes during promotion", "WAL replay",
	)
	got, err := ai.Recommend(context.Background(), b, people)
	if err != nil || got.Choice != 2 || got.Body != strings.Replace(referralAnswer, " first.", " first --", 1) || got.Why != referralReason {
		t.Fatal(got, err)
	}
	if !strings.HasSuffix(people[1].Evidence, "sk-SECRET_LEAK") || !strings.HasSuffix(b.Samples[0], "hidden.example.org") {
		t.Fatal("modified an input while redacting the model request")
	}
}

func TestRecommendOptionalReply(t *testing.T) {
	skipLegacyContract(t)
	b := Brief{Network: "x", Kind: "reply", Summary: referralRequest}
	people := []PublicVoice{{Name: "ada_db", Evidence: "I measured write loss on promotion during replica lag."}}
	expected := Recommendation{Choice: 1, Body: referralAnswer, Why: referralReason, Plain: "I'd compare commit positions before promoting the replica."}
	raw, _ := json.Marshal(expected)
	ai := creativeFixture(t, string(raw), "ada_db", "previous is empty", "standalone English reply")
	got, err := ai.Recommend(context.Background(), b, people)
	if err != nil || got != expected {
		t.Fatal(got, err)
	}
	for _, invalid := range []string{"", "Ask [person] about the lag.", "Ask @ada_db about the lag.", "See the example.net page.", strings.Repeat("the ", 71)} {
		expected.Plain = invalid
		raw, _ := json.Marshal(expected)
		ai = creativeFixture(t, string(raw))
		if got, err := ai.Recommend(context.Background(), b, people); !errors.Is(err, errReferral) || got != (Recommendation{}) {
			t.Fatal("invalid plain reply", invalid, got, err)
		}
	}
	ai = creativeFixture(t, `{"choice":0,"body":"","why":"","plain":""}`)
	if got, err := ai.Recommend(context.Background(), b, people); err != nil || got != (Recommendation{}) {
		t.Fatal(got, err)
	}
	b.Previous = "Try checking the replica's write position."
	ai = creativeFixture(t, referralResult(0, "", ""), b.Previous)
	if got, err := ai.Recommend(context.Background(), b, people); err != nil || got != (Recommendation{}) {
		t.Fatal(got, err)
	}
}

func TestRecommendNoModelCall(t *testing.T) {
	skipLegacyContract(t)
	ai := OpenAI{Key: "fake", transport: roundTrip(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected model request")
		return nil, nil
	})}
	b := Brief{Network: "x", Kind: "reply", Summary: referralRequest}
	people := []PublicVoice{{Name: "ada_db", Evidence: "Tested replica lag."}}
	for _, invalid := range [][]PublicVoice{nil, {{Name: "ada_db"}}, {{Name: "@bad", Evidence: "Tested replica lag."}}, {{Name: "ada_db", Evidence: "private@example.org"}}} {
		if got, err := ai.Recommend(context.Background(), b, invalid); err != nil || got != (Recommendation{}) {
			t.Fatal(got, err)
		}
	}
	if got, err := ai.Recommend(context.Background(), Brief{Kind: "reply", Summary: "private@example.org"}, people); err != nil || got != (Recommendation{}) {
		t.Fatal(got, err)
	}
	for _, invalid := range []Brief{{Kind: "email", Summary: referralRequest}, {Kind: "post", Summary: referralRequest}, {Network: "threads", Kind: "comment", Summary: referralRequest}} {
		if _, err := ai.Recommend(context.Background(), invalid, people); err == nil {
			t.Fatal("accepted unsupported destination", invalid)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ai.Recommend(ctx, b, people); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestRecommendRejectsInvalidOutput(t *testing.T) {
	skipLegacyContract(t)
	b := Brief{Kind: "reply", Network: "linkedin", Summary: referralRequest, Previous: "Check for lag during promotion."}
	activity := "We always run a chaos test on the last Saturday in September."
	people := []PublicVoice{{Name: "Ada Lee", Evidence: "I traced missing writes to a lagging replica.", Activity: []string{activity}},
		{Name: "Redacted", Evidence: "private@example.org"}}
	bad := []string{
		`{}`, `{"choice":0,"body":""}`, `{"choice":0,"body":null,"why":""}`,
		`{"choice":0,"choice":0,"body":"","why":""}`, `{"choice":0,"body":"","why":"","name":"Ada"}`,
		`{"choice":0,"body":"","why":""}{}`, referralResult(0, "", referralReason),
		referralResult(0, referralAnswer, ""), referralResult(-1, referralAnswer, referralReason),
		referralResult(2, referralAnswer, referralReason), referralResult(3, referralAnswer, referralReason),
	}
	for _, body := range []string{
		"No need to check.", "[person]", "Look at [person] and [person].", "Try [person]foo for advice.",
		"Try a[person] for advice.", "Try [person] and [other].", "Ask [person] and @another.",
		"Ask [person] at https://example.net", "Ask [person] at example.net", "Ask [person] on 212-555-0182.",
		"Ask [person] with sk-fakeabc123", "Я бы спросил [person].", "[person] " + activity,
	} {
		bad = append(bad, referralResult(1, body, referralReason))
	}
	for _, why := range []string{"", "As [person] shows.", "Try @another for help.", "See the example.net page.", activity, strings.Repeat("the ", 61)} {
		bad = append(bad, referralResult(1, referralAnswer, why))
	}
	for _, out := range bad {
		ai := creativeFixture(t, out)
		if got, err := ai.Recommend(context.Background(), b, people); !errors.Is(err, errReferral) || got != (Recommendation{}) {
			t.Errorf("accepted %q, got %#v %v", out, got, err)
		}
	}
}

func TestRecommendLengthAfterMention(t *testing.T) {
	skipLegacyContract(t)
	for _, tc := range []struct {
		network, name string
		limit         int
	}{{"x", "replica_engine", 280}, {"linkedin", "Ada Lovelace", 1250}, {"", "Ada Lovelace", 1250}} {
		b := Brief{Kind: "comment", Network: tc.network, Summary: referralRequest, Previous: "Check for lag during promotion."}
		people := []PublicVoice{{Name: tc.name, Evidence: "I measured replica lag during promotion."}}
		// The emoji costs two units in both X weight and UTF-16. The tag is
		// longer than the marker, so measuring only the template is wrong.
		prefix := "Ask [person] about the lag. "
		body := prefix + "🧪" + strings.Repeat("a", tc.limit-len(strings.Replace(prefix, "[person]", "@"+tc.name, 1))-2)
		for i, candidate := range []string{body, body + "a"} {
			got, err := creativeFixture(t, referralResult(1, candidate, referralReason)).Recommend(context.Background(), b, people)
			if i == 0 && (err != nil || got.Body != candidate) || i == 1 && !errors.Is(err, errReferral) {
				t.Fatal(tc, i, got, err)
			}
		}
	}
}
