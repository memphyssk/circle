package app

import (
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Public publishing memory is separate from correspondence. No mail,
// direct message, contact note or unapproved draft is archived here.
type StrategyLog struct {
	Posts  map[string]strategyPost
	Views  map[string]strategyOpinion
	Hidden map[string]int64
	Tests  map[string]strategyExperiment
}

type strategyPost struct {
	ID, Network, URL, Body, Humor string
	Published                     int64
	Public                        bool
	Topics                        []string
	Rate                          *float64
}
type strategyOpinion struct {
	ID, Text, Source, URL string
	When                  int64
}
type strategyExperiment struct {
	Kind  string
	Start int64
}
type strategyRank struct {
	ID, Channel, Title, Why string
	Score                   int
}
type strategyBrief struct {
	Headline, Detail     string
	Radar                []radarStory
	Priorities           []strategyRank
	Memory               []strategyPost
	Revisit              []strategyRevisit
	Opinions, Candidates []strategyOpinion
	Experiments          []strategyTestView
	Learning             []string
}

const strategyMaxPosts = 600

var (
	strategyClaim    = regexp.MustCompile("(?i)\\b(i (think|believe|expect|predict|prefer|doubt|would|insist|suspect)|i[’']d |my (view|take|bet|prediction)|we (should|need to)|teams should|should always|should never)\\b")
	strategyForecast = regexp.MustCompile("(?i)\\b(i expect|i predict|my (bet|prediction)|will (be|replace|become|reduce|cause|grow|double)|next (year|quarter)|by 20[2-9][0-9])\\b")
	strategySentence = regexp.MustCompile("[^.!?\\n]+[.!?]?")
)

func strategyNetwork(net string) string {
	if net == "threads" {
		return "Threads"
	}
	if net == "x" {
		return "X"
	}
	return "LinkedIn"
}
func strategyLabels(text string) []string {
	var labels []string
	for label, named := range topicFeatures(authorWords(text)) {
		if named {
			labels = append(labels, label)
		}
	}
	sort.Strings(labels)
	return labels[:min(6, len(labels))]
}
func strategyKey(network, body string) string {
	return digest([]byte(network + "\n" + strings.ToLower(strings.Join(topicWord.FindAllString(authorWords(body), -1), " "))))
}

func (b *Board) recordStrategy(now time.Time) {
	h := &b.Strategy
	if h.Posts == nil {
		h.Posts = map[string]strategyPost{}
	}
	until := now.AddDate(-1, 0, 0).UnixMilli()
	for k, at := range h.Hidden {
		if at < until {
			delete(h.Hidden, k)
		}
	}
	save := func(network, url, text string, at int64, public bool, observation bool) {
		if text == "" || at < until || at > now.UnixMilli() {
			return
		}
		k := impactID(url)
		existing, found := h.Posts[k]
		if found && !observation {
			return
		}
		if !found || existing.Body != text || existing.Published != at || existing.Public != public {
			h.Posts[k] = strategyPost{ID: k, Network: network, URL: url, Body: text, Published: at, Public: public, Humor: existing.Humor, Topics: strategyLabels(text)}
		}
	}
	// Confirmed parent permalinks remain valid if the source reply was held.
	for _, c := range b.Cards {
		if c.Kind != "post" || c.Permalink == "" || c.Approved == 0 || b.Impact.Ignore[c.ID] != "" {
			continue
		}
		valid := c.confirmedThreadsPost() || c.Network == "x" && xOwnedStatus(c.Permalink, c.Account) || c.Network == "" && postRE.MatchString(c.Permalink)
		if valid && (c.Status == "confirmed" || c.Status == "linking" || c.Status == "partial" || c.Status == "unknown") {
			save(c.Network, c.Permalink, c.Body, max(c.Approved, c.At), c.Network == "", false)
		}
	}
	for _, o := range b.Items {
		if o.Kind != "own" || o.Date == "" || !validURL(o.URL) {
			continue
		}
		net := ""
		if xOwnedStatus(o.URL, o.Profile) {
			net = "x"
		} else if !postRE.MatchString(o.URL) || !profileRE.MatchString(o.Profile) {
			continue
		}
		date, err := time.Parse(time.RFC3339, o.Date)
		if err != nil {
			continue
		}
		if !o.Public {
			// Account-default X posts are not assumed public. Preserve the duplicate
			// check for a confirmed post, but remove its text from opinion discovery.
			key := impactID(o.URL)
			if old, found := h.Posts[key]; found && old.Public {
				old.Public = false
				h.Posts[key] = old
			}
			continue
		}
		save(net, o.URL, o.Text, date.UnixMilli(), true, true)
	}
	for key, p := range h.Posts {
		if p.Published < until {
			delete(h.Posts, key)
			continue
		}
		if p.Rate != nil {
			continue
		}
		if p.Network == "x" {
			if x := b.Impact.X[key]; x.Sampled > 0 && x.Likes != nil && x.Views != nil && *x.Likes >= 0 {
				p.Rate = impactRate(*x.Likes, *x.Views)
			}
		} else if l := b.Impact.Posts[key]; p.Network == "" && l.Sampled > 0 {
			p.Rate = impactRate(l.Reactions, l.Impressions)
		}
		if p.Rate != nil {
			h.Posts[key] = p
		}
	}
	if len(h.Posts) > strategyMaxPosts {
		for _, p := range h.byDate()[strategyMaxPosts:] {
			delete(h.Posts, p.ID)
		}
	}
	// Retire derived opinions when the original becomes private or disappears.
	for k, v := range h.Views {
		if !h.supports(v) {
			delete(h.Views, k)
		}
	}
}

func (h *StrategyLog) supports(v strategyOpinion) bool {
	if v.Source == "" {
		return true
	}
	p := h.Posts[v.Source]
	return p.Public && strings.Contains(authorWords(p.Body), v.Text)
}

func (b *Board) clearStrategy(network string) {
	h := &b.Strategy
	for k, p := range h.Posts {
		if p.Network == network {
			delete(h.Posts, k)
		}
	}
	for k, v := range h.Views {
		if !h.supports(v) {
			delete(h.Views, k)
		}
	}
	delete(h.Tests, network)
}

func (h *StrategyLog) byDate() []strategyPost {
	rows := make([]strategyPost, 0, len(h.Posts))
	for _, p := range h.Posts {
		rows = append(rows, p)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Published == rows[j].Published {
			return rows[i].ID < rows[j].ID
		}
		return rows[i].Published > rows[j].Published
	})
	return rows
}

// Compare normalized wording on the same network. This intentionally allows
// an independently reviewed X adaptation of a LinkedIn idea.
func (b *Board) repeatedPost(c Card, now time.Time) bool {
	if c.Kind != "post" || strings.TrimSpace(c.Body) == "" {
		return false
	}
	if c.MentionName != "" {
		c.Body = strings.TrimSuffix(c.Body, generatedInvitation(c))
	}
	words := strings.Fields(strings.ToLower(authorWords(c.Body)))
	if len(words) == 0 || len(topicWord.FindAllString(authorWords(c.Body), 1)) == 0 {
		return false
	}
	sig := strategyKey(c.Network, c.Body)
	shingles := func(words []string) map[string]bool {
		v := map[string]bool{}
		for i := 4; i <= len(words); i++ {
			v[strings.Join(words[i-4:i], " ")] = true
		}
		return v
	}
	mine := shingles(words)
	for _, p := range b.Strategy.Posts {
		if p.Network != c.Network || p.Published > now.UnixMilli() || p.Published < now.AddDate(-1, 0, 0).UnixMilli() {
			continue
		}
		if sig == strategyKey(p.Network, p.Body) {
			return true
		}
		if len(words) < 18 || p.Published < now.AddDate(0, 0, -45).UnixMilli() {
			continue
		}
		other := shingles(strings.Fields(strings.ToLower(authorWords(p.Body))))
		common := 0
		for k := range other {
			if mine[k] {
				common++
			}
		}
		if len(mine) >= 12 && 100*common >= 85*max(len(mine), len(other)) {
			return true
		}
	}
	return false
}

func strategyOpinionOK(text string) bool {
	return len([]rune(text)) <= 320 && len(strings.Fields(text)) >= 3 && !strings.ContainsAny(text, "@<>\r\n") &&
		strings.IndexFunc(text, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf) }) < 0 &&
		!linkRE.MatchString(text) && !voiceReject.MatchString(text) && voiceEnglish.MatchString(text)
}
func (h *StrategyLog) opinions(memory []strategyPost) ([]strategyOpinion, []strategyOpinion) {
	var approved, proposed []strategyOpinion
	seen := map[string]bool{}
	for _, v := range h.Views {
		approved = append(approved, v)
		seen[strategyKey("", v.Text)] = true
	}
	sort.Slice(approved, func(i, j int) bool {
		if approved[i].When == approved[j].When {
			return approved[i].ID < approved[j].ID
		}
		return approved[i].When > approved[j].When
	})
	for _, p := range memory {
		if !p.Public || voiceReject.MatchString(p.Body) || repost.MatchString(p.Body) {
			continue
		}
		clean := authorWords(p.Body)
		for _, sentence := range strategySentence.FindAllString(p.Body, 12) {
			text := strings.TrimSpace(sentence)
			if len(strings.Fields(text)) < 6 || strings.HasSuffix(text, "?") || !strategyClaim.MatchString(text) || !strategyOpinionOK(text) || !strings.Contains(clean, text) {
				continue
			}
			key := strategyKey("", text)
			if seen[key] || h.Hidden[key] != 0 {
				continue
			}
			proposed = append(proposed, strategyOpinion{ID: key, Text: text, Source: p.ID, URL: p.URL, When: p.Published})
			seen[key] = true
			break
		}
		if len(proposed) >= 8 {
			break
		}
	}
	return approved, proposed
}

func (a *Engine) strategyCommand(method string, p Params) (any, error) {
	now := a.now()
	err := a.mutate(func(s *State, b *Board) error {
		h := &b.Strategy
		if h.Views == nil {
			h.Views = map[string]strategyOpinion{}
		}
		if h.Hidden == nil {
			h.Hidden = map[string]int64{}
		}
		switch method {
		case "strategyOpinion", "strategyAccept", "strategyDismiss":
			text := strings.TrimSpace(p.Text)
			v := strategyOpinion{ID: strategyKey("", text), Text: text}
			if method != "strategyOpinion" {
				_, options := h.opinions(h.byDate())
				found := false
				for _, o := range options {
					if o.ID == p.ID && o.Source == p.OtherID {
						v = o
						found = true
						break
					}
				}
				if !found {
					return ErrStale
				}
				if method == "strategyDismiss" {
					h.Hidden[v.ID] = now.UnixMilli()
					return nil
				}
			}
			if !strategyOpinionOK(v.Text) {
				return errors.New("Write an English viewpoint in 3 or more words and up to 320 characters. Leave out links, handles and personal details.")
			}
			if _, ok := h.Views[v.ID]; ok {
				return errors.New("This opinion is already saved.")
			}
			if len(h.Views) >= 100 {
				return errors.New("Remove a viewpoint before adding another. You have 100 saved.")
			}
			v.When = now.UnixMilli()
			h.Views[v.ID] = v
			delete(h.Hidden, v.ID)
			b.log(now, "Opinion saved", "Available for related public drafts.", "")
		case "strategyForget":
			if _, ok := h.Views[p.ID]; !ok {
				return ErrStale
			}
			delete(h.Views, p.ID)
			h.Hidden[p.ID] = now.UnixMilli()
		case "strategyExperiment":
			if p.Network != "" && p.Network != "x" {
				return ErrStale
			}
			if h.Tests == nil {
				h.Tests = map[string]strategyExperiment{}
			}
			if p.Kind == "" {
				delete(h.Tests, p.Network)
				return nil
			}
			if _, ok := strategyDimensions[p.Kind]; !ok {
				return errors.New("Choose a supported comparison.")
			}
			if h.Tests[p.Network].Kind == p.Kind {
				return nil
			}
			h.Tests[p.Network] = strategyExperiment{Kind: p.Kind, Start: now.UnixMilli()}
		case "strategyHumor":
			memory, ok := h.Posts[p.ID]
			if !ok || p.Kind != "" && p.Kind != "dry" && p.Kind != "absurd" {
				return ErrStale
			}
			memory.Humor = p.Kind
			h.Posts[p.ID] = memory
		default:
			return errors.New("Unknown briefing action.")
		}
		return nil
	})
	return true, err
}
