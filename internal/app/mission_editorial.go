package app

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

type missionSample struct {
	ID, Body, URL, Label string
	At                   int64
	Rate                 *float64
}
type missionContinuation struct {
	Original                       missionSample
	Topic, URL, Headline, Question string
}
type missionPortfolio struct {
	Network, Next, Hint string
	Adjustments         []string
	Counts, Pending     []int
	Total, Measured     int
	Median              []*float64
	History             []missionSample
	Followups           []missionContinuation
}

var missionLabels = []struct {
	key string
	re  *regexp.Regexp
}{
	{"experiment", regexp.MustCompile("(?i)\\b(experiment|a/b test|stopping rule|test for a week|one-week test|hypothesis|pilot results)\\b")},
	{"debate", regexp.MustCompile("(?i)\\b(debate|both sides|two views|which side|pick one|agree or disagree|arguments? for and against|would you rather|pros and cons)\\b")},
	{"amplify", regexp.MustCompile("(?i)\\b(credit to|thanks to|shout out|shoutout|congratulations to|worth following|recommend reading|guest post|co-authored)\\b")},
	{"contrarian", regexp.MustCompile("(?i)\\b(contrarian|unpopular opinion|counterexample|disagree|conventional wisdom|the opposite|what if|overrated|underestimated|most people think)\\b")},
	{"humor", regexp.MustCompile("(?i)\\b(punchline|sarcasm|plot twist|punch line|just kidding|meme|satire)\\b")},
	{"industry", regexp.MustCompile("(?i)\\b(announced|report|according to|new study|research shows|the news|this week.s reading|news this week|funding round|new release)\\b")},
}
var missionAngles = []string{
	"Defend an original opinion. Say what would change your mind.",
	"Interpret the news. Identify one practical consequence.",
	"Challenge a common assumption with a testable counterexample.",
	"Show an absurd contradiction with a short visual joke.",
	"Build on a public contribution with credit. Never invent praise.",
	"Give two defensible views and invite a specific counterargument.",
	"Suggest a small test with a success measure and a stopping rule.",
}

func missionClass(text string) string {
	for _, rule := range missionLabels {
		if rule.re.MatchString(text) {
			return rule.key
		}
	}
	return "opinion"
}
func (b *Board) missionPortfolio(net string, now time.Time) missionPortfolio {
	n := len(missionBuckets)
	out := missionPortfolio{Network: net, Counts: make([]int, n), Pending: make([]int, n), Median: make([]*float64, n)}
	rates := make([][]float64, n)
	start := now.AddDate(0, 0, -28).UnixMilli()
	for _, p := range b.Strategy.Posts {
		if p.Network != net || !p.Public || p.Published < start || p.Published > now.UnixMilli() {
			continue
		}
		key := b.Mission.Labels[p.ID]
		if key == "" {
			key = missionClass(p.Body)
		}
		i := slices.Index(missionBuckets, key)
		if i < 0 {
			continue
		}
		out.Counts[i]++
		out.Total++
		if p.Rate != nil {
			rates[i] = append(rates[i], *p.Rate)
			out.Measured++
		}
		out.History = append(out.History, missionSample{p.ID, clip(p.Body, 220), p.URL, key, p.Published, p.Rate})
	}
	sort.Slice(out.History, func(i, j int) bool {
		if out.History[i].At != out.History[j].At {
			return out.History[i].At > out.History[j].At
		}
		return out.History[i].ID < out.History[j].ID
	})
	out.History = out.History[:min(24, len(out.History))]
	total := out.Total
	for _, c := range b.Cards {
		if c.Day != day(now) || c.Network != net || c.Kind != "post" {
			continue
		}
		switch c.Status {
		case "review", "approved", "sending":
		default:
			continue
		}
		key := missionClass(c.Body)
		if c.Amplify != nil {
			key = "amplify"
		}
		i := slices.Index(missionBuckets, key)
		out.Pending[i]++
		total++
	}
	best, largest := 0, -100000
	for i, percent := range b.Mission.options().Mix {
		if len(rates[i]) >= 3 {
			out.Median[i] = impactMedian(rates[i])
		}
		if percent == 0 {
			continue
		}
		shift, lesson := b.bucketShift(net, i, rates, now)
		if lesson != "" {
			out.Adjustments = append(out.Adjustments, lesson)
		}
		deficit := (total+1)*percent - 100*(out.Counts[i]+out.Pending[i]) + shift
		if deficit > largest {
			largest = deficit
			best = i
		}
	}
	out.Next = missionBuckets[best]
	out.Hint = missionAngles[best]
	return out
}

func (b *Board) missionFollowups(net string, now time.Time) []missionContinuation {
	var list []missionContinuation
	linked := map[string]bool{}
	for _, c := range b.Cards {
		if c.Network == net && c.Kind == "post" && c.URL != "" {
			linked[c.URL] = true
		}
	}
	latest := map[string]int64{}
	for _, p := range b.Strategy.Posts {
		if p.Network != net || !p.Public || p.Published > now.UnixMilli() || p.Published < now.AddDate(0, -3, 0).UnixMilli() {
			continue
		}
		for _, topic := range p.Topics {
			latest[topic] = max(latest[topic], p.Published)
		}
	}
	seen := map[string]bool{}
	for _, p := range b.Strategy.byDate() {
		age := now.Sub(time.UnixMilli(p.Published))
		if p.Network != net || !p.Public || age < 7*24*time.Hour || age > 90*24*time.Hour || linked[p.URL] {
			continue
		}
		for _, t := range p.Topics {
			if seen[t] || latest[t] != p.Published || strings.HasPrefix(t, "#") {
				continue
			}
			s := missionSample{ID: p.ID, Body: clip(authorWords(p.Body), 270), URL: p.URL, At: p.Published, Rate: p.Rate}
			if s.Body == "" {
				continue
			}
			question := "Which condition would change your earlier view?"
			if strategyForecast.MatchString(s.Body) {
				question = "What has happened since your prediction? Leave the outcome open unless the evidence settles it."
			}
			title, url := b.strategyStory(t, p.Published, now)
			if title == "" && age < 14*24*time.Hour {
				continue
			}
			if linked[url] {
				continue
			}
			if title == "" {
				url = p.URL
			}
			list = append(list, missionContinuation{Original: s, Topic: t, URL: url, Headline: title, Question: question})
			seen[t] = true
			break
		}
		if len(list) == 4 {
			break
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Headline != "" && list[j].Headline == "" })
	return list
}

// Only public writing and user-designated public editorial settings enter
// the writer. No private goals, people, correspondence or outcomes.
func (b *Board) missionStyle(net string, now time.Time) string {
	if !b.missionReady() || !b.Mission.enabled() || !b.Mission.active("brand") && !b.Mission.active("influence") {
		return ""
	}
	p := b.missionPortfolio(net, now)
	prefs := b.Mission.options()
	values := prefs.Voice
	style := fmt.Sprintf("%s Out of 100: creativity %d, curiosity %d, dissent %d, sarcasm %d, professionalism %d, storytelling %d, promotion %d, testing %d. Never invent personal stories.", p.Hint, values[0], values[1], values[2], values[3], values[4], values[5], values[6], values[7])
	if lab := b.Mission.Labs[net]; lab.Prior != "" && lab.PriorAt > now.AddDate(0, 0, -56).UnixMilli() && b.Mission.ownsTest(net, b.Strategy.Tests[net]) {
		style += " " + lab.Prior
	}
	if prefs.Focus != "" {
		style += " Focus on " + prefs.Focus
	}
	return clip(style, 300)
}

func (b *Board) missionStories(news []editor.Story, net string, now time.Time) []editor.Story {
	m := &b.Mission
	if !m.enabled() || !b.missionReady() || (!m.active("brand") && !m.active("influence") && !m.active("intelligence")) {
		return news
	}
	prefs := m.options()
	focus := topicFeatures(prefs.Focus + " " + b.ownerContext(true))
	strong := ""
	if !m.FixedMix {
		strong = b.strategyBest(net, now)
	}
	// Keep the original slice immutable. Promote a matching headline before
	// considering a follow-up on a public opinion.
	ordered := slices.Clone(news)
	bestAt, score := -1, 0
	for i, s := range ordered {
		if !s.Published.IsZero() && (s.Published.After(now) || now.Sub(s.Published) > 48*time.Hour) {
			continue
		}
		n := 0
		for key := range topicFeatures(s.Title + " " + s.Summary) {
			if key == strong && strong != "" {
				n++
			}
			if _, ok := focus[key]; ok {
				n++
			}
		}
		if n > score {
			score = n
			bestAt = i
		}
	}
	if bestAt > 0 {
		v := ordered[bestAt]
		copy(ordered[1:bestAt+1], ordered[:bestAt])
		ordered[0] = v
	}
	if !m.active("brand") {
		return ordered
	}
	// Follow-ups occupy a normal post slot at most twice a week per channel.
	// No story can circumvent the review queue or the channel budget.
	if len(ordered) > 0 && now.Weekday() != time.Tuesday && now.Weekday() != time.Friday {
		return ordered
	}
	rows := b.missionFollowups(net, now)
	if len(rows) == 0 {
		return ordered
	}
	row := rows[0]
	if net == "x" && !editor.XSource(row.URL) || net == "" && !validURL(row.URL) {
		return ordered
	}
	title := "Revisiting " + row.Topic
	if row.Headline != "" {
		title = clip(title+" · "+row.Headline, 150)
	}
	summary := fmt.Sprintf("My earlier public post %q. %s", row.Original.Body, row.Question)
	if row.Headline != "" {
		summary += " Related headline · " + row.Headline
	}
	next := editor.Story{Title: title, Source: "Earlier public writing", URL: row.URL, Summary: summary}
	return append([]editor.Story{next}, ordered...)
}
