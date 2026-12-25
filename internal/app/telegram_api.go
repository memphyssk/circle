package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Bot tokens are part of Telegram's URL. Keep redirects and all raw URL,
// transport and provider errors out of the application and its diagnostics.
type telegramAPI struct {
	token     string
	transport http.RoundTripper
}

type tgFailure struct {
	code  int
	delay time.Duration
}

func (e *tgFailure) Error() string {
	switch e.code {
	case 401, 404:
		return "Telegram rejected the bot token. Reconnect with a new BotFather token."
	case 403:
		return "Open the private chat and unblock the bot in Telegram."
	case 409:
		return "Another service is using this bot. Use a dedicated bot for Circle."
	case 429:
		return "Telegram is limiting requests. Circle will retry automatically."
	}
	return "Telegram is unavailable. Check the connection to Telegram."
}

func (api telegramAPI) call(ctx context.Context, method string, params Object, png []byte, out any) error {
	var body bytes.Buffer
	content := "application/json"
	if len(png) > 0 {
		w := multipart.NewWriter(&body)
		for k, v := range params {
			b, err := json.Marshal(v)
			if err != nil || w.WriteField(k, string(b)) != nil {
				return &tgFailure{}
			}
		}
		f, err := w.CreateFormFile("document", "circle.png")
		if err != nil {
			return &tgFailure{}
		}
		if _, err = f.Write(png); err != nil || w.Close() != nil {
			return &tgFailure{}
		}
		content = w.FormDataContentType()
	} else if json.NewEncoder(&body).Encode(params) != nil {
		return &tgFailure{}
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.telegram.org/bot"+api.token+"/"+method, &body)
	if err != nil {
		return &tgFailure{}
	}
	req.Header.Set("Content-Type", content)
	client := http.Client{Transport: api.transport, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return &tgFailure{}
	}
	defer resp.Body.Close()
	var envelope struct {
		OK         bool
		Result     json.RawMessage
		Parameters struct {
			Retry int `json:"retry_after"`
		}
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&envelope) != nil || !envelope.OK || resp.StatusCode != http.StatusOK {
		return &tgFailure{resp.StatusCode, time.Duration(envelope.Parameters.Retry) * time.Second}
	}
	if out != nil && json.Unmarshal(envelope.Result, out) != nil {
		return &tgFailure{}
	}
	return nil
}

type tgUser struct {
	ID       int64
	IsBot    bool `json:"is_bot"`
	Username string
}
type tgMessage struct {
	ID   int64 `json:"message_id"`
	Date int64
	From tgUser
	Chat struct {
		ID   int64
		Type string
	}
	Text    string
	Voice   *tgVoice
	Reply   *tgMessage      `json:"reply_to_message"`
	Forward json.RawMessage `json:"forward_origin,omitempty"`
}
type tgCallback struct {
	ID, Data string
	From     tgUser
	Message  tgMessage
}
type tgUpdate struct {
	ID       int64 `json:"update_id"`
	Message  *tgMessage
	Callback *tgCallback `json:"callback_query"`
}

func (m tgMessage) private(actor tgUser) bool {
	return !actor.IsBot && actor.ID > 0 && actor.ID == m.Chat.ID && m.Chat.Type == "private" && len(m.Forward) == 0
}

func tgButton(label, action string) Object {
	return Object{"text": label, "callback_data": action}
}
func tgKeys(rows ...[]Object) Object { return Object{"inline_keyboard": rows} }

func (s *telegramSession) send(chat int64, text string, markup Object, png []byte) (int64, error) {
	return s.sendMessage(chat, text, markup, png, true)
}

// Only an approved, public discussion reply is sent as copyable plain text.
// Previews, prompts, attachments and all private data retain forwarding protection.
func (s *telegramSession) sendMessage(chat int64, text string, markup Object, png []byte, protect bool) (int64, error) {
	// Serialize messages and pace multipart previews within Telegram's chat limit.
	if delay := time.Until(s.nextSend); delay > 0 {
		select {
		case <-time.After(delay):
		case <-s.ctx.Done():
			return 0, ErrStale
		}
	}
	if s.ctx.Err() != nil || chat <= 0 || s.owner != 0 && chat != s.owner {
		return 0, ErrStale
	}
	fields := Object{"chat_id": chat, "protect_content": protect}
	method := "sendMessage"
	if len(png) > 0 {
		method = "sendDocument"
	} else {
		fields["text"] = text
		fields["link_preview_options"] = Object{"is_disabled": true}
		if markup != nil {
			fields["reply_markup"] = markup
		}
	}
	var result struct {
		ID int64 `json:"message_id"`
	}
	err := s.api.call(s.ctx, method, fields, png, &result)
	s.nextSend = time.Now().Add(time.Second)
	if err == nil && result.ID <= 0 {
		err = &tgFailure{}
	}
	return result.ID, err
}

func (s *telegramSession) say(text string) error {
	_, err := s.send(s.owner, text, nil, nil)
	return err
}

func (s *telegramSession) poll(paired bool) {
	if paired {
		if err := s.say("Paired with Circle. Your daily briefing starts with a full preview. Use /today for counts or /next to review. Approve can send immediately."); err != nil {
			s.status(err.Error())
		}
	}
	var offset int64
	retry := time.Second
	for s.ctx.Err() == nil {
		var updates []tgUpdate
		params := Object{"allowed_updates": []string{"message", "callback_query"}, "offset": offset, "limit": 20, "timeout": 12}
		err := s.api.call(s.ctx, "getUpdates", params, nil, &updates)
		if err == nil {
			for _, u := range updates {
				if s.ctx.Err() != nil {
					return
				}
				if u.ID < offset {
					continue
				}
				offset = u.ID + 1
				if err = s.update(u); err != nil {
					break
				}
			}
			if err == nil && s.owner > 0 {
				err = s.digest(false)
			}
		}
		if s.ctx.Err() != nil {
			return
		}
		if err == nil {
			s.status("")
			paired = false
			retry = time.Second
			continue
		}
		s.status(err.Error())
		if failure, ok := err.(*tgFailure); ok {
			// Telegram may still be releasing the pairing worker's canceled poll.
			if failure.code == 409 && paired {
				paired = false
				retry = 15 * time.Second
			} else if failure.code == 401 || failure.code == 404 || failure.code == 409 {
				return
			}
			retry = max(retry, failure.delay)
		}
		select {
		case <-time.After(retry):
		case <-s.ctx.Done():
			return
		}
		retry = min(2*retry, 2*time.Minute)
	}
}

func (api telegramAPI) verify(ctx context.Context) (tgUser, error) {
	var user tgUser
	if err := api.call(ctx, "getMe", Object{}, nil, &user); err != nil {
		return tgUser{}, err
	}
	if !user.IsBot || user.ID <= 0 || !tgBotName.MatchString(user.Username) || !strings.HasPrefix(api.token, strconv.FormatInt(user.ID, 10)+":") {
		return tgUser{}, &tgFailure{401, 0}
	}
	var hook struct{ URL string }
	if err := api.call(ctx, "getWebhookInfo", Object{}, nil, &hook); err != nil {
		return tgUser{}, err
	}
	if hook.URL != "" {
		return tgUser{}, &tgFailure{409, 0}
	}
	return user, nil
}
