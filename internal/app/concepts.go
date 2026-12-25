package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

// Reviews are private workspace records. Neither a positive taste rating
// nor a critic decision is a social approval or a generation ticket.
type conceptSession struct {
	ID, Topic, Audience, Network, Brief, Package string
	Rev                                          int
	At                                           int64
	editor.CreativeRound
	Film *editor.MemePlan `json:",omitempty"`
}
type tasteEntry struct {
	ID    string
	Index int
	editor.Rating
}

func (f FormatLog) examples() []editor.Rating {
	var list []editor.Rating
	for _, v := range f.Taste[:min(16, len(f.Taste))] {
		e := v.Rating
		e.Asset = "" // no asset references or URLs go to the writer
		list = append(list, e)
	}
	return list
}
func (f *FormatLog) remember(s conceptSession) {
	if s.ID == "" {
		return
	}
	for _, old := range f.Rounds {
		if s.ID == old.ID {
			return
		}
	}
	f.Rounds = append([]conceptSession{s}, f.Rounds[:min(19, len(f.Rounds))]...)
}
func (f FormatLog) session(key string) *conceptSession {
	if key == "" {
		return nil
	}
	for i, s := range f.Rounds {
		if s.ID == key {
			return &f.Rounds[i]
		}
	}
	for i := range f.Items {
		if s := f.Items[i].Concepts; s != nil && s.ID == key {
			return s
		}
	}
	return nil
}
func (f *FormatLog) rate(p Params) error {
	if !p.Live || p.phone != nil || p.telegram != nil {
		return ErrStale
	}
	k := p.Posts
	same := func(v tasteEntry) bool { return v.ID == p.ID && v.Index == k }
	if p.Clear {
		f.Taste = slices.DeleteFunc(f.Taste, same)
		return nil
	}
	r := f.session(p.ID)
	if r == nil || k < 1 || k > len(r.Ideas) {
		return ErrStale
	}
	c := r.Ideas[k-1]
	if p.Data != "" && ((c.Kind != "gif" && c.Kind != "meme") || !gifID.MatchString(p.Data)) {
		return ErrStale
	}
	note := strings.TrimSpace(p.Note)
	if note != "" && (!publishText(note, 160) || strings.ContainsAny(note, "@<>") || linkRE.MatchString(note)) {
		return errors.New("Use a short public preference without links or handles.")
	}
	v := tasteEntry{ID: r.ID, Index: k, Rating: editor.Rating{Topic: r.Topic, Like: p.Allow, Idea: c, Note: note, Asset: p.Data}}
	f.Taste = slices.DeleteFunc(f.Taste, same)
	f.Taste = append([]tasteEntry{v}, f.Taste[:min(39, len(f.Taste))]...)
	return nil
}
func conceptKey(topic, detail, audience, network string) string {
	data, _ := json.Marshal([]string{strings.TrimSpace(topic), strings.TrimSpace(detail), strings.TrimSpace(audience), network})
	return digest(data)
}
func conceptPlan(ctx context.Context, w editor.OpenAI, in editor.CreativeInput, now time.Time) (*conceptSession, error) {
	r, err := w.Concepts(ctx, in)
	if err != nil {
		return nil, err
	}
	s := &conceptSession{ID: id(), Topic: in.Topic, Audience: in.Audience, Network: in.Network, Brief: conceptKey(in.Topic, in.Detail, in.Audience, in.Network), At: now.UnixMilli(), CreativeRound: r}
	if c, ok := r.Winner(); ok && in.FilmOnly {
		film, err := w.PreviewFilm(ctx, in, c)
		if err != nil {
			return nil, err
		}
		s.Film = &film
	}
	return s, nil
}

func (a *Engine) creativeCommand(method string, p Params, now time.Time) (any, error) {
	if !p.Live || !a.st.Live || p.phone != nil || p.telegram != nil {
		return nil, ErrStale
	}
	if method == "formatTaste" {
		return true, a.mutate(func(_ *State, b *Board) error { return b.Formats.rate(p) })
	}
	b, cfg := a.st.board(), a.st.Settings
	if !cfg.hasWriter() {
		return nil, errors.New("Connect the writer in Settings to use the creative critic.")
	}
	if a.busy["concepts"] {
		return nil, errors.New("The critic is still working.")
	}
	in := editor.CreativeInput{Topic: strings.TrimSpace(p.Format.Topic), Detail: strings.TrimSpace(p.Text), Audience: strings.TrimSpace(p.Format.Audience), Network: p.Network, Taste: b.Formats.examples()}
	in.GiphyOnly = a.giphyOnly
	in.FilmOnly = p.Kind == "film"
	in.NapkinOnly = p.Kind == "napkin"
	if p.ID != "" {
		it := b.formatItem(p.ID)
		if !b.clipVersion(it, p, now) {
			return nil, ErrStale
		}
		in.Topic, in.Detail, in.Audience, in.Network = it.Topic, it.Body, it.Audience, it.Network
	} else if !p.PublicTopic || !publishText(in.Topic, 120) || len([]rune(in.Detail)) > 500 || len([]rune(in.Audience)) > 160 || p.Rev != 0 || p.Posts != 0 || in.Network != "" && in.Network != "x" {
		return nil, errors.New("Enter a short public topic and audience.")
	}
	for _, old := range b.Formats.Rounds {
		if old.Topic == in.Topic {
			if c, ok := old.Winner(); ok {
				in.Avoid = append(in.Avoid, c.Script())
			}
			if len(in.Avoid) == 3 {
				break
			}
		}
	}
	w := a.writer(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	a.busy["concepts"] = true
	a.mu.Unlock()
	plan, err := conceptPlan(ctx, w, in, now)
	a.mu.Lock()
	delete(a.busy, "concepts")
	if err != nil {
		return nil, err
	}
	cur := a.st.Settings
	if !a.st.Live || a.st.Paused || cur.Account != cfg.Account || cur.XAccount != cfg.XAccount || writerIdentity(cur) != writerIdentity(cfg) {
		return nil, ErrStale
	}
	plan.Package, plan.Rev = p.ID, p.Rev
	return plan, a.mutate(func(_ *State, b *Board) error {
		if p.ID != "" {
			it := b.formatItem(p.ID)
			if !b.clipVersion(it, p, a.now()) || it.Body != in.Detail {
				return ErrStale
			}
			it.Concepts = plan
		}
		b.Formats.remember(*plan)
		return nil
	})
}

func (a *Engine) critiqueFilm(p Params, now time.Time) error {
	b, cfg := a.st.board(), a.st.Settings
	it := b.formatItem(p.ID)
	if !p.Allow || !p.Live || !a.st.Live || p.phone != nil || p.telegram != nil || !b.clipVersion(it, p, now) || it.Muse != nil || !publishText(p.Text, 1200) {
		return ErrStale
	}
	if !cfg.hasWriter() {
		return errors.New("Connect the writer before spending creator credits.")
	}
	if a.busy["filmCritic"] {
		return errors.New("A film is already under review.")
	}
	in := b.Formats.examples()
	topic, post := it.Topic, it.Body
	w := a.writer(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	a.busy["filmCritic"] = true
	a.mu.Unlock()
	err := w.CheckFilm(ctx, topic, post, p.Text, in)
	a.mu.Lock()
	delete(a.busy, "filmCritic")
	cur := a.st.Settings
	if !a.st.Live || a.st.Paused || cur.Account != cfg.Account || cur.XAccount != cfg.XAccount || writerIdentity(cur) != writerIdentity(cfg) {
		return ErrStale
	}
	return err
}
