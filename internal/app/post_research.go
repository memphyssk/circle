package app

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
)

// Only an explicit public topic or a known public story is a search lead.
// A draft, private context and revision requests stay out of web research.
func (b *Board) postLead(v editor.Brief, now time.Time) (editor.ResearchSource, bool) {
	match := func(title, source, link string) bool {
		return (v.Title == title || v.Title == clip(title, 160)) &&
			(v.Source == source || v.Source == clip(source, 100)) && link == v.URL
	}
	for _, s := range b.News {
		if match(s.Title, s.Source, s.URL) {
			return editor.ResearchSource{Title: s.Title, URL: s.URL}, true
		}
	}
	switch v.Source {
	case "Research":
		for _, record := range b.Research.Items {
			if record.Kind == "person" || record.Profile != "" {
				continue
			}
			for _, s := range record.Sources {
				if match(s.Title, "Research", s.URL) {
					return editor.ResearchSource{Title: s.Title, URL: s.URL}, true
				}
			}
		}
	case "Public network discussion", "Recurring public topic":
		for _, topic := range b.publicTopics(now) {
			if match(topic.Name, v.Source, "") {
				return editor.ResearchSource{Title: topic.Name}, true
			}
		}
	case "Earlier public writing":
		for _, row := range b.missionFollowups(v.Network, now) {
			title := "Revisiting " + row.Topic
			if row.Headline != "" {
				title = clip(title+" · "+row.Headline, 150)
			}
			if match(title, v.Source, row.URL) {
				if row.Headline != "" {
					return editor.ResearchSource{Title: row.Headline, URL: row.URL}, true
				}
				// Don't visit the author's profile or search the previous post.
				return editor.ResearchSource{Title: row.Topic}, true
			}
		}
	default:
		if v.PublicTopic {
			return editor.ResearchSource{Title: v.Title, URL: v.URL}, true
		}
		// An original personal brief stays between the author and the writer.
		return editor.ResearchSource{}, false
	}
	// A stale public reference must not downgrade into an unresearched draft.
	return editor.ResearchSource{}, true
}

var (
	postHNPrefix   = regexp.MustCompile(`(?i)^(?:ask|show|tell|launch) hn:\s*`)
	postSeparators = regexp.MustCompile(`[:;/|"“”$%…·]`)
	postReference  = regexp.MustCompile(`(?i)(?:\S*@\S+|https?://\S+|www\.\S+|\b[\pL\d.-]+\.[a-z]{2,}\b\S*|\[\d+\])`)
)

func postQuery(title string, paid bool) string {
	title = postHNPrefix.ReplaceAllString(title, "")
	if postReference.MatchString(title) {
		return ""
	}
	q, err := editor.CleanResearchQuery(clip(postSeparators.ReplaceAllString(title, " "), 140))
	if err != nil {
		return ""
	}
	// Indexes match all query words. Prefer a named product, event or
	// version over submitting a full headline written by one publication.
	if paid || len(strings.Fields(q)) <= 4 {
		return q
	}
	if labels := textTopics(q); len(labels) > 0 {
		label, _ := editor.CleanResearchQuery(labels[0])
		return label
	}
	var terms []string
	for _, w := range focusWords.FindAllString(q, -1) {
		if focusName(w) || termCandidate(strings.ToLower(w)) {
			terms = append(terms, w)
		}
		if len(terms) == 3 {
			break
		}
	}
	if len(terms) < 2 {
		return q
	}
	query, _ := editor.CleanResearchQuery(strings.Join(terms, " "))
	return query
}

func postText(s string, n int) string {
	return clip(strings.Join(strings.Fields(postReference.ReplaceAllString(s, " ")), " "), n)
}

func postEvidence(src []editor.ResearchSource) []string {
	var evidence []string
	for _, s := range src {
		if s.Title != "" && s.Excerpt != "" {
			evidence = append(evidence, s.Title+"\n"+s.Excerpt)
		}
	}
	return evidence
}

func (a *Engine) researchPost(ctx context.Context, v *editor.Brief, cfg Config) error {
	return a.researchStory(ctx, v, cfg, a.walkPublic)
}

func (a *Engine) researchStory(ctx context.Context, v *editor.Brief, cfg Config, walk publicWalk) error {
	if v.Kind != "post" {
		return nil
	}
	v.Evidence, v.ResearchKey = nil, ""
	if err := ctx.Err(); err != nil {
		return err
	}
	a.mu.Lock()
	b := &a.st.Real
	if !a.st.Live || !cfg.hasWriter() || b.Research.Off {
		a.mu.Unlock()
		return nil
	}
	lead, public := b.postLead(*v, a.now())
	a.mu.Unlock()
	if !public {
		return nil
	}
	// Full public title for model planning, including product and version.
	topic := postQuery(lead.Title, true)
	if topic == "" && !(v.PublicTopic && sources.SafeResearchURL(lead.URL)) {
		return editor.ErrNoContribution
	}
	seed := editor.Investigation{Kind: "post", Topic: topic}
	if u := sources.CleanResearchURL(lead.URL); u != "" {
		seed.Links = []editor.ResearchSource{{Title: walkText(lead.Title, 180), URL: u}}
	}
	it, err := a.deepPublicWith(ctx, cfg, seed, walk)
	if err != nil {
		return err
	}
	v.ResearchKey, v.Evidence = it.Key, it.writingEvidence()
	if it.Key != "" && len(v.Evidence) == 0 {
		return editor.ErrNoContribution
	}
	return nil
}
