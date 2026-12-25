package app

import (
	"context"
	"encoding/base64"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/local/circle/internal/meme"
)

// A selected external clip becomes a native MP4 in the same encrypted
// publication record as local video. Only provenance and the digest need
// to appear in the small format view. Private media URLs never leave the Mac.
type motionClip struct {
	Automatic                bool `json:",omitempty"`
	Provider, Ref, Hash, Alt string
	Meme, MemeWhy            string `json:",omitempty"`
}
type museJob struct {
	ID, Prompt, Ticket string
	Meme, MemeWhy      string `json:",omitempty"`
	Credits            float64
	At                 int64
}

var gifID = regexp.MustCompile("^[A-Za-z0-9]{5,42}$")
var movieID = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

func (m motionClip) title() string {
	if m.Provider == "screen" {
		return "Circle · Screen story"
	}
	if m.Provider == "giphy" {
		return "GIPHY · " + m.Ref
	}
	return "Higgsfield · Muse Video 2"
}
func (it *formatItem) canClip() bool {
	if it == nil {
		return false
	}
	switch it.Format {
	case "meme", "video", "case", "roundup", "experiment", "prediction", "debate", "interview", "collab":
		return true
	}
	return false
}
func (b *Board) clipVersion(it *formatItem, p Params, now time.Time) bool {
	if !it.canClip() || it.Rev != p.Rev {
		return false
	}
	if it.CardID == "" {
		return p.Posts == 0
	}
	c := b.card(it.CardID)
	return c != nil && c.FormatID == it.ID && c.Status == "review" && c.Rev == p.Posts && c.Day == day(now) && it.Bound == formatSeal(*c)
}

func (a *Engine) planMeme(p Params, now time.Time) (any, error) {
	b, cfg := a.st.board(), a.st.Settings
	if !p.Live {
		return nil, ErrStale
	}
	// Pitches use only a public topic and angle or a versioned saved post.
	// They never reserve a creator job, clear its ticket or replace a clip.
	var topic, body, card, ticket string
	if p.ID == "" {
		topic, body = strings.TrimSpace(p.Format.Topic), strings.TrimSpace(p.Text)
		if !p.PublicTopic || !publishText(topic, 120) || len([]rune(body)) > 500 || p.Rev != 0 || p.Posts != 0 {
			return nil, errors.New("Enter a public topic to preview a joke.")
		}
	} else {
		it := b.formatItem(p.ID)
		if !b.clipVersion(it, p, now) {
			return nil, ErrStale
		}
		topic, body, card = it.Topic, it.Body, it.CardID
		if it.Muse != nil {
			ticket = it.Muse.Ticket
		}
	}
	if !cfg.hasWriter() {
		return nil, errors.New("Connect the writer to match a meme or choose a reference manually.")
	}
	if a.busy["memePlan"] {
		return nil, errors.New("A meme match is already in progress.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	w := a.writer(cfg)
	a.busy["memePlan"] = true
	a.mu.Unlock()
	plan, err := w.PlanMeme(ctx, topic, body, p.Kind, clip(p.Feedback, 160))
	a.mu.Lock()
	delete(a.busy, "memePlan")
	if err != nil {
		return nil, err
	}
	cur := a.st.Settings
	if !a.st.Live || a.st.Paused || cur.Account != cfg.Account || cur.XAccount != cfg.XAccount || cur.OpenAI.Active != cfg.OpenAI.Active || cur.OpenAI.Mode != cfg.OpenAI.Mode || cur.AIKey != cfg.AIKey {
		return nil, ErrStale
	}
	if p.ID != "" {
		b = a.st.board()
		it := b.formatItem(p.ID)
		if !b.clipVersion(it, p, a.now()) || it.CardID != card || it.Body != body || it.Topic != topic ||
			(it.Muse == nil && ticket != "") || (it.Muse != nil && it.Muse.Ticket != ticket) {
			return nil, ErrStale
		}
	}
	return plan, nil
}

// Reserve a single generation before spending credits on the Mac. A crash
// or a lost response must never cause an unattended second submission.
func (a *Engine) museCommand(method string, p Params, now time.Time) (any, error) {
	if !a.st.Live || p.phone != nil || p.telegram != nil {
		return nil, ErrStale
	}
	if method == "formatMusePlan" {
		return a.planMeme(p, now)
	}
	out := ""
	err := a.mutate(func(s *State, b *Board) error {
		it := b.formatItem(p.ID)
		if !b.clipVersion(it, p, now) {
			return ErrStale
		}
		switch method {
		case "formatMuseBegin":
			credits, e := strconv.ParseFloat(p.Data, 64)
			_, known := meme.Find(p.Kind)
			if !known || !publishText(p.Feedback, 160) || it.Muse != nil || !p.Allow || !publishText(p.Text, meme.SceneLimit) || e != nil || !(credits > 0 && credits <= 100) {
				return ErrStale
			}
			out = id()
			it.Muse = &museJob{Ticket: out, Meme: p.Kind, MemeWhy: p.Feedback, Prompt: p.Text, Credits: credits, At: now.UnixMilli()}
		case "formatMuseJob":
			if it.Muse == nil || it.Muse.Ticket != p.OtherID || it.Muse.ID != "" || !movieID.MatchString(p.Text) {
				return ErrStale
			}
			it.Muse.ID = p.Text
		case "formatMuseReset":
			if it.Muse == nil || !p.Allow || it.Muse.Ticket != p.OtherID {
				return ErrStale
			}
			it.Muse = nil
		default:
			return ErrStale
		}
		return nil
	})
	return out, err
}

func (a *Engine) clipCommand(method string, p Params, now time.Time) (any, error) {
	b := a.st.board()
	it := b.formatItem(p.ID)
	if !a.st.Live || p.phone != nil || p.telegram != nil || !b.clipVersion(it, p, now) {
		return nil, ErrStale
	}
	owner := a.st.Settings.ownerID(it.Network)
	key := digest([]byte(it.ID + "." + strconv.Itoa(it.Rev) + "." + it.CardID + "." + strconv.Itoa(p.Posts) + "." + owner.profile + "." + owner.installation))
	if method == "mediaClipStart" {
		if a.mediaStage != nil && a.mediaStage.Expires > now.UnixMilli() {
			return nil, errMedia
		}
		a.mediaStage = &mediaUpload{ID: id(), Format: it.ID, Hash: key, Expires: now.Add(3 * time.Minute).UnixMilli()}
		return a.mediaStage.ID, nil
	}
	st := a.mediaStage
	if st == nil || st.ID != p.OtherID || st.Format != it.ID || st.Hash != key || st.Expires <= now.UnixMilli() {
		return nil, ErrStale
	}
	if method == "mediaClipChunk" {
		part, e := base64.StdEncoding.Strict().DecodeString(p.Data)
		if e != nil || len(part) == 0 || len(part) > 512<<10 || p.At != int64(len(st.Bytes)) || len(st.Bytes)+len(part) > packageLimit {
			a.mediaStage = nil
			return nil, errMedia
		}
		st.Bytes = append(st.Bytes, part...)
		return len(st.Bytes), nil
	}
	a.mediaStage = nil
	if method != "mediaClipFinish" || len(st.Bytes) < 12 || p.At != int64(len(st.Bytes)) || !publishText(p.Text, 300) {
		return nil, errMedia
	}
	switch p.Kind {
	case "screen":
		if it.Concepts == nil || it.Concepts.ID != p.Data {
			return nil, ErrStale
		}
		c, ok := it.Concepts.Winner()
		if !ok {
			return nil, ErrStale
		}
		switch c.Kind {
		case "alert", "chat", "checkout", "calendar", "still", "meme":
		default:
			return nil, ErrStale
		}
	case "giphy":
		if !gifID.MatchString(p.Data) {
			return nil, errMedia
		}
	case "muse":
		if it.Muse == nil || !movieID.MatchString(p.Data) || it.Muse.ID != p.Data {
			return nil, errMedia
		}
	default:
		return nil, errMedia
	}
	return true, a.mutate(func(s *State, b *Board) error {
		v := b.formatItem(p.ID)
		v.Motion = &motionClip{Provider: p.Kind, Ref: p.Data, Hash: digest(st.Bytes), Alt: p.Text}
		if p.Kind == "muse" {
			v.Motion.Meme, v.Motion.MemeWhy = v.Muse.Meme, v.Muse.MemeWhy
		}
		v.Rev++
		if err := b.queueWithClip(v, s, now, "", false, st.Bytes); err != nil {
			return err
		}
		c := b.card(v.CardID)
		if c == nil {
			return ErrStale
		}
		return b.allowFormat(*c, now)
	})
}
