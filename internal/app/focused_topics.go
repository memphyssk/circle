package app

import (
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Industry and interest buckets remain useful for matching people to stories.
// A topic, however, should identify something two people can actually discuss.
const currentTopicWindow = 24 * time.Hour

var (
	focusWords   = regexp.MustCompile(`[\p{L}\p{N}]+(?:\.[0-9]+)*`)
	breakClause  = regexp.MustCompile(`(?:[\n\r!?;,:•]|\.\s)+`)
	joinVersion  = regexp.MustCompile(`(?i)\b([a-z]{2,})([0-9]+(?:\.[0-9]+)*)\b`)
	camelWord    = regexp.MustCompile(`([a-z])([A-Z][a-z]+)`)
	genericTopic = func() map[string]bool {
		m := map[string]bool{}
		add := func(s string) { m[topicIdentity(s)] = true }
		for term, category := range subjects {
			add(term)
			add(category)
		}
		for _, s := range strings.Split("machine learning and ai|machine learning ai|artificial intelligence and ml|ai and ml|artificial intelligence and machine learning|ai technology|ai tools|large language models|language models|ai models|ai industry|ai research|ai development|agentic ai|software development|software engineering|tech industry|tech news|industry news|social media|digital transformation|business strategy|product management|economic growth|startup funding|technology news|artificial general intelligence|climate change|future of work|data science|generative artificial intelligence|mobile games|video games|machine learning models|developer tools|artificial intelligence trends|personal growth|leadership development|customer experience|product launches|product launch|new product|breaking news|latest news|solar energy|new release|release date|press release|this week|read more|learn more|cloud services|network security|big data|deep tech|job market|tech startups|market trends|social networks|tech companies|financial markets|digital marketing|software testing|ai adoption|ai safety|emerging technologies|market analysis|software release|tech conference|international conference|annual conference|open source software", "|") {
			add(s)
		}
		return m
	}()
	eventWords = map[string]string{
		"releases": "release", "released": "release", "launch": "release", "launches": "release", "launched": "release", "release": "release", "rollout": "release", "shipping": "release", "debut": "release",
		"ruling": "ruling", "strike": "strike", "recall": "recall", "summit": "Summit", "conference": "Conference", "prize": "Prize", "prizes": "Prize", "election": "election", "outage": "outage", "ipo": "IPO", "acquisition": "acquisition", "merger": "merger", "ban": "ban", "trial": "trial", "lawsuit": "lawsuit", "verdict": "verdict", "final": "final", "hackathon": "Hackathon", "bill": "Bill", "act": "Act", "breach": "breach", "trailer": "trailer", "tariffs": "tariffs", "fine": "fine", "shutdown": "shutdown", "resignation": "resignation", "layoffs": "layoffs", "bankruptcy": "bankruptcy", "antitrust": "antitrust", "patch": "patch", "delay": "delay", "delayed": "delay", "pricing": "pricing", "eclipse": "eclipse", "award": "Award", "awards": "Awards", "games": "Games", "funding": "funding", "exploit": "exploit", "decision": "decision", "update": "update", "cut": "cut", "sale": "sale", "redesign": "redesign", "bug": "bug", "partnership": "partnership", "cup": "Cup", "walkout": "walkout",
	}
)

func topicIdentity(s string) string {
	var b strings.Builder
	for _, c := range strings.ReplaceAll(strings.ToLower(s), " and ", " ") {
		if unicode.IsLetter(c) || unicode.IsDigit(c) || c == '.' {
			b.WriteRune(c)
		}
	}
	return b.String()
}

func focusWord(s string) string {
	switch strings.ToLower(s) {
	case "eu", "gta", "gpt", "ai", "nasa", "nba", "fda", "us", "ftc", "fcc", "aws", "sec", "wto", "ipo", "ios", "uefa", "fifa", "nato", "uk", "wwdc", "ces", "cdc", "nfl", "bts":
		if strings.EqualFold(s, "ios") {
			return "iOS"
		}
		return strings.ToUpper(s)
	case "openai":
		return "OpenAI"
	case "chatgpt":
		return "ChatGPT"
	case "iphone":
		return "iPhone"
	case "macos":
		return "macOS"
	case "iphoneos":
		return "iPhoneOS"
	}
	if strings.ToUpper(s) == s && len(s) <= 5 {
		return s
	}
	f, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(f)) + strings.ToLower(s[n:])
}

func focusTokens(text string) []string {
	text = joinVersion.ReplaceAllString(text, "${1} ${2}")
	words := focusWords.FindAllString(text, 500)
	for i, w := range words {
		if i > 0 && strings.EqualFold(words[i-1], "gta") && strings.EqualFold(w, "vi") {
			words[i] = "6"
		}
	}
	return words
}

func specificLabel(v string) bool {
	if len(v) > 240 || strings.ContainsAny(v, "@<>/\r\n") || linkRE.MatchString(v) {
		return false
	}
	words := focusWords.FindAllString(v, 10)
	if len(words) < 2 || len(words) > 9 || genericTopic[topicIdentity(v)] || utf8.RuneCountInString(v) > 60 {
		return false
	}
	// Reject hollow variants such as "AI news" and "latest tech trends".
	var core []string
	for _, w := range words {
		switch strings.ToLower(w) {
		case "new", "latest", "trends", "trend", "analysis", "insights", "future", "of", "the", "and", "in", "news", "innovation", "developments", "trending", "updates", "update", "hot", "discussions", "discussion", "industry", "sector", "global", "general", "business", "top", "recent", "advances", "emerging", "technologies", "technology", "market", "tech", "topic", "topics", "impact", "world", "research", "applications", "strategy", "growth", "adoption", "ecosystem", "tools", "tool", "models", "model", "platforms", "social", "network":
			continue
		}
		core = append(core, strings.ToLower(w))
	}
	if len(core) == 2 && core[0] == core[1] {
		return false
	}
	if len(core) == 0 || genericTopic[topicIdentity(strings.Join(core, " "))] {
		return false
	}
	return len(core) > 1 || (len(core) == 1 && len(core[0]) > 3 && !topicStop[core[0]] && eventWords[core[0]] == "")
}

func focusName(w string) bool {
	first, _ := utf8.DecodeRuneInString(w)
	k := strings.ToLower(w)
	if !(unicode.IsUpper(first) || strings.EqualFold(w, "ios") || strings.EqualFold(w, "iphone") || strings.EqualFold(w, "macos")) || len(w) < 2 || topicStop[k] || eventWords[k] != "" {
		return false
	}
	switch k {
	case "the", "our", "its", "that", "and", "why", "was", "how", "let", "new", "for", "now", "has", "are", "who", "will", "just", "you", "can", "did", "out", "not", "announcing", "breaking", "latest", "big", "public", "another", "finally", "launching", "interesting", "available", "real", "annual", "tech", "open", "read", "watch", "join", "introducing", "meet", "welcome", "announced", "first", "last", "coming", "tomorrow", "got", "here", "what", "great", "congrats", "congratulations", "thank", "thanks", "happy", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday", "from", "via", "with", "more", "only", "leading", "major", "next", "huge", "we", "it", "an", "as", "if", "in", "at", "by", "on", "to", "is", "my", "no", "of", "do", "us", "so":
		return false
	}
	return true
}

// Offline extraction deliberately avoids general adjacent word pairs. Group a
// named incident, law, award or product release, preserving versions and digits.
func textTopics(text string) []string {
	if text == "" {
		return nil
	}
	var labels []string
	seen := map[string]bool{}
	add := func(label string) {
		key := topicIdentity(label)
		if !seen[key] && specificLabel(label) && len(labels) < 8 {
			labels = append(labels, label)
			seen[key] = true
		}
	}
	// Do not split iOS, OpenAI or other mixed-case product names.
	if strings.ContainsRune(text, '#') {
		text = camelWord.ReplaceAllString(text, "${1} ${2}")
	}
	// Preserve sentence and clause boundaries while leaving decimal
	// versions intact. A name at the end of one sentence cannot qualify
	// an event at the start of the next.
	words := focusTokens(breakClause.ReplaceAllString(text, " and "))
	for i := 0; i < len(words) && len(labels) < 8; i++ {
		w := words[i]
		lower := strings.ToLower(w)
		named := focusName(w)
		if !named && (w[0] >= '0' && w[0] <= '9' || len(w) < 3 || topicStop[lower] || eventWords[lower] != "" || lower == "our" || lower == "new" || lower == "the" || lower == "and" || lower == "for" || lower == "its") {
			continue
		}
		end := i + 1
		if named {
			for end < len(words) && end-i < 3 && focusName(words[end]) {
				first, _ := utf8.DecodeRuneInString(w)
				next, _ := utf8.DecodeRuneInString(words[end])
				if unicode.In(first, unicode.Latin) != unicode.In(next, unicode.Latin) {
					break
				}
				end++
			}
		}
		number := end < len(words) && words[end][0] >= '0' && words[end][0] <= '9'
		if number {
			end++
		}
		event := ""
		if end < len(words) {
			event = eventWords[strings.ToLower(words[end])]
		}
		if event == "" && i >= 2 && strings.EqualFold(words[i-1], "of") {
			event = eventWords[strings.ToLower(words[i-2])]
		}
		if event == "" && i >= 1 && (number || named) {
			prior := strings.ToLower(words[i-1])
			if prior == "released" || prior == "launches" || prior == "launched" || prior == "releases" {
				event = eventWords[prior]
			}
		}
		if event == "" && !number && end == i+1 {
			continue
		}
		if !named && !number && event != "Prize" && event != "Summit" && event != "Act" && event != "Cup" && event != "Awards" {
			continue
		}
		if number && !named && !strings.EqualFold(w, "gta") && !strings.EqualFold(w, "gpt") && event == "" {
			continue
		}
		var parts []string
		for _, tok := range words[i:end] {
			parts = append(parts, focusWord(tok))
		}
		if event != "" {
			parts = append(parts, event)
		}
		add(strings.Join(parts, " "))
		i = end - 1
	}
	sort.Strings(labels)
	return labels
}

func focusLabels(text string, model []string) []string {
	var labels []string
	seen := map[string]bool{}
	for _, v := range model {
		v = strings.Trim(strings.Join(strings.Fields(v), " "), "# .")
		if !specificLabel(v) {
			continue
		}
		if parts := textTopics(v); len(parts) == 1 && (topicIdentity(parts[0]) == topicIdentity(v) || len(focusTokens(v)) == len(strings.Fields(parts[0])) && strings.HasSuffix(parts[0], " release")) {
			v = parts[0]
		}
		key := topicIdentity(v)
		if !seen[key] {
			labels = append(labels, v)
			seen[key] = true
		}
	}
	if len(labels) == 0 {
		return textTopics(authorWords(text))
	}
	return labels
}

func growingTopic(now, before, count, prior int) bool {
	return prior > 0 && now >= 2 && now > before && int64(now)*int64(prior) > int64(before)*int64(count)
}

// A projection of the current archive, never stored in the workspace or
// accepted from browser input. An edit or visibility change breaks the match.
type topicSnapshot struct {
	text, profile, author, owner string
	analyzed                     int64
	public, adviceRequest        bool
	labels                       []string
}

func (a *Engine) refreshTopics() {
	b := &a.st.Real
	cached := b.topicIndex
	b.topicIndex = nil
	if !a.st.Live || a.feed.blocked || a.st.Settings.FeedDisabled {
		return
	}
	matches := map[string]topicSnapshot{}
	for _, o := range b.Items {
		if o.Kind != "post" || o.URL == "" {
			continue
		}
		site := "linkedin"
		if strings.HasPrefix(o.URL, xBase) {
			site = "x"
		}
		owner := a.st.Settings.ownerID(site).profile
		p := a.feed.posts[feedKey(site, owner, o.URL)]
		if p != nil && (p.Owner != owner || owner == "" || p.Text != o.Text || p.Profile != o.Profile || p.Public != o.Public || p.Author != o.Author) {
			p = nil
		}
		v := topicSnapshot{text: o.Text, profile: o.Profile, author: o.Author, owner: owner, public: o.Public}
		if p != nil {
			v.analyzed = p.Analyzed
			v.adviceRequest = p.adviceRequest()
		}
		if prev, ok := cached[o.URL]; ok && prev.matches(o) && prev.owner == owner && prev.analyzed == v.analyzed {
			v.labels = prev.labels
		} else if p != nil {
			v.labels = feedSearchTopics(p)
		} else {
			v.labels = textTopics(authorWords(o.Text))
		}
		matches[o.URL] = v
	}
	b.topicIndex = matches
}

func (v topicSnapshot) matches(o Observation) bool {
	return v.text == o.Text && v.profile == o.Profile && v.public == o.Public && v.author == o.Author
}

func (b *Board) focused(o Observation) []string {
	if v, ok := b.topicIndex[o.URL]; ok && v.matches(o) {
		return v.labels
	}
	return textTopics(authorWords(o.Text))
}
