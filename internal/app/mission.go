package app

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Mission stores choices and aggregate review snapshots. Public content and
// relationship evidence are read from their respective stores on demand.
type MissionLog struct {
	Rev                  int
	Enabled, Demo        bool
	Focus                string
	Primary, Series      string
	WeeklyFocus          string
	FixedMix             bool
	Feedback             map[string]int
	Voice, Mix           []int
	Tracks               map[string]missionTrack
	Labels               map[string]string
	Labs                 map[string]missionLab
	Changes              []missionChange
	Reviews              []missionReview
	Planned, Week, Month string
	Pace                 map[string]int
	Last                 int64
}

type missionParams struct {
	Focus      string
	Voice, Mix []int
	Target     int
}
type missionTrack struct {
	State, Direction string
	Target, Priority int
	Changed          int64
}
type missionChange struct {
	At            int64
	Title, Detail string
}
type missionReview struct {
	Cycle, Start, Through string
	At                    int64
	Results               missionMetrics
	Goals                 []int
	Note                  string
}
type missionLab struct {
	Prior   string
	PriorAt int64
	Kind    string
	Start   int64
	Paused  bool
}
type missionGoalSpec struct {
	ID, Name, Unit, Question, Destination, Call string
	DefaultTarget                               int
}

var missionGoals = []missionGoalSpec{
	{"influence", "Influence", "people responding", "Which ideas bring new people into the conversation?", "strategy", "Review the public discussion", 25},
	{"business", "Business", "people with opportunity signals", "Who has asked for help or shared a timely opening?", "relations", "Review opportunities", 5},
	{"relationships", "Relationships", "relationships reactivated", "Who would benefit from a thoughtful follow-up?", "relations", "Find someone to reconnect with", 4},
	{"expansion", "Expansion", "new correspondents", "Who shares an interest with you outside your usual circle?", "intel", "Explore new voices", 10},
	{"intelligence", "Intelligence", "corroborated topics", "What is emerging across independent voices?", "topics", "Inspect public sources", 8},
	{"brand", "Personal brand", "public writing days", "Which original arguments deserve a follow-up?", "studio", "Prepare an original post", 20},
}
var missionVoiceNames = []string{"Creativity", "Curiosity", "Contrarian thinking", "Sarcasm", "Professionalism", "Personal storytelling", "Commercial self-promotion", "Experimentation"}
var missionDefaultVoice = []int{90, 95, 100, 75, 85, 65, 20, 85}
var missionDefaultMix = []int{25, 20, 15, 15, 10, 10, 5}
var missionBucketNames = []string{"Original opinion", "Industry interpretation", "Contrarian view", "Humor or meme", "Network amplification", "Debate", "Experiment"}
var missionBuckets = []string{"opinion", "industry", "contrarian", "humor", "amplify", "debate", "experiment"}

func (m *MissionLog) options() missionParams {
	voice, mix := m.Voice, m.Mix
	if len(voice) != len(missionDefaultVoice) {
		voice = missionDefaultVoice
	}
	if len(mix) != len(missionDefaultMix) {
		mix = missionDefaultMix
	}
	return missionParams{Focus: m.Focus, Voice: slices.Clone(voice), Mix: slices.Clone(mix)}
}
func (m *MissionLog) track(g missionGoalSpec) missionTrack {
	t := m.Tracks[g.ID]
	if t.State == "" {
		t.State = "active"
	}
	if t.Target == 0 {
		t.Target = g.DefaultTarget
	}
	return t
}
func (m *MissionLog) active(id string) bool {
	if !m.enabled() {
		return false
	}
	t := m.Tracks[id]
	return t.State == "" || t.State == "active"
}
func (m *MissionLog) enabled() bool { return m.Rev == 0 || m.Enabled }
func (m *MissionLog) begin() {
	if m.Rev == 0 {
		m.Enabled = true
		m.Rev = 1
	}
	if m.Tracks == nil {
		m.Tracks = map[string]missionTrack{}
	}
	if m.Labs == nil {
		m.Labs = map[string]missionLab{}
	}
	if m.Labels == nil {
		m.Labels = map[string]string{}
	}
}

func (m *MissionLog) note(now time.Time, title, detail string) {
	m.Changes = append([]missionChange{{now.UnixMilli(), title, detail}}, m.Changes[:min(len(m.Changes), 39)]...)
}

func missionValid(text string) bool {
	return len([]rune(text)) <= 220 && !strings.ContainsAny(text, "@<>") && !linkRE.MatchString(text) && strings.IndexFunc(text, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf) }) < 0
}
func missionRange(values []int, n int, total bool) bool {
	if len(values) != n {
		return false
	}
	sum := 0
	for _, v := range values {
		if v < 0 || v > 100 {
			return false
		}
		sum += v
	}
	return !total || sum == 100
}

func (a *Engine) missionCommand(method string, p Params) (any, error) {
	now := a.now()
	err := a.mutate(func(_ *State, b *Board) error {
		m := &b.Mission
		if m.Rev != p.Rev {
			return ErrStale
		}
		m.begin()
		switch method {
		case "missionObjective":
			if p.ID != "" && (!m.active(p.ID) || !slices.ContainsFunc(missionGoals, func(g missionGoalSpec) bool { return p.ID == g.ID })) {
				return ErrStale
			}
			m.Primary = p.ID
			name := "Automatic"
			if m.Primary != "" {
				name = objectiveName(m.Primary)
			}
			m.note(now, "First priority", name)
		case "missionSeries":
			if !slices.ContainsFunc(objectiveSeries, func(s objectiveSeriesChoice) bool { return s.ID == p.Kind }) {
				return ErrStale
			}
			m.Series = p.Kind
			m.note(now, "Writing series", m.seriesChoice().Name)
		case "missionAdaptive":
			m.FixedMix = !p.Allow
			detail := "Use my targets without adjusting them for reviews or audience response."
			if p.Allow {
				detail = "Use review decisions and measured response when planning future drafts."
			}
			m.note(now, "Adaptive planning", detail)
		case "missionPreferences":
			q := p.Mission
			focus := strings.TrimSpace(q.Focus)
			if !missionValid(focus) {
				return errors.New("Use a short public editorial focus without handles or links. Limit it to 220 characters.")
			}
			if !missionRange(q.Voice, len(missionVoiceNames), false) || !missionRange(q.Mix, len(missionBuckets), true) {
				return errors.New("Use whole numbers from 0 to 100. The seven publishing targets must add up to 100%.")
			}
			m.Voice, m.Mix, m.Focus = slices.Clone(q.Voice), slices.Clone(q.Mix), focus
			if q.Voice[7] < 50 {
				b.suspendMissionLabs()
			}
			m.note(now, "Editorial settings updated", "New choices apply to future recommendations and writing.")
		case "missionTrack":
			i := slices.IndexFunc(missionGoals, func(g missionGoalSpec) bool { return g.ID == p.ID })
			if i < 0 {
				return ErrStale
			}
			g := missionGoals[i]
			t := m.track(g)
			var reason string
			switch p.Kind {
			case "pause":
				if t.State != "active" {
					return ErrStale
				}
				t.State = "paused"
				reason = "Paused. Existing review cards remain under your control."
			case "cancel":
				if t.State == "stopped" {
					return ErrStale
				}
				t.State = "stopped"
				reason = "Stopped future planning for this initiative."
			case "resume":
				if t.State == "active" {
					return ErrStale
				}
				t.State = "active"
				reason = "Resumed planning."
			case "redirect":
				text := strings.TrimSpace(p.Mission.Focus)
				if !missionValid(text) || p.Mission.Target < 1 || p.Mission.Target > 10000 {
					return errors.New("Use a target from 1 to 10,000 and a direction up to 220 characters without links or handles.")
				}
				t.Direction = text
				t.Target = p.Mission.Target
				reason = fmt.Sprintf("Revised monthly target · %d %s", t.Target, g.Unit)
			case "more", "less":
				if t.State != "active" {
					return ErrStale
				}
				delta := 1
				if p.Kind == "less" {
					delta = -1
				}
				t.Priority = max(-2, min(2, t.Priority+delta))
				reason = fmt.Sprintf("Planning priority adjusted to %+d.", t.Priority)
			default:
				return ErrStale
			}
			t.Changed = now.UnixMilli()
			m.Tracks[g.ID] = t
			if t.State != "active" && m.Primary == g.ID {
				m.Primary = ""
			}
			delete(m.Pace, g.ID)
			if !m.active("brand") && !m.active("influence") {
				b.suspendMissionLabs()
			}
			m.note(now, g.Name, reason)
		case "missionEnabled":
			m.Enabled = p.Allow
			if !p.Allow {
				b.suspendMissionLabs()
				m.note(now, "Strategy paused", "Daily activity and previous approvals are unchanged.")
			} else {
				m.note(now, "Strategy resumed", "Daily planning is active.")
			}
		case "missionPlan":
			if !b.missionReady() {
				return errors.New("Complete Ask Me or set a direction before planning.")
			}
			if !m.enabled() {
				return errors.New("Resume strategy before updating the plan.")
			}
			b.planMission(now)
		case "missionLabel":
			post, exists := b.Strategy.Posts[p.ID]
			if !exists || !post.Public {
				return ErrStale
			}
			if p.Kind == "" {
				delete(m.Labels, p.ID)
			} else if slices.Contains(missionBuckets, p.Kind) {
				m.Labels[p.ID] = p.Kind
			} else {
				return ErrStale
			}
		case "missionLab":
			if p.Network != "" && p.Network != "x" {
				return ErrStale
			}
			net := p.Network
			if p.Allow {
				if !m.enabled() || (!m.active("brand") && !m.active("influence")) || m.options().Voice[7] < 50 {
					return errors.New("Resume Strategy and set experimentation to at least 50 to run automatic comparisons.")
				}
				if e := b.Strategy.Tests[net]; e.Kind != "" && !m.ownsTest(net, e) {
					return errors.New("Finish your manual comparison in Briefing before starting an automatic one.")
				}
				lab := m.Labs[net]
				lab.Paused = false
				m.Labs[net] = lab
				b.rotateMissionLab(net, now, false)
			} else {
				b.stopMissionLab(net, true)
				m.note(now, strategyNetwork(net)+" experiments paused", "Manual comparisons in Briefing are unchanged.")
			}
		default:
			return ErrStale
		}
		m.Rev++
		return nil
	})
	return true, err
}

func (m *MissionLog) ownsTest(net string, t strategyExperiment) bool {
	l := m.Labs[net]
	return l.Start != 0 && l.Start == t.Start && l.Kind == t.Kind
}
func (b *Board) stopMissionLab(net string, pause bool) {
	m := &b.Mission
	if m.ownsTest(net, b.Strategy.Tests[net]) {
		delete(b.Strategy.Tests, net)
	}
	l := m.Labs[net]
	l.Start = 0
	l.Paused = pause
	m.Labs[net] = l
}
func (b *Board) suspendMissionLabs() {
	for _, net := range []string{"", "x"} {
		if b.Mission.ownsTest(net, b.Strategy.Tests[net]) {
			b.stopMissionLab(net, false)
		}
	}
}

func (b *Board) rotateMissionLab(net string, now time.Time, automatic bool) {
	m := &b.Mission
	l := m.Labs[net]
	if l.Paused || !m.enabled() || m.options().Voice[7] < 50 {
		return
	}
	current := b.Strategy.Tests[net]
	if current.Kind != "" && !m.ownsTest(net, current) {
		return
	}
	if current.Kind == "" && l.Start > 0 && automatic {
		// A deliberate stop from Briefing must survive future daily runs.
		b.stopMissionLab(net, true)
		return
	}
	if current.Kind == "" && automatic {
		ready := false
		for _, post := range b.Strategy.Posts {
			if post.Network == net && post.Public && post.Published <= now.UnixMilli() && post.Published >= now.AddDate(0, 0, -56).UnixMilli() {
				ready = true
				break
			}
		}
		if !ready {
			return
		}
	}
	if current.Kind != "" {
		v := b.strategyComparison(net, current.Kind, now)
		if v.Preferred < 0 && now.Sub(time.UnixMilli(current.Start)) < 28*24*time.Hour {
			return
		}
		msg := v.Note
		if v.Preferred < 0 {
			msg = "After 28 days neither group had a clear advantage. Trying another variable."
		} else {
			msg = fmt.Sprintf("%s led by median response per 1,000. Comparing another variable next.", v.Arms[v.Preferred].Name)
			if current.Kind != "timing" {
				l.Prior = strategyHint(v)
				l.PriorAt = now.UnixMilli()
			}
		}
		m.note(now, strategyNetwork(net)+" · "+v.Title, msg)
	}
	if b.Strategy.Tests == nil {
		b.Strategy.Tests = map[string]strategyExperiment{}
	}
	kinds := []string{"hook", "format", "timing"}
	// Humor comparisons need labels. They are opt-in from Briefing.
	next := kinds[(slices.Index(kinds, l.Kind)+1)%len(kinds)]
	b.Strategy.Tests[net] = strategyExperiment{Kind: next, Start: now.UnixMilli()}
	l.Kind = next
	l.Start = now.UnixMilli()
	l.Paused = false
	m.Labs[net] = l
	m.note(now, strategyNetwork(net)+" comparison started", strategyDimensions[next].title+" · only future drafts may change.")
}

func (b *Board) recordMission(now time.Time) {
	b.updateObjectiveFeedback(now)
	m := &b.Mission
	for id := range m.Labels {
		if !b.Strategy.Posts[id].Public {
			delete(m.Labels, id)
		}
	}
	for _, c := range b.Cards {
		if c.Kind != "post" || c.Permalink == "" || !(c.Status == "confirmed" || c.Status == "partial") {
			continue
		}
		key := impactID(c.Permalink)
		if m.Labels[key] != "" || !b.Strategy.Posts[key].Public {
			continue
		}
		label := ""
		if c.Amplify != nil {
			label = "amplify"
		} else if it := b.formatItem(c.FormatID); it != nil {
			label = map[string]string{"meme": "humor", "poll": "debate", "debate": "debate", "roundup": "industry", "experiment": "experiment", "interview": "amplify", "collab": "amplify"}[it.Format]
		}
		if label != "" {
			if m.Labels == nil {
				m.Labels = map[string]string{}
			}
			m.Labels[key] = label
		}
	}
}

func (b *Board) planMission(now time.Time) {
	m := &b.Mission
	if !m.enabled() || !b.missionReady() {
		return
	}
	m.begin()
	week, month := missionStarts(now)
	data := b.missionEvidence(now)
	if m.Week != day(week) || m.Month != day(month) {
		if m.Month != day(month) {
			b.closeMissionReview("Month", month.AddDate(0, -1, 0), month, now, data)
			m.Month = day(month)
		}
		if m.Week != day(week) {
			b.closeMissionReview("Week", week.AddDate(0, 0, -7), week, now, data)
			m.Week = day(week)
		}
	}
	previousLead := m.lead()
	b.updateObjectiveFeedback(now)
	monthly := data.measure(month, now.Add(time.Millisecond))
	m.Pace = map[string]int{}
	total := month.AddDate(0, 1, -1).Day()
	for _, g := range missionGoals {
		if !m.active(g.ID) {
			continue
		}
		t := m.track(g)
		n := monthly.value(g.ID)
		expected := (t.Target*now.Day() + total - 1) / total
		switch {
		case n >= t.Target:
			m.Pace[g.ID] = -6
		case n < expected:
			m.Pace[g.ID] = 1 + min(2, (expected-n)*2/expected)
		}
	}
	m.WeeklyFocus = m.weeklyFocus(data, now)
	if lead := m.lead(); lead != "" && (lead != previousLead || m.Planned == "") {
		for _, g := range missionGoals {
			if lead == g.ID {
				m.note(now, "Plan adjusted", fmt.Sprintf("%s · %d of %d %s this month.", g.Name, monthly.value(g.ID), m.track(g).Target, g.Unit))
			}
		}
	}
	if m.active("brand") || m.active("influence") {
		for _, net := range []string{"", "x"} {
			b.rotateMissionLab(net, now, true)
		}
	} else {
		b.suspendMissionLabs()
	}
	if m.Planned != day(now) {
		m.Rev++
	}
	m.Planned = day(now)
	m.Last = now.UnixMilli()
}
func missionStarts(now time.Time) (time.Time, time.Time) {
	d := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return d.AddDate(0, 0, -(int(d.Weekday())+6)%7), d.AddDate(0, 0, 1-now.Day())
}
func (b *Board) closeMissionReview(cycle string, start, end, now time.Time, e *missionEvidence) {
	m := &b.Mission
	stats := e.measure(start, end)
	var targets []int
	for _, g := range missionGoals {
		targets = append(targets, m.track(g).Target)
	}
	note := missionLesson(stats)
	r := missionReview{Cycle: cycle, Start: day(start), Through: day(end.AddDate(0, 0, -1)), At: now.UnixMilli(), Results: stats, Goals: targets, Note: note}
	m.Reviews = append([]missionReview{r}, m.Reviews[:min(19, len(m.Reviews))]...)
	m.note(now, cycle+" reviewed", note)
}

func (b *Board) demoMission(now time.Time) {
	m := &b.Mission
	m.begin()
	m.Demo = true
	m.Focus = "What makes software teams trust the next release?"
	m.Tracks["relationships"] = missionTrack{Target: 3, Priority: 1, Direction: "Help engineering leaders compare release practices."}
	b.planMission(now)
}

func (b *Board) missionGoal() string {
	m := &b.Mission
	if !m.enabled() || !b.missionReady() {
		return ""
	}
	var priorities []string
	for _, g := range missionGoals {
		if m.active(g.ID) {
			priorities = append(priorities, g.ID)
		}
	}
	sort.SliceStable(priorities, func(i, j int) bool { return m.rank(priorities[i]) > m.rank(priorities[j]) })
	var goals []string
	for _, id := range priorities {
		label := id
		if text := m.Tracks[id].Direction; text != "" {
			label += " (" + text + ")"
		}
		goals = append(goals, label)
	}
	if len(goals) == 0 {
		return ""
	}
	why := ""
	if m.WeeklyFocus != "" && m.active(m.WeeklyFocus) && !m.FixedMix && m.Feedback[m.WeeklyFocus] >= 0 {
		why = " " + weeklyReason[m.WeeklyFocus]
	}
	return clip("Prioritize "+strings.Join(goals, ", ")+". "+m.Focus+why, 600)
}
