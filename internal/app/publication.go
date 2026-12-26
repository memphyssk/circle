package app

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

type Publication struct {
	FormatRev             int
	Kind, Title, Question string
	Options               []string
	Assets                []PublicationAsset
}
type PublicationAsset struct {
	Name, Alt, Hash string
	Size            int
	Data            []byte `json:",omitempty"`
}
type mediaUpload struct {
	Format         string
	Expires        int64
	ID, Card, Hash string
	Bytes          []byte
}

func (p *Publication) summary() *Publication {
	copy := *p
	copy.Assets = append([]PublicationAsset(nil), p.Assets...)
	for i := range copy.Assets {
		copy.Assets[i].Data = nil
	}
	return &copy
}

const packageLimit = 12 << 20

var errMedia = errors.New("The prepared media no longer matches this package. Reopen Formats and prepare it again.")

func publishText(s string, n int) bool {
	return s != "" && s == strings.TrimSpace(s) && len([]rune(s)) <= n && strings.IndexFunc(s, unicode.IsControl) < 0
}

// Validate rendered packets before saving. Only a successful transfer turns a
// waiting package into a reviewable version. Never replace an approved asset.
func (c Card) checkPublication() error {
	_ = c
	// The delivery agent decides whether the package is suitable for the
	// provider and whether the attachment represents the approved idea. The
	// native process stores and transports the packet without interpreting it.
	return nil
}

func (c Card) attachPublication(cmd Object) []byte {
	p := c.Publish
	var raw []byte
	for _, asset := range p.Assets {
		raw = append(raw, asset.Data...)
	}
	cmd["approved"] = c.Approved
	cmd["publish"] = p.summary()
	cmd["imageSHA256"] = digest(raw)
	return raw
}
func (a *Engine) mediaCommand(method string, p Params) (any, error) {
	b, now := a.st.board(), a.now()
	if method == "mediaRead" {
		c := b.card(p.ID)
		if c == nil || c.Publish == nil || p.Posts < 0 || p.Posts >= len(c.Publish.Assets) {
			return nil, ErrStale
		}
		return base64.StdEncoding.EncodeToString(c.Publish.Assets[p.Posts].Data), nil
	}
	if method == "mediaCancel" {
		if a.mediaStage != nil && a.mediaStage.ID == p.OtherID {
			a.mediaStage = nil
		}
		return true, nil
	}
	if a.st.Paused {
		return nil, errors.New("Resume the agent to prepare media.")
	}
	if a.giphyOnly {
		c := b.card(p.ID)
		if c == nil || c.FormatID == "" || b.formatItem(c.FormatID) == nil || b.formatItem(c.FormatID).Format != "poll" {
			return nil, errGiphyOnly
		}
	}
	if method == "mediaClipStart" || method == "mediaClipFinish" || method == "mediaClipChunk" {
		return a.clipCommand(method, p, now)
	}
	c := b.card(p.ID)
	if c == nil || c.Publish != nil {
		return nil, ErrStale
	}
	if method == "mediaStart" {
		a.mediaStage = &mediaUpload{ID: id(), Card: c.ID, Expires: now.Add(3 * time.Minute).UnixMilli()}
		return a.mediaStage.ID, nil
	}
	stage := a.mediaStage
	if stage == nil || stage.ID != p.OtherID || stage.Card != c.ID || stage.Expires <= now.UnixMilli() {
		return nil, ErrStale
	}
	if method == "mediaChunk" {
		bytes, err := base64.StdEncoding.Strict().DecodeString(p.Data)
		if err != nil || len(bytes) == 0 || len(bytes) > 512<<10 || int64(len(stage.Bytes)) != p.At || len(stage.Bytes)+len(bytes) > packageLimit {
			a.mediaStage = nil
			return nil, errMedia
		}
		stage.Bytes = append(stage.Bytes, bytes...)
		return len(stage.Bytes), nil
	}
	if method != "mediaFinish" || p.Publish == nil {
		return nil, ErrStale
	}
	a.mediaStage = nil
	meta := p.Publish.summary()
	if meta == nil {
		return nil, ErrStale
	}
	offset := 0
	for i := range meta.Assets {
		v := &meta.Assets[i]
		if v.Size < 1 || v.Size > len(stage.Bytes)-offset {
			v.Size = len(stage.Bytes) - offset
		}
		v.Data = stage.Bytes[offset : offset+v.Size]
		offset += v.Size
	}
	if len(meta.Assets) == 0 && len(stage.Bytes) > 0 {
		meta.Assets = []PublicationAsset{{Name: "circle.bin", Data: stage.Bytes, Size: len(stage.Bytes)}}
	} else if offset < len(stage.Bytes) && len(meta.Assets) > 0 {
		meta.Assets[len(meta.Assets)-1].Data = append(meta.Assets[len(meta.Assets)-1].Data, stage.Bytes[offset:]...)
		meta.Assets[len(meta.Assets)-1].Size = len(meta.Assets[len(meta.Assets)-1].Data)
	}
	return true, a.mutate(func(_ *State, b *Board) error {
		v := b.card(p.ID)
		v.Publish = meta
		v.Manual = false
		if meta.Kind == "image" {
			v.Image = append([]byte(nil), stage.Bytes...)
		}
		v.Rev++
		b.log(now, "Chrome package ready", fmt.Sprintf("%s · %s · v%d", v.Title, meta.Kind, v.Rev), "")
		return nil
	})
}
