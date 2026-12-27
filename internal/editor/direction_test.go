package editor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestDirectionLocal(t *testing.T) {
	skipLegacyContract(t)
	keep := Direction{Destination: "keep", Artwork: "keep", Mention: "keep", Clock: "keep", Reaction: "keep", Shape: "keep"}
	write := keep
	write.Rewrite = true
	for _, tc := range []struct {
		in   string
		want Direction
	}{
		{"make this an X thread", Direction{"x", "keep", "keep", "keep", "keep", "thread", true}},
		{"Could you turn this comment into a broader LinkedIn post?", Direction{"linkedin", "keep", "keep", "keep", "keep", "keep", true}},
		{"Use LinkedIn instead.", Direction{"linkedin", "keep", "keep", "keep", "keep", "keep", true}},
		{"Please switch from LinkedIn to Threads", Direction{"threads", "keep", "keep", "keep", "keep", "keep", true}},
		{"Please make this a more nuanced post for LinkedIn", Direction{"linkedin", "keep", "keep", "keep", "keep", "keep", true}},
		{"Use LinkedIn, remove the tag and make the image funnier", Direction{"linkedin", "refresh", "remove", "keep", "keep", "keep", true}},
		{"Turn this thread into a single X post.", Direction{"x", "keep", "keep", "keep", "keep", "single", true}},
		{"Publish at 4 pm", Direction{"keep", "keep", "keep", "16:00", "keep", "keep", false}},
		{"Schedule this for 12:20 a.m.", Direction{"keep", "keep", "keep", "00:20", "keep", "keep", false}},
		{"Publish on X at four p.m.", Direction{"x", "keep", "keep", "16:00", "keep", "keep", true}},
		{"Post at 12 pm", Direction{"keep", "keep", "keep", "12:00", "keep", "keep", false}},
		{"Move it to 23:59 instead", Direction{"keep", "keep", "keep", "23:59", "keep", "keep", false}},
		{"On approval", Direction{"keep", "keep", "keep", "now", "keep", "keep", false}},
		{"Send it on approval", Direction{"keep", "keep", "keep", "now", "keep", "keep", false}},
		{"Clear the schedule", Direction{"keep", "keep", "keep", "now", "keep", "keep", false}},
		{"Make image funnier", Direction{"keep", "refresh", "keep", "keep", "keep", "keep", false}},
		{"Redo the illustration and tag a relevant contact.", Direction{"keep", "refresh", "suggest", "keep", "keep", "keep", false}},
		{"Don't tag anyone", Direction{"keep", "keep", "remove", "keep", "keep", "keep", false}},
		{"Love instead", Direction{"keep", "keep", "keep", "keep", "Love", "keep", false}},
		{"React with Insightful instead of Like", Direction{"keep", "keep", "keep", "keep", "Insightful", "keep", false}},
		{"Shorter", write},
		{"Make it more interesting for CFOs", write},
		{"I would love the tone to be funnier", write},
		{"I saw this post on LinkedIn. Make it broader.", write},
		{"Don't turn it into an X thread", write},
		{"Don't remove the tag", write},
		{"Do not use Threads", write},
		{"Use X or Threads", write},
		{"Use X and switch to LinkedIn", write},
		{"Keep the image, only change the writing", write},
		{"Rewrite for LinkedIn audiences", write},
		{"Add the phrase “post on Threads”", write},
		{"Use X as an example", write},
		{"Don't publish now", write},
		{"Change the date in paragraph one to 4pm", write},
		{"Post at 00:87", write},
		{"Post at 4", write},
		{"Post tomorrow at 4 pm", write},
		{"", keep},
	} {
		if got := LocalDirection(tc.in); got != tc.want {
			t.Errorf("%q => %+v, want %+v", tc.in, got, tc.want)
		}
	}
}

func TestDirectionWriterRoutes(t *testing.T) {
	skipLegacyContract(t)
	for _, plan := range []bool{false, true} {
		var output string
		a := OpenAI{Key: "fake-key-for-test"}
		auth := "Bearer fake-key-for-test"
		if plan {
			a.PlanToken = func(ctx context.Context) (string, error) { return "mock-plan-secret", nil }
			auth = "Bearer mock-plan-secret"
		}
		a.transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			buf, _ := io.ReadAll(req.Body)
			body := string(buf)
			if req.Header.Get("Authorization") != auth || !strings.Contains(body, `"strict":true`) || !strings.Contains(body, `"store":false`) || strings.Contains(body, `"tools":`) {
				t.Fatal("wrong request")
			}
			for _, forbidden := range []string{"fake-key-for-test", "mock-plan-secret", "example.org", "@hidden", "sk-private123"} {
				if strings.Contains(body, forbidden) {
					t.Fatalf("sent %s", forbidden)
				}
			}
			if strings.Contains(output, `"posts"`) {
				for _, want := range []string{"revised_x_thread", "Our review process", "Are tests enough", "emphasize friction", "Use a dry tone", "The reviewer clock excludes CI"} {
					if strings.Count(body, want) != 1 {
						t.Errorf("%s missing or repeated", want)
					}
				}
			} else if !strings.Contains(body, "review_direction") || !strings.Contains(body, "Make this an X thread") {
				t.Error("missing the review instruction")
			}
			result := ideaEnvelope(output)
			if plan {
				result = "data: {\"type\":\"response.completed\",\"response\":" + result + "}\n\n"
			}
			return response(200, result)
		})
		ctx := context.Background()
		output = `{"destination":"x","shape":"thread","mention":"keep","clock":"16:00","artwork":"refresh","reaction":"keep","rewrite":true}`
		inst := "Make this an X thread and redesign the artwork. Publish at 4 pm. @hidden https://example.org sk-private123"
		for _, kind := range []string{"post", "comment", "discussion"} {
			got, err := a.Interpret(ctx, inst, kind, "")
			if err != nil || got.Destination != "x" || got.Shape != "thread" || !got.Rewrite || got.Clock != "16:00" || got.Artwork != "refresh" {
				t.Fatal(kind, got, err)
			}
		}
		b := Brief{Network: "x", Previous: "Our review process is under scrutiny.", Style: "Use a dry tone. fake-key-for-test", Feedback: "emphasize friction", Evidence: []string{"The reviewer clock excludes CI. @hidden https://example.org"}, Source: "https://example.org", URL: "https://example.org", Summary: "Credit @hidden", Samples: []string{"How would you review it? sk-private123"}}
		prior := []string{b.Previous, "Are tests enough for this review?"}
		output = `{"posts":["Review time is a poor proxy for quality — timing stops before deployment.","What would you measure alongside review speed?"]}`
		got, err := a.RewriteThread(ctx, b, prior)
		if err != nil || len(got) != 2 || got[0] != "Review time is a poor proxy for quality -- timing stops before deployment." || prior[0] != b.Previous || b.Samples[0] != "How would you review it? sk-private123" {
			t.Fatal(got, err)
		}
	}
}

func TestDirectionStrictResult(t *testing.T) {
	skipLegacyContract(t)
	var raw string
	a := OpenAI{Key: "fixture", transport: roundTrip(func(*http.Request) (*http.Response, error) { return response(200, ideaEnvelope(raw)) })}
	base := `{"destination":"keep","artwork":"keep","mention":"keep","clock":"keep","reaction":"keep","shape":"keep","rewrite":true}`
	for _, bad := range []string{
		`{}`, `null`, base + base, strings.Replace(base, `"rewrite":true`, `"rewrite":null`, 1),
		strings.Replace(base, `"rewrite":true`, `"rewrite":false,"rewrite":true`, 1),
		strings.Replace(base, `"rewrite":true`, `"rewrite":true,"send":true`, 1),
		strings.Replace(base, `"rewrite":true`, `"rewrite":false`, 1),
		strings.Replace(base, `"destination":"keep"`, `"destination":"x"`, 1),
		strings.Replace(base, `"shape":"keep"`, `"shape":"thread"`, 1),
		strings.Replace(base, `"clock":"keep"`, `"clock":"now"`, 1),
		strings.Replace(base, `"clock":"keep"`, `"clock":"25:00"`, 1),
		strings.Replace(base, `"artwork":"keep"`, `"artwork":"delete"`, 1),
		strings.Replace(base, `"reaction":"keep"`, `"reaction":"Love"`, 1),
		strings.Replace(base, `"mention":"keep"`, `"mention":"@person"`, 1),
	} {
		raw = bad
		if _, err := a.Interpret(context.Background(), "Do not use X. Make it shorter.", "post", ""); !errors.Is(err, errDirectionOutput) {
			t.Errorf("accepted %s", bad)
		}
	}
	raw = strings.Replace(base, `"destination":"keep"`, `"destination":"x"`, 1)
	for _, kind := range []string{"message", "invitation", "reply", "email", "reaction"} {
		if _, err := a.Interpret(context.Background(), "Move this to X", kind, ""); !errors.Is(err, errDirectionOutput) {
			t.Fatalf("converted %s", kind)
		}
	}
}

func TestDirectionThreadValidation(t *testing.T) {
	skipLegacyContract(t)
	var output string
	a := OpenAI{Key: "fixture", transport: roundTrip(func(*http.Request) (*http.Response, error) { return response(200, ideaEnvelope(output)) })}
	b := Brief{Previous: "What makes a useful review?", Summary: "Why do so many teams still measure a good review in lines of code?"}
	first := "Why do we reward a quick review?"
	for _, bad := range [][]string{
		nil, {first}, {first, first}, {first, strings.ToLower(first) + "!"},
		{first, "Should we measure the time? https://example.org"},
		{first, "What would @someone measure?"},
		{first, "This is our proposal " + strings.Repeat("💡", 140)},
		{first, b.Summary},
		{first, "This & that", "The third idea", "Another one", "The fifth idea", "The last one"},
	} {
		buf, _ := json.Marshal(map[string][]string{"posts": bad})
		output = string(buf)
		if got, err := a.RewriteThread(context.Background(), b, nil); !errors.Is(err, errThreadDraft) || len(got) != 0 {
			t.Errorf("accepted %s", output)
		}
	}
}

func TestDirectionNoInvalidInputCalls(t *testing.T) {
	a := OpenAI{Key: "fixture", transport: roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected request"); return nil, nil })}
	for _, instr := range []string{"", "   ", strings.Repeat("🎙", 1501), "one\x00two"} {
		if _, e := a.Interpret(context.Background(), instr, "post", ""); !errors.Is(e, errDirectionInput) {
			t.Fatal(e)
		}
	}
	if _, e := a.RewriteThread(context.Background(), Brief{}, nil); !errors.Is(e, errThreadDraft) {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := a.Interpret(ctx, "shorter", "post", ""); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if _, e := a.RewriteThread(ctx, Brief{}, nil); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
