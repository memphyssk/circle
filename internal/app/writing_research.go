package app

import (
	"context"
	"regexp"
	"strings"

	"github.com/local/circle/internal/editor"
)

type writingLookup func(context.Context, Config, editor.Investigation) (researchItem, error)

var redditAuthorRef = regexp.MustCompile(`(?i)(?:^|[^a-z0-9_])/?(?:u|user)/[a-z0-9_-]+`)

// Callers supply only already-public writing. Keep a place for each post
// even when the first one is long. Never pass the writer's brief, targeting
// preferences, contacts, match reasons, style or examples to the researcher.
func publicWritingSeed(kind string, texts ...string) editor.Investigation {
	var excerpts []string
	for _, s := range texts {
		text := walkText(redditAuthorRef.ReplaceAllString(authorWords(s), " "), 1950/len(texts))
		if text != "" {
			excerpts = append(excerpts, text)
		}
	}
	body := strings.Join(excerpts, "\n")
	topic := postQuery(strings.Join(walkWords.FindAllString(body, 24), " "), false)
	return editor.Investigation{Kind: kind, Topic: topic, Context: body}
}

func (b *Board) attachWritingResearch(c *Card, key string) {
	if key == "" {
		return
	}
	c.ResearchKey = key
	if report := b.researchItem(key); report != nil {
		c.Findings = report.writingEvidence()
	}
}
