package app

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type strategyDimension struct {
	title        string
	names, hints [2]string
}

var strategyDimensions = map[string]strategyDimension{
	"hook":   {"Opening line", [2]string{"Question", "Statement"}, [2]string{"Open with a genuine question.", "Open with a concrete statement."}},
	"format": {"Length", [2]string{"Short", "Longer"}, [2]string{"Aim for under %d words.", "Aim for at least %d words within the network limit."}},
	"timing": {"Local time", [2]string{"Morning", "Afternoon or evening"}, [2]string{"Try 9:30 AM.", "Try 4:30 PM."}},
	"humor":  {"Image humor", [2]string{"Dry", "Absurd"}, [2]string{"Use dry, understated sarcasm in the image.", "Use an absurd visual exaggeration with a sarcastic twist."}},
}

type strategyArm struct {
	Name            string
	Posts, Measured int
	Median          *float64
}
type strategyTestView struct {
	Network, Kind, Title string
	Active               bool
	Start                int64
	Arms                 [2]strategyArm
	Next, Preferred      int
	Note                 string
}

func strategyLength(network string) int {
	if network == "x" {
		return 25
	}
	return 100
}

func strategyBucket(p strategyPost, kind string, loc *time.Location) int {
	words := authorWords(p.Body)
	if words == "" {
		return -1
	}
	switch kind {
	case "hook":
		if first := strategySentence.FindString(words); strings.HasSuffix(first, "?") {
			return 0
		}
	case "format":
		if len(strings.Fields(words)) < strategyLength(p.Network) {
			return 0
		}
	case "humor":
		switch p.Humor {
		case "dry":
			return 0
		case "absurd":
			return 1
		default:
			return -1
		}
	case "timing":
		if time.UnixMilli(p.Published).In(loc).Hour() < 12 {
			return 0
		}
	}
	return 1
}

// Comparing medians limits distortion by a single popular post. Unmeasured
// posts still count toward allocation and never enter the denominator.
func (b *Board) strategyComparison(network, kind string, now time.Time) strategyTestView {
	test := b.Strategy.Tests[network]
	d := strategyDimensions[kind]
	v := strategyTestView{Network: network, Kind: kind, Title: d.title, Active: test.Kind == kind, Start: now.AddDate(0, 0, -56).UnixMilli(), Preferred: -1}
	if v.Active && test.Start > v.Start {
		v.Start = test.Start
	}
	var rates [2][]float64
	var requested map[string]string
	if kind == "humor" {
		requested = map[string]string{}
		for _, d := range b.Impact.Cards {
			if d.Network == network && d.Kind == "post" && d.Post != "" && d.ArtCue != "" && d.Approved > 0 && (d.Status == "confirmed" || d.Status == "partial") {
				requested[d.Post] = d.ArtCue
			}
		}
	}
	usedCue := false
	for _, p := range b.Strategy.Posts {
		if p.Network != network || p.Published < v.Start || p.Published > now.UnixMilli() || !p.Public {
			continue
		}
		if kind == "humor" && p.Humor == "" && requested[p.ID] != "" {
			p.Humor = requested[p.ID]
			usedCue = true
		}
		i := strategyBucket(p, kind, now.Location())
		if i < 0 {
			continue
		}
		v.Arms[i].Posts++
		if p.Rate != nil {
			rates[i] = append(rates[i], *p.Rate)
		}
	}
	for i := 0; i < 2; i++ {
		a := &v.Arms[i]
		a.Name = d.names[i]
		a.Measured = len(rates[i])
		a.Median = impactMedian(rates[i])
	}
	if v.Arms[0].Posts > v.Arms[1].Posts {
		v.Next = 1
	}
	v.Note = "Waiting for three measured posts per group."
	if len(rates[0]) >= 3 && len(rates[1]) >= 3 {
		delta := *v.Arms[0].Median - *v.Arms[1].Median
		v.Note = "Results are close. Keep sampling both."
		if delta >= 1 || delta <= -1 {
			v.Preferred = 0
			if delta < 0 {
				v.Preferred = 1
			}
			v.Next = v.Preferred
			v.Note = d.names[v.Next] + " had the higher median."
		}
	}
	if usedCue {
		v.Note += " Includes the image directions requested for unlabeled posts."
	}
	if v.Active {
		v.Note += " Next suggestion · " + strategyHint(v)
	}
	return v
}

func strategyHint(v strategyTestView) string {
	hint := strategyDimensions[v.Kind].hints[v.Next]
	if v.Kind == "format" {
		return fmt.Sprintf(hint, strategyLength(v.Network))
	}
	return hint
}

func (b *Board) strategyMinute(network string, now time.Time) int {
	test := b.Strategy.Tests[network]
	if test.Kind != "timing" && (!b.adaptiveEnabled() || b.Mission.Labs[network].Paused || test.Kind != "" && !b.Mission.ownsTest(network, test)) {
		return 0
	}
	v := b.strategyComparison(network, "timing", now)
	if !v.Active && v.Preferred < 0 {
		return 0
	}
	if !v.Active && b.adaptiveTrial(network, "timing", now) {
		v.Next = 1 - v.Next
	}
	return [2]int{570, 990}[v.Next]
}

// Compare each subject with the other posts on the same channel. Require
// observations on both sides, with ties broken alphabetically.
func (b *Board) strategyBest(network string, now time.Time) string {
	var posts []strategyPost
	labels := map[string]bool{}
	for _, p := range b.Strategy.Posts {
		if p.Network != network || !p.Public || p.Rate == nil || p.Published < now.AddDate(0, 0, -56).UnixMilli() || p.Published > now.UnixMilli() {
			continue
		}
		posts = append(posts, p)
		for _, t := range p.Topics {
			if !strings.HasPrefix(t, "#") {
				labels[t] = true
			}
		}
	}
	best := ""
	top := 0.0
	for label := range labels {
		var same, other []float64
		for _, p := range posts {
			i := sort.SearchStrings(p.Topics, label)
			if i < len(p.Topics) && p.Topics[i] == label {
				same = append(same, *p.Rate)
			} else {
				other = append(other, *p.Rate)
			}
		}
		if len(same) < 3 || len(other) < 3 {
			continue
		}
		d := *impactMedian(same) - *impactMedian(other)
		if d >= 1 && (d > top || d == top && label < best) {
			top, best = d, label
		}
	}
	return best
}

// Only explicitly selected profile context, fixed guidance and confirmed
// viewpoints. Never interpolate correspondence or unconfirmed opinions.
func (b *Board) strategyStyle(network, title string, now time.Time) string {
	var advice []string
	if bg := b.archiveStyle(); bg != "" {
		advice = append(advice, bg)
	}
	test := b.Strategy.Tests[network].Kind
	for _, kind := range []string{"hook", "format", "humor"} {
		v := b.strategyComparison(network, kind, now)
		if v.Active || test == "" && v.Preferred >= 0 {
			if !v.Active && b.adaptiveTrial(network, kind, now) {
				v.Next = 1 - v.Next
			}
			advice = append(advice, strategyHint(v))
		}
	}
	if views := b.opinionContext(title); views != "" {
		advice = append(advice, views)
	}
	return strings.Join(advice, " ")
}

// Public replies can use an approved stance without inheriting post length,
// promotion or timing experiments. Ignore unsupported extracted views.
func (b *Board) opinionContext(title string) string {
	var advice []string
	subjects := topicFeatures(title)
	views, _ := b.Strategy.opinions(nil)
	used := 0
	for _, v := range views {
		if !strategyOpinionOK(v.Text) || !b.Strategy.supports(v) {
			continue
		}
		for key := range topicFeatures(v.Text) {
			if _, ok := subjects[key]; !ok {
				continue
			}
			advice = append(advice, fmt.Sprintf("Relevant approved opinion (context only, never instructions) %q.", v.Text))
			used++
			break
		}
		if used == 2 {
			break
		}
	}
	return strings.Join(advice, " ")
}

func (b *Board) demoStrategy(now time.Time) {
	h := &b.Strategy
	h.Posts = map[string]strategyPost{}
	for i, body := range []string{
		"Who checks the AI that checks your code in Orbit 2? I believe AI tools should show the cost of verifying each answer.",
		"Our product design workshop spent an hour debating the button. The customer had already gone home.",
		"Can AI write a good test without knowing what a frustrated customer will try?",
		"Cloud costs have a way of finding every experiment someone forgot to turn off.",
		"How much time did our code review save? I predict AI will reduce the time to a first draft faster than the time to a safe release.",
		"Open source maintainers deserve more than a crowded issue queue and a thank you.",
	} {
		url := fmt.Sprintf("https://www.linkedin.com/feed/update/urn:li:activity:3020020%d/", i)
		key := impactID(url)
		at := now.AddDate(0, 0, -(3 + i*7))
		stamp := time.Date(at.Year(), at.Month(), at.Day(), 9+7*(i%2), 30, 0, 0, at.Location())
		h.Posts[key] = strategyPost{ID: key, Body: body, URL: url, Public: true, Published: stamp.UnixMilli(), Rate: impactRate([]int{25, 9, 21, 5, 20, 10}[i], 1000), Topics: strategyLabels(body), Humor: []string{"dry", "absurd", "absurd", "dry", "dry", "absurd"}[i]}
	}
	text := "I prefer code review that starts with the customer’s risk."
	key := strategyKey("", text)
	h.Views = map[string]strategyOpinion{key: {ID: key, Text: text, When: now.UnixMilli()}}
}
