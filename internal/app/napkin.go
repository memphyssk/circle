package app

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image/png"
	"strconv"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

// No bearer URLs or creator credentials are stored in the workspace.
type napkinJob struct {
	Round, Job, Words, Sketch, Alt, Hash string
	Credits                              float64
}

// Reserve one draft per winning review before submitting a paid generation.
// Checking or resuming a saved job never creates another order.
func (a *Engine) napkinCommand(method string, p Params, now time.Time) (any, error) {
	if !p.Live || !a.st.Live || p.phone != nil || p.telegram != nil || a.st.Paused {
		return nil, ErrStale
	}
	b := a.st.board()
	if method == "formatNapkinBegin" {
		round := b.Formats.session(p.ID)
		credits, e := strconv.ParseFloat(p.Data, 64)
		if !p.Allow || round == nil || round.Package != "" || e != nil || !(credits > 0 && credits <= 100) {
			return nil, ErrStale
		}
		c, ok := round.Winner()
		if !ok || c.Kind != "napkin" || c.NapkinCopy() != p.Text || c.Query != p.Kind {
			return nil, ErrStale
		}
		count := 0
		for _, v := range b.Formats.Items {
			if v.Napkin != nil && v.Napkin.Round == round.ID {
				return nil, errors.New("This sketch already has a saved package. Open it to resume.")
			}
			if v.CardID == "" {
				count++
			}
		}
		if count >= 20 {
			return nil, errors.New("Queue or discard an unfinished draft first.")
		}
		job := &napkinJob{Round: round.ID, Words: p.Text, Sketch: c.Query, Credits: credits, Alt: "Handwritten napkin. " + strings.ReplaceAll(c.NapkinCopy(), "\n", ". ")}
		it := formatItem{ID: id(), Format: "napkin", Rev: 1, Created: now.UnixMilli(), Day: day(now), Topic: round.Topic, Audience: round.Audience, Network: round.Network, Writer: "Circle · Higgsfield", Why: round.Reviews[round.Pick-1].Reason, Napkin: job,
			Draft: editor.FormatDraft{Body: strings.TrimSpace(round.Tension), Title: "Napkin sketch", Caption: "A closer look"}}
		if err := it.finalize(); err != nil {
			return nil, err
		}
		return it.ID, a.mutate(func(_ *State, b *Board) error {
			b.Formats.Items = append([]formatItem{it}, b.Formats.Items...)
			return nil
		})
	}
	it := b.formatItem(p.ID)
	if it == nil || it.Rev != p.Rev || it.Format != "napkin" || it.Napkin == nil || it.Napkin.Hash != "" || it.CardID != "" {
		return nil, ErrStale
	}
	if method == "formatNapkinJob" {
		if it.Napkin.Job != "" || !movieID.MatchString(p.Text) || it.Napkin.Round != p.OtherID {
			return nil, ErrStale
		}
		return true, a.mutate(func(_ *State, _ *Board) error { it.Napkin.Job = p.Text; return nil })
	}
	if it.Napkin.Job == "" || p.Text != it.Napkin.Job {
		return nil, ErrStale
	}
	if method == "formatNapkinStart" {
		if a.mediaStage != nil && a.mediaStage.Expires > now.UnixMilli() {
			return nil, errMedia
		}
		a.mediaStage = &mediaUpload{ID: id(), Format: it.ID, Hash: it.Napkin.Job, Expires: now.Add(3 * time.Minute).UnixMilli()}
		return a.mediaStage.ID, nil
	}
	st := a.mediaStage
	if st == nil || st.Format != p.ID || st.ID != p.OtherID || st.Hash != p.Text || st.Expires <= now.UnixMilli() || p.At != int64(len(st.Bytes)) {
		return nil, errMedia
	}
	if method == "formatNapkinChunk" {
		part, err := base64.StdEncoding.Strict().DecodeString(p.Data)
		if err != nil || len(part) == 0 || len(part) > 512<<10 || len(st.Bytes)+len(part) > 5<<20 {
			a.mediaStage = nil
			return nil, errMedia
		}
		st.Bytes = append(st.Bytes, part...)
		return len(st.Bytes), nil
	}
	if method != "formatNapkinFinish" {
		return nil, ErrStale
	}
	a.mediaStage = nil
	cfg, e := png.DecodeConfig(bytes.NewReader(st.Bytes))
	if e != nil || cfg.Width != 1024 || cfg.Height != 1024 {
		return nil, errMedia
	}
	if _, err := png.Decode(bytes.NewReader(st.Bytes)); err != nil {
		return nil, errMedia
	}
	return true, a.mutate(func(_ *State, _ *Board) error {
		it.SketchPNG = st.Bytes
		it.Napkin.Hash = digest(st.Bytes)
		it.Rev++
		return nil
	})
}
