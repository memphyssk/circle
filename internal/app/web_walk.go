package app

import (
	"context"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
)

// An investigation only accepts public input. Credentials for writing or
// searching belong to the respective clients, never to the public page reader.
type investigationPlanner interface {
	PlanInvestigation(context.Context, editor.Investigation) (editor.SearchPlan, error)
	SynthesizeInvestigation(context.Context, editor.Investigation) ([]editor.Finding, error)
}

type webReport struct {
	ActivityInsights []editor.ActivityInsight
	Sources          []editor.ResearchSource
	Findings         []editor.Finding
	Queries          []string
	Pages            int // Attempted public pages, excluding automatic redirect hops.
}

type walkLimit struct {
	rounds, queries, pages int
	timeout                time.Duration
}

func researchLimit(kind string) walkLimit {
	switch kind {
	case "reply":
		return walkLimit{2, 2, 8, 90 * time.Second}
	case "long":
		return walkLimit{5, 6, 30, 5 * time.Minute}
	default:
		return walkLimit{3, 4, 16, 3 * time.Minute}
	}
}

type webWalk struct {
	brief                    editor.Investigation
	limit                    walkLimit
	pages                    int
	readable                 map[int]bool // one-based source IDs of documents we actually read
	visited, asked, passages map[string]bool
}

var walkHandle = regexp.MustCompile(`^@[A-Za-z0-9_]{1,30}$`)
var walkWords = regexp.MustCompile(`[\pL\pM\pN]+`)
var walkSecret = regexp.MustCompile(`(?i)\b(?:sk-[a-z0-9_-]{6,}|gh[pousr]_[a-z0-9_]{10,}|[a-z0-9_-]{36,}|(?:bearer|authorization|api[ _-]?key|access[ _-]?token|secret|password|token|credential|passphrase)\b(?:\s*[:=]\s*|\s+)(?:bearer\s+)?[^\s,;]+)`)

func walkText(s string, limit int) string {
	return postText(walkSecret.ReplaceAllString(s, " "), limit)
}

// Store only cleaned public URLs even when the caller is a trusted search
// client. Anchor text and index titles alone never count as evidence.
func walkLink(s editor.ResearchSource) editor.ResearchSource {
	s.URL = sources.CleanResearchURL(s.URL)
	if s.URL == "" {
		return editor.ResearchSource{}
	}
	s.Title = walkText(s.Title, 200)
	if s.Title == "" {
		u, _ := url.Parse(s.URL)
		s.Title = u.Hostname()
	}
	s.Excerpt = walkText(s.Excerpt, 12000)
	return s
}

func (w *webWalk) evidence(s editor.ResearchSource, document bool) {
	if s.URL == "" || len(w.brief.Sources) >= 40 || len(strings.Fields(s.Excerpt)) < 8 || strings.EqualFold(s.Title, s.Excerpt) {
		return
	}
	key := digest([]byte(strings.ToLower(s.Excerpt)))
	if w.passages[key] {
		return
	}
	for _, prev := range w.brief.Sources {
		if prev.URL == s.URL {
			return
		}
		// Syndications may add a short footer or a stripped link. Keep
		// distinct reporting when just the opening words match.
		small, large := s.Excerpt, prev.Excerpt
		if len(small) > len(large) {
			small, large = large, small
		}
		if len(small) >= 100 && len(large)-len(small) <= 24 && strings.HasPrefix(large, small) {
			return
		}
	}
	w.passages[key] = true
	w.brief.Sources = append(w.brief.Sources, s)
	w.readable[len(w.brief.Sources)] = document
}

// Interleave the links found on distinct pages or in different searches.
// Otherwise a site's navigation links could crowd out all other leads.
func (w *webWalk) candidates(groups [][]editor.ResearchSource) []editor.ResearchSource {
	seen := map[string]bool{}
	var out []editor.ResearchSource
	for i := 0; len(out) < 64; i++ {
		active := false
		for _, g := range groups {
			if i >= len(g) {
				continue
			}
			active = true
			s := g[i]
			if s.URL != "" && !seen[s.URL] && !w.visited[s.URL] {
				seen[s.URL] = true
				out = append(out, s)
				if len(out) == 64 {
					break
				}
			}
		}
		if !active {
			break
		}
	}
	return out
}

func (w *webWalk) visit(ctx context.Context, read func(context.Context, []string) []sources.PublicPage, selected []editor.ResearchSource) {
	if read == nil || ctx.Err() != nil {
		return
	}
	var links []string
	var batch []editor.ResearchSource
	for _, s := range selected {
		if len(links) >= 6 || w.pages >= w.limit.pages {
			break
		}
		if s.URL == "" || w.visited[s.URL] {
			continue
		}
		w.pages++
		w.visited[s.URL] = true
		links = append(links, s.URL)
		batch = append(batch, s)
	}
	if len(links) == 0 {
		return
	}
	rows := read(ctx, links)
	groups := [][]editor.ResearchSource{w.brief.Links}
	for i, s := range batch {
		document := false
		// A hosted search may provide a supported finding even when the
		// original publisher declined the anonymous read.
		if i < len(rows) {
			p := rows[i]
			if dest := sources.CleanResearchURL(p.URL); dest != "" {
				w.visited[dest] = true
				if body := walkText(p.Text, 12000); len(strings.Fields(body)) >= 8 {
					document = true
					s = editor.ResearchSource{URL: dest, Title: p.Title, Excerpt: body}
					if s.Title == "" {
						s.Title = batch[i].Title
					}
				}
				var group []editor.ResearchSource
				for _, link := range p.Links[:min(len(p.Links), 36)] {
					group = append(group, walkLink(editor.ResearchSource{Title: link.Title, URL: link.URL}))
				}
				groups = append(groups, group)
			}
		}
		w.evidence(walkLink(s), document)
	}
	w.brief.Links = w.candidates(groups)
}

// A display name and a platform or directory keyword are ambiguous. Require
// an additional search term, such as a project, role or technical claim.
func walkQualified(person, query string) bool {
	if person == "" {
		return true
	}
	name := walkWords.FindAllString(strings.ToLower(person), -1)
	for _, word := range walkWords.FindAllString(strings.ToLower(query), -1) {
		switch word {
		case "profile", "contacts", "connections", "professional", "people", "linkedin", "twitter", "bio", "biography":
			continue
		}
		if len(word) >= 2 && !slices.Contains(name, word) {
			return true
		}
	}
	return false
}

func (w *webWalk) search(ctx context.Context, client researchClient, terms []string) []editor.ResearchSource {
	if client == nil {
		return nil
	}
	var groups [][]editor.ResearchSource
	// Reserve search capacity for questions that arise after reading.
	maxCalls := min(2, w.limit.queries-len(w.brief.Queries))
	if w.brief.Kind == "reply" {
		maxCalls = min(1, maxCalls)
	}
	for _, term := range terms {
		if maxCalls <= 0 || ctx.Err() != nil {
			break
		}
		q, err := editor.CleanResearchQuery(term)
		k := strings.ToLower(q)
		if err != nil || w.asked[k] || walkSecret.MatchString(q) || !walkQualified(w.brief.Person, q) {
			continue
		}
		maxCalls--
		w.asked[k] = true
		w.brief.Queries = append(w.brief.Queries, q)
		found, err := client.Research(ctx, q)
		if err != nil {
			continue
		}
		var group []editor.ResearchSource
		for _, s := range found.Sources[:min(len(found.Sources), 8)] {
			if found.Provider != "OpenAI web search" || w.brief.Kind == "person" {
				s.Excerpt = ""
			}
			s = walkLink(s)
			if w.visited[s.URL] {
				// A cited summary may recover an inaccessible original,
				// without a second request for the same public URL.
				w.evidence(s, false)
				continue
			}
			group = append(group, s)
		}
		groups = append(groups, group)
	}
	return w.candidates(groups)
}

// The writer may choose another source on any domain. New URLs are clean
// public paths only. Query parameters are available through numbered links
// returned by the reader and search clients, not composed by the model.
func (w *webWalk) choose(p editor.SearchPlan) []editor.ResearchSource {
	var selected []editor.ResearchSource
	for _, n := range p.Links[:min(len(p.Links), 6)] {
		if n > 0 && n <= len(w.brief.Links) {
			selected = append(selected, w.brief.Links[n-1])
		}
	}
	for _, raw := range p.URLs[:min(len(p.URLs), 3)] {
		if !strings.ContainsAny(raw, "?#") {
			selected = append(selected, walkLink(editor.ResearchSource{URL: raw}))
		}
	}
	return selected
}

// A hosted search summary isn't an original passage about a person.
// This also applies to a person mentioned in a topical reply.
func (w *webWalk) supported(f editor.Finding) bool {
	personal := f.Kind == "persona" || f.Kind == "connection" || f.Kind == "engagement"
	if w.brief.Kind == "person" && !personal || personal && w.brief.Person == "" || len(f.Sources) == 0 {
		return false
	}
	for _, id := range f.Sources {
		if id < 1 || id > len(w.brief.Sources) || personal && !w.readable[id] {
			return false
		}
	}
	return true
}

// Only the synthesis step can attribute an excerpt to a public identity.
// Uncited pages may describe a namesake. Never save them in a person report.
func (r webReport) citedOnly() webReport {
	out := webReport{Pages: r.Pages, Queries: r.Queries}
	remap := map[int]int{}
	for _, f := range r.Findings {
		f.Sources = slices.Clone(f.Sources)
		for i, id := range f.Sources {
			if remap[id] == 0 {
				out.Sources = append(out.Sources, r.Sources[id-1])
				remap[id] = len(out.Sources)
			}
			f.Sources[i] = remap[id]
		}
		out.Findings = append(out.Findings, f)
	}
	return out
}

func investigateWeb(ctx context.Context, seed editor.Investigation, planner investigationPlanner, search researchClient, read func(context.Context, []string) []sources.PublicPage) (webReport, error) {
	if err := ctx.Err(); err != nil {
		return webReport{}, err
	}
	limit := researchLimit(seed.Kind)
	ctx, cancel := context.WithTimeout(ctx, limit.timeout)
	defer cancel()
	deadline, _ := ctx.Deadline()
	// Save part of the caller's actual remaining time for synthesis.
	crawl, stop := context.WithDeadline(ctx, deadline.Add(-min(time.Until(deadline)/4, 50*time.Second)))
	defer stop()
	w := webWalk{limit: limit, visited: map[string]bool{}, asked: map[string]bool{}, passages: map[string]bool{}, readable: map[int]bool{}}
	w.brief = editor.Investigation{Kind: seed.Kind, Topic: walkText(seed.Topic, 300), Context: walkText(seed.Context, 3000), Person: walkText(seed.Person, 140), Profile: sources.CleanResearchURL(seed.Profile)}
	for _, row := range seed.Activity[:min(len(seed.Activity), 16)] {
		if s := walkText(row, 500); s != "" {
			w.brief.Activity = append(w.brief.Activity, s)
		}
	}
	if walkHandle.MatchString(seed.Profile) && !walkSecret.MatchString(seed.Profile) {
		w.brief.Profile = seed.Profile
	}
	for _, s := range seed.Sources[:min(len(seed.Sources), 8)] {
		w.evidence(walkLink(s), false)
	}
	for _, s := range seed.Links[:min(len(seed.Links), 64)] {
		s.Excerpt = ""
		if link := walkLink(s); link.URL != "" {
			w.brief.Links = append(w.brief.Links, link)
		}
	}
	// Read supplied public pages before planning. Never treat the subject's
	// identity anchor as a navigation request.
	w.visit(crawl, read, w.brief.Links)
	if w.brief.Topic == "" && w.brief.Person == "" && len(w.brief.Sources) > 0 {
		w.brief.Topic = w.brief.Sources[0].Title
	}
	for round := 0; round < limit.rounds && w.pages < limit.pages && crawl.Err() == nil; round++ {
		var plan editor.SearchPlan
		var err error
		if planner != nil {
			plan, err = planner.PlanInvestigation(crawl, w.brief)
		}
		if planner == nil || err != nil {
			if round != 0 || seed.Person != "" || seed.Kind == "person" {
				break
			}
			// Only the supplied public topic can be a fallback search.
			// Never substitute context, identity, or text found on a page.
			plan = editor.SearchPlan{Queries: []string{seed.Topic}}
		}
		beforePages, beforeQueries := w.pages, len(w.brief.Queries)
		selected := w.choose(plan)
		found := w.search(crawl, search, plan.Queries)
		w.brief.Links = w.candidates([][]editor.ResearchSource{found, w.brief.Links})
		w.visit(crawl, read, append(selected, found...))
		if planner == nil || err != nil || (w.pages == beforePages && len(w.brief.Queries) == beforeQueries) {
			break
		}
	}
	stop()
	if err := ctx.Err(); err != nil {
		return webReport{}, err
	}
	out := webReport{Sources: w.brief.Sources, Pages: w.pages, Queries: w.brief.Queries}
	if len(out.Sources) == 0 {
		return out, editor.ErrNoContribution
	}
	if planner != nil {
		w.brief.Links = nil
		findings, err := planner.SynthesizeInvestigation(ctx, w.brief)
		if ctx.Err() != nil {
			return webReport{}, ctx.Err()
		}
		if err == nil {
			for _, f := range findings {
				if w.supported(f) {
					out.Findings = append(out.Findings, f)
				}
			}
		}
	}
	if seed.Kind == "person" {
		out = out.citedOnly()
		if len(out.Findings) == 0 {
			return out, editor.ErrNoContribution
		}
	}
	for i := range out.Sources {
		out.Sources[i].Excerpt = clip(out.Sources[i].Excerpt, 1100)
	}
	return out, nil
}
