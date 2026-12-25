package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/art"
	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/meme"
)

type formatParams struct {
	Session                                  string
	Pitch                                    *editor.MemePlan
	Topic, Audience, PartnerID, Contribution string
	Draft                                    editor.FormatDraft
}
type FormatLog struct {
	Rounds []conceptSession `json:",omitempty"`
	Taste  []tasteEntry     `json:",omitempty"`
	Daily  bool
	Items  []formatItem
}
type formatBar struct {
	Label string
	Value int
}
type formatItem struct {
	Napkin                                            *napkinJob      `json:",omitempty"`
	SketchPNG                                         []byte          `json:",omitempty"`
	Concepts                                          *conceptSession `json:",omitempty"`
	ID, Format, Network, Topic, Audience, Why, Writer string
	Day, CardID, Status, Bound, Permalink             string
	PartnerID, Partner, Contribution                  string
	Body, Comment, Alt                                string
	Consent, Manual                                   bool
	Created                                           int64
	Rev                                               int
	Draft                                             editor.FormatDraft
	Motion                                            *motionClip `json:",omitempty"`
	Muse                                              *museJob    `json:",omitempty"`
	Chart                                             []formatBar
	Evidence                                          []ideaSource
	ResearchKey                                       string   `json:",omitempty"`
	Findings                                          []string `json:",omitempty"` // Keep cited context available to Adjust, never in the published body.
}
type formatPick struct {
	ID, Kind, Topic, Why, Audience string
	Score                          int
}
type formatState struct {
	Rounds      []conceptSession
	Taste       []tasteEntry
	Critic      bool
	Memes       []meme.Reference
	Kinds       []editor.FormatSpec
	Picks       []formatPick
	Sources     []ideaSource
	Topics      []formatBar
	Items       []formatItem
	Learning    []string
	Daily, Busy bool
}

func (b *Board) formatItem(id string) *formatItem {
	for i := range b.Formats.Items {
		if b.Formats.Items[i].ID == id {
			return &b.Formats.Items[i]
		}
	}
	return nil
}
func (b *Board) recordFormats(now time.Time) {
	var keep []formatItem
	for _, it := range b.Formats.Items {
		if c := b.card(it.CardID); c != nil && c.FormatID == it.ID {
			it.Status, it.Permalink, it.Manual = c.Status, c.Permalink, c.Manual
		} else if it.Day != day(now) && (it.Status == "review" || it.Status == "approved") {
			it.Status = "expired"
		}
		if it.Created >= now.AddDate(0, 0, -90).UnixMilli() || it.Status == "sending" || it.Status == "linking" {
			keep = append(keep, it)
		}
	}
	b.Formats.Items = keep
}

func (b *Board) formatState(now time.Time) formatState {
	f := formatState{Rounds: b.Formats.Rounds, Taste: b.Formats.Taste, Critic: true, Memes: meme.All(), Kinds: editor.Formats, Daily: b.Formats.Daily}
	for _, it := range b.Formats.Items {
		if len(f.Items) < 28 || it.Day == day(now) || it.CardID == "" {
			it.SketchPNG = nil
			f.Items = append(f.Items, it)
		}
	}
	var public []Observation
	for _, o := range b.Items {
		if o.Public && o.Kind == "post" {
			public = append(public, o)
		}
	}
	for _, t := range b.networkTopics(public, now) {
		if t.Now > 0 && len([]rune(t.Name)) <= 42 && !strings.ContainsAny(t.Name, "@<>") && !linkRE.MatchString(t.Name) {
			f.Topics = append(f.Topics, formatBar{t.Name, t.Now})
		}
		if len(f.Topics) == 6 {
			break
		}
	}
	for _, src := range b.ideaSources(now) {
		if src.at >= now.AddDate(0, 0, -7).UnixMilli() && editor.XSource(src.URL) {
			f.Sources = append(f.Sources, src)
		}
		if len(f.Sources) == 30 {
			break
		}
	}
	top, n := "new technology", 0
	if len(f.Topics) > 0 {
		top, n = f.Topics[0].Label, f.Topics[0].Value
	} else if len(f.Sources) > 0 {
		top = clip(f.Sources[0].Title, 55)
	}
	type stats struct {
		count, denied, approved int
		rates                   []float64
	}
	performance := map[string]*stats{}
	for _, it := range b.Formats.Items {
		if it.CardID == "" {
			continue
		}
		key := it.Format + it.Network
		r := performance[key]
		if r == nil {
			r = &stats{}
			performance[key] = r
		}
		r.count++
		if it.Status == "denied" {
			r.denied++
		}
		if it.Status == "confirmed" || it.Status == "partial" {
			r.approved++
			if post, ok := b.Strategy.Posts[impactID(it.Permalink)]; ok && post.Rate != nil && post.Network == it.Network {
				r.rates = append(r.rates, *post.Rate)
			}
		}
	}
	for _, spec := range f.Kinds {
		score := 38
		audience := "Operators comparing practical trade-offs"
		why := spec.Description
		switch spec.ID {
		case "poll":
			if n >= 2 {
				score = 74
				why = fmt.Sprintf("%d authors discussed %s in the last 28 days. Ask which trade-off matters.", n, top)
			}
		case "chart":
			if len(f.Topics) < 2 {
				continue
			}
			score = 69
			why = fmt.Sprintf("Compare %d observed topics using distinct author counts.", len(f.Topics))
			audience = "Readers who like evidence"
		case "roundup":
			if len(f.Sources) < 2 {
				continue
			}
			score = 63
			why = fmt.Sprintf("%d public items from the last week offer material for a digest.", len(f.Sources))
			audience = "Busy readers catching up"
		case "case", "experiment":
			score = 60
			audience = "Builders looking for a practical test"
		case "carousel", "video":
			score = 54
			audience = "Visual learners"
		case "debate", "prediction":
			score = 56
			audience = "Decision makers comparing alternatives"
		case "meme":
			score = 49
			audience = "Peers who appreciate a dry joke"
		}
		for _, net := range []string{"", "x"} {
			r := performance[spec.ID+net]
			if r == nil {
				continue
			}
			detail := fmt.Sprintf("%s · %s · %d published, %d denied", strategyNetwork(net), spec.Title, r.approved, r.denied)
			score -= min(12, r.denied*3)
			if len(r.rates) >= 3 {
				rate := *impactMedian(r.rates)
				unit := "reactions per 1,000 impressions"
				if net == "x" {
					unit = "likes per 1,000 views"
				}
				insight := fmt.Sprintf("%s median of %.1f %s across %d measured posts.", strategyNetwork(net), rate, unit, len(r.rates))
				why += " " + insight
				detail += " · " + insight
				score += min(16, int(rate))
			} else {
				detail += fmt.Sprintf(" · %d/3 measured for learning", len(r.rates))
			}
			f.Learning = append(f.Learning, detail)
		}
		if len(b.Formats.Items) > 0 && b.Formats.Items[0].Format == spec.ID {
			score -= 14
		}
		f.Picks = append(f.Picks, formatPick{ID: "fmt-" + spec.ID + "-" + digest([]byte(top))[:12], Kind: spec.ID, Topic: top, Why: why, Audience: audience, Score: max(1, min(score, 99))})
	}
	sort.SliceStable(f.Picks, func(i, j int) bool { return f.Picks[i].Score > f.Picks[j].Score })
	return f
}
func (a *Engine) formatView() any {
	f := a.st.board().formatState(a.now())
	if a.giphyOnly {
		f.reactionsOnly()
	} else if a.st.Live {
		f.Kinds = append(slices.Clone(f.Kinds), editor.NapkinFormat)
	}
	f.Busy = a.busy["formats"]
	return f
}
func (a *Engine) formatOffers(view any) []offer {
	f, ok := view.(formatState)
	if !ok || len(f.Topics)+len(f.Sources) == 0 {
		return nil
	}
	var list []offer
	for _, p := range f.Picks {
		spec, _ := editor.FormatByID(p.Kind)
		list = append(list, offer{ID: p.ID, Title: spec.Title + " · " + p.Topic, Why: p.Why, Score: p.Score, At: a.now().UnixMilli(), Label: "Open format"})
		if len(list) >= 5 {
			break
		}
	}
	return list
}

func (it *formatItem) finalize() error {
	d := it.Draft
	if err := d.Validate(it.Format, it.Network); err != nil {
		return err
	}
	it.Body = d.Body
	if it.Format == "poll" && it.Network == "x" && !strings.Contains(d.Body, d.Question) {
		it.Body += "\n\n" + d.Question
	}
	if it.PartnerID != "" {
		it.Body += "\n\n" + it.Partner + " -- " + it.Contribution
	}
	checked := d
	checked.Body = it.Body
	if err := checked.Validate(it.Format, it.Network); err != nil {
		return err
	}
	it.Alt = art.Alt(d.Title, d.Caption)
	if it.Napkin != nil {
		it.Alt = it.Napkin.Alt
	}
	if it.Format == "meme" {
		it.Alt = d.Title + " " + d.Caption
	}
	if it.Format == "chart" {
		parts := []string{}
		for _, v := range it.Chart {
			parts = append(parts, fmt.Sprintf("%s %d", v.Label, v.Value))
		}
		it.Alt = "Distinct authors per public topic in 28 days. " + strings.Join(parts, ", ") + "."
	}
	if len([]rune(it.Alt)) > 300 {
		return errors.New("shorten the visual caption")
	}
	var links []string
	for _, v := range it.Evidence {
		links = append(links, v.URL)
		if it.Network == "x" {
			break
		}
	}
	it.Comment = strings.Join(links, "\n")
	if len([]rune(it.Comment)) > 1250 {
		return errors.New("source links exceed the comment limit")
	}
	return nil
}
func (b *Board) formatBrief(now time.Time, p Params, cfg Config) (formatItem, editor.FormatBrief, error) {
	f := b.formatState(now)
	var req editor.FormatBrief
	var it formatItem
	if p.Network != "" && p.Network != "x" {
		return it, req, ErrStale
	}
	spec, ok := editor.FormatByID(p.Kind)
	if !ok {
		return it, req, errors.New("choose a format")
	}
	it = formatItem{ID: id(), Format: p.Kind, Network: p.Network, Rev: 1, Created: now.UnixMilli(), Day: day(now), Manual: spec.Native, Topic: clip(p.Format.Topic, 120), Audience: clip(p.Format.Audience, 160), Writer: "Local", Why: spec.Description}
	for _, pick := range f.Picks {
		if pick.Kind != p.Kind {
			continue
		}
		if it.Topic == "" {
			it.Topic = pick.Topic
		}
		if it.Audience == "" {
			it.Audience = pick.Audience
		}
		if it.Topic == pick.Topic {
			it.Why = pick.Why
		}
	}
	if spec.Consent {
		for _, v := range b.People {
			if v.ID == p.Format.PartnerID && !v.Muted && v.Name != "" {
				it.PartnerID, it.Partner = v.ID, v.Name
				break
			}
		}
		it.Contribution = strings.TrimSpace(p.Format.Contribution)
		if it.PartnerID == "" || it.Contribution == "" || len([]rune(it.Contribution)) > 700 || strings.ContainsAny(it.Partner+it.Contribution, "@<>") || linkRE.MatchString(it.Partner+it.Contribution) {
			return it, req, errors.New("choose a contributor and add their exact, link-free words (up to 700 characters)")
		}
	}
	if p.ID != "" {
		for _, src := range f.Sources {
			if src.ID == p.ID {
				it.Evidence = append(it.Evidence, src)
				break
			}
		}
		if len(it.Evidence) == 0 {
			return it, req, errors.New("that source is no longer available")
		}
	}
	if p.Kind == "roundup" {
		for _, v := range f.Sources {
			if v.ID != p.ID && len(it.Evidence) < 3 {
				it.Evidence = append(it.Evidence, v)
			}
		}
		if len(it.Evidence) < 2 {
			return it, req, errors.New("refresh news or feeds for two public sources from this week")
		}
	}
	if it.Topic == "" {
		return it, req, errors.New("choose a topic or add a public source")
	}
	voice := b
	if p.Network == "x" {
		voice = &Board{Voice: b.XVoice, Samples: b.XSamples}
	}
	req = editor.FormatBrief{Topic: it.Topic, Network: p.Network, Format: p.Kind, Audience: it.Audience, Goal: clip(p.Text, 500), Style: b.editorialStyle(voice, p.Network, it.Topic, cfg.Style, now), Samples: strings.Split(voice.Samples, "\n\n")}
	for _, v := range it.Evidence {
		headline := v.Title
		if v.Channel == "LinkedIn" || v.Channel == "X" {
			headline = clip(strings.Join(strings.Fields(v.Text), " "), 80)
		}
		req.Evidence = append(req.Evidence, headline+"\n"+v.Text)
	}
	if it.Format == "chart" {
		if len(f.Topics) < 2 {
			return it, req, errors.New("two observed topics are needed for a comparison")
		}
		it.Chart = f.Topics[:min(5, len(f.Topics))]
		for _, v := range it.Chart {
			req.Evidence = append(req.Evidence, fmt.Sprintf("%s · %d observed authors in 28 days", v.Label, v.Value))
		}
	}
	return it, req, nil
}

func (b *Board) demoFormats(now time.Time) {
	for _, kind := range []string{"poll", "carousel"} {
		item, req, e := b.formatBrief(now, Params{Kind: kind, Format: formatParams{Topic: "AI code review"}}, Config{})
		if e != nil {
			continue
		}
		item.Draft = editor.LocalFormat(req)
		if item.finalize() == nil {
			b.Formats.Items = append(b.Formats.Items, item)
		}
	}
}
func (it formatItem) image(data string) ([]byte, error) {
	if it.Format == "napkin" {
		if it.Napkin == nil || len(it.SketchPNG) == 0 || it.Napkin.Hash != digest(it.SketchPNG) {
			return nil, errors.New("Finish the napkin image before adding it to review.")
		}
		return it.SketchPNG, nil
	}
	if it.Format != "meme" && it.Format != "chart" {
		return art.Render(it.Draft.Title, it.Draft.Caption), nil
	}
	raw, ok := strings.CutPrefix(data, "data:image/png;base64,")
	bad := errors.New("render a valid square PNG before queueing")
	if !ok || len(raw) > 7<<20 {
		return nil, bad
	}
	buf, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(buf) > 5<<20 {
		return nil, bad
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(buf))
	if err != nil || cfg.Width != 1024 || cfg.Height != 1024 {
		return nil, bad
	}
	if _, err := png.Decode(bytes.NewReader(buf)); err != nil {
		return nil, bad
	}
	return buf, nil
}
func formatSeal(c Card) string {
	data, _ := json.Marshal([]string{c.ID, c.FormatID, c.Network, c.Account, c.Body, c.Title, c.Comment, c.URL, c.Alt, digest(c.Image), c.MentionName, c.MentionURL, strings.Join(c.Thread, "\n")})
	return digest(data)
}
func (b *Board) partnerValid(it formatItem) bool {
	if it.PartnerID == "" {
		return false
	}
	for _, p := range b.People {
		if p.ID == it.PartnerID && p.Name == it.Partner && !p.Muted {
			return true
		}
	}
	return false
}

// The format seal describes the preview before the media transfer. Recheck
// the saved draft against the rendered packet at both approval and dispatch.
func (it *formatItem) matchesPublication(p *Publication) bool {
	if p == nil || p.FormatRev != it.Rev {
		return false
	}
	if m := it.Motion; m != nil {
		return p.Kind == "video" && len(p.Assets) == 1 && m.Hash == p.Assets[0].Hash && m.Alt == p.Assets[0].Alt && p.Title == m.title()
	}
	switch it.Format {
	case "poll":
		return p.Kind == "poll" && p.Title == "" && p.Question == it.Draft.Question && slices.Equal(p.Options, it.Draft.Options)
	case "carousel":
		if it.Network == "x" {
			return p.Kind == "gallery" && len(p.Assets) == len(it.Draft.Slides)
		}
		return p.Kind == "document" && it.Network == ""
	case "video":
		return p.Kind == "video"
	default:
		return false
	}
}

func (b *Board) allowFormat(c Card, now time.Time) error {
	if c.FormatID == "" {
		return nil
	}
	it := b.formatItem(c.FormatID)
	if it == nil || it.Day != day(now) || it.CardID != c.ID || c.Kind != "post" || it.Body != c.Body || it.Comment != c.Comment || it.Network != c.Network || it.Bound != formatSeal(c) {
		return ErrStale
	}
	spec, ok := editor.FormatByID(it.Format)
	native := spec.Native || it.Motion != nil
	if !ok || c.Manual || native != (c.Publish != nil) {
		return errors.New("prepare this package in Formats before approval")
	}
	if native && !it.matchesPublication(c.Publish) {
		return errMedia
	}
	if spec.Consent && (!it.Consent || !b.partnerValid(*it)) {
		return errors.New("confirm the contributor approved this exact version in Formats")
	}
	return nil
}

func (b *Board) queueFormat(it *formatItem, s *State, now time.Time, data string, scheduled bool) error {
	return b.queueWithClip(it, s, now, data, scheduled, nil)
}
func (b *Board) queueWithClip(it *formatItem, s *State, now time.Time, data string, scheduled bool, clip []byte) error {
	spec, _ := editor.FormatByID(it.Format)
	pending := s.Live && b.giphyOnly && activeFormat(it.Format) && it.canClip() && it.Motion == nil
	if b.giphyOnly && it.Format != "poll" && !pending && (it.Motion == nil || it.Motion.Provider != "giphy") {
		return errGiphyOnly
	}
	if it.CardID == "" && spec.Consent && (!it.Consent || !b.partnerValid(*it)) {
		return errors.New("record contributor consent to the final wording first")
	}
	c := Card{Kind: "post", Findings: it.Findings, ResearchKey: it.ResearchKey, FormatID: it.ID, Manual: spec.Native, Network: it.Network, Title: spec.Title + " · " + it.Topic, Target: it.Topic, Source: "Formats · " + spec.Title, Body: it.Body, Alt: it.Alt, Reason: it.Why, Comment: it.Comment, Account: s.Settings.Account, Name: "Your LinkedIn profile"}
	count := s.Settings.Posts
	if it.Network == "x" {
		c.Account = s.Settings.XAccount
		c.Name = "Your X account"
		count = s.Settings.XPosts
	}
	if !s.Live {
		c.Account = "Demo profile"
		if it.Network == "x" {
			c.Account = demoXAccount
		}
	}
	if len(it.Evidence) > 0 {
		c.URL = it.Evidence[0].URL
	}
	var err error
	if m := it.Motion; m != nil {
		if len(clip) == 0 {
			old := b.card(it.CardID)
			if old == nil || old.Publish == nil || len(old.Publish.Assets) != 1 {
				return errMedia
			}
			clip = old.Publish.Assets[0].Data
		}
		c.Alt = m.Alt
		c.Manual = false
		if !b.giphyOnly {
			c.Image = art.Render(it.Draft.Title, it.Draft.Caption)
		}
		c.Publish = &Publication{Kind: "video", Title: m.title(), FormatRev: it.Rev, Assets: []PublicationAsset{{Name: "circle-" + m.Provider + ".mp4", Alt: m.Alt, Hash: m.Hash, Data: clip, Size: len(clip)}}}
	} else if pending {
		c.awaitGiphy()
	} else if b.giphyOnly && it.Format == "poll" {
		c.Alt = it.Draft.Question
		// Native polls contain no media bytes. Derive their exact payload
		// from the saved revision even when WebKit is closed.
		if s.Live {
			c.Manual = false
			c.Publish = &Publication{Kind: "poll", FormatRev: it.Rev, Question: it.Draft.Question, Options: slices.Clone(it.Draft.Options)}
		}
	} else if (scheduled || it.CardID != "") && data == "" && (it.Format == "chart" || it.Format == "meme") {
		// A placeholder is never sent. The WebKit renderer stages the final PNG
		// using the same verified revision flow as larger Chrome attachments.
		c.Image = art.Render(it.Draft.Title, it.Draft.Caption)
		c.Manual = true
	} else {
		c.Image, err = it.image(data)
	}
	if err != nil {
		return err
	}
	if err = c.validate(); err != nil {
		return err
	}
	if scheduled {
		c.At = b.suggestedNetworkTime(now, s.Settings, c.Network, count)
	}
	for _, other := range b.Cards {
		if other.ID != it.CardID && other.Day == day(now) && other.Network == c.Network && other.Body == c.Body {
			return errors.New("this copy is already on today’s list")
		}
	}
	if it.CardID == "" {
		if err = b.add(c, now); err != nil {
			return err
		}
		c = b.Cards[len(b.Cards)-1]
		it.CardID = c.ID
	} else {
		old := b.card(it.CardID)
		if old == nil || old.FormatID != it.ID || old.Status != "review" || old.Account != c.Account || old.Day != day(now) {
			return ErrStale
		}
		c.At = old.At
		c.PreviousBody, c.PreviousComment = old.Body, old.Comment
		c.ID, c.Rev, c.Status, c.Created, c.Day, c.Slot = old.ID, old.Rev+1, "review", old.Created, old.Day, old.Slot
		*old = c
	}
	it.Day, it.Bound, it.Status, it.Manual = day(now), formatSeal(c), "review", c.Manual
	b.log(now, "Format ready for review", c.Title, c.URL)
	return nil
}

func (a *Engine) formatCommand(method string, p Params) (any, error) {
	if a.giphyOnly {
		if strings.HasPrefix(method, "formatNapkin") || strings.HasPrefix(method, "formatMuse") || method == "formatClearClip" || method == "formatConcepts" && p.Kind != "" && p.Kind != "gif" {
			return nil, errGiphyOnly
		}
		if method == "formatCover" {
			it := a.st.board().formatItem(p.ID)
			if it == nil || it.Napkin == nil || it.Napkin.Hash == "" {
				return nil, errGiphyOnly
			}
		}
	}
	if method == "formatCover" {
		it := a.st.board().formatItem(p.ID)
		if it == nil || it.Rev != p.Rev {
			return nil, ErrStale
		}
		raw, err := it.image("")
		if err != nil {
			return nil, err
		}
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw), nil
	}
	now := a.now()
	if a.st.Paused {
		return nil, errors.New("resume the agent to work on formats")
	}
	if method == "formatConcepts" || method == "formatTaste" {
		return a.creativeCommand(method, p, now)
	}
	if strings.HasPrefix(method, "formatNapkin") {
		return a.napkinCommand(method, p, now)
	}
	if method == "formatMuseBegin" {
		if err := a.critiqueFilm(p, now); err != nil {
			return nil, err
		}
		now = a.now()
	}
	if strings.HasPrefix(method, "formatMuse") {
		return a.museCommand(method, p, now)
	}
	if a.busy["formats"] || a.busy["daily"] || a.busy["astra"] {
		return nil, errors.New("wait for the current draft or account task to complete")
	}
	if method == "formatRewrite" {
		return a.rewriteFormat(p, now, a.writer(a.st.Settings))
	}
	if method == "formatMake" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return a.makeFormat(ctx, now, p, false, nil)
	}
	return true, a.mutate(func(s *State, b *Board) error {
		if method == "formatDaily" {
			b.Formats.Daily = p.Allow
			return nil
		}
		it := b.formatItem(p.ID)
		if it == nil || it.Rev != p.Rev || it.CardID != "" && it.Status != "review" {
			return ErrStale
		}
		switch method {
		case "formatClearClip":
			c := b.card(it.CardID)
			if c == nil || c.Rev != p.Posts || it.Motion == nil || c.Status != "review" || c.Day != day(now) {
				return ErrStale
			}
			it.Motion = nil
			it.Rev++
			return b.queueFormat(it, s, now, "", false)
		case "formatTiming":
			c := b.card(it.CardID)
			if c == nil || c.Manual || c.Rev != p.Posts || c.Status != "review" || c.Day != day(now) || c.FormatID != it.ID {
				return ErrStale
			}
			if p.At != 0 && (p.At <= now.UnixMilli() || day(time.UnixMilli(p.At)) != day(now)) {
				return errors.New("Choose a later time today or clear the time for immediate dispatch.")
			}
			c.At = p.At
			c.Rev++
		case "formatSave":
			it.Rev++
			it.Consent = false
			next := p.Format.Draft
			// A manual rewrite changes the premise. Never use client-supplied
			// production notes or silently restage the previous copy.
			next.Meme, next.MemeWhy, next.Scene = it.Draft.Meme, it.Draft.MemeWhy, it.Draft.Scene
			if next.Body != it.Draft.Body || next.Title != it.Draft.Title || next.Caption != it.Draft.Caption {
				next.Meme, next.MemeWhy, next.Scene = "", "", ""
				it.Concepts = nil
				if it.Motion != nil && it.Motion.Automatic {
					it.Motion = nil
				}
			}
			it.Draft = next
			if err := it.finalize(); err != nil {
				return err
			}
			if it.CardID != "" {
				if err := b.queueFormat(it, s, now, p.Data, false); err != nil {
					return err
				}
				b.card(it.CardID).Feedback = clip(p.Feedback, 500)
			}
		case "formatConsent":
			if !b.partnerValid(*it) {
				return ErrStale
			}
			it.Consent = p.Allow
			it.Rev++
			if b.giphyOnly && s.Live && it.Consent && it.canClip() {
				return b.queueFormat(it, s, now, "", false)
			}
		case "formatQueue":
			if it.CardID != "" {
				return ErrStale
			}
			return b.queueFormat(it, s, now, p.Data, false)
		case "formatDiscard":
			if it.CardID != "" {
				return ErrStale
			}
			for i := range b.Formats.Items {
				if b.Formats.Items[i].ID == p.ID {
					b.Formats.Items = append(b.Formats.Items[:i], b.Formats.Items[i+1:]...)
					break
				}
			}
		case "formatDone":
			c := b.card(it.CardID)
			if !p.Allow || c == nil || c.Status != "review" || !c.Manual || c.FormatID != it.ID || c.Day != day(now) || c.Publish != nil {
				return ErrStale
			}
			c.Status = "manual"
			c.Result = "Marked complete by you. No provider receipt."
			c.Rev++
			b.log(now, "Manual completion", c.Title, "")
		default:
			return ErrStale
		}
		return nil
	})
}

// The engine lock is always held on entry and return. Provider I/O runs
// outside it, then the workspace and author are checked before committing.
func (a *Engine) makeFormat(ctx context.Context, now time.Time, p Params, daily bool, subject *editor.Brief) (any, error) {
	if a.giphyOnly && (!activeFormat(p.Kind) || p.Format.Pitch != nil) {
		return nil, errGiphyOnly
	}
	if p.Kind == "napkin" {
		return nil, errors.New("Compare napkin ideas before rendering a still image.")
	}
	cfg, live := a.st.Settings, a.st.Live
	if !live {
		cfg = Config{}
	}
	b := a.st.board()
	pending := 0
	for _, v := range b.Formats.Items {
		if v.CardID == "" {
			pending++
		}
	}
	if !daily && pending >= 20 {
		return nil, errors.New("queue or discard an unfinished draft before adding another")
	}
	it, brief, err := b.formatBrief(now, p, cfg)
	if err != nil {
		return nil, err
	}
	if live && cfg.hasWriter() {
		brief.CopyOnly = true
		taste := b.Formats.examples()
		if p.Format.Session != "" {
			round := b.Formats.session(p.Format.Session)
			if daily || !it.canClip() || round == nil || round.Package != "" || round.Brief != conceptKey(p.Format.Topic, p.Text, p.Format.Audience, p.Network) {
				return nil, ErrStale
			}
			if a.giphyOnly {
				if c, ok := round.Winner(); !ok || c.Kind != "gif" {
					return nil, errGiphyOnly
				}
			}
			v := *round
			it.Concepts = &v
			if c, ok := round.Winner(); ok && c.Kind != "text" {
				brief.Goal += "\nSupporting media already selected. Write copy that complements this public sketch without repeating its ending. " + c.Script()
			}
		}
		if !daily && p.PublicTopic && p.Kind != "chart" && !b.Research.Off && strings.TrimSpace(p.Format.Topic) != "" {
			subject = &editor.Brief{Kind: "post", Network: it.Network, Title: it.Topic, Source: "Your brief", PublicTopic: true}
			if len(it.Evidence) > 0 && strings.HasPrefix(it.Evidence[0].ID, "news-") {
				subject.URL = it.Evidence[0].URL
			}
		}
		a.busy["formats"] = true
		a.changed()
		a.mu.Unlock()
		if subject != nil {
			err = a.researchPost(ctx, subject, cfg)
			if err == nil && len(subject.Evidence) == 0 {
				err = editor.ErrNoContribution
			}
			it.ResearchKey = subject.ResearchKey
			it.Findings = subject.Evidence
			brief.Evidence = append(brief.Evidence, it.Findings...)
		}
		if err == nil {
			w := a.writer(cfg)
			it.Draft, err = w.Format(ctx, brief)
			if err == nil && !a.giphyOnly && it.canClip() && it.Concepts == nil && p.Format.Pitch == nil {
				it.Concepts, _ = conceptPlan(ctx, w, editor.CreativeInput{GiphyOnly: a.giphyOnly, Topic: it.Topic, Detail: it.Draft.Body, Audience: it.Audience, Network: it.Network, Taste: taste}, now)
			}
		}
		a.mu.Lock()
		delete(a.busy, "formats")
		a.changed()
		if err != nil {
			return nil, err
		}
		it.Writer = editor.DefaultTextModel
		if cfg.OpenAI.Mode == "plan" {
			it.Writer = editor.DefaultPlanTextModel
		}
	} else {
		it.Draft = editor.LocalFormat(brief)
	}
	if ctx.Err() != nil || a.st.Live != live || a.st.Paused || day(now) != day(a.now()) || live && (a.st.Settings.Account != cfg.Account || a.st.Settings.XAccount != cfg.XAccount || writerIdentity(a.st.Settings) != writerIdentity(cfg)) {
		return nil, ErrStale
	}
	if !daily && p.Format.Pitch != nil && (it.Format == "meme" || it.Format == "video") {
		pitch, ok := p.Format.Pitch.ForDraft()
		if !ok {
			return nil, errors.New("Preview the joke again before attaching it.")
		}
		it.Draft.Meme, it.Draft.MemeWhy, it.Draft.Scene = pitch.Meme, pitch.MemeWhy, pitch.Scene
	}
	if err = it.finalize(); err != nil {
		return nil, err
	}
	return it.ID, a.mutate(func(s *State, b *Board) error {
		if live && a.giphyOnly && it.canClip() && it.PartnerID == "" {
			if daily && !b.Formats.Daily {
				return ErrStale
			}
			// Reserve the same review slot before searching, even during an outage.
			if err := b.queueFormat(&it, s, a.now(), "", daily); err != nil {
				return err
			}
		} else if daily {
			if !b.Formats.Daily {
				return ErrStale
			}
			// A scheduled visual must not silently replace a pass or a
			// text-only choice with the generic artwork.
			noMedia := it.canClip() && live && cfg.hasWriter() && it.Concepts == nil
			if it.Concepts != nil {
				c, ok := it.Concepts.Winner()
				noMedia = !ok || c.Kind == "text"
			}
			if a.giphyOnly && it.Format != "poll" {
				noMedia = it.Motion == nil
			}
			if noMedia {
				b.log(a.now(), "Saved copy without media", it.Topic, "")
			} else if err := b.queueFormat(&it, s, a.now(), "", true); err != nil {
				return err
			}
		}
		if it.Concepts != nil {
			b.Formats.remember(*it.Concepts)
		}
		b.Formats.Items = append([]formatItem{it}, b.Formats.Items...)
		return nil
	})
}

// Only a current public trend or a known, fresh news story may seed an
// automatic search. A format suggestion can otherwise contain a contributor
// name, an arbitrary excerpt or a label aggregated over the last 28 days.
func (b *Board) formatSubject(now time.Time, sources []ideaSource, network string) (*editor.Brief, string) {
	if topics := b.publicTopics(now); len(topics) != 0 {
		return &editor.Brief{Kind: "post", Network: network, Title: topics[0].Name, Source: "Public network discussion"}, ""
	}
	for _, src := range sources {
		if src.author != "" || !strings.HasPrefix(src.ID, "news-") {
			continue
		}
		for _, story := range b.News {
			if story.URL == src.URL && story.Title != "" && !story.Published.After(now) && now.Sub(story.Published) <= 48*time.Hour {
				return &editor.Brief{Kind: "post", Network: network, Title: story.Title, Source: story.Source, URL: story.URL}, src.ID
			}
		}
	}
	return nil, ""
}

func (a *Engine) dailyFormat(ctx context.Context, now time.Time) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.st.Live || !a.st.Real.Formats.Daily || a.st.Paused || a.busy["formats"] || day(now) != day(a.now()) {
		return nil
	}
	b, cfg := &a.st.Real, a.st.Settings
	counts := map[string]int{}
	slots := 0
	for _, c := range b.Cards {
		if c.Day != day(now) || c.pool() != generalPool {
			continue
		}
		slots++
		if c.FormatID != "" {
			return nil
		}
		if c.Kind == "post" {
			counts[c.Network]++
		}
	}
	if slots >= generalDailyLimit {
		return nil
	}
	network := ""
	if cfg.Account == "" || counts[""] >= cfg.Posts {
		if cfg.XAccount == "" || counts["x"] >= cfg.XPosts {
			return nil
		}
		network = "x"
	}
	f := b.formatState(now)
	if len(f.Topics)+len(f.Sources) == 0 {
		return nil
	}
	for _, pick := range f.Picks {
		spec, _ := editor.FormatByID(pick.Kind)
		if spec.Consent || a.giphyOnly && !activeFormat(pick.Kind) {
			continue
		}
		p := Params{Live: true, Kind: pick.Kind, Network: network, Format: formatParams{Topic: pick.Topic, Audience: pick.Audience}}
		var subject *editor.Brief
		if cfg.hasWriter() && !b.Research.Off && pick.Kind != "chart" {
			subject, p.ID = b.formatSubject(now, f.Sources, network)
			if subject == nil {
				return nil
			}
			p.Format.Topic = subject.Title
		} else if len(f.Topics) == 0 && len(f.Sources) > 0 {
			p.ID = f.Sources[0].ID
		}
		_, err := a.makeFormat(ctx, now, p, true, subject)
		if errors.Is(err, editor.ErrNoContribution) {
			return nil
		}
		return err
	}
	return nil
}

// Pairing may supply a missing account on an existing, unapproved post. Bind
// the updated author only if the saved draft matched before pairing.
func (b *Board) bindPostAuthor(c *Card, account string) {
	var it *formatItem
	if c.FormatID != "" {
		it = b.formatItem(c.FormatID)
		if it == nil || it.CardID != c.ID || it.Bound != formatSeal(*c) {
			return
		}
	}
	c.Account = account
	c.Rev++
	if it != nil {
		it.Bound = formatSeal(*c)
	}
}

type formatWriter interface {
	Format(context.Context, editor.FormatBrief) (editor.FormatDraft, error)
}

// Reuse the reviewed evidence, even if the current feed has changed. Never
// ask the model to supply a guest's identity, answer, permission or routing.
func (a *Engine) rewriteFormat(p Params, now time.Time, w formatWriter) (any, error) {
	cfg := a.st.Settings
	b := a.st.board()
	it := b.formatItem(p.ID)
	feedback := strings.TrimSpace(p.Feedback)
	if !a.st.Live || !p.Live || !cfg.hasWriter() || a.st.Paused || it == nil || it.Rev != p.Rev || feedback == "" || len([]rune(feedback)) > 1500 {
		return nil, ErrStale
	}
	cardID := it.CardID
	cardRev := 0
	if cardID != "" {
		c := b.card(cardID)
		if c == nil || c.Status != "review" || c.Day != day(now) || it.Bound != formatSeal(*c) {
			return nil, ErrStale
		}
		cardRev = c.Rev
	}
	prior, err := json.Marshal(it.Draft)
	if err != nil {
		return nil, err
	}
	voice := b
	if it.Network == "x" {
		voice = &Board{Voice: b.XVoice, Samples: b.XSamples}
	}
	req := editor.FormatBrief{
		Revision: true, CopyOnly: true,
		Topic: it.Topic, Audience: it.Audience, Network: it.Network, Format: it.Format,
		Style:   b.editorialStyle(voice, it.Network, it.Topic, cfg.Style, now),
		Samples: strings.Split(voice.Samples, "\n\n"),
		Goal:    "Revise the saved draft. Preserve the stated facts and address this feedback. " + feedback + "\nSaved draft for reference only\n" + string(prior),
	}
	for _, v := range it.Evidence {
		req.Evidence = append(req.Evidence, v.Text)
	}
	req.Evidence = append(req.Evidence, it.Findings...)
	for _, v := range it.Chart {
		req.Evidence = append(req.Evidence, fmt.Sprintf("%s · %d observed authors in 28 days", v.Label, v.Value))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	a.busy["formats"] = true
	a.changed()
	eligible, taste := it.canClip(), b.Formats.examples()
	a.mu.Unlock()
	draft, err := w.Format(ctx, req)
	var next *conceptSession
	if live, ok := w.(editor.OpenAI); ok && !a.giphyOnly && eligible && err == nil {
		next, _ = conceptPlan(ctx, live, editor.CreativeInput{GiphyOnly: a.giphyOnly, Topic: req.Topic, Detail: draft.Body, Audience: req.Audience, Network: req.Network, Taste: taste}, now)
	}
	a.mu.Lock()
	delete(a.busy, "formats")
	a.changed()
	if err != nil {
		return nil, err
	}
	cur := a.st.Settings
	if ctx.Err() != nil || !a.st.Live || a.st.Paused || day(now) != day(a.now()) || cur.Account != cfg.Account || cur.XAccount != cfg.XAccount || cur.OpenAI.Active != cfg.OpenAI.Active || cur.OpenAI.Mode != cfg.OpenAI.Mode || cur.AIKey != cfg.AIKey {
		return nil, ErrStale
	}
	return true, a.mutate(func(s *State, b *Board) error {
		item := b.formatItem(p.ID)
		if item == nil || item.Rev != p.Rev || item.CardID != cardID {
			return ErrStale
		}
		item.Rev++
		item.Consent = false
		item.Writer = editor.DefaultTextModel
		if cfg.OpenAI.Mode == "plan" {
			item.Writer = editor.DefaultPlanTextModel
		}
		item.Draft = draft
		item.Concepts = next
		if item.Motion != nil && item.Motion.Automatic {
			item.Motion = nil
		}
		if next != nil {
			b.Formats.remember(*next)
		}
		if err := item.finalize(); err != nil {
			return err
		}
		if cardID != "" {
			c := b.card(cardID)
			if c == nil || c.Status != "review" || c.Rev != cardRev {
				return ErrStale
			}
			if err := b.queueFormat(item, s, a.now(), "", false); err != nil {
				return err
			}
			c.Feedback = feedback
		}
		return nil
	})
}
