package app

import (
	"context"
	"encoding/base64"
	"errors"
	"slices"
	"time"

	"github.com/local/circle/internal/creative"
	"github.com/local/circle/internal/editor"
)

// Both the hosted workspace and the standalone app use this profile.
// Preserve older drafts and their approval seals without re-rendering them.
func NewGIPHY(db DB, emit func(string, any)) (*Engine, error) {
	a, e := New(db, emit)
	if e == nil {
		a.giphyOnly = true
		a.memes = &giphyWorker{search: creative.Candidates, fetch: getReaction}
		a.st.Settings.CloudImages = false
	}
	return a, e
}

var errGiphyOnly = errors.New("Visual generation is paused. Circle matches existing GIPHY memes automatically.")

func activeFormat(kind string) bool {
	switch kind {
	case "poll", "meme", "case", "roundup", "experiment", "prediction", "debate", "interview", "collab":
		return true
	}
	return false
}

func (f *formatState) reactionsOnly() {
	f.Memes = nil
	f.Kinds = slices.DeleteFunc(slices.Clone(f.Kinds), func(s editor.FormatSpec) bool { return !activeFormat(s.ID) })
	for i, v := range f.Kinds {
		if v.ID == "meme" {
			f.Kinds[i].Title = "GIPHY meme"
			f.Kinds[i].Description = "Circle finds and attaches a matching GIPHY meme automatically. You can change it before approval."
		}
	}
	f.Picks = slices.DeleteFunc(f.Picks, func(p formatPick) bool { return !activeFormat(p.Kind) })
}
func (c *Card) awaitGiphy() {
	c.Image, c.Publish, c.Alt, c.GiphyID = nil, nil, "", ""
	c.GiphyQuery = "reaction"
	c.GiphyChecked = false
}
func (c Card) giphyPending() bool {
	return c.GiphyQuery != "" && c.GiphyID == "" && c.Kind == "post"
}
func (b *Board) giphyApproval(c Card) error {
	if c.Kind != "post" || c.Network == "threads" {
		return nil
	}
	if c.FormatID != "" {
		it := b.formatItem(c.FormatID)
		if it != nil && (it.Format == "poll" && it.Motion == nil || it.Motion != nil && it.Motion.Provider == "giphy" && gifID.MatchString(it.Motion.Ref)) {
			return nil
		}
	} else if gifID.MatchString(c.GiphyID) && !c.giphyPending() {
		return nil
	}
	return errors.New("Circle is matching a GIPHY meme automatically. Approval will be available when it is ready.")
}

type reactionMedia struct {
	id, alt     string
	clip, still []byte
}

func getReaction(ctx context.Context, id, alt string, still bool) (reactionMedia, error) {
	var m reactionMedia
	if !gifID.MatchString(id) || !publishText(alt, 300) || linkRE.MatchString(alt) {
		return m, errMedia
	}
	m.id, m.alt = id, alt
	var err error
	if still {
		m.still, err = creative.Still(ctx, id)
	} else {
		var v string
		v, err = creative.Clip(ctx, id)
		if err == nil {
			m.clip, err = base64.StdEncoding.Strict().DecodeString(v)
		}
	}
	return m, err
}

func (m reactionMedia) asset() PublicationAsset {
	return PublicationAsset{Name: "circle-giphy.mp4", Alt: m.alt, Hash: digest(m.clip), Data: m.clip, Size: len(m.clip)}
}
func (m reactionMedia) apply(c *Card) {
	c.GiphyID, c.Alt, c.Image, c.Publish = m.id, m.alt, m.still, nil
	if len(m.clip) > 0 {
		c.Publish = &Publication{Kind: "video", Title: "GIPHY · " + m.id, FormatRev: max(1, c.Rev), Assets: []PublicationAsset{m.asset()}}
	}
}
func (c Card) needsStill() bool {
	return c.MentionURL != "" || c.MentionName != "" || len(c.Thread) > 0
}

// X can accept a still image immediately. A GIPHY MP4 adds an asynchronous
// processing step that makes a browser receipt harder to reconcile, so normal
// X posts use the inspected still frame while LinkedIn keeps its video path.
func (c Card) giphyStill() bool {
	return c.Network == "x" || c.needsStill()
}

func (f FormatLog) giphyRatings() []editor.Rating {
	var out []editor.Rating
	for _, v := range f.Taste {
		if v.Asset != "" {
			out = append(out, editor.Rating{Like: v.Like, Asset: v.Asset})
		}
	}
	return out
}

// Only an asset ID and alt text cross this boundary. Fetch the original
// directly from GIPHY, never trust an uploaded file labeled as a GIF.
func (a *Engine) applyGiphy(p Params, now time.Time) (any, error) {
	if !p.Live || !a.st.Live || a.st.Paused || p.phone != nil || p.telegram != nil || !gifID.MatchString(p.Data) || !p.Allow {
		return nil, ErrStale
	}
	fmtDraft := p.Kind == "format"
	valid := func() bool {
		b := a.st.board()
		if fmtDraft {
			it := b.formatItem(p.ID)
			return it != nil && activeFormat(it.Format) && it.Format != "poll" && b.clipVersion(it, p, a.now())
		}
		c := b.card(p.ID)
		return p.Kind == "card" && c != nil && c.Kind == "post" && c.Network != "threads" && c.FormatID == "" && c.Status == "review" && c.Rev == p.Rev && c.Day == day(now) && !c.Manual
	}
	if !valid() {
		return nil, ErrStale
	}
	cfg := a.st.Settings
	still := !fmtDraft && (a.st.board().card(p.ID).giphyStill() || a.localBrowser())
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	a.mu.Unlock()
	m, err := getReaction(ctx, p.Data, p.Text, still)
	a.mu.Lock()
	if err != nil {
		return nil, err
	}
	if !a.st.Live || a.st.Paused || day(now) != day(a.now()) || a.st.Settings.Account != cfg.Account || a.st.Settings.XAccount != cfg.XAccount || !valid() {
		return nil, ErrStale
	}
	return true, a.mutate(func(s *State, b *Board) error {
		if fmtDraft {
			it := b.formatItem(p.ID)
			it.Motion = &motionClip{Provider: "giphy", Ref: m.id, Hash: digest(m.clip), Alt: m.alt}
			it.Rev++
			if e := b.queueWithClip(it, s, now, "", false, m.clip); e != nil {
				return e
			}
			return b.allowFormat(*b.card(it.CardID), now)
		}
		c := b.card(p.ID)
		c.Rev++
		c.GiphyQuery = "" // Manual choices stay selected through copy edits.
		m.apply(c)
		if e := c.validate(); e != nil {
			return e
		}
		return b.guardPackage(*c, now)
	})
}
