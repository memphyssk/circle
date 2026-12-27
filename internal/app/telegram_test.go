package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/local/circle/internal/gmail"
)

const tgTestToken = "123456:TEST_token_for_circle_no_external_requests"
const tgTestActor int64 = 5000000999

// Only local calls. Use Bot API-shaped JSON for both the polling worker and
// outbound messages. A blocking poll must exit as soon as pairing ends.
type tgMock struct {
	updates     chan []tgUpdate
	polls       chan int64
	sent        chan Object
	webhook     bool
	fail        bool
	publicReply string
}

func newTGMock() *tgMock {
	return &tgMock{updates: make(chan []tgUpdate, 10), polls: make(chan int64, 10), sent: make(chan Object, 24)}
}
func (m *tgMock) RoundTrip(r *http.Request) (*http.Response, error) {
	if m.fail {
		return nil, errors.New("url error: " + r.URL.String())
	}
	if r.Method != "POST" || r.URL.Host != "api.telegram.org" || !strings.HasPrefix(r.URL.Path, "/bot"+tgTestToken+"/") {
		panic("unknown Telegram destination")
	}
	var result any
	var params Object
	method := path.Base(r.URL.Path)
	if method != "sendDocument" {
		if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
			panic(err)
		}
	}
	switch method {
	case "getMe":
		result = Object{"id": 123456, "username": "CircleTestBot", "is_bot": true}
	case "getWebhookInfo":
		hook := ""
		if m.webhook {
			hook = "https://example.invalid/"
		}
		result = Object{"url": hook}
	case "getUpdates":
		m.polls <- int64(params["offset"].(float64))
		select {
		case result = <-m.updates:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
	case "sendDocument", "sendMessage":
		if method == "sendDocument" {
			f, _, err := r.FormFile("document")
			if err != nil {
				panic(err)
			}
			doc, err := io.ReadAll(f)
			if err != nil {
				panic(err)
			}
			f.Close()
			params = Object{"image": doc, "protect_content": r.FormValue("protect_content") == "true"}
		}
		if params["protect_content"] != true && (m.publicReply == "" || params["text"] != m.publicReply || params["reply_markup"] != nil) {
			panic("unprotected Telegram preview")
		}
		m.sent <- params
		result = Object{"message_id": 44}
	case "answerCallbackQuery":
		result = true
	default:
		panic("unexpected method " + method)
	}
	body, _ := json.Marshal(Object{"ok": true, "result": result})
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
}

func tgIncoming(actor int64, text string, clock time.Time) *tgMessage {
	m := &tgMessage{From: tgUser{ID: actor}, Text: text, ID: 90, Date: clock.Unix()}
	m.Chat.ID, m.Chat.Type = actor, "private"
	return m
}

func takeTG[T any](t *testing.T, ch chan T) T {
	t.Helper()
	select {
	case data := <-ch:
		return data
	case <-time.After(4 * time.Second):
		t.Fatal("Telegram mock timeout")
		var v T
		return v
	}
}

func TestTelegramPairingAndDigest(t *testing.T) {
	r, _ := newApprovalRig(t, true, approvalPost())
	mock := newTGMock()
	r.telegram.transport = mock
	connect := Params{Live: true, Secret: tgTestToken}
	mock.webhook = true
	r.reject(t, "telegramConnect", connect)
	mock.webhook = false
	uri, err := r.Handle("telegramConnect", connect)
	if err != nil {
		t.Fatal(err)
	}
	link := uri.(string)
	nonce := strings.TrimPrefix(link, "https://t.me/CircleTestBot?start=")
	if len(nonce) != 32 {
		t.Fatal("wrong pairing link")
	}
	cancel := Params{Live: true}
	defer r.do(t, "telegramDisconnect", cancel)
	if takeTG(t, mock.polls) != 0 {
		t.Fatal("invalid offset")
	}
	m := tgIncoming(tgTestActor, "/start "+nonce, r.clock)
	group := *m
	group.Chat.Type = "group"
	other := tgIncoming(tgTestActor+1, "/start unknown", r.clock)
	mock.updates <- []tgUpdate{{ID: 21, Message: &group}, {ID: 22, Message: other}}
	if takeTG(t, mock.polls) != 23 || len(mock.sent) != 0 {
		t.Fatal("unpaired chat was answered")
	}
	mock.updates <- []tgUpdate{{ID: 23, Message: m}}
	data := takeTG(t, mock.sent)
	code := regexp.MustCompile(`\b[0-9]{6}\b`).FindString(data["text"].(string))
	if len(code) != 6 || data["chat_id"] != float64(tgTestActor) {
		t.Fatal("missing code")
	}
	if takeTG(t, mock.polls) != 24 {
		t.Fatal("poll offset was lost")
	}
	state, err := r.Handle("state", cancel)
	if err != nil {
		t.Fatal(err)
	}
	visible := state.(json.RawMessage)
	if bytes.Contains(visible, []byte(tgTestToken)) || bytes.Contains(visible, []byte(nonce)) || bytes.Contains(visible, []byte(`"`+code+`"`)) {
		t.Fatal("secret sent to UI state")
	}
	r.reject(t, "telegramConfirm", Params{Live: true, Secret: "bad"})
	if len(mock.sent) > 0 || r.st.Telegram.Token != "" {
		t.Fatal("confirmed before proof")
	}
	r.do(t, "telegramConfirm", Params{Live: true, Secret: code})
	if r.st.Telegram.Owner != tgTestActor || r.st.Telegram.Token != tgTestToken {
		t.Fatal("wrong owner")
	}
	var portable portableBoard
	if err := r.store.Load(&portable); err != nil {
		t.Fatal(err)
	}
	copy, _ := json.Marshal(portable)
	if bytes.Contains(copy, []byte(tgTestToken)) || bytes.Contains(copy, []byte("CircleTestBot")) {
		t.Fatal("bot credentials in backup")
	}
	if greeting := takeTG(t, mock.sent)["text"].(string); !strings.Contains(greeting, "/today") {
		t.Fatal("missing confirmation")
	}
	takeTG(t, mock.polls)
	mock.updates <- []tgUpdate{}
	if summary := takeTG(t, mock.sent)["text"].(string); !strings.Contains(summary, "1 ready") || !strings.Contains(summary, "15 sec") || strings.Contains(summary, approvalPost().Body) {
		t.Fatal("unexpected summary")
	}
	if !bytes.Equal(takeTG(t, mock.sent)["image"].([]byte), approvalPost().Image) || !strings.Contains(takeTG(t, mock.sent)["text"].(string), approvalPost().Body) {
		t.Fatal("daily private briefing did not include first full draft")
	}
	takeTG(t, mock.polls)
	mock.updates <- []tgUpdate{}
	takeTG(t, mock.polls)
	if len(mock.sent) != 0 {
		t.Fatal("repeat digest")
	}
	session := r.telegram.session
	r.do(t, "telegramPause", Params{Live: true, Enabled: true})
	if session.ctx.Err() == nil || r.telegram.session != nil {
		t.Fatal("poll still active")
	}
	r.do(t, "telegramDisconnect", cancel)
	if r.st.Telegram != (telegramConfig{}) {
		t.Fatal("retained Telegram credentials")
	}
}

func tgRig(t *testing.T) (*approvalRig, *telegramSession, *tgMock) {
	t.Helper()
	r, _ := newApprovalRig(t, true, approvalPost())
	mock := newTGMock()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s := &telegramSession{a: r.Engine, api: telegramAPI{tgTestToken, mock}, ctx: ctx, cancel: cancel, owner: tgTestActor, bot: 123456, previews: map[string]tgRef{}}
	r.telegram.session = s
	r.telegram.transport = mock
	r.st.Telegram = telegramConfig{Token: tgTestToken, Owner: s.owner, Bot: s.bot}
	return r, s, mock
}

func tgClick(s *telegramSession, data string, mid int64) tgUpdate {
	m := tgIncoming(s.owner, "", s.a.now())
	m.ID = mid
	m.From = tgUser{ID: s.bot, IsBot: true}
	return tgUpdate{Callback: &tgCallback{ID: "cb-1", Data: data, Message: *m, From: tgUser{ID: s.owner}}}
}

func tgRun(t *testing.T, s *telegramSession, u tgUpdate) {
	t.Helper()
	s.nextSend = time.Time{}
	if err := s.update(u); err != nil {
		t.Fatal(err)
	}
}
func tgRefFor(t *testing.T, s *telegramSession) tgRef {
	t.Helper()
	c := s.a.st.Real.Cards[0]
	ref := tgRef{id: c.ID, rev: c.Rev, hash: c.hash(), day: c.Day, message: 44, until: s.a.now().Add(time.Minute)}
	s.previews["test"] = ref
	return ref
}
func TestTelegramReview(t *testing.T) {
	r, s, m := tgRig(t)
	tgRun(t, s, tgUpdate{Message: tgIncoming(s.owner, "/next", r.clock)})
	if !bytes.Equal(takeTG(t, m.sent)["image"].([]byte), approvalPost().Image) {
		t.Fatal("image differs")
	}
	draft := takeTG(t, m.sent)
	post := approvalPost()
	for _, field := range []string{post.Comment, post.Alt, post.Body, post.Account} {
		if !strings.Contains(draft["text"].(string), field) {
			t.Fatal("missing field", field)
		}
	}
	rows := draft["reply_markup"].(map[string]any)["inline_keyboard"].([]any)
	action := rows[0].([]any)[0].(map[string]any)["callback_data"].(string)
	if !strings.HasPrefix(action, "approve:") || len(action) > 64 {
		t.Fatal("callback length")
	}
	cb := tgClick(s, action, 44)
	bad := tgClick(s, action, 44)
	bad.Callback.From.ID++
	tgRun(t, s, bad)
	tgRun(t, s, tgClick(s, action, 45))
	r.check(t, "review", 0)
	tgRun(t, s, cb)
	r.check(t, "confirmed", 3)
	tgRun(t, s, cb)
	r.check(t, "confirmed", 3)
}

func TestTelegramAdjustDenyAndRevocation(t *testing.T) {
	skipLegacyContract(t)
	r, s, mock := tgRig(t)
	r.st.Real.Cards[0].Body += " A second sentence."
	ref := tgRefFor(t, s)
	tgRun(t, s, tgClick(s, "adjust:test", 44))
	if s.prompt == nil {
		t.Fatal("no adjustment requested")
	}
	if v := takeTG(t, mock.sent)["text"].(string); !strings.Contains(v, "what to change") || strings.Contains(v, "replacement") {
		t.Fatal("adjustment did not ask for directions")
	}
	m := tgIncoming(s.owner, "Please shorten this.", r.clock)
	tgRun(t, s, tgUpdate{Message: m})
	if c := r.check(t, "review", 0); c.Rev != 1 {
		t.Fatal("plain text silently revised card")
	}
	m.Reply = &tgMessage{ID: s.prompt.message, From: tgUser{ID: s.bot}}
	tgRun(t, s, tgUpdate{Message: m})
	c := r.check(t, "review", 0)
	if c.Body != approvalPost().Body || c.Feedback != m.Text || c.Comment != approvalPost().Comment || c.Alt != approvalPost().Alt || c.Rev != 2 {
		t.Fatal("directions were not applied to the package")
	}
	if s.waiting != nil {
		s.nextSend = time.Time{}
		if err := s.digest(false); err != nil {
			t.Fatal(err)
		}
	}
	if s.waiting != nil || len(s.previews) != 1 {
		t.Fatal("revised draft was not redisplayed for approval")
	}
	for _, v := range s.previews {
		if v.rev != 2 || v.hash != c.hash() {
			t.Fatal("stale capability bound to revision")
		}
	}
	p := Params{Live: true, ID: c.ID, Rev: 1, telegram: &telegramPermit{s, ref}}
	r.reject(t, "approve", p)
	p.Rev = c.Rev
	p.telegram.ref = tgRefFor(t, s)
	r.reject(t, "options", p)
	p.telegram.ref.hash = "incorrect hash"
	r.reject(t, "approve", p)
	p.telegram.ref = tgRefFor(t, s)
	p.telegram.ref.until = r.clock
	r.reject(t, "approve", p)
	p.telegram.ref = tgRefFor(t, s)
	r.do(t, "telegramPause", Params{Live: true, Enabled: true})
	r.reject(t, "approve", p)
	r.check(t, "review", 0)

	r, s, _ = tgRig(t)
	tgRefFor(t, s)
	tgRun(t, s, tgClick(s, "deny:test", 44))
	r.check(t, "denied", 0)
}

func TestTelegramPrivatePreviewAndRedaction(t *testing.T) {
	c := Card{Kind: "email", Account: "owner@example.org", Body: "My reply.", Target: "Original body", Mail: &gmail.Message{From: "target@example.org", Subject: "A real subject", Body: "secret thread", ThreadID: "internal id"}}
	v := tgPreview(c, 1, 1, time.UTC)
	if strings.Contains(v, "Original body") || strings.Contains(v, "secret thread") || strings.Contains(v, "internal id") || !strings.Contains(v, c.Body) || !strings.Contains(v, c.Mail.From) || !strings.Contains(v, c.Mail.Subject) {
		t.Fatal(v)
	}
	input := strings.Repeat("🟢a", 4000)
	parts := tgSplit(input)
	for _, part := range parts {
		if len(utf16.Encode([]rune(part))) > 3900 {
			t.Fatal("oversized Telegram message")
		}
	}
	if strings.Join(parts, "") != input {
		t.Fatal("preview truncated")
	}
	m := newTGMock()
	m.fail = true
	_, err := (telegramAPI{tgTestToken, m}).verify(context.Background())
	if err == nil || strings.Contains(err.Error(), tgTestToken) {
		t.Fatal("token exposed")
	}
}
