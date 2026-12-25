package app

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/local/circle/internal/editor"
)

// Counts are people, not post counts. Matched is the network coverage shared
// by the two periods, including authors who did not mention this subject.
// Undated evidence never affects counts, comparisons or story rankings.
type Topic struct {
	Name                                 string
	Growing                              bool
	CurrentAuthors, PreviousAuthors      int
	Now, Before, Matched                 int
	MatchedNow, MatchedBefore, Unmatched int
	Evidence, Undated                    []Observation
}

const topicWindow = 28 * 24 * time.Hour

// Broad affinity categories are useful for interest matching. They never
// supply the trending subjects, which use focused_topics.go instead.
var subjects = func() map[string]string {
	groups := map[string]string{
		"Code review & testing": "code review|code reviews|codereview|reviewing code|ai generated code|ai assisted coding|test suite|software testing|automated tests|unit tests|unit testing|pull requests|ревью кода|тестирование",
		"AI & machine learning": "ai|artificial intelligence|machine learning|machinelearning|llm|llms|deep learning|generative ai|genai|openai|chatgpt|anthropic|claude|нейросети|нейросеть|ии|искусственный интеллект",
		"Agents & automation":   "ai agents|aiagents|agentic|autonomous agents|automation|workflow automation|автоматизация|ии агенты",
		"Developer communities": "developer community|developer communities|developer advocate|developer relations|devrel|developercommunity|сообщество разработчиков",
		"Community events":      "meetup|meetups|conference|conferences|webinar|community event|design event|hackathon|митап|конференция",
		"Accessibility":         "accessible design|web accessibility|accessibility|a11y|inclusive design|доступность",
		"Hiring & careers":      "hiring|job opening|open roles|recruiting|recruitment|careers|layoffs|вакансии|вакансия|найм",
		"Data privacy":          "privacy|consent|gdpr|data protection|personal data|конфиденциальность",
		"Cybersecurity":         "cybersecurity|cyber security|security|data breach|infosec|passkeys|кибербезопасность",
		"Funding & investment":  "funding|fundraising|venture capital|seed round|series a|series b|venturecapital|investors|investment|ipo|инвестиции",
		"Pricing & growth":      "pricing|subscriptions|customer acquisition|revenue|retention|monetization|growth marketing|выручка",
		"Open source":           "open source|opensource|open weights|foss|открытый код",
		"Cloud infrastructure":  "cloud computing|kubernetes|data center|data centers|datacenter|datacenters|aws|cloud infrastructure|cloud costs|serverless",
		"Hardware & chips":      "chip|chips|gpu|gpus|hardware|semiconductors|semiconductor|nvidia|чипы",
		"Product design":        "product design|design systems|user research|ux|ui design|design thinking|user experience|дизайн продукта",
		"Climate & energy":      "climate|renewables|renewable energy|decarbonization|solar|solar power|energy storage|clean energy|sustainability|климат",
		"Robotics":              "robotics|robots|humanoid|humanoids|робототехника",
		"Health technology":     "healthtech|health tech|digital health|biotech|medtech|healthcare|telemedicine",
		"Financial technology":  "fintech|payments|digital banking|финтех",
		"Remote work":           "remote work|hybrid work|remotework|distributed teams|удаленная работа",
	}
	out := map[string]string{}
	for label, terms := range groups {
		for _, term := range strings.Split(terms, "|") {
			out[term] = label
		}
	}
	return out
}()

var (
	topicWord  = regexp.MustCompile(`#?[\p{L}\p{N}_]+`)
	topicURL   = regexp.MustCompile(`(?i)(?:https?://|www\.)\S+|\S*@\S+`)
	quotedText = regexp.MustCompile(`(?s)"[^"]*"|“[^”]*”|«[^»]*»`)
	repost     = regexp.MustCompile(`(?i)^(?:(?:repost(?:ed|ing)?|reshar(?:e|ed|ing)|shared a post|forwarded message|original post)\b|quote:|rt @|репост)`)
	signature  = regexp.MustCompile(`(?i)^(?:--+|___+|sent from my\b.*|best regards[,.!]?|kind regards[,.!]?|regards[,.!]?|follow me\b.*|subscribe to\b.*|с уважением[,!.]?)$`)
	topicStop  = func() map[string]bool {
		m := map[string]bool{}
		for _, word := range strings.Fields("about after again also another been before best better both building built came change check comments could days does doing done each every everyone excited first found from give going good great happy have here into just know last like linkedin little looking made make making many more most much need never next only other over people please post posts question really recent same share sharing should some started still take team than that their them there these they thing things think this those through time today together very want week well what when where which while will with work working would year years your этот этом один когда очень только были меня сегодня больше есть") {
			m[word] = true
		}
		return m
	}()
)

// Ignore embedded quotations, forwarded material, URLs and obvious signature
// blocks. Keep the original observation untouched for the evidence view.
func authorWords(raw string) string {
	raw = strings.TrimSpace(raw)
	if repost.MatchString(raw) {
		return ""
	}
	var keep []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if signature.MatchString(line) || repost.MatchString(line) {
			break
		}
		if !strings.HasPrefix(line, ">") {
			keep = append(keep, line)
		}
	}
	return strings.TrimSpace(topicURL.ReplaceAllString(quotedText.ReplaceAllString(strings.Join(keep, "\n"), " "), " "))
}

func termCandidate(word string) bool {
	n := utf8.RuneCountInString(word)
	return n >= 4 && n <= 26 && !topicStop[word] && strings.IndexFunc(word, func(r rune) bool { return !unicode.IsLetter(r) }) == -1
}

// Values mark named/hashtag subjects. A plain phrase only qualifies when
// recurring. Use the same feature keys for ranking publishers' headlines.
func topicFeatures(text string) map[string]bool {
	found := map[string]bool{}
	phrases, tags := 0, 0
	for _, line := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return strings.ContainsRune(".?!\n,;:•", r) }) {
		words := topicWord.FindAllString(line, -1)
		used := make([]bool, len(words))
		for i, tok := range words {
			word := strings.TrimPrefix(tok, "#")
			words[i] = word
			if strings.HasPrefix(tok, "#") && subjects[word] == "" && !topicStop[word] && utf8.RuneCountInString(word) >= 2 && utf8.RuneCountInString(word) <= 32 {
				if tags < 8 && !found[tok] {
					found[tok] = true
					tags++
				}
				used[i] = true
			}
			for start := max(0, i-2); start <= i; start++ {
				if label := subjects[strings.Join(words[start:i+1], " ")]; label != "" {
					found[label] = true
					for j := start; j <= i; j++ {
						used[j] = true
					}
				}
			}
		}
		for i := 1; i < len(words) && phrases < 24; i++ {
			if !used[i] && !used[i-1] && termCandidate(words[i-1]) && termCandidate(words[i]) {
				found[words[i-1]+" "+words[i]] = false
				phrases++
			}
		}
	}
	return found
}

func topics(items []Observation, now time.Time) []Topic {
	return (&Board{}).networkTopics(items, now)
}

// Only a manual merge lets Circle count two network identities as the same
// person. Evidence retains the native status and handle for reply routing.
func (b *Board) networkTopics(items []Observation, now time.Time) []Topic {
	return b.discussions(items, now, topicWindow)
}
func (b *Board) publicTopics(now time.Time) []Topic {
	var public []Observation
	for _, o := range b.Items {
		if o.Kind == "post" && o.Public {
			public = append(public, o)
		}
	}
	return b.currentTopics(public, now)
}

func (b *Board) currentTopics(items []Observation, now time.Time) []Topic {
	rows := b.discussions(items, now, currentTopicWindow)
	fresh := rows[:0]
	for _, v := range rows {
		if v.Now >= 2 && (v.Growing || v.PreviousAuthors == 0) {
			fresh = append(fresh, v)
		}
	}
	return fresh[:min(len(fresh), 30)]
}
func (b *Board) discussions(items []Observation, now time.Time, span time.Duration) []Topic {
	aliases := map[string]string{}
	muted := map[string]bool{}
	for _, p := range b.People {
		if p.Muted {
			for _, url := range []string{p.Profile, p.XProfile} {
				if url != "" {
					muted[strings.ToLower(strings.TrimRight(url, "/"))] = true
				}
			}
		}
		if p.Profile != "" && p.XProfile != "" {
			aliases[strings.ToLower(strings.TrimRight(p.XProfile, "/"))] = strings.ToLower(strings.TrimRight(p.Profile, "/"))
		}
	}
	return aggregateTopics(items, now, aliases, span, b.focused, muted)
}
func aggregateTopics(items []Observation, now time.Time, aliases map[string]string, span time.Duration, extract func(Observation) []string, muted map[string]bool) []Topic {
	type evidence struct {
		obs  Observation
		date time.Time
	}
	type subject struct {
		label  string
		people [3]map[string]*evidence
	}
	byName := map[string]*subject{}
	coverage := [2]map[string]bool{{}, {}}
	// Canonical profiles prevent a display-name change from adding a second
	// person. Skip name-only observations when several profiles share a name.
	names := map[string]string{}
	for _, item := range items {
		if item.Kind != "post" || item.Profile == "" {
			continue
		}
		name := strings.ToLower(strings.Join(strings.Fields(item.Author), " "))
		p := strings.ToLower(strings.TrimRight(item.Profile, "/"))
		if last, ok := names[name]; ok && last != p {
			names[name] = ""
		} else {
			names[name] = p
		}
	}
	for _, item := range items {
		if item.Kind != "post" {
			continue
		}
		var date time.Time
		period := 2
		if span == currentTopicWindow && (item.Date == "" || !strings.Contains(item.Date, "T")) {
			continue
		}
		if item.Date != "" {
			var err error
			date, err = time.Parse(time.RFC3339, item.Date)
			if err != nil {
				date, err = time.ParseInLocation(time.DateOnly, item.Date, now.Location())
			}
			age := now.Sub(date)
			if err != nil || age < 0 || age >= 2*span {
				continue
			}
			period = int(age / span)
		}
		name := strings.ToLower(strings.Join(strings.Fields(item.Author), " "))
		if name == "" || name == "linkedin member" || name == "unknown" {
			continue
		}
		who := strings.ToLower(strings.TrimRight(item.Profile, "/"))
		if who == "" {
			profile, has := names[name]
			if has && profile == "" {
				continue
			}
			if has {
				who = profile
			} else {
				who = "name:" + name
			}
		}
		if muted[who] {
			continue
		}
		if alias := aliases[who]; alias != "" {
			who = alias
		}
		words := authorWords(item.Text)
		if words == "" {
			continue
		}
		if period < 2 {
			coverage[period][who] = true
		}
		entry := &evidence{item, date}
		for _, label := range extract(item) {
			key := topicIdentity(label)
			set := byName[key]
			if set == nil {
				set = &subject{label: label}
				byName[key] = set
			} else if label < set.label {
				set.label = label
			}
			if set.people[period] == nil {
				set.people[period] = map[string]*evidence{}
			}
			if old, ok := set.people[period][who]; !ok || date.After(old.date) || (date.Equal(old.date) && item.ID < old.obs.ID) {
				set.people[period][who] = entry
			}
		}
	}
	matched := 0
	for who := range coverage[0] {
		if coverage[1][who] {
			matched++
		}
	}
	out := []Topic{}
	for _, set := range byName {
		name := set.label
		current, undated := set.people[0], set.people[2]
		for who := range undated {
			if current[who] != nil {
				delete(undated, who)
			}
		}
		n := len(current) + len(undated)
		if n == 0 {
			continue
		}
		t := Topic{Name: name, Now: len(current), Before: len(set.people[1]), Matched: matched, Evidence: []Observation{}, Undated: []Observation{}}
		// Keep the matched-author counts for historical comparisons. Current
		// growth also needs an increase in the share of all observed authors.
		t.CurrentAuthors, t.PreviousAuthors = len(coverage[0]), len(coverage[1])
		t.Growing = growingTopic(t.Now, t.Before, t.CurrentAuthors, t.PreviousAuthors)
		t.Unmatched = len(coverage[0]) + len(coverage[1]) - 2*matched
		for who := range current {
			if coverage[1][who] {
				t.MatchedNow++
			}
		}
		for who := range set.people[1] {
			if coverage[0][who] {
				t.MatchedBefore++
			}
		}
		rows := make([]*evidence, 0, n)
		for _, group := range []map[string]*evidence{current, undated} {
			for _, row := range group {
				rows = append(rows, row)
			}
		}
		sort.Slice(rows, func(i, j int) bool {
			a, b := rows[i], rows[j]
			if !a.date.Equal(b.date) {
				return a.date.After(b.date)
			}
			if a.obs.Author != b.obs.Author {
				return a.obs.Author < b.obs.Author
			}
			return a.obs.ID < b.obs.ID
		})
		for _, row := range rows {
			if row.date.IsZero() {
				t.Undated = append(t.Undated, row.obs)
			} else {
				t.Evidence = append(t.Evidence, row.obs)
			}
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if span == currentTopicWindow {
			if x.Growing != y.Growing {
				return x.Growing
			}
			if x.Now-x.Before != y.Now-y.Before {
				return x.Now-x.Before > y.Now-y.Before
			}
		}
		if x.Now != y.Now {
			return x.Now > y.Now
		}
		if len(x.Undated) != len(y.Undated) {
			return len(x.Undated) > len(y.Undated)
		}
		return x.Name < y.Name
	})
	return out
}

// Keep private records out of the public writer. Network activity changes
// order only. The returned stories contain exactly the original feed data.
func rankNews(news []editor.Story, items []Observation, now time.Time) []editor.Story {
	return orderNews(news, topics(items, now), now)
}
func orderNews(news []editor.Story, discussion []Topic, now time.Time) []editor.Story {
	type ranked struct {
		story editor.Story
		score float64
		title map[string]bool
	}
	interest := map[string]float64{}
	for _, t := range discussion {
		if t.Now == 0 {
			continue
		}
		weight := math.Log2(float64(1 + t.Now))
		if t.Growing {
			weight *= 1.5
		}
		interest[topicIdentity(t.Name)] = weight
	}
	values := make([]ranked, 0, len(news))
	for _, story := range news {
		age := now.Sub(story.Published).Hours()
		fresh := max(0., 1-age/48)
		if age < 0 {
			fresh = 0
		}
		hn := min(1., math.Log2(float64(max(0, story.Score)+1))/10)
		relevant := 0.
		for i, text := range []string{story.Title, story.Summary} {
			for _, name := range textTopics(text) {
				relevant = max(relevant, interest[topicIdentity(name)]/float64(i+1))
			}

		}
		terms := map[string]bool{}
		for _, word := range topicWord.FindAllString(strings.ToLower(story.Title), -1) {
			if len(word) >= 2 && !topicStop[word] {
				terms[word] = true
			}
		}
		values = append(values, ranked{story, 1.8*relevant + 1.5*fresh + hn, terms})
	}
	sort.SliceStable(values, func(i, j int) bool { return values[i].score > values[j].score })
	// Keep repeated coverage available for checking, but surface other stories
	// first. The reader already deduplicates identical source URLs.
	selected := []ranked{}
	tail := []editor.Story{}
	out := make([]editor.Story, 0, len(news))
	for _, v := range values {
		repeated := false
		for _, prev := range selected {
			if strings.EqualFold(strings.TrimSpace(v.story.Title), strings.TrimSpace(prev.story.Title)) {
				repeated = true
				break
			}
			overlap := 0
			for word := range v.title {
				if prev.title[word] {
					overlap++
				}
			}
			if overlap >= 3 && 4*overlap >= 3*max(len(v.title), len(prev.title)) {
				repeated = true
				break
			}
		}
		if repeated {
			tail = append(tail, v.story)
		} else {
			selected = append(selected, v)
			out = append(out, v.story)
		}
	}
	return append(out, tail...)
}
