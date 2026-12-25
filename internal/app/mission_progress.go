package app

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

type missionMetrics struct {
	ThreadsPublished                                                                  int
	Respondents, Business, Reactivated, NewPeople, Topics, WritingDays                int
	Active, Reciprocal, Repeat, Replies, Inbound, Outbound, TierOne, Posts            int
	LinkedInImpressions, XViews, LinkedInMeasured, XMeasured, LIResponses, XResponses int
}

func (m missionMetrics) value(key string) int {
	return map[string]int{"influence": m.Respondents, "business": m.Business, "relationships": m.Reactivated, "expansion": m.NewPeople, "intelligence": m.Topics, "brand": m.WritingDays}[key]
}

type missionEvent struct {
	at                    int64
	incoming, opportunity bool
}
type missionDiscussion struct {
	when   int64
	person string
	topics []string
}
type missionEvidence struct {
	b             *Board
	conversations map[string][]missionEvent
	speakers      []missionDiscussion
	stars         map[string]bool
	loc           *time.Location
}

func (b *Board) missionEvidence(now time.Time) *missionEvidence {
	e := &missionEvidence{b: b, loc: now.Location(), conversations: map[string][]missionEvent{}, stars: map[string]bool{}}
	ignored := map[string]bool{}
	identities := map[string]string{}
	for _, p := range b.People {
		if p.Muted {
			ignored[p.ID] = true
		}
		if p.Star {
			e.stars[p.ID] = true
		}
		for _, s := range []string{p.Profile, p.XProfile, p.Email} {
			if s == "" {
				continue
			}
			k := relIdentity(s)
			if old := identities[k]; old != "" && old != p.ID {
				ignored[old] = true
				ignored[p.ID] = true
			}
			identities[k] = p.ID
		}
	}
	group := map[string]bool{}
	for _, ch := range b.Sources.Chats {
		if len(ch.Participants) != 2 {
			for _, v := range ch.Items {
				group[relKey(ch.Channel, ch.ID+"-"+v.ID)] = true
			}
		}
	}
	floor := now.AddDate(0, -3, 0).UnixMilli()
	for id, rows := range b.relationEvents(now) {
		if id == "" || ignored[id] {
			continue
		}
		var direct []missionEvent
		for _, v := range rows {
			if group[v.ID] || v.Approx || v.At <= 0 || v.At > now.UnixMilli() || v.At < now.AddDate(0, -8, 0).UnixMilli() {
				continue
			}
			if v.Direction == "post" && v.At >= floor {
				labels := strategyLabels(v.Text)
				if len(labels) > 0 {
					e.speakers = append(e.speakers, missionDiscussion{v.At, id, labels})
				}
			}
			if v.Direction != "in" && v.Direction != "out" {
				continue
			}
			ev := missionEvent{at: v.At, incoming: v.Direction == "in"}
			if ev.incoming && v.At >= floor {
				content := strings.TrimSpace(relationQuote.Split(v.Text, 2)[0])
				if !relNegative.MatchString(content) {
					for _, op := range relationOpportunities {
						if op.match.MatchString(content) {
							ev.opportunity = true
							break
						}
					}
				}
			}
			direct = append(direct, ev)
		}
		if len(direct) > 0 {
			sort.SliceStable(direct, func(i, j int) bool { return direct[i].at < direct[j].at })
			e.conversations[id] = direct
		}
	}
	return e
}

// Use half-open periods in the Mac's timezone and count each person once
// across sources. A later reply is an observation, not causal attribution.
func (e *missionEvidence) measure(start, end time.Time) missionMetrics {
	lo, hi := start.UnixMilli(), end.UnixMilli()
	var v missionMetrics
	for id, rows := range e.conversations {
		var previous, first, lastOut int64
		inbound, outbound, returned, opportunity := false, false, false, false
		days := map[string]bool{}
		for _, ev := range rows {
			if ev.at < lo {
				previous = ev.at
				continue
			}
			if ev.at >= hi {
				break
			}
			if first == 0 {
				first = ev.at
			}
			if ev.incoming {
				inbound = true
				v.Inbound++
				days[day(time.UnixMilli(ev.at).In(e.loc))] = true
				opportunity = opportunity || ev.opportunity
				if lastOut > 0 && ev.at > lastOut && ev.at-lastOut <= (7*24*time.Hour).Milliseconds() {
					returned = true
				}
			} else {
				v.Outbound++
				outbound = true
				lastOut = ev.at
			}
		}
		if first == 0 {
			continue
		}
		v.Active++
		if e.stars[id] {
			v.TierOne++
		}
		if inbound {
			v.Respondents++
			if len(days) > 1 {
				v.Repeat++
			}
			if previous == 0 {
				v.NewPeople++
			}
		}
		if opportunity {
			v.Business++
		}
		if returned {
			v.Replies++
		}
		if inbound && outbound {
			v.Reciprocal++
			if previous > 0 && first-previous >= (30*24*time.Hour).Milliseconds() {
				v.Reactivated++
			}
		}
	}
	subjects := map[string]string{}
	for _, p := range e.speakers {
		if p.when < lo || p.when >= hi {
			continue
		}
		for _, label := range p.topics {
			id, ok := subjects[label]
			if !ok {
				subjects[label] = p.person
			} else if id != "" && id != p.person {
				subjects[label] = ""
				v.Topics++
			}
		}
	}
	// Account-default visibility is not evidence of public reach. Count
	// confirmed Threads deliveries separately from public engagement.
	for _, d := range e.b.Impact.Cards {
		if d.Network == "threads" && d.Kind == "post" && d.Status == "confirmed" && d.Approved >= lo && d.Approved < hi {
			v.ThreadsPublished++
		}
	}
	days := map[string]bool{}
	for _, p := range e.b.Strategy.Posts {
		if !p.Public || p.Published < lo || p.Published >= hi {
			continue
		}
		v.Posts++
		days[day(time.UnixMilli(p.Published).In(e.loc))] = true
		if p.Network == "x" {
			m := e.b.Impact.X[p.ID]
			if m.Sampled > 0 && m.Views != nil && *m.Views > 0 && m.Likes != nil {
				v.XViews += *m.Views
				v.XResponses += *m.Likes
				v.XMeasured++
			}
		} else {
			m := e.b.Impact.Posts[p.ID]
			if m.Sampled > 0 && m.Impressions > 0 {
				v.LinkedInImpressions += m.Impressions
				v.LIResponses += m.Reactions
				v.LinkedInMeasured++
			}
		}
	}
	v.WritingDays = len(days)
	return v
}

func missionLesson(v missionMetrics) string {
	switch {
	case v.Active == 0 && v.Posts == 0:
		return "No dated evidence here yet."
	case v.Respondents > 0 && v.Reciprocal*2 < v.Respondents:
		return "Many incoming conversations were one-way. Who is still waiting for a reply?"
	case v.Posts > 0 && v.LinkedInMeasured+v.XMeasured == 0:
		return "Public writing is visible but reach is still unmeasured. Allow time for a 24–48 hour reading."
	case v.Reactivated > 0:
		return fmt.Sprintf("Two-way contact resumed with %d after a quiet spell.", v.Reactivated)
	case v.Posts > 0 && v.Repeat == 0:
		return "Explore a follow-up question. No one was observed responding on two different days."
	case v.Business > 0:
		return "Review requests and opportunities with a concrete offer of help."
	default:
		return "Develop the most useful conversation into a follow-up."
	}
}

type missionInitiative struct {
	missionGoalSpec
	missionTrack
	Stage, Action, Reason, Card, Route           string
	Current, Expected, Weekly, WeekTarget, Score int
}
type missionState struct {
	Objectives                                 objectiveView
	Enabled, Ready                             bool
	Rev                                        int
	VoiceNames, CategoryNames, Categories      []string
	Preferences                                missionParams
	Last                                       int64
	WeekStart, MonthStart, NextWeek, NextMonth string
	Week, Month, PreviousWeek, PreviousMonth   missionMetrics
	Lesson                                     string
	Initiatives                                []missionInitiative
	Reviews                                    []missionReview
	Changes                                    []missionChange
	Portfolio                                  []missionPortfolio
	Labs                                       []missionTest
}
type missionTest struct {
	Network              string
	Auto, Paused, Manual bool
	Comparison           strategyTestView
}

func missionArea(c Card) string {
	switch {
	case c.Campaign != nil:
		return c.Campaign.Objective
	case c.Kind == "invitation":
		return "expansion"
	case c.Kind == "email" || c.Idea != nil:
		return "business"
	case c.Kind == "message" || c.Memory != nil:
		return "relationships"
	case c.Kind == "reply" || c.Kind == "comment" || c.Amplify != nil:
		return "influence"
	case c.Kind == "post" && (c.Source == "Industry news" || c.URL != "" && c.FormatID == ""):
		return "intelligence"
	case c.Kind == "post":
		return "brand"
	}
	return ""
}
func (b *Board) missionReady() bool {
	if b.Mission.Demo || b.canPlanForOwner() || b.Mission.Focus != "" {
		return true
	}
	for _, t := range b.Mission.Tracks {
		if t.Direction != "" {
			return true
		}
	}
	return false
}
func (b *Board) missionPriority(c Card, now time.Time) int {
	key := missionArea(c)
	m := &b.Mission
	if key == "" || !m.active(key) || !b.missionReady() {
		return 0
	}
	priority := m.Tracks[key].Priority*3 + m.Pace[key] + m.adaptiveWeight(key)
	if key == m.Primary {
		priority += 6
	}
	if key == m.lead() && m.Planned == day(now) {
		priority += 2
	}
	return min(8, max(-8, priority))
}

func (m *MissionLog) rank(id string) int {
	score := m.Tracks[id].Priority*2 + m.Pace[id] + m.adaptiveWeight(id)
	if m.Primary == id {
		score += 24
	}
	return score
}

func (m *MissionLog) lead() string {
	key := ""
	best := -100
	for _, g := range missionGoals {
		if m.active(g.ID) && m.rank(g.ID) > best {
			best = m.rank(g.ID)
			key = g.ID
		}
	}
	return key
}

func (a *Engine) missionView() any {
	b, now := a.st.board(), a.now()
	m := &b.Mission
	w, mo := missionStarts(now)
	nw, nm := w.AddDate(0, 0, 7), mo.AddDate(0, 1, 0)
	e := b.missionEvidence(now)
	end := now.Add(time.Millisecond)
	v := missionState{Enabled: m.enabled(), Ready: b.missionReady(), Rev: m.Rev, Last: m.Last, Preferences: m.options(), VoiceNames: missionVoiceNames, CategoryNames: missionBucketNames, Categories: missionBuckets, Reviews: m.Reviews, Changes: m.Changes, WeekStart: day(w), MonthStart: day(mo), NextWeek: day(nw), NextMonth: day(nm), Week: e.measure(w, end), Month: e.measure(mo, end), PreviousWeek: e.measure(w.AddDate(0, 0, -7), w), PreviousMonth: e.measure(mo.AddDate(0, -1, 0), mo)}
	v.Reviews = append([]missionReview(nil), m.Reviews...)
	for i := range v.Reviews {
		v.Reviews[i].Note = editor.InsightText(v.Reviews[i].Note)
	}
	v.Lesson = missionLesson(v.Week)
	v.Objectives = b.objectives(now, e)
	total := float64(nm.AddDate(0, 0, -1).Day())
	for _, g := range missionGoals {
		t := m.track(g)
		item := missionInitiative{missionGoalSpec: g, missionTrack: t, Current: v.Month.value(g.ID), Weekly: v.Week.value(g.ID), Action: g.Call, Route: g.Destination}
		item.Expected = int(math.Ceil(float64(t.Target*now.Day()) / total))
		item.WeekTarget = int(math.Ceil(float64(t.Target*7) / total))
		item.Score = max(10, min(95, 62+m.rank(g.ID)*4))
		item.Stage, item.Reason = "Explore", g.Question
		if item.Current > 0 {
			item.Stage = "Build"
			item.Reason = fmt.Sprintf("%d still needed to reach this month’s target. %s", max(0, t.Target-item.Current), g.Question)
		}
		if !v.Ready {
			item.Stage = "Set direction"
		}
		if item.Current >= t.Target {
			item.Stage = "Review"
			item.Score -= 20
			item.Action = "Review results"
			item.Route = "results"
			item.Reason = "Target met. What would you repeat next month?"
		}
		if item.Stage != "Review" {
			for _, c := range b.Cards {
				if c.Status == "review" && c.Day == day(now) && missionArea(c) == g.ID {
					item.Card = c.ID
					item.Action = "Review card"
					item.Route = "card"
					item.Reason = c.Title
					item.Stage = "Review draft"
					break
				}
			}
		}
		if !m.active(g.ID) {
			item.Stage = "Paused"
			if t.State == "stopped" {
				item.Stage = "Stopped"
			}
		}
		v.Initiatives = append(v.Initiatives, item)
	}
	sort.SliceStable(v.Initiatives, func(i, j int) bool {
		a, b := v.Initiatives[i], v.Initiatives[j]
		if a.State != b.State {
			return a.State < b.State
		}
		return a.Score > b.Score
	})
	for _, network := range []string{"", "x"} {
		p := b.missionPortfolio(network, now)
		p.Followups = b.missionFollowups(network, now)
		v.Portfolio = append(v.Portfolio, p)
		test := b.Strategy.Tests[network]
		lab := missionTest{Network: network, Paused: m.Labs[network].Paused}
		if test.Kind != "" {
			lab.Auto = m.ownsTest(network, test)
			lab.Manual = !lab.Auto
			lab.Comparison = b.strategyComparison(network, test.Kind, now)
		}
		v.Labs = append(v.Labs, lab)
	}
	return v
}

func (a *Engine) missionOffers(view any) []offer {
	v, ok := view.(missionState)
	if !ok || !v.Enabled || !v.Ready {
		return nil
	}
	var rows []offer
	for _, g := range v.Initiatives {
		if g.State != "active" || g.Card != "" || g.Stage == "Review" {
			continue
		}
		rows = append(rows, offer{ID: g.ID, Title: g.Name + " · " + g.Action, Label: "Open initiative", Score: g.Score, At: v.Last, Why: fmt.Sprintf("%d of %d %s this month. %s", g.Current, g.missionTrack.Target, g.Unit, g.Question)})
		if len(rows) >= 2 {
			break
		}
	}
	return rows
}
