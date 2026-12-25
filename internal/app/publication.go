package app

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"
	"regexp"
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

var assetName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,110}\.(png|pdf|mp4)$`)
var errMedia = errors.New("The prepared media no longer matches this package. Reopen Formats and prepare it again.")

func publishText(s string, n int) bool {
	return s != "" && s == strings.TrimSpace(s) && len([]rune(s)) <= n && strings.IndexFunc(s, unicode.IsControl) < 0
}

// Validate rendered packets before saving. Only a successful transfer turns a
// waiting package into a reviewable version. Never replace an approved asset.
func (c Card) checkPublication() error {
	p := c.Publish
	if c.FormatID == "" && (p == nil || !gifID.MatchString(c.GiphyID) || p.Kind != "video" || p.Title != "GIPHY · "+c.GiphyID || len(p.Assets) != 1 || p.Assets[0].Alt != c.Alt) {
		return errMedia
	}
	if p == nil || c.Manual || p.FormatRev < 1 || c.Kind != "post" || len(c.Thread) > 0 || c.MentionURL != "" || c.MentionName != "" {
		return errMedia
	}
	if p.Kind == "poll" {
		if len(p.Assets) != 0 || !publishText(p.Question, 140) || len(p.Options) < 2 || len(p.Options) > 4 || c.Network == "x" && !strings.Contains(c.Body, p.Question) {
			return errMedia
		}
		seen := map[string]bool{}
		for _, choice := range p.Options {
			if !publishText(choice, 25) || seen[strings.ToLower(choice)] {
				return errMedia
			}
			seen[strings.ToLower(choice)] = true
		}
		return nil
	}
	if p.Question != "" || len(p.Options) > 0 || !publishText(p.Title, 140) {
		return errMedia
	}
	switch p.Kind {
	case "video":
		if len(p.Assets) != 1 {
			return errMedia
		}
	case "document":
		if len(p.Assets) != 1 || c.Network != "" {
			return errMedia
		}
	case "gallery":
		if len(p.Assets) < 2 || len(p.Assets) > 4 || c.Network != "x" {
			return errMedia
		}
	default:
		return errMedia
	}
	total := 0
	for _, asset := range p.Assets {
		total += asset.Size
		if asset.Size < 12 || total > packageLimit || len(asset.Data) != asset.Size || digest(asset.Data) != asset.Hash || !assetName.MatchString(asset.Name) || !publishText(asset.Alt, 300) {
			return errMedia
		}
		switch p.Kind {
		case "gallery":
			cfg, err := png.DecodeConfig(bytes.NewReader(asset.Data))
			if err != nil || cfg.Width != 1024 || cfg.Height != 1024 || asset.Size > 5<<20 || !strings.HasSuffix(asset.Name, ".png") {
				return errMedia
			}
		case "document":
			if !strings.HasSuffix(asset.Name, ".pdf") || !bytes.HasPrefix(asset.Data, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(asset.Data), []byte("%%EOF")) {
				return errMedia
			}
		case "video":
			if !strings.HasSuffix(asset.Name, ".mp4") || string(asset.Data[4:8]) != "ftyp" || !bytes.Contains(asset.Data, []byte("moov")) || !bytes.Contains(asset.Data, []byte("mdat")) {
				return errors.New("Use a browser with MP4 recording for video publishing. No post has been sent.")
			}
		}
	}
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
		if c == nil || c.Rev != p.Rev || c.Publish == nil || p.Posts < 0 || p.Posts >= len(c.Publish.Assets) {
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
	if c == nil || c.Status != "review" || c.Day != day(now) || c.Rev != p.Rev || !c.Manual || c.FormatID == "" || c.Publish != nil {
		return nil, ErrStale
	}
	it := b.formatItem(c.FormatID)
	if it == nil || it.CardID != p.ID || it.Bound != formatSeal(*c) || it.Day != c.Day {
		return nil, ErrStale
	}
	if method == "mediaStart" {
		a.mediaStage = &mediaUpload{ID: id(), Card: c.ID, Hash: c.hash(), Expires: now.Add(3 * time.Minute).UnixMilli()}
		return a.mediaStage.ID, nil
	}
	stage := a.mediaStage
	if stage == nil || stage.ID != p.OtherID || stage.Card != c.ID || stage.Expires <= now.UnixMilli() || stage.Hash != c.hash() {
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
	if meta.FormatRev != it.Rev {
		return nil, ErrStale
	}
	expected := it.Format
	if expected == "chart" || expected == "meme" {
		if meta.Kind != "image" || len(meta.Assets) != 1 || meta.Assets[0].Size != len(stage.Bytes) {
			return nil, errMedia
		}
		raw, err := it.image("data:image/png;base64," + base64.StdEncoding.EncodeToString(stage.Bytes))
		if err != nil {
			return nil, err
		}
		return true, a.mutate(func(_ *State, b *Board) error {
			v := b.card(p.ID)
			v.Image = raw
			v.Manual = false
			v.Rev++
			b.formatItem(v.FormatID).Bound = formatSeal(*v)
			if err := v.validate(); err != nil {
				return err
			}
			if err := b.allowFormat(*v, now); err != nil {
				return err
			}
			b.log(now, "Chrome image ready", v.Title, "")
			return nil
		})
	}
	if expected == "carousel" {
		expected = "document"
		if it.Network == "x" {
			expected = "gallery"
		}
	}
	if meta.Kind != expected {
		return nil, errMedia
	}
	if meta.Kind == "poll" {
		meta.Question = it.Draft.Question
		meta.Options = append([]string(nil), it.Draft.Options...)
		meta.Title = ""
	} else if meta.Kind == "gallery" && len(meta.Assets) != len(it.Draft.Slides) {
		return nil, errMedia
	}
	offset := 0
	for i := range meta.Assets {
		v := &meta.Assets[i]
		if v.Size < 1 || v.Size > len(stage.Bytes)-offset {
			return nil, errMedia
		}
		v.Data = stage.Bytes[offset : offset+v.Size]
		v.Hash = digest(v.Data)
		offset += v.Size
	}
	if offset != len(stage.Bytes) {
		return nil, errMedia
	}
	return true, a.mutate(func(_ *State, b *Board) error {
		v := b.card(p.ID)
		v.Publish = meta
		v.Manual = false
		v.Rev++
		if err := v.validate(); err != nil {
			return err
		}
		if err := b.allowFormat(*v, now); err != nil {
			return err
		}
		b.log(now, "Chrome package ready", fmt.Sprintf("%s · %s · v%d", v.Title, meta.Kind, v.Rev), "")
		return nil
	})
}
