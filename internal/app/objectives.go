package app

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// Store only predefined labels and counts. Review notes and private
// correspondence never enter the publishing heuristics.
type objectiveDecisions struct {
	AsIs, Edited, Denied int
}

func (v objectiveDecisions) total() int { return v.AsIs + v.Edited + v.Denied }

func (v objectiveDecisions) weight() int {
	// A revision that was eventually approved is weaker positive evidence.
	// With fewer than four decisions leave the original weights untouched.
	n := v.total()
	switch {
	case n < 4:
		return 0
	case v.Denied*3 >= n*2:
		return -2
	case v.Denied*2 >= n:
		return -1
	case v.AsIs*4 >= n*3:
		return 2
	case (v.AsIs+v.Edited)*4 >= n*3:
		return 1
	}
	return 0
}

func (b *Board) decisionsSince(start, through string, include func(impactDecision) bool) objectiveDecisions {
	var v objectiveDecisions
	for _, d := range b.Impact.Cards {
		if d.Day < start || d.Day > through || include != nil && !include(d) {
			continue
		}
		switch d.Status {
		case "denied":
			v.Denied++
		case "approved", "confirmed", "simulated", "partial", "linking", "sending":
			if d.Approved <= 0 {
				continue
			}
			if d.Edited {
				v.Edited++
			} else {
				v.AsIs++
			}
		}
	}
	return v
}

func (b *Board) updateObjectiveFeedback(now time.Time) {
	m := &b.Mission
	m.Feedback = nil
	if m.WeeklyFocus != "" && (m.FixedMix || !m.active(m.WeeklyFocus) || !b.missionReady() || m.Planned != day(now)) {
		m.WeeklyFocus = ""
	}
	if !m.enabled() || m.FixedMix || !b.missionReady() || len(b.Impact.Cards) < 4 {
		return
	}
	start, through := day(now.AddDate(0, 0, -27)), day(now)
	for _, g := range missionGoals {
		if !m.active(g.ID) {
			continue
		}
		d := b.decisionsSince(start, through, func(d impactDecision) bool {
			return d.Area == g.ID
		})
		if n := d.weight(); n != 0 {
			if m.Feedback == nil {
				m.Feedback = make(map[string]int)
			}
			m.Feedback[g.ID] = n
		}
	}
}

// A single observed change can move a close call by up to two points.
// The weekly trend never overrides a manually selected first priority.
var weeklyReason = map[string]string{
	"business":      "More people raised possible business openings. Follow up on specific requests.",
	"relationships": "Fewer conversations went both ways. Revisit a recent exchange.",
	"expansion":     "Fewer new people responded. Invite a fresh perspective.",
	"influence":     "Several conversations were one-way. Look for an unanswered question.",
	"intelligence":  "More topics drew independent voices. Compare where their accounts differ.",
	"brand":         "Public writing slowed down. Build on an earlier argument.",
}

func (m *MissionLog) weeklyFocus(data *missionEvidence, now time.Time) string {
	if m.FixedMix || !m.enabled() {
		return ""
	}
	end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start := end.AddDate(0, 0, -7)
	a, b := data.measure(start, end), data.measure(start.AddDate(0, 0, -7), start)
	if a.Active+a.Posts+a.Topics == 0 {
		return ""
	}
	changes := []struct {
		id   string
		seen bool
	}{
		{"business", a.Business >= b.Business+2},
		{"relationships", b.Reciprocal >= a.Reciprocal+2},
		{"expansion", b.NewPeople >= a.NewPeople+2},
		{"influence", a.Respondents >= a.Reciprocal+3},
		{"intelligence", a.Topics >= b.Topics+2},
		{"brand", b.WritingDays >= a.WritingDays+2},
	}
	for _, item := range changes {
		if item.seen && m.active(item.id) && m.Pace[item.id] >= 0 && m.Feedback[item.id] >= 0 {
			return item.id
		}
	}
	return ""
}

func (m *MissionLog) adaptiveWeight(id string) int {
	if m.FixedMix {
		return 0
	}
	n := m.Feedback[id]
	if id != "" && id == m.WeeklyFocus && n >= 0 {
		n += 2
	}
	return n
}

func objectiveName(id string) string {
	for _, g := range missionGoals {
		if g.ID == id {
			return g.Name
		}
	}
	return ""
}

type objectiveSeriesChoice struct {
	ID, Name, Prompt string
}

// Explicit choices are fixed recurring structures, never claims about the
// author's life. Automatic uses this week's goal and the measured content mix.
var objectiveSeries = []objectiveSeriesChoice{
	{"", "Automatic", ""},
	{"field", "Field notes", "Trace one overlooked detail to a practical consequence. Show the detail in a wry sketch."},
	{"test", "Reality check", "Pair a bold claim with a falsifiable test. Picture the claim failing in a dry visual joke."},
	{"trade", "Hidden cost", "Name the real trade-off. Picture the overlooked cost as a line on an absurd invoice."},
	{"question", "Open question", "Compare two plausible answers. Show a funny dilemma and invite a third answer."},
	{"none", "No series", ""},
}

func (m *MissionLog) seriesChoice() objectiveSeriesChoice {
	for _, opt := range objectiveSeries {
		if opt.ID == m.Series {
			return opt
		}
	}
	return objectiveSeries[0]
}

func (m *MissionLog) recurringSeries(bucket string) objectiveSeriesChoice {
	opt := m.seriesChoice()
	if opt.ID != "" {
		return opt
	}
	switch bucket {
	case "contrarian", "experiment":
		return objectiveSeries[2]
	case "humor":
		return objectiveSeries[3]
	case "debate", "amplify":
		return objectiveSeries[4]
	}
	switch m.lead() {
	case "intelligence", "brand":
		return objectiveSeries[1]
	case "business":
		return objectiveSeries[3]
	default:
		return objectiveSeries[4]
	}
}

func (b *Board) seriesInstruction(network string, now time.Time) string {
	m := &b.Mission
	if !b.missionReady() || !m.active("brand") && !m.active("influence") || m.Series == "none" {
		return ""
	}
	// One recurring installment per channel per week. Explicit experiments
	// still determine the hook, length, humor and posting time.
	week, _ := missionStarts(now)
	for _, p := range b.Strategy.Posts {
		if p.Network == network && p.Published >= week.UnixMilli() && p.Published <= now.UnixMilli() {
			return ""
		}
	}
	for _, d := range b.Impact.Cards {
		if d.Network == network && d.Kind == "post" && d.Day >= day(week) && d.Day <= day(now) && d.Approved > 0 && d.Status != "review" && d.Status != "denied" {
			return ""
		}
	}
	for _, c := range b.Cards {
		if c.Network == network && c.Kind == "post" && c.Day >= day(week) && c.Day <= day(now) && c.Status != "denied" && c.Status != "closed" {
			return ""
		}
	}
	opt := m.recurringSeries(b.missionPortfolio(network, now).Next)
	return "Recurring format for an original post only. " + opt.Name + ". " + opt.Prompt + " Vary the wording. Defer to explicit writing preferences and active experiments."
}

// Compute a bounded tie-breaker, in hundredths of one draft. Use one channel
// at a time. No missing measurement is treated as zero audience response.
func (b *Board) bucketShift(net string, i int, rates [][]float64, now time.Time) (int, string) {
	if b.Mission.FixedMix || !b.Mission.enabled() || !b.missionReady() {
		return 0, ""
	}
	d := b.decisionsSince(day(now.AddDate(0, 0, -27)), day(now), func(d impactDecision) bool {
		bucket := d.Bucket
		if label := b.Mission.Labels[d.Post]; label != "" {
			bucket = label
		}
		return d.Network == net && d.Kind == "post" && bucket == missionBuckets[i]
	})
	n := d.weight() * 15
	var why []string
	if n != 0 {
		why = append(why, fmt.Sprintf("%d approved as written, %d revised, %d declined", d.AsIs, d.Edited, d.Denied))
	}
	if len(rates[i]) >= 3 {
		var other []float64
		for j, r := range rates {
			if j != i {
				other = append(other, r...)
			}
		}
		if len(other) >= 3 {
			own, rest := *impactMedian(rates[i]), *impactMedian(other)
			if own-rest >= 1 || rest-own >= 1 {
				if own > rest {
					n += 25
				} else {
					n -= 25
				}
				why = append(why, fmt.Sprintf("median %.1f vs %.1f responses per 1,000 across %d and %d measured posts", own, rest, len(rates[i]), len(other)))
			}
		}
	}
	if n == 0 {
		return 0, ""
	}
	direction := "Favor"
	if n < 0 {
		direction = "Deprioritize"
	}
	return n, direction + " " + strings.ToLower(missionBucketNames[i]) + " · " + strings.Join(why, " · ")
}

type objectiveView struct {
	Primary, Lead, Series, Start, Through string
	Adaptive                              bool
	Options                               []objectiveSeriesChoice
	Last, Prior                           missionMetrics
	Decisions                             objectiveDecisions
	Stronger, Quiet, Learning             []string
	Next                                  string
}

// Compare full, local calendar days. A quieter relationship needs a real
// two-way baseline. Single sends and anonymous impressions never qualify.
func (b *Board) objectives(now time.Time, e *missionEvidence) objectiveView {
	m := &b.Mission
	end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start := end.AddDate(0, 0, -7)
	prior := start.AddDate(0, 0, -7)
	v := objectiveView{Primary: m.Primary, Lead: m.lead(), Series: m.Series, Adaptive: !m.FixedMix, Options: objectiveSeries, Start: day(start), Through: day(end.AddDate(0, 0, -1)), Last: e.measure(start, end), Prior: e.measure(prior, start)}
	v.Decisions = b.decisionsSince(v.Start, v.Through, nil)
	type change struct {
		name string
		star bool
		at   int64
	}
	var rising, quiet []change
	for _, p := range b.People {
		rows := e.conversations[p.ID]
		if p.Muted || strings.TrimSpace(p.Name) == "" || len(rows) == 0 {
			continue
		}
		var oldIn, oldOut, newIn, newOut bool
		last := int64(0)
		for _, row := range rows {
			if row.at < prior.UnixMilli() || row.at >= end.UnixMilli() {
				continue
			}
			last = row.at
			if row.at < start.UnixMilli() {
				oldIn, oldOut = oldIn || row.incoming, oldOut || !row.incoming
			} else {
				newIn, newOut = newIn || row.incoming, newOut || !row.incoming
			}
		}
		entry := change{clip(p.Name, 50), p.Star, last}
		if newIn && newOut && !(oldIn && oldOut) {
			rising = append(rising, entry)
		}
		if oldIn && oldOut && !newIn && !newOut {
			quiet = append(quiet, entry)
		}
	}
	names := func(rows []change) []string {
		sort.SliceStable(rows, func(i, j int) bool {
			if rows[i].star != rows[j].star {
				return rows[i].star
			}
			if rows[i].at != rows[j].at {
				return rows[i].at > rows[j].at
			}
			return rows[i].name < rows[j].name
		})
		var names []string
		for _, p := range rows[:min(len(rows), 3)] {
			names = append(names, p.name)
		}
		return names
	}
	v.Stronger, v.Quiet = names(rising), names(quiet)
	if m.WeeklyFocus != "" && m.active(m.WeeklyFocus) && !m.FixedMix && m.Feedback[m.WeeklyFocus] >= 0 {
		v.Learning = append(v.Learning, objectiveName(m.WeeklyFocus)+" · "+weeklyReason[m.WeeklyFocus])
	}
	for _, g := range missionGoals {
		if n := m.Feedback[g.ID]; n != 0 && m.active(g.ID) {
			direction := "Higher"
			if n < 0 {
				direction = "Lower"
			}
			v.Learning = append(v.Learning, direction+" priority for "+strings.ToLower(g.Name))
		}
	}
	for _, g := range missionGoals {
		if g.ID == v.Lead {
			v.Next = g.Question
			break
		}
	}
	if m.active("relationships") && len(v.Quiet) > 0 && v.Lead == "relationships" {
		v.Next = "Look for a timely reason to reconnect with " + v.Quiet[0] + "."
	} else if v.Lead == "influence" && v.Last.Respondents > v.Last.Reciprocal {
		v.Next = "Follow up on conversations that still need a second voice."
	}
	return v
}

// Personalize a follow-up with real first-party evidence. Preserve the standard
// interview quota, order of initial questions and skip/later controls.
func (b *Board) ownerQuestions(posts []ownerPost, now time.Time) []ownerQuestion {
	h := &b.Interview
	questions := h.questionSet(posts, now)
	if len(posts) == 0 || b.Mission.FixedMix || !b.Mission.enabled() || h.Answers["goals"].Text == "" || h.Answers["voice"].Text == "" {
		return questions
	}
	week, _ := missionStarts(now)
	start := week.AddDate(0, 0, -7)
	d := b.decisionsSince(day(start), day(week.AddDate(0, 0, -1)), func(d impactDecision) bool { return d.Network == "" && d.Kind == "post" })
	var q ownerQuestion
	if d.Denied+d.Edited >= 3 {
		q = ownerQuestion{ID: "tune-drafts", Label: "Draft feedback", Text: "What should change in the next batch of LinkedIn posts?", Reason: fmt.Sprintf("Last week you revised %d and declined %d LinkedIn posts.", d.Edited, d.Denied), Choices: []string{"Lead with a specific consequence for the reader", "Try a sharper counterexample", "Keep the premise and cut the setup"}}
	} else if best := b.strategyBest("", now); best != "" {
		q = ownerQuestion{ID: "tune-" + digest([]byte(best))[:16], Label: "Audience fit", Text: "Do you want to write more about " + best + "?", Reason: "LinkedIn posts on this topic earned a higher median response per 1,000 impressions over the last eight weeks.", Choices: []string{"Explore a different side of " + best, "Keep " + best + " occasional", "Try a different subject next"}}
	}
	if q.ID == "" || h.Deferred[q.ID] < 0 || h.Deferred[q.ID] > now.UnixMilli() {
		return questions
	}
	if prev, ok := h.Answers[q.ID]; ok && time.UnixMilli(prev.At).After(now.AddDate(0, 0, -90)) {
		return questions
	}
	q.Kind, q.Score, q.Field, q.PublicAllowed = "Weekly review", 97, "calibration", true
	questions = append(questions, q)
	slices.SortStableFunc(questions, func(a, b ownerQuestion) int { return b.Score - a.Score })
	return questions
}
