package app

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
)

// X may provide just the author's public handle. This is an identity
// hint for a planner, not permission to search an arbitrary @address.
func researchDisplayName(name, profile string) string {
	if strings.HasPrefix(profile, xBase) && strings.EqualFold(strings.TrimSpace(name), "@"+strings.TrimPrefix(profile, xBase)) {
		return strings.TrimPrefix(profile, xBase)
	}
	return walkText(name, 120)
}

// Only a selected contact ID can join identities. A shared display name,
// email, export, or mention in a post is never evidence of a match.
func (b *Board) personSeed(id string) (editor.Investigation, error) {
	i := b.contactIndex(id)
	if i < 0 || b.People[i].Muted {
		return editor.Investigation{}, ErrStale
	}
	p := b.People[i]
	var profiles []string
	if verifiedMemberURL(p.Profile) {
		profiles = append(profiles, p.Profile)
	}
	if p.XProfile != "" && normalizeXProfile(p.XProfile) == p.XProfile {
		profiles = append(profiles, p.XProfile)
	}
	if len(profiles) == 0 {
		return editor.Investigation{}, ErrStale
	}
	for j, other := range b.People {
		if i != j && (other.ID == id || sameProfile(other.Profile, p.Profile) || sameProfile(other.XProfile, p.XProfile)) {
			return editor.Investigation{}, ErrStale
		}
	}
	seed := editor.Investigation{Kind: "person", Profile: profiles[0]}
	for _, profile := range profiles {
		seed.Links = append(seed.Links, editor.ResearchSource{Title: "Public professional profile", URL: profile})
	}
	b.publicWriting(&seed, profiles, "")
	if seed.Person == "" {
		seed.Person = researchDisplayName(p.Name, seed.Profile)
	}
	if seed.Person == "" {
		return editor.Investigation{}, ErrStale
	}
	seed.Topic = seed.Person
	return seed, nil
}

// Public writing is a lead for resolving a professional identity. It cannot
// by itself establish a relationship or become a cited finding.
func (b *Board) publicWriting(seed *editor.Investigation, profiles []string, exclude string) {
	type row struct {
		o  Observation
		at int64
	}
	var rows []row
	seen := map[string]bool{exclude: true}
	for i := len(b.Items) - 1; i >= 0; i-- {
		o := b.Items[i]
		if !slices.Contains(profiles, o.Profile) || seen[o.URL] || o.Kind != "post" && o.Kind != "profile" {
			continue
		}
		seen[o.URL] = true
		if !o.Public || o.ID == "" || o.Author == "" {
			continue
		}
		if o.Kind == "profile" {
			if o.URL != o.Profile {
				continue
			}
		} else if !(verifiedMemberURL(o.Profile) && postRE.MatchString(o.URL) || xOwnedStatus(o.URL, o.Profile)) {
			continue
		}
		at := o.Seen
		if date, err := time.Parse(time.RFC3339, o.Date); err == nil {
			at = date.UnixMilli()
		}
		rows = append(rows, row{o, at})
	}
	slices.SortStableFunc(rows, func(a, b row) int { return cmp.Compare(b.at, a.at) })
	posts := 0
	for _, r := range rows {
		o := r.o
		if o.Kind == "post" && posts >= 3 && seed.Person != "" {
			continue
		}
		text := walkText(authorWords(o.Text), 260)
		if text == "" {
			continue
		}
		if seed.Person == "" && o.Profile == seed.Profile {
			seed.Person = researchDisplayName(o.Author, o.Profile)
		}
		if o.Kind == "profile" {
			seed.Context += "\nPublic profile: " + text
		} else if posts < 3 {
			seed.Context += "\nOther public writing: " + text
			posts++
		}
	}
	seed.Context = strings.TrimSpace(seed.Context)
}

// Reconstruct the public target from the current board. Drafts, adjustment
// instructions, titles, and private relationship context are never inputs.
func (b *Board) publicReplyTarget(c Card) (Observation, Observation, bool) {
	// The live reply agent owns target identity, parentage and account meaning.
	// Native state supplies the closest bounded observations as context and does
	// not reject a reply because a stale snapshot disagrees with the request.
	var target, root Observation
	parent := commentParent(c.URL)
	for i := len(b.Items) - 1; i >= 0; i-- {
		o := b.Items[i]
		if target.ID == "" && ((c.EvidenceID != "" && o.ID == c.EvidenceID) || c.URL != "" && o.URL == c.URL) {
			target = o
		}
		if parent != "" && root.URL == "" && o.URL == parent {
			root = o
		}
	}
	if target.ID == "" {
		target = Observation{ID: c.EvidenceID, URL: c.URL, Profile: c.Profile, Author: c.Name, Text: c.Target, Kind: c.Kind, Public: true}
	}
	return target, root, target.ID != "" || target.URL != "" || target.Text != ""
}

func (b *Board) replySeed(c Card) (editor.Investigation, bool) {
	target, root, ok := b.publicReplyTarget(c)
	if !ok {
		return editor.Investigation{}, false
	}
	seed := editor.Investigation{Kind: "reply", Profile: target.Profile, Person: researchDisplayName(target.Author, target.Profile)}
	seed.Context = walkText(target.Text, 950)
	if root.URL != "" {
		seed.Context += "\nParent post: " + walkText(root.Text, 450)
	}
	for _, o := range []Observation{target, root} {
		if labels := b.focused(o); len(labels) != 0 {
			seed.Topic = walkText(labels[0], 140)
			break
		}
	}
	// Send only clean document links from the matched public text, never
	// the reply URL's query or a link supplied by a proposed response.
	for _, link := range topicURL.FindAllString(target.Text, 8) {
		if u := sources.CleanResearchURL(strings.TrimRight(link, ".,;!?")); u != "" {
			seed.Links = append(seed.Links, editor.ResearchSource{Title: "Public reference", URL: u})
			if len(seed.Links) == 3 {
				break
			}
		}
	}
	// An empty local snapshot is still useful context. The browser agent may
	// obtain the missing material from the live page.
	b.publicWriting(&seed, []string{target.Profile}, target.URL)
	return seed, true
}
