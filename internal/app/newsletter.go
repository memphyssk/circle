package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
)

type savedEdition struct {
	Title, Body string
	ResearchKey string `json:",omitempty"`
	Created     int64
	Rev, Posts  int
	Extracts    bool
}

func editionSources(b *Board, now time.Time) []strategyPost {
	var result []strategyPost
	for _, p := range b.Strategy.Posts {
		if !p.Public || p.Published > now.UnixMilli() || p.Published < now.AddDate(0, 0, -7).UnixMilli() || !sources.PublicURL(p.URL) || len(strings.Fields(p.Body)) < 6 {
			continue
		}
		result = append(result, p)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Published == result[j].Published {
			return result[i].URL < result[j].URL
		}
		return result[i].Published > result[j].Published
	})
	seen := map[string]bool{}
	unique := result[:0]
	for _, p := range result {
		k := strategyKey("", p.Body)
		if seen[k] || seen[p.URL] {
			continue
		}
		seen[k] = true
		seen[p.URL] = true
		unique = append(unique, p)
		if len(unique) == 6 {
			break
		}
	}
	return unique
}
func editionMatch(b *Board, posts []strategyPost) bool {
	for _, p := range posts {
		found := false
		for _, cur := range b.Strategy.Posts {
			if cur.Public && cur.URL == p.URL && cur.Body == p.Body {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
func weeklyDigest(posts []strategyPost, now time.Time) editor.EditionText {
	var body []string
	for _, p := range posts {
		excerpt := clip(p.Body, 650)
		if len(excerpt) < len(strings.TrimSpace(p.Body)) {
			excerpt += "…"
		}
		body = append(body, excerpt)
	}
	return editor.EditionText{Title: "Notes from the week of " + now.AddDate(0, 0, -6).Format("2 January"), Body: strings.Join(body, "\n\n")}
}
func (a *Engine) beginEdition(auto bool) error {
	s := &a.st
	r := &a.overnight
	if !s.Live || s.Paused || r.writing || s.Real.Newsletter.Body != "" {
		return errors.New("Finish or clear the current edition before drafting another.")
	}
	now := a.now()
	posts := editionSources(&s.Real, now)
	if len(posts) < 2 {
		return errors.New("Circle needs two different public posts of yours from the last seven days.")
	}
	cfg := s.Settings
	old := s.Real.Newsletter
	style := s.Real.editorialStyle(&s.Real, "", "weekly newsletter", cfg.Style, now)
	writer := a.writer(cfg)
	r.writing = true
	r.editionMessage = ""
	go func() {
		var sourceText, links []string
		for _, post := range posts {
			sourceText = append(sourceText, post.Body)
			links = append(links, post.URL)
		}
		var text editor.EditionText
		var report researchItem
		var err error
		if cfg.hasWriter() {
			ctx, cancel := context.WithTimeout(context.Background(), 7*time.Minute)
			report, err = a.deepPublic(ctx, cfg, publicWritingSeed("long", sourceText...))
			if err == nil {
				text, err = writer.Newsletter(ctx, sourceText, style, report.writingEvidence()...)
			}
			cancel()
		}
		extracts := !cfg.hasWriter() || err != nil
		if extracts {
			text = weeklyDigest(posts, now)
			report = researchItem{}
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		r.writing = false
		if !s.Live || s.Paused || a.backup.restoring || auto && !s.Briefing.Weekly || s.Real.Newsletter != old || s.Settings.Account != cfg.Account || s.Settings.XAccount != cfg.XAccount || writerIdentity(s.Settings) != writerIdentity(cfg) || !editionMatch(&s.Real, posts) {
			r.editionMessage = "The account or source posts changed. Draft again when ready."
			a.changed()
			return
		}
		if err != nil {
			r.editionMessage = "OpenAI didn’t finish this edition. Circle saved excerpts instead."
		}
		if err := a.mutate(func(s *State, b *Board) error {
			b.Newsletter = savedEdition{ResearchKey: report.Key, Title: text.Title, Body: text.Body + "\n\nOriginal posts\n" + strings.Join(links, "\n"), Posts: len(posts), Extracts: extracts, Created: now.UnixMilli(), Rev: old.Rev + 1}
			b.log(now, "Substack draft ready", fmt.Sprintf("From %d public posts.", len(posts)), "")
			return nil
		}); err != nil {
			r.editionMessage = "Couldn’t save the weekly draft in this workspace."
			a.changed()
		}
	}()
	return nil
}
func (a *Engine) editionCommand(method string, p Params) (any, error) {
	r := &a.overnight
	if method == "editionCreate" {
		return true, a.beginEdition(false)
	}
	if method == "editionAuto" {
		r.nextEdition = time.Time{}
		return true, a.mutate(func(s *State, b *Board) error { s.Briefing.Weekly = p.Enabled; return nil })
	}
	if r.writing {
		return nil, ErrStale
	}
	r.editionMessage = ""
	return true, a.mutate(func(s *State, b *Board) error {
		n := &b.Newsletter
		if n.Rev != p.Rev || n.Body == "" {
			return ErrStale
		}
		switch method {
		case "editionSave":
			title := strings.Join(strings.Fields(p.Title), " ")
			body := strings.TrimSpace(p.Body)
			if title == "" || body == "" || utf8.RuneCountInString(title) > 160 || utf8.RuneCountInString(body) > 24000 {
				return errors.New("Enter a title up to 160 characters and a body up to 24,000 characters.")
			}
			n.Title = title
			n.Body = body
			n.Rev++
		case "editionClear":
			*n = savedEdition{Created: n.Created, Rev: n.Rev + 1}
		default:
			return ErrStale
		}
		return nil
	})
}
