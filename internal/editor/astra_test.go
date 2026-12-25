package editor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestPlanStream(t *testing.T) {
	b := Brief{Title: "Testing code"}
	d := Local(b)
	plan := func(context.Context) (string, error) { return "plan", nil }
	var token string
	var count int
	var blocked string
	var stream string
	status := 200
	ai := OpenAI{Key: "project", PlanToken: plan, PlanBlocked: func(msg string) { blocked = msg }, transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		count++
		token = req.Header.Get("Authorization")
		if req.URL.Path == "/v1/responses" {
			var data map[string]any
			if json.NewDecoder(req.Body).Decode(&data) != nil || data["model"] != "gpt-6.3-astra" || data["store"] != false || data["stream"] != true || data["max_output_tokens"] != nil || len(data["input"].([]any)) != 1 || token != "Bearer plan" {
				t.Fatal("wrong plan request")
			}
		}
		return response(status, stream)
	})}
	stream = "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":" + success(d) + "}\n\n"
	got, err := ai.Write(context.Background(), b)
	if err != nil || got.Body != d.Body {
		t.Fatalf("bad draft %v", err)
	}
	delta, _ := json.Marshal(d)
	line, _ := json.Marshal(map[string]string{"type": "response.output_text.delta", "delta": string(delta)})
	stream = "data: " + string(line) + "\n\n"
	if _, err := ai.Write(context.Background(), b); err == nil {
		t.Fatal("accepted truncated stream")
	}
	stream += "data: {\"type\":\"response.completed\"}\n\n"
	if got, err = ai.Write(context.Background(), b); err != nil || got.Body != d.Body {
		t.Fatalf("delta completion %v", err)
	}
	stream = "data: {\"type\":\"response.failed\",\"response\":{\"error\":{\"code\":\"subscription_sharing_usage_limit_exceeded\",\"message\":\"SECRET\"}}}\n"
	if _, err = ai.Write(context.Background(), b); err == nil || blocked == "" || strings.Contains(err.Error(), "SECRET") {
		t.Fatal("quota block", err)
	}
	status = 401
	blocked = ""
	if _, err = ai.Write(context.Background(), b); err == nil || blocked == "" || count != 5 {
		t.Fatal("unexpected retry")
	}
	ai.PlanToken = func(context.Context) (string, error) { return "", errors.New("stop") }
	if _, err = ai.Write(context.Background(), b); err == nil || count != 5 {
		t.Fatal("silent billing fallback")
	}
	_, _ = ai.Image(context.Background(), d)
	if count != 6 || token != "Bearer project" {
		t.Fatal("image credentials")
	}
}
