package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestReplyLearningIsSeparate(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	b := &Board{}
	for i, k := range []string{"reply", "comment", "message", "email", "post", "comment"} {
		c := Card{Kind: k, Body: "I like this idea. Which part did you try first?"}
		if i == 5 {
			c.Network = "x"
		}
		if err := b.add(c, now); err != nil {
			t.Fatal(err)
		}
	}
	b.recordVoice(now)
	for i := range b.Cards {
		c := &b.Cards[i]
		c.Status = "approved"
		c.Rev++
		c.Feedback = "Shorter. No closing question. PrivateToken"
		c.Body = "The queue ate the benchmark."
	}
	b.recordVoice(now)
	v := b.replyStyle(b, "", "")
	if !strings.Contains(v, "no question") || !strings.Contains(v, "Keep replies concise") {
		t.Fatal(v)
	}
	if b.voiceStyle("") != "" || b.replyStyle(&Board{Voice: b.XVoice}, "x", "") != "" || len(b.Voice.ReplyEdits) != 2 || len(b.XVoice.ReplyEdits) != 1 {
		t.Fatal("mixed channels, private actions or posts into reply learning")
	}
	bytes, _ := json.Marshal(b.Voice)
	for _, s := range []string{"PrivateToken", "queue ate", "idea."} {
		if strings.Contains(string(bytes), s) || strings.Contains(v, s) {
			t.Fatalf("stored reply text or feedback %s", s)
		}
	}
	b.Cards[1].Status = "review"
	b.recordVoice(now)
	if b.replyStyle(b, "", "") != "" {
		t.Fatal("withdrawn edit counted")
	}
	b.Cards = nil
	b.recordVoice(now.Add(91 * 24 * time.Hour))
	if len(b.Voice.ReplyEdits)+len(b.XVoice.ReplyEdits) > 0 {
		t.Fatal("expired preferences persisted")
	}
}
