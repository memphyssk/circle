package app

import (
	"errors"
	"fmt"
	"github.com/local/circle/internal/editor"
	"sort"
	"strings"
	"time"
)

func (h *InterviewLog) questionSet(posts []ownerPost, now time.Time) []ownerQuestion {
	if len(posts) == 0 {
		return nil
	}
	var out []ownerQuestion
	top := clip(posts[0].Text, 105)
	subject := "the decision in this post"
	if len(h.Report.Subjects) > 0 {
		subject = h.Report.Subjects[0]
	}
	add := func(key, field, label, kind, question, reason string, score int, choices ...string) {
		if a, ok := h.Answers[key]; ok {
			if now.Sub(time.UnixMilli(a.At)) < 90*24*time.Hour || key != field {
				return
			}
			kind, question, reason, score = "Revisit", "What would you change about this answer today?", clip(a.Text, 200), 42
		}
		if until := h.Deferred[key]; until < 0 || until > now.UnixMilli() {
			return
		}
		q := ownerQuestion{ID: key, Field: field, Label: label, Kind: kind, Text: question, Reason: reason, Score: score, Choices: choices, PublicAllowed: publicInterviewField(field)}
		if key == field && kind != "Revisit" {
			for i, v := range h.Reading.Insights {
				if v.Field != field || v.Sample < 1 || v.Sample > len(posts) {
					continue
				}
				q.Kind, q.Text, q.Reason = "Hypothesis", v.Question, v.Hypothesis
				q.Example, q.Link = clip(posts[v.Sample-1].Text, 260), posts[v.Sample-1].URL
				q.Choices = nil
				q.Score = max(score, 96-i*2)
				break
			}
		}
		if q.Example == "" && (field == "experience" || field == "opinions" || field == "voice" || field == "challenge") {
			q.Example, q.Link = clip(posts[0].Text, 260), posts[0].URL
		}
		out = append(out, q)
	}
	headline := clip(h.Headline, 120)
	add("goals", "goals", "Strategic goal", "Choose or explain",
		"What should your network help you accomplish in the next 90 days?",
		"Your headline says “"+headline+"”. Which outcome would make the activity worthwhile?", 100,
		"Have more substantive conversations across my network", "Meet prospective customers", "Find strong collaborators", "Build a reputation for original thinking")
	add("position", "position", "Positioning", "Correction",
		"What should someone remember about you after reading your posts?",
		"Your profile leads with “"+headline+"”. Your writing may be moving in another direction.", 82)
	add("audience", "audience", "Audience", "Decision",
		"Whose response would make a post about "+subject+" worth publishing?",
		"An audience can be narrower than your job title suggests.", 93,
		"Practitioners who disagree", "Founders and operators", "Potential partners", "The wider professional community")
	add("opinions", "opinions", "Point of view", "Challenge",
		"What popular assumption about "+subject+" would you argue against in public?",
		"A counterargument can turn a familiar subject into a debate.", 91)
	add("experience", "experience", "Firsthand story", "Experience",
		"Can you describe a real decision behind this post, including what surprised you?",
		"A turning point can make a good follow-up post.", 89)
	voiceWhy := fmt.Sprintf("The median sample has %d words. %d of %d samples end in a question.", h.Report.Words, h.Report.Questions, h.Report.Samples)
	add("voice", "voice", "Writing voice", "Calibration",
		"What should the writer keep or change about the way this sounds?", voiceWhy, 95,
		"Keep the dry humor and short paragraphs", "Use fewer rhetorical questions", "Use a sharper opening and a concrete example", "End with a direct question")
	add("topics", "topics", "Editorial focus", "Priorities",
		"Which subjects should you become known for this year?",
		"Your recent writing includes “"+top+"”. Tell me what still matters.", 84)
	add("criteria", "criteria", "Business fit", "Decision",
		"What would qualify a company or person as a genuinely useful business lead?",
		"A specific role, stage or need helps filter weak matches.", 87)
	add("geography", "geography", "Geography", "Priorities",
		"Which cities, countries or regions should Circle prioritize for business introductions?",
		"This guides the ranking of potential introductions.", 74)
	add("admired", "admired", "People to learn from", "Reference",
		"Whose judgment do you admire, and which part of their approach is worth learning from?",
		"This can guide future interview questions.", 70)
	add("relationships", "relationships", "Relationship context", "Private context",
		"Which relationship deserves more attention right now, and what should Circle understand about it?",
		"Frequency alone cannot distinguish a trusted relationship from a busy inbox.", 76)
	add("avoid", "avoid", "Off-limit topics", "Boundary",
		"Which subjects should Circle avoid? List short topics separated by commas.",
		"Public answers can guide future posts.", 94)
	add("challenge", "challenge", "Challenge level", "Calibration",
		"When your post echoes the consensus, how hard should the agent push back?",
		"This sets the tone for alternative angles.", 85,
		"Ask me for the strongest counterexample", "Propose a contrarian draft for my approval", "Pressure-test the premise privately", "Keep public drafts diplomatic")
	add("direction", "direction", "Future direction", "Scenario",
		"If your most popular theme attracted the wrong audience, what would you change?",
		"A high reaction count can hide a mismatch with your goals.", 66)
	if a := h.Answers["goals"]; a.Text != "" {
		add("tradeoff", "tradeoff", "Success test", "Follow-up",
			"Which concrete result would tell you the strategy is working?", "You said “"+clip(a.Text, 160)+"”. Define how to tell whether the next month helped.", 90)
	}
	if a := h.Answers["criteria"]; a.Text != "" {
		add("exclusions", "exclusions", "Deal breakers", "Follow-up",
			"What would make an otherwise promising introduction a waste of time?", "Your business criteria include “"+clip(a.Text, 135)+"”.", 88)
	}
	if a := h.Answers["opinions"]; a.Text != "" {
		add("counterexample", "counterexample", "What would change your mind", "Challenge",
			"What evidence would make you reverse that view?", "You said “"+clip(a.Text, 160)+"”. Try arguing the other side.", 92)
	}
	if a := h.Answers["voice"]; a.Text != "" {
		add("calibration", "calibration", "Voice calibration", "Choose or explain",
			"Which opening is closer to something you would actually write?",
			"You asked for “"+clip(a.Text, 135)+"”. Compare two possible openings about "+subject+".", 83,
			"Lead with a direct question, like “What would change your mind?”", "Lead with a dry observation, like “The demo worked. Then someone used it.”")
	}
	// One specific follow-up per new first-party sample, in addition to
	// recurring quarterly reviews. Content hashes prevent repetitive nudges.
	for i, p := range posts[:min(4, len(posts))] {
		key := "post-" + digest([]byte(p.Text))[:16]
		before := len(out)
		add(key, "experience", "Story behind a post", "Post follow-up", "What happened next, and did it change your mind?", "An earlier post is a useful starting point for a follow-up or correction.", 65-i)
		if len(out) > before {
			out[len(out)-1].Example, out[len(out)-1].Link = clip(p.Text, 260), p.URL
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

func (a *Engine) ownerInterviewState() (out interviewState) {
	if a.st.Live {
		defer func() { a.profileView(&out) }()
	}
	b := a.st.board()
	h, now := b.Interview, a.now()
	ready := b.ownerReady()
	posts := b.ownerPosts()
	out = interviewState{Profile: h.Profile, Headline: h.Headline, Name: h.Name, Text: h.Text, Ready: ready,
		HasProfile: ownerProfileValid(h.Profile, h.Text), HasPosts: len(posts) > 0, Deep: h.Deep, Imported: h.Imported,
		Rev: h.Rev, Captured: h.Captured, Analyzed: h.Analyzed, DeepAt: h.DeepAt, Pace: h.Pace,
		Busy: a.busy["captureOwner"] || a.busy["analyzeOwner"] || a.busy["daily"], Writer: a.st.Live && a.st.Settings.hasWriter()}
	if !ready {
		return out
	}
	out.Report, out.Reading = h.Report, h.Reading
	out.Samples = posts[:min(12, len(posts))]
	out.Questions = b.ownerQuestions(posts, now)
	for _, v := range h.Answers {
		out.Answers = append(out.Answers, v)
	}
	sort.Slice(out.Answers, func(i, j int) bool {
		x, y := out.Answers[i], out.Answers[j]
		if x.At != y.At {
			return x.At > y.At
		}
		return x.ID < y.ID
	})
	for _, until := range h.Deferred {
		if until < 0 || until > now.UnixMilli() {
			out.Skipped++
		}
	}
	if h.LastDay == day(now) {
		out.Today = h.Today
	}
	switch out.Pace {
	case "manual":
		out.Limit = 0
	case "one":
		out.Limit = 1
	default:
		out.Pace = "three"
		out.Limit = 3
	}
	out.Count = min(len(out.Questions), max(0, out.Limit-out.Today))
	if out.Count > 0 {
		out.Next = out.Questions[0].Text
	}
	return out
}
func (a *Engine) interviewView() any {
	out := a.ownerInterviewState()
	for _, r := range []*editor.OwnerReading{&out.Reading, &out.XReading} {
		if r.Summary != "" {
			r.Summary = editor.InsightText(r.Summary)
			// A nonempty summary marks a completed reading in the UI.
			if r.Summary == "" {
				r.Summary = "Writing profile ready."
			}
		}
		r.Audience = editor.InsightText(r.Audience)
		r.Topics = editor.InsightText(r.Topics)
		r.Voice = editor.InsightText(r.Voice)
		r.Insights = append([]editor.OwnerInsight(nil), r.Insights...)
		for i := range r.Insights {
			r.Insights[i].Hypothesis = editor.InsightText(r.Insights[i].Hypothesis)
		}
	}
	for i := range out.Questions {
		if q := &out.Questions[i]; q.Kind == "Hypothesis" {
			q.Reason = editor.InsightText(q.Reason)
		}
	}
	return out
}

func (a *Engine) interviewCommand(method string, p Params) (any, error) {
	now := a.now()
	if p.Rev != a.st.board().Interview.Rev {
		return nil, ErrStale
	}
	in := p.Interview
	return true, a.mutate(func(s *State, b *Board) error {
		h := &b.Interview
		if method == "interviewImport" {
			if !s.Live || !p.Allow {
				return errors.New("confirm that this is your LinkedIn profile and original writing")
			}
			profile := strings.TrimSuffix(strings.TrimSpace(in.Profile), "/") + "/"
			profile = strings.Replace(profile, "https://linkedin.com/", "https://www.linkedin.com/", 1)
			if s.Settings.Account != "" && !sameProfile(s.Settings.Account, profile) || h.Profile != "" && !sameProfile(h.Profile, profile) {
				return errors.New("use the same LinkedIn profile as the current workspace")
			}
			text := cleanOwnerText(in.Text, 10000)
			if !ownerProfileValid(profile, text) {
				return errors.New("add your LinkedIn profile URL and a headline or summary of at least 20 characters")
			}
			if a.busy["captureOwner"] || a.busy["daily"] {
				return errors.New("wait for the current LinkedIn capture to finish")
			}
			// Clear the previous owner's samples before accepting the new ones.
			if b.sampleOwnerChanged(profile) {
				b.resetOwner()
			}
			if sample := strings.TrimSpace(in.Posts); sample != "" {
				sample = clip(strings.ReplaceAll(sample, "\r\n", "\n"), 18000)
				if !strings.Contains(b.Samples, sample) {
					b.Samples = clip(sample+"\n\n"+b.Samples, 48000)
				}
			}
			b.ingestOwner(profile, text, now)
			h.Imported = true
			b.log(now, "Profile supplied", "Profile and original writing checked.", "")
			return nil
		}
		if method == "interviewClear" {
			if !p.Allow {
				return errors.New("confirm clearing your interview")
			}
			b.clearInterview()
			return nil
		}
		if !b.ownerReady() {
			return errors.New("review your profile and authored posts before answering")
		}
		if h.Answers == nil {
			h.Answers = map[string]ownerAnswer{}
		}
		if h.Deferred == nil {
			h.Deferred = map[string]int64{}
		}
		if h.LastDay != day(now) {
			h.LastDay, h.Today = day(now), 0
		}
		switch method {
		case "interviewDeep":
			if p.Allow && (!s.Live || !s.Settings.hasWriter()) {
				return errors.New("connect a writer to analyze your profile in more detail")
			}
			h.Deep = p.Allow
			if !h.Deep {
				h.DeepAt = 0
				h.Reading = editor.OwnerReading{}
			}
		case "interviewReject":
			// Dismiss an unsupported inference without suppressing the underlying
			// question or converting a model guess into user guidance.
			found := false
			for i, insight := range h.Reading.Insights {
				if insight.Field == p.ID && insight.Question == in.Question {
					h.Reading.Insights = append(h.Reading.Insights[:i], h.Reading.Insights[i+1:]...)
					found = true
					break
				}
			}
			if !found {
				return ErrStale
			}
		case "interviewPace":
			if in.Pace != "one" && in.Pace != "three" && in.Pace != "manual" {
				return ErrStale
			}
			h.Pace = in.Pace
		case "interviewRestore":
			h.Deferred = nil
		case "interviewDelete":
			if _, ok := h.Answers[p.ID]; !ok {
				return ErrStale
			}
			delete(h.Answers, p.ID)
			delete(h.Deferred, p.ID)
		case "interviewAnswer", "interviewEdit", "interviewLater", "interviewSkip":
			answer, known := h.Answers[p.ID]
			if method == "interviewEdit" {
				if !known {
					return ErrStale
				}
			} else {
				var current ownerQuestion
				for _, q := range b.ownerQuestions(b.ownerPosts(), now) {
					if q.ID == p.ID {
						current = q
						break
					}
				}
				if current.ID == "" || current.Text != in.Question {
					return ErrStale
				}
				h.Today++
				if method == "interviewSkip" {
					h.Deferred[p.ID] = -1
					h.Rev++
					return nil
				}
				if method == "interviewLater" {
					h.Deferred[p.ID] = now.AddDate(0, 0, 7).UnixMilli()
					h.Rev++
					return nil
				}
				answer = ownerAnswer{ID: p.ID, Question: current.Text, Field: current.Field, Label: current.Label, PublicAllowed: current.PublicAllowed}
			}
			text := strings.TrimSpace(in.Text)
			if !validInterviewValue(text) {
				return errors.New("enter an answer of up to 1,200 characters")
			}
			if in.Scope != "private" && in.Scope != "public" {
				return errors.New("choose who may use this answer")
			}
			if in.Scope == "public" && (!answer.PublicAllowed || !publicInterviewField(answer.Field) || strings.ContainsAny(text, "@<>") || linkRE.MatchString(text)) {
				return errors.New("public writing guidance must be shareable and free of links, addresses and handles")
			}
			answer.Text, answer.Scope, answer.At = text, in.Scope, now.UnixMilli()
			h.Answers[p.ID] = answer
			delete(h.Deferred, p.ID)
		default:
			return ErrStale
		}
		h.Rev++
		return nil
	})
}
