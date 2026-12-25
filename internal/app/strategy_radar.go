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
	if q := strategyQuestions[name]; q != "" {
		return q
	}
	return "Who benefits from " + name + " if everyone’s first prediction is wrong?"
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
	muted := map[string]bool{}
	for _, p := range b.People {
		if p.XProfile != "" && p.Profile != "" {
			aliases[p.XProfile] = p.Profile
		}
		if p.Muted {
			muted[p.Profile] = true
			muted[p.XProfile] = true
		}
	}
	grouped := map[string]*bucket{}
	population := [3]map[string]bool{{}, {}, {}}
	const span = currentTopicWindow
	for _, o := range b.Items {
		if o.Kind != "post" || !o.Public || o.Author == "" || o.Profile == "" || muted[o.Profile] || !(postRE.MatchString(o.URL) && profileRE.MatchString(o.Profile) || xOwnedStatus(o.URL, o.Profile)) {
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
		if recent < 2 {
			continue
		}
		row := radarStory{Topic: name, Question: counterpoint(name), Recent: recent, Previous: previous, Earlier: earlier, Change: recent - previous, Acceleration: recent - 2*previous + earlier}
		for i, p := range population {
			row.Coverage[i] = len(p)
		}
		if row.Coverage[1] > 0 && !growingTopic(recent, previous, row.Coverage[0], row.Coverage[1]) {
			continue
		}
		row.Rising = row.Coverage[1] > 0 && row.Coverage[2] > 0 && row.Acceleration > 0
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
	sort.Slice(rows, func(i, j int) bool {
		a, c := rows[i], rows[j]
		if a.Rising != c.Rising {
			return a.Rising
		}
		if a.Rising && a.Acceleration != c.Acceleration {
			return a.Acceleration > c.Acceleration
		}
		if a.Recent != c.Recent {
			return a.Recent > c.Recent
		}
		if a.Change != c.Change {
			return a.Change > c.Change
		}
		return a.Topic < c.Topic
	})
	rows = rows[:min(len(rows), 6)]
	for i, row := range rows {
		rows[i].News, rows[i].NewsURL = b.strategyStory(row.Topic, 0, now)
	}
	return rows
}
func (b *Board) strategyStory(topic string, after int64, now time.Time) (string, string) {
	for _, s := range b.News {
		if !validURL(s.URL) || s.Published.UnixMilli() <= after || s.Published.After(now) || now.Sub(s.Published) > 48*time.Hour {
			continue
		}
		for _, v := range textTopics(s.Title + " " + s.Summary) {
			if strings.EqualFold(v, topic) {
				return clip(s.Title, 160), s.URL
			}
		}
		if _, ok := topicFeatures(s.Title + " " + s.Summary)[topic]; ok {
			return clip(s.Title, 160), s.URL
		}
	}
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
	score, why := 54, "A chance to reconnect"
	switch c.Kind {
	case "reply", "email":
		score, why = 82, "An open conversation"
	case "post":
		score, why = 73, "An original post for your audience"
	case "message":
		score, why = 65, "A personal follow-up"
	case "comment":
		score, why = 60, "An opening in a public conversation"
		if c.Source == "X notification" {
			score, why = 82, "Someone replied to you on X"
		}
	case "reaction":
		score, why = 39, "A lightweight way to acknowledge a connection"
	}
	if c.At > now.UnixMilli() && c.At <= now.Add(time.Hour).UnixMilli() {
		score += 10
		why += " · planned within the hour"
	}
	for _, p := range b.People {
		if !p.Star || p.Muted {
			continue
		}
		if c.Profile != "" && (c.Profile == p.Profile || c.Profile == p.XProfile) || c.Kind == "email" && c.Name != "" && strings.EqualFold(c.Name, p.Email) {
			score += 9
			why += " · Tier 1"
			break
		}
	}
	if c.Kind == "post" {
		if best := b.strategyBest(c.Network, now); best != "" {
			if _, ok := topicFeatures(c.Title + " " + c.Body)[best]; ok {
				score += 8
				why += " · strong past response on " + best
			}
		}
	}
	for _, o := range b.Items {
		if c.EvidenceID == "" || c.EvidenceID != o.ID {
			continue
		}
		if published, err := time.Parse(time.RFC3339, o.Date); err == nil && !published.After(now) && now.Sub(published) < 6*time.Hour {
			score += 8
			why += " · active in the last six hours"
		}
		break
	}
	yes, no := 0, 0
	for _, d := range b.Impact.Cards {
		if d.Kind != c.Kind || d.Network != c.Network || d.Day >= day(now) || d.Day < day(now.AddDate(0, 0, -28)) {
			continue
		}
		if d.Status == "denied" {
			no++
		} else if d.Approved > 0 {
			yes++
		}
	}
	if yes+no >= 5 {
		if no*3 >= (yes+no)*2 {
			score -= 12
			why += " · often declined"
		} else if yes*5 >= (yes+no)*4 {
			score += 4
			why += " · often approved"
		}
	}
	if boost := b.missionPriority(c, now); boost != 0 {
		score += boost
		why += " · initiative fit"
	}
	return min(99, score), why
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
	sort.SliceStable(v.Priorities, func(i, j int) bool { return v.Priorities[i].Score > v.Priorities[j].Score })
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
		if len(v.Priorities) == 1 {
			v.Headline = "One card to review"
		}
		v.Detail = "Start with " + v.Priorities[0].Title + "."
	}
	if len(v.Radar) > 0 {
		top := v.Radar[0]
		v.Headline = top.Topic
		v.Detail = fmt.Sprintf("%d people discussed this in the last 24 hours.", top.Recent)
		if top.Coverage[1] > 0 {
			v.Detail += fmt.Sprintf(" That’s up from %d in the previous 24 hours.", top.Previous)
		}
		if len(v.Priorities) > 0 {
			v.Detail += " First to review · " + v.Priorities[0].Title
		}
	}
	if uncertain > 0 {
		v.Headline = "Back in Review"
		v.Detail = fmt.Sprintf("%d %s awaiting delivery. Open Review to see the last attempt.", uncertain, map[bool]string{true: "card is", false: "cards are"}[uncertain == 1])
	}
	return v
}
