package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestVoiceExamples(t *testing.T) {
	b := Board{Samples: strings.Join([]string{
		"When the tests pass, do you trust the result?",
		"I check our customer conversations before celebrating.",
		"I CHECK OUR CUSTOMER CONVERSATIONS BEFORE CELEBRATING.",
		"Reposted from someone else who is on the team",
		"From: A colleague with a forwarded message",
		"Да, это короткое предложение на русском языке.",
		"“What did the original author say here?”",
	}, "\n\n")}
	r := b.voiceReport()
	if r.Samples != 2 || r.Skipped != 5 || r.FirstPerson != 1 || r.Confidence != "Low" || r.QuestionEnds != 1 || r.MedianWords != 8 || r.SentenceWords != 8 {
		t.Fatalf("profile: %+v", r)
	}
	if b.voiceStyle("Use warmth.") != "Use warmth." {
		t.Fatal("few examples changed the prompt")
	}
	b.Samples += "\n\nWhat is the best use of a checklist?\n\nMy biggest concern is the review.\n\nOne thing I would change today."
	if b.voiceReport().Confidence != "Moderate" || !strings.Contains(b.voiceStyle("Use warmth."), "5 original samples") || strings.Contains(b.voiceStyle(""), "customer conversations") {
		t.Fatal(b.voiceReport(), b.voiceStyle(""))
	}
	b.Samples = ""
	if b.voiceReport().Samples != 0 || b.voiceStyle("") != "" {
		t.Fatal("old sample metrics survived")
	}
}

func TestVoiceApprovals(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	var b Board
	for _, k := range []string{"post", "post", "email", "reply", "message", "post"} {
		if err := b.add(Card{Kind: k, Body: "An absolute masterpiece of meetings.\n\nWhat should we do today?"}, now); err != nil {
			t.Fatal(err)
		}
	}
	b.recordVoice(now)
	for i := range b.Cards {
		x := &b.Cards[i]
		x.Rev++
		x.Body = "I would skip the meeting."
		x.Feedback = "Shorten. More sarcastic. NeverSentValue."
		x.Status = "approved"
		if i == 1 {
			x.Status = "review"
		}
		if i == 5 {
			x.Status = "denied"
		}
	}
	b.recordVoice(now)
	b.recordVoice(now)
	r := b.voiceReport()
	if r.Edits != 1 || len(r.Preferences) != 0 {
		t.Fatal("learned unapproved edits", r)
	}
	b.Cards[1].Status = "approved"
	b.recordVoice(now)
	got := b.voiceStyle("Keep it personal.")
	for _, label := range []string{"concise", "no question", "one paragraph", "dry humor"} {
		if !strings.Contains(got, label) {
			t.Fatal(label, got)
		}
	}
	data, err := json.Marshal(b.Voice)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"NeverSentValue", "skip the meeting", "absolute masterpiece"} {
		if strings.Contains(string(data), secret) || strings.Contains(got, secret) {
			t.Fatal("stored or repeated raw text")
		}
	}
	b.Cards[1].Status = "review"
	b.recordVoice(now)
	if b.voiceReport().Edits != 1 || b.voiceStyle("") != "" {
		t.Fatal("cancelled approval retained", b.voiceReport())
	}
	b.Cards = nil
	b.recordVoice(now.Add(24 * time.Hour))
	if b.voiceReport().Edits != 1 {
		t.Fatal("lost edit at midnight")
	}
	b.recordVoice(now.Add(91 * 24 * time.Hour))
	if b.voiceReport().Edits != 0 {
		t.Fatal("expired votes remain")
	}
}

func TestVoiceAdjustmentWithoutNewText(t *testing.T) {
	var b Board
	now := time.Now()
	_ = b.add(Card{Kind: "post", Body: "I check before I ship."}, now)
	b.recordVoice(now)
	b.Cards[0].Rev++
	b.Cards[0].At = now.Add(time.Hour).UnixMilli()
	b.Cards[0].Status = "approved"
	b.recordVoice(now)
	if b.voiceReport().Edits != 0 {
		t.Fatal("rescheduling counted as a writing change")
	}
}
