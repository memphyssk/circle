package app

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type radarEvidence struct {
	Author, URL, Text string
	When              int64
}
type radarStory struct {
	Topic, Question, News, NewsURL                  string
	Recent, Previous, Earlier, Change, Acceleration int
	Coverage                                        [3]int
	Rising                                          bool
	Evidence                                        []radarEvidence
}
type strategyRevisit struct {
	Post                     strategyPost
	Subject, Story, StoryURL string
	Days                     int
}

var strategyQuestions = map[string]string{
	"Code review & testing": "Could a faster code review hide a slower release? Count the time spent debugging after deployment.",
	"AI & machine learning": "What if the model with the best score costs the most to check? Compare the time to a result someone will sign.",
	"Agents & automation":   "Which task gets worse when every step is automated? Pick one decision worth keeping with a human.",
	"Developer communities": "Could a smaller developer group solve more problems? Compare time to a useful answer.",
	"Accessibility":         "How many customers can complete the task after every automated accessibility check passes?",
	"Funding & investment":  "What could a company lose by raising a larger round? Consider the options a smaller plan keeps open.",
	"Cloud infrastructure":  "When is keeping an idle server cheaper? Count the recovery time and customer impact.",
	"Hiring & careers":      "Which open role would disappear if a team stopped doing one recurring task?",
	"Data privacy":          "Which product decision improves when a team stops collecting a field?",
	"Open source":           "What if adoption grows faster than the maintainer’s capacity to review changes?",
	"Pricing & growth":      "Could a higher price reduce total customer cost? Consider support and implementation.",
	"Hardware & chips":      "What would still be slow if compute were free?",
	"Product design":        "What would a customer finish faster if one feature disappeared?",
}

func counterpoint(name string) string {
	// The strategy agent owns questions and counterpoints. Keep the topic as
	// evidence without manufacturing a native editorial angle.
	_ = name
	return ""
}

// Three equal rolling windows. Count each person at most once per topic and
// period. A mention is evidence of attention, never evidence of agreement.
func (b *Board) radar(now time.Time) []radarStory {
	type bucket struct {
		label    string
		people   [3]map[string]bool
		examples map[string]radarEvidence
	}
	aliases := map[string]string{}
	for _, p := range b.People {
		if p.XProfile != "" && p.Profile != "" {
			aliases[p.XProfile] = p.Profile
		}
	}
	grouped := map[string]*bucket{}
	population := [3]map[string]bool{{}, {}, {}}
	const span = currentTopicWindow
	for _, o := range b.Items {
		if o.Author == "" || o.Profile == "" {
			continue
		}
		at, e := time.Parse(time.RFC3339, o.Date)
		age := now.Sub(at)
		if e != nil || age < 0 || age >= 3*span {
			continue
		}
		i := int(age / span)
		who := o.Profile
		if alias := aliases[who]; alias != "" {
			who = alias
		}
		who = strings.ToLower(who)
		text := authorWords(o.Text)
		if text == "" {
			continue
		}
		population[i][who] = true
		for _, name := range b.focused(o) {
			key := topicIdentity(name)
			g := grouped[key]
			if g == nil {
				g = &bucket{people: [3]map[string]bool{{}, {}, {}}, examples: map[string]radarEvidence{}}
				grouped[key] = g
			}
			if g.label == "" || g.label > name {
				g.label = name
			}
			g.people[i][who] = true
			if i == 0 && g.examples[who].When < at.UnixMilli() {
				g.examples[who] = radarEvidence{clip(o.Author, 100), o.URL, clip(o.Text, 280), at.UnixMilli()}
			}
		}
	}
	var rows []radarStory
	for _, g := range grouped {
		name := g.label
		recent, previous, earlier := len(g.people[0]), len(g.people[1]), len(g.people[2])
		if recent < 1 {
			continue
		}
		row := radarStory{Topic: name, Question: counterpoint(name), Recent: recent, Previous: previous, Earlier: earlier, Change: recent - previous, Acceleration: recent - 2*previous + earlier}
		for i, p := range population {
			row.Coverage[i] = len(p)
		}
		// Trend interpretation belongs to the strategy agent. Counts and windows
		// remain evidence only.
		row.Rising = false
		for _, e := range g.examples {
			row.Evidence = append(row.Evidence, e)
		}
		sort.Slice(row.Evidence, func(i, j int) bool {
			if row.Evidence[i].When == row.Evidence[j].When {
				return row.Evidence[i].URL < row.Evidence[j].URL
			}
			return row.Evidence[i].When > row.Evidence[j].When
		})
		row.Evidence = row.Evidence[:min(4, len(row.Evidence))]
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Topic < rows[j].Topic })
	rows = rows[:min(len(rows), 6)]
	for i, row := range rows {
		rows[i].News, rows[i].NewsURL = b.strategyStory(row.Topic, 0, now)
	}
	return rows
}
func (b *Board) strategyStory(topic string, after int64, now time.Time) (string, string) {
	// News matching is an agent decision. The native process exposes the
	// collected stories through the normal evidence channels.
	_ = b
	_ = topic
	_ = after
	_ = now
	return "", ""
}

func (b *Board) forecasts(memory []strategyPost, now time.Time) []strategyRevisit {
	var list []strategyRevisit
	for _, p := range memory {
		if !p.Public || !strategyForecast.MatchString(authorWords(p.Body)) {
			continue
		}
		age := now.Sub(time.UnixMilli(p.Published))
		if age < 7*24*time.Hour {
			continue
		}
		r := strategyRevisit{Post: p, Days: int(age.Hours() / 24)}
		for _, label := range p.Topics {
			r.Story, r.StoryURL = b.strategyStory(label, p.Published, now)
			if r.Story != "" {
				r.Subject = label
				break
			}
		}
		if r.Story == "" && age < 30*24*time.Hour {
			continue
		}
		if r.Subject == "" && len(p.Topics) > 0 {
			r.Subject = p.Topics[0]
		}
		r.Post.Body = clip(r.Post.Body, 320)
		list = append(list, r)
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Story != "" && list[j].Story == "" })
	return list[:min(len(list), 4)]
}

func (b *Board) cardPriority(c Card, now time.Time) (int, string) {
	// Card priority and explanation belong to the review agent. Preserve the
	// card as an unranked candidate for the current agent observation.
	_ = b
	_ = c
	_ = now
	return 0, "The review agent will prioritize this card from the current evidence."
}

func (b *Board) strategyView(now time.Time) any {
	h := &b.Strategy
	v := strategyBrief{Radar: b.radar(now), Memory: h.byDate()}
	v.Opinions, v.Candidates = h.opinions(v.Memory)
	v.Revisit = b.forecasts(v.Memory, now)
	for i := range v.Memory {
		v.Memory[i].Body = clip(v.Memory[i].Body, 480)
	}
	uncertain := 0
	for _, c := range b.Cards {
		if c.needsDeliveryCheck() {
			uncertain++
		}
		if c.Status != "review" || c.Day != day(now) {
			continue
		}
		n, why := b.cardPriority(c, now)
		label := strategyNetwork(c.Network)
		if c.Kind == "email" {
			label = "Gmail"
		}
		v.Priorities = append(v.Priorities, strategyRank{ID: c.ID, Title: c.Title, Channel: label, Score: n, Why: why})
	}
	// Preserve board order. Priority is chosen by the connected review agent.
	for _, network := range []string{"", "x"} {
		if label := b.strategyBest(network, now); label != "" {
			v.Learning = append(v.Learning, strategyNetwork(network)+" · "+label+" has drawn a higher response than your recent baseline.")
		}
		for _, kind := range []string{"hook", "format", "humor", "timing"} {
			v.Experiments = append(v.Experiments, b.strategyComparison(network, kind, now))
		}
	}
	v.Headline, v.Detail = "Ready for a first look", "Run a brief to collect recent posts and prepare a review list."
	if len(v.Priorities) > 0 {
		v.Headline = fmt.Sprintf("%d cards to review", len(v.Priorities))
		v.Detail = "The review agent will choose the next card from the current evidence."
	}
	if len(v.Radar) > 0 {
		v.Headline = "Strategy evidence ready"
		v.Detail = "The strategy agent will interpret the collected topics and news."
	}
	if uncertain > 0 {
		v.Headline = "Back in Review"
		v.Detail = fmt.Sprintf("%d %s awaiting delivery. Open Review to see the last attempt.", uncertain, map[bool]string{true: "card is", false: "cards are"}[uncertain == 1])
	}
	return v
}
