package app

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestTelegramScheduledBriefAndRestart(t *testing.T) {
	r, s, m := tgRig(t)
	r.st.Real.Review = ReviewPlan{Time: "12:15", Minutes: 1}
	if err := s.digest(false); err != nil || len(m.sent) != 0 {
		t.Fatal("alert before review time", err)
	}
	r.clock = r.clock.Add(15 * time.Minute)
	r.st.Telegram.Quiet = true
	if err := s.digest(false); err != nil || len(m.sent) != 0 {
		t.Fatal("muted push", err)
	}
	r.st.Telegram.Quiet = false
	if err := s.digest(false); err != nil {
		t.Fatal(err)
	}
	if len(m.sent) != 3 || r.st.Telegram.BriefDay != day(r.clock) || len(s.previews) != 1 {
		t.Fatal("expected summary, image and preview")
	}
	var saved State
	if err := r.store.Load(&saved); err != nil || saved.Telegram.BriefDay != day(r.clock) {
		t.Fatal("briefing marker not saved")
	}
	s.announced = nil
	s.nextDigest = time.Time{}
	if err := s.digest(false); err != nil || len(m.sent) != 3 {
		t.Fatal("duplicate push after restart")
	}
	s.nextSend = time.Time{}
	if err := s.digest(true); err != nil || len(m.sent) != 4 {
		t.Fatal("explicit summary blocked")
	}
}

func TestTelegramAdvancesAndSummarizes(t *testing.T) {
	r, s, m := tgRig(t)
	if err := r.st.Real.add(Card{Kind: "comment", Body: "My other draft.", Name: "Person", Account: fixtureAccount}, r.clock); err != nil {
		t.Fatal(err)
	}
	tgRefFor(t, s)
	tgRun(t, s, tgClick(s, "deny:test", 44))
	if msg := takeTG(t, m.sent)["text"].(string); !strings.Contains(msg, "Denied.") || !strings.Contains(msg, "My other draft.") {
		t.Fatal(msg)
	}
	if len(s.previews) != 1 {
		t.Fatal("next card not ready")
	}
	for key, ref := range s.previews {
		tgRun(t, s, tgClick(s, "deny:"+key, ref.message))
	}
	if msg := takeTG(t, m.sent)["text"].(string); !strings.Contains(msg, "Review complete") || !strings.Contains(msg, "2 denied") {
		t.Fatal(msg)
	}
	if len(s.previews) != 0 || len(r.frames) != 0 {
		t.Fatal("denied cards dispatched")
	}
}

func TestTelegramDiscussionIsManual(t *testing.T) {
	r, s, m := tgRig(t)
	url := "https://www.reddit.com/r/tooling/comments/abc123/"
	x := roamItem{ID: digest([]byte(url)), URL: url, Community: "r/tooling", Title: "How do you check reviews?", Checked: true, Published: r.clock.Add(-time.Hour).UnixMilli(), Excerpt: "What tools do you use?", Reply: "Compare the time spent fixing missed issues.", Rev: 1}
	r.st.Real.Cards = nil
	r.st.Real.Roam.Items = []roamItem{x}
	r.st.Real.queueDiscussions(r.clock)
	if len(s.queue().cards) != 1 {
		t.Fatal("discussion missing")
	}
	tgRun(t, s, tgUpdate{Message: tgIncoming(s.owner, "/next", r.clock)})
	if msg := takeTG(t, m.sent)["text"].(string); !strings.Contains(msg, "Manual posting") || !strings.Contains(msg, x.URL) || !strings.Contains(msg, x.Reply) {
		t.Fatal(msg)
	}
	m.publicReply = x.Reply
	for key, ref := range s.previews {
		tgRun(t, s, tgClick(s, "approve:"+key, ref.message))
	}
	r.check(t, "handoff", 0)
	if msg := takeTG(t, m.sent)["text"].(string); !strings.Contains(msg, "post it yourself") || !strings.Contains(msg, x.URL) {
		t.Fatal(msg)
	}
	if msg := takeTG(t, m.sent); msg["text"] != x.Reply || msg["protect_content"] != false {
		t.Fatal("copyable public reply missing")
	}
	if msg := takeTG(t, m.sent)["text"].(string); !strings.Contains(msg, "Manual replies ready") || strings.Contains(msg, "delivery results") {
		t.Fatal(msg)
	}
}

func TestTelegramVoiceIsBoundToPrompt(t *testing.T) {
	r, s, m := tgRig(t)
	r.st.Settings.AIKey = "fictional-project"
	r.st.Settings.OpenAI.Mode = "api"
	ref := tgRefFor(t, s)
	ref.adjust = "revise"
	s.prompt = &ref
	note := tgVoice{ID: "abc", Duration: 12, Size: 53}
	calls := 0
	filePath := "voice/file_42.oga"
	s.api.transport = overnightHTTP(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/sendMessage") {
			return m.RoundTrip(req)
		}
		calls++
		var body string
		switch req.URL.Host + req.URL.Path {
		case "api.telegram.org/bot" + tgTestToken + "/getFile":
			if req.Header.Get("Authorization") != "" || req.Method != "POST" {
				t.Fatal("credential mix-up")
			}
			var params Object
			if json.NewDecoder(req.Body).Decode(&params) != nil || params["file_id"] != "abc" {
				t.Fatal("wrong file request")
			}
			body = `{"ok":true,"result":{"file_id":"abc","file_path":"` + filePath + `"}}`
		case "api.telegram.org/file/bot" + tgTestToken + "/voice/file_42.oga":
			if req.Method != "GET" || req.Header.Get("Authorization") != "" {
				t.Fatal("wrong download request")
			}
			body = "OggS.....OpusHead....."
		case "api.openai.com/v1/audio/transcriptions":
			if req.Header.Get("Authorization") != "Bearer fictional-project" || req.Method != "POST" || strings.Contains(req.URL.String(), tgTestToken) {
				t.Fatal("incorrect transcription authorization")
			}
			f, h, e := req.FormFile("file")
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			raw, _ := io.ReadAll(f)
			if string(raw) != "OggS.....OpusHead....." || req.FormValue("model") != "gpt-transcribe" || h.Header.Get("Content-Type") != "audio/ogg" {
				t.Fatal("malformed audio upload")
			}
			body = `{"text":"Use a sharper angle and move this to X."}`
		default:
			t.Fatal("unexpected network call")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	msg := tgIncoming(s.owner, "", r.clock)
	msg.Voice = &note
	tgRun(t, s, tgUpdate{Message: msg})
	msg.Reply = &tgMessage{ID: ref.message, From: tgUser{ID: s.bot}}
	msg.Forward = json.RawMessage(`{}`)
	tgRun(t, s, tgUpdate{Message: msg})
	if calls != 0 || s.prompt == nil {
		t.Fatal("unbound or forwarded voice reached transcriber")
	}
	msg.Forward = nil
	if direction, err := s.voiceDirection(ref, note); err != nil || direction != "Use a sharper angle and move this to X." || calls != 3 {
		t.Fatal("voice did not decode", direction, err)
	}
	filePath = "../tokens"
	if _, err := s.voiceDirection(ref, note); err == nil || calls != 4 {
		t.Fatal("untrusted path downloaded")
	}
	note.Duration = 91
	if _, err := s.voiceDirection(ref, note); err == nil || calls != 4 {
		t.Fatal("oversized recording accepted")
	}
	note.Duration = 20
	r.st.Settings.OpenAI.Mode = "plan"
	tgRun(t, s, tgUpdate{Message: msg})
	if calls != 4 || s.prompt == nil {
		t.Fatal("plan charged a separate API project or lost adjustment prompt")
	}
	r.st.Settings.OpenAI.Mode = "api"
	r.st.Real.Cards[0].Rev++
	if _, err := s.voiceDirection(ref, note); err != ErrStale || calls != 4 {
		t.Fatal("stale revision uploaded recording")
	}
}

func TestTelegramFailedRevisionResurfacesDraft(t *testing.T) {
	r, s, m := tgRig(t)
	ref := tgRefFor(t, s)
	s.forget(ref.id)
	s.waiting = &ref
	r.busy["revise"] = true
	if err := s.digest(false); err != nil || len(m.sent) != 0 {
		t.Fatal("showed original while revision running")
	}
	delete(r.busy, "revise")
	if err := s.digest(false); err != nil {
		t.Fatal(err)
	}
	takeTG(t, m.sent)
	msg := takeTG(t, m.sent)["text"].(string)
	if !strings.Contains(msg, "couldn’t make that change") || !strings.Contains(msg, approvalPost().Body) || s.waiting != nil || len(s.previews) != 1 {
		t.Fatal("original not returned after failure")
	}
}

func TestTelegramDirectionChangesPlatformAndTime(t *testing.T) {
	skipLegacyContract(t)
	r, s, m := tgRig(t)
	r.st.Settings.XAccount = demoXAccount
	old := tgRefFor(t, s)
	tgRun(t, s, tgClick(s, "adjust:test", 44))
	if s.prompt == nil || len(s.previews) != 0 {
		t.Fatal("old preview survived an adjustment")
	}
	msg := tgIncoming(s.owner, "Move this to X and schedule at 4 pm.", r.clock)
	msg.Reply = &tgMessage{ID: s.prompt.message, From: tgUser{ID: s.bot, IsBot: true}}
	tgRun(t, s, tgUpdate{Message: msg})
	c := r.check(t, "review", 0)
	if c.ID != old.id || c.Rev != 2 || c.Account != demoXAccount || c.Network != "x" || c.Feedback != msg.Text || c.Body != approvalPost().Body || c.Comment != c.URL || c.At != r.clock.Add(4*time.Hour).UnixMilli() {
		t.Fatal("platform or time revision not applied")
	}
	if s.waiting != nil {
		s.nextSend = time.Time{}
		if err := s.digest(false); err != nil {
			t.Fatal(err)
		}
	}
	var last string
	for len(m.sent) > 0 {
		if text, ok := takeTG(t, m.sent)["text"].(string); ok {
			last = text
		}
	}
	if !strings.Contains(last, "X · post") || !strings.Contains(last, demoXAccount) || !strings.Contains(last, "16:00") || !strings.Contains(last, "version 2") || strings.Contains(last, msg.Text) {
		t.Fatal("wrong revised preview", last)
	}
	tgRun(t, s, tgClick(s, "approve:test", 44))
	r.check(t, "review", 0)
}
