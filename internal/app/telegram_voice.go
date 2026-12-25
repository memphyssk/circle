package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"regexp"
	"strings"
	"time"
)

// A voice note is consumed only as a direct response to the outstanding
// adjustment prompt. Never put the bot URL, provider output or audio in logs.
type tgVoice struct {
	ID       string `json:"file_id"`
	Duration int
	Size     int64 `json:"file_size"`
}

const tgVoiceLimit int64 = 4 << 20

var tgVoicePath = regexp.MustCompile(`^[a-zA-Z0-9_-]+/[a-zA-Z0-9_-]+\.(?:oga|ogg|opus)$`)
var tgVoiceFailure = errors.New("I couldn’t transcribe that voice note. Reply to the same prompt with text or another voice note.")

func tgVoiceKey(cfg Config) string {
	// The ChatGPT plan and any key stored solely for images must stay separate.
	if (cfg.OpenAI.Mode == "api" || cfg.OpenAI.Mode == "") && cfg.AIKey != "" {
		return cfg.AIKey
	}
	return ""
}

func (s *telegramSession) voiceAccess(ref tgRef) (string, error) {
	a := s.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if s.currentLocked(ref) == nil {
		return "", ErrStale
	}
	key := tgVoiceKey(a.st.Settings)
	if key == "" {
		return "", errors.New("Voice notes need the OpenAI API project selected for writing. You can dictate a text reply with your keyboard.")
	}
	return key, nil
}

func (s *telegramSession) voiceDirection(ref tgRef, note tgVoice) (string, error) {
	key, err := s.voiceAccess(ref)
	if err != nil {
		return "", err
	}
	if note.ID == "" || len(note.ID) > 512 || note.Duration < 0 || note.Duration > 90 || note.Size < 0 || note.Size > tgVoiceLimit {
		return "", errors.New("Reply to the same prompt with a voice note up to 90 seconds and 4 MB, or use text.")
	}
	ctx, cancel := context.WithTimeout(s.ctx, 60*time.Second)
	defer cancel()
	var f struct {
		Path string `json:"file_path"`
		ID   string `json:"file_id"`
		Size int64  `json:"file_size"`
	}
	if s.api.call(ctx, "getFile", Object{"file_id": note.ID}, nil, &f) != nil || f.ID != note.ID || f.Size < 0 || f.Size > tgVoiceLimit || !tgVoicePath.MatchString(f.Path) {
		return "", tgVoiceFailure
	}
	client := http.Client{Transport: s.api.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.telegram.org/file/bot"+s.api.token+"/"+f.Path, nil)
	if err != nil {
		return "", tgVoiceFailure
	}
	res, err := client.Do(req)
	if err != nil {
		return "", tgVoiceFailure
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength > tgVoiceLimit {
		return "", tgVoiceFailure
	}
	audio, err := io.ReadAll(io.LimitReader(res.Body, tgVoiceLimit+1))
	if err != nil || int64(len(audio)) > tgVoiceLimit || !bytes.HasPrefix(audio, []byte("OggS")) || !bytes.Contains(audio[:min(256, len(audio))], []byte("OpusHead")) {
		return "", tgVoiceFailure
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if writer.WriteField("model", "gpt-transcribe") != nil || writer.WriteField("response_format", "json") != nil {
		return "", tgVoiceFailure
	}
	file, err := writer.CreatePart(textproto.MIMEHeader{"Content-Disposition": {`form-data; name="file"; filename="direction.ogg"`}, "Content-Type": {"audio/ogg"}})
	if err != nil {
		return "", tgVoiceFailure
	}
	if _, err = file.Write(audio); err != nil || writer.Close() != nil {
		return "", tgVoiceFailure
	}
	req, err = http.NewRequestWithContext(ctx, "POST", "https://api.openai.com/v1/audio/transcriptions", &body)
	if err != nil {
		return "", tgVoiceFailure
	}
	if current, err := s.voiceAccess(ref); err != nil || current != key {
		return "", ErrStale
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+key)
	result, err := client.Do(req)
	if err != nil {
		return "", tgVoiceFailure
	}
	defer result.Body.Close()
	var transcript struct{ Text string }
	if result.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(result.Body, 64<<10)).Decode(&transcript) != nil || strings.TrimSpace(transcript.Text) == "" {
		return "", tgVoiceFailure
	}
	if current, err := s.voiceAccess(ref); err != nil || current != key {
		return "", ErrStale
	}
	return strings.TrimSpace(transcript.Text), nil
}
