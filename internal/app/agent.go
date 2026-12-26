package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

type agentParams struct{ Daily, Challenges bool }
type AgentLog struct {
	Off, Quiet bool
	Last       int64
	Plans      []agentPlan
	Reviews    map[string]agentCritique
	Feedback   []string
}
type agentCritique struct {
	editor.Critique
	Rev    int
	At     int64
	Writer string
}
type agentPlan struct {
	ID, Title, Reason, Challenge, Measure, Writer, Status, Note string
	At                                                          int64
	Steps                                                       []agentStep
}
type agentStep struct {
	Key, Area, ID, Title, Instruction, State string
	Rev                                      int
}
type coordinator interface {
	Coordinate(context.Context, editor.PlanInput) (editor.PlanOutput, error)
	Challenge(context.Context, editor.CritiqueBrief) (editor.Critique, error)
}
type agentInput struct {
	brief   editor.PlanInput
	choices map[string]agentStep
	mark    string
}

func (b *Board) recordAgent(now time.Time) {
	h := &b.Agent
	for id, r := range h.Reviews {
		c := b.card(id)
		if c == nil || c.Rev != r.Rev || c.Day != day(now) || c.Status != "review" {
			delete(h.Reviews, id)
		}
	}
	var plans []agentPlan
	for _, p := range h.Plans {
		if p.At < now.AddDate(0, 0, -30).UnixMilli() || len(plans) >= 24 {
			continue
		}
		if p.Status == "active" && p.At < now.AddDate(0, 0, -7).UnixMilli() {
			p.Status = "expired"
		}
		complete := true
		for i, t := range p.Steps {
			if t.Area == "today" && t.State == "" {
				c := b.card(t.ID)
				switch {
				case c == nil:
					t.State = "expired"
				case c.Status == "confirmed" || c.Status == "simulated":
					t.State = c.Status
				case c.Status == "denied" || c.Status == "closed":
					t.State = "closed"
				case c.Rev != t.Rev:
					t.State = "changed"
				}
				p.Steps[i] = t
			}
			if t.State == "" {
				complete = false
			}
		}
		if complete && p.Status == "active" {
			p.Status = "reviewed"
		}
		plans = append(plans, p)
	}
	h.Plans = plans
}
func (b *Board) demoAgent(now time.Time) {
	// Demo mode no longer fabricates critiques or plans. The same connected
	// agent path is used in live and demo workspaces.
	_ = now
}
func (a *Engine) agentView() any {
	b := a.st.board()
	reviews := map[string]agentCritique{}
	if !b.Agent.Quiet {
		for _, c := range b.Cards {
			if c.Day != day(a.now()) || c.Kind != "post" || c.Status != "review" {
				continue
			}
			r, ok := b.Agent.Reviews[c.ID]
			if !ok || r.Rev != c.Rev {
				continue
			}
			r.Concern = editor.InsightText(r.Concern)
			r.Counterpoint = editor.InsightText(r.Counterpoint)
			r.Change = editor.InsightText(r.Change)
			reviews[c.ID] = r
		}
	}
	plans := append([]agentPlan(nil), b.Agent.Plans...)
	for i := range plans {
		p := &plans[i]
		p.Reason = editor.InsightText(p.Reason)
		p.Challenge = editor.InsightText(p.Challenge)
		p.Measure = editor.InsightText(p.Measure)
		p.Steps = append([]agentStep(nil), p.Steps...)
		for j := range p.Steps {
			p.Steps[j].Instruction = editor.InsightText(p.Steps[j].Instruction)
		}
	}
	return Object{"Plans": plans, "Reviews": reviews, "Last": b.Agent.Last, "Daily": !b.Agent.Off, "Challenges": !b.Agent.Quiet, "Busy": a.busy["agentPlan"] || a.busy["agentChallenge"]}
}
func (a *Engine) agentCommand(method string, p Params) (any, error) {
	b := a.st.board()
	if method == "agentPlan" || method == "agentChallenge" {
		if a.st.Paused || a.busy["agentPlan"] || a.busy["agentChallenge"] || a.busy["daily"] || a.busy["astra"] || a.busy["research"] {
			return nil, errors.New("Resume Circle and wait for the active task.")
		}
		if !b.canPlanForOwner() {
			return nil, errors.New("Your agent is waiting for verified profile material. Check progress in Ask Me.")
		}
		if method == "agentChallenge" {
			c := b.card(p.ID)
			if b.Agent.Quiet || c == nil || c.Kind != "post" || c.Rev != p.Rev || c.Status != "review" {
				return nil, ErrStale
			}
			if !a.st.Live || !a.st.Settings.hasWriter() {
				return nil, errors.New("Connect your writer for a deeper critique.")
			}
		}
		a.busy[method] = true
		a.changed()
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			var err error
			if method == "agentPlan" {
				err = a.planDay(ctx, false, nil)
			} else {
				err = a.critique(ctx, p.ID, p.Rev, nil)
			}
			a.mu.Lock()
			defer a.mu.Unlock()
			delete(a.busy, method)
			if err != nil {
				a.emit("notice", err.Error())
				_ = a.mutate(func(_ *State, b *Board) error { b.log(a.now(), "Planner stopped", err.Error(), ""); return nil })
			}
			a.changed()
		}()
		return true, nil
	}
	return true, a.mutate(func(_ *State, b *Board) error {
		h := &b.Agent
		if method == "agentOptions" {
			h.Off = !p.Agent.Daily
			h.Quiet = !p.Agent.Challenges
			if h.Quiet {
				h.Reviews = nil
			}
			return nil
		}
		for i := range h.Plans {
			x := &h.Plans[i]
			if x.ID != p.ID {
				continue
			}
			switch method {
			case "agentStep":
				if x.Status != "active" {
					return ErrStale
				}
				for j, k := range x.Steps {
					if k.Key == p.OtherID && k.State == "" && k.Area != "today" {
						x.Steps[j].State = "checked"
						return nil
					}
				}
				return ErrStale
			case "agentDecide":
				switch p.Kind {
				case "paused", "dismissed", "reviewed", "active":
					x.Status = p.Kind
				default:
					return ErrStale
				}
				if msg := clip(p.Feedback, 340); msg != "" {
					x.Note = msg
					h.Feedback = append([]string{msg}, h.Feedback...)
					if len(h.Feedback) > 6 {
						h.Feedback = h.Feedback[:6]
					}
				}
				return nil
			default:
				return ErrStale
			}
		}
		return ErrStale
	})
}
func (a *Engine) agentSnapshot() agentInput {
	b := a.st.board()
	now := a.now()
	h := a.view()["Hub"].(hubState)
	input := agentInput{choices: map[string]agentStep{}}
	input.brief = editor.PlanInput{Goal: b.missionGoal() + " " + h.Goal, Owner: b.ownerPlanningContext(), Feedback: strings.Join(b.Agent.Feedback, "\n")}
	input.mark = relKey(input.brief.Goal, input.brief.Owner, input.brief.Feedback, b.Interview.Profile, b.Interview.Fingerprint)
	for _, m := range h.Items {
		step := agentStep{Key: m.Key, Area: m.Area, ID: m.ID, Title: m.Title}
		why := m.Why
		if m.Area == "today" {
			c := b.card(m.ID)
			if c == nil {
				continue
			}
			step.Rev = c.Rev
			// Only a public draft may provide body text. Private evidence stays
			// in the originating workflow. Steps are internal navigation only.
			if c.Kind == "post" {
				why = clip(c.Body, 410)
			} else {
				why = "Review a pending " + c.Kind + " in Today."
				step.Title = "Review a " + c.Kind
			}
		}
		if m.Area == "memory" || m.Area == "trips" {
			why = "A private contact follow-up is due. Inspect it in its original workflow."
			step.Title = "Private reminder"
			if m.Area == "trips" {
				step.Title = "Meeting opportunity from Calendar"
			}
		}
		input.choices[m.Key] = step
		input.brief.Evidence = append(input.brief.Evidence, editor.PlanEvidence{Key: m.Key, Title: step.Title, Area: m.Area, Observation: why, Score: m.Score})
	}
	for _, r := range b.Research.Items {
		if len(input.brief.Evidence) >= 24 {
			break
		}
		if r.Kind == "person" || r.Profile != "" || r.Status != "ready" || r.At < now.AddDate(0, 0, -7).UnixMilli() {
			continue
		}
		k := relKey("research", r.Key, r.Summary)
		input.choices[k] = agentStep{Key: k, ID: r.Key, Area: "research", Title: r.Title}
		input.brief.Evidence = append(input.brief.Evidence, editor.PlanEvidence{Key: k, Area: "research", Title: r.Title, Observation: clip(r.Summary, 440), Score: 73})
	}
	return input
}
func (a *Engine) planDay(ctx context.Context, automatic bool, client coordinator) error {
	a.mu.Lock()
	b := a.st.board()
	cfg, live := a.st.Settings, a.st.Live
	now := a.now()
	if a.st.Paused || !b.canPlanForOwner() || automatic && (b.Agent.Off || !live || day(time.UnixMilli(b.Agent.Last)) == day(now)) {
		a.mu.Unlock()
		return nil
	}
	in := a.agentSnapshot()
	if client == nil && live && cfg.hasWriter() {
		client = a.writer(cfg)
	}
	a.mu.Unlock()
	var result editor.PlanOutput
	if client == nil {
		return errors.New("Connect an agent to plan the day.")
	}
	result, err := client.Coordinate(ctx, in.brief)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil || a.st.Live != live || a.st.Paused || cfg.Account != a.st.Settings.Account || cfg.XAccount != a.st.Settings.XAccount || !a.st.board().canPlanForOwner() || day(a.now()) != day(now) || a.st.Settings.AIKey != cfg.AIKey || a.st.Settings.OpenAI.Active != cfg.OpenAI.Active || a.st.Settings.OpenAI.Mode != cfg.OpenAI.Mode || automatic && a.st.board().Agent.Off {
		return ErrStale
	}
	fresh := a.agentSnapshot()
	if fresh.mark != in.mark {
		return ErrStale
	}
	return a.mutate(func(_ *State, b *Board) error {
		h := &b.Agent
		h.Last = a.now().UnixMilli()
		n := 0
		for _, x := range result.Initiatives {
			if n >= 3 || len(x.Steps) < 2 || len(x.Steps) > 4 {
				continue
			}
			plan := agentPlan{ID: id(), At: h.Last, Status: "active", Writer: "Astra", Title: x.Title, Reason: x.Reason, Challenge: x.Challenge, Measure: x.Measure}
			seen := map[string]bool{}
			for _, m := range x.Steps {
				t, ok := in.choices[m.Key]
				if !ok || seen[m.Key] || fresh.choices[m.Key] != t {
					break
				}
				seen[m.Key] = true
				t.Instruction = m.Instruction
				plan.Steps = append(plan.Steps, t)
			}
			if len(plan.Steps) != len(x.Steps) {
				continue
			}
			h.Plans = append([]agentPlan{plan}, h.Plans...)
			n++
		}
		detail := "New initiatives are ready for review."
		if n == 0 {
			detail = "No fresh combination met the evidence checks. Existing initiatives retained."
		}
		b.log(now, "Planning complete", detail, "")
		return nil
	})
}
func (a *Engine) critique(ctx context.Context, id string, rev int, client coordinator) error {
	a.mu.Lock()
	b, cfg := a.st.board(), a.st.Settings
	c := b.card(id)
	if !a.st.Live || a.st.Paused || b.Agent.Quiet || c == nil {
		a.mu.Unlock()
		return ErrStale
	}
	if client == nil {
		if !cfg.hasWriter() {
			a.mu.Unlock()
			return nil
		}
		client = a.writer(cfg)
	}
	brief := editor.CritiqueBrief{Title: c.Title, Body: c.Body, Source: c.Target, Voice: b.ownerContext(true), PastView: b.strategyStyle(c.Network, c.Title, a.now())}
	if c.Publish != nil && c.Publish.Kind == "poll" {
		brief.Body += "\n" + c.Publish.Question + "\n" + strings.Join(c.Publish.Options, ", ")
	}
	owner, started := b.Interview.Rev, day(a.now())
	a.mu.Unlock()
	report, err := client.Challenge(ctx, brief)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil || !a.st.Live || a.st.Paused || a.st.Real.Agent.Quiet || owner != a.st.Real.Interview.Rev || cfg.XAccount != a.st.Settings.XAccount || !a.st.Real.canPlanForOwner() || cfg.Account != a.st.Settings.Account || started != day(a.now()) || a.st.Settings.AIKey != cfg.AIKey || a.st.Settings.OpenAI.Active != cfg.OpenAI.Active || a.st.Settings.OpenAI.Mode != cfg.OpenAI.Mode {
		return ErrStale
	}
	return a.mutate(func(_ *State, b *Board) error {
		v := b.card(id)
		if v == nil {
			return ErrStale
		}
		if b.Agent.Reviews == nil {
			b.Agent.Reviews = map[string]agentCritique{}
		}
		b.Agent.Reviews[id] = agentCritique{Critique: report, Rev: rev, Writer: "Astra", At: a.now().UnixMilli()}
		return nil
	})
}
func (a *Engine) dailyAgent(ctx context.Context) error {
	if err := a.planDay(ctx, true, nil); err != nil {
		return err
	}
	if a.deferWeekly(ctx) {
		return nil
	}
	a.mu.Lock()
	b := a.st.board()
	var next string
	var rev int
	if !b.Agent.Off && !b.Agent.Quiet && b.canPlanForOwner() && a.st.Settings.hasWriter() && day(time.UnixMilli(b.Last["critic"])) != day(a.now()) {
		for _, c := range b.Cards {
			if c.Kind == "post" && c.Day == day(a.now()) && c.Status == "review" && !c.Manual && b.Agent.Reviews[c.ID].Rev != c.Rev {
				next, rev = c.ID, c.Rev
				break
			}
		}
		if next != "" {
			if err := a.mutate(func(_ *State, b *Board) error { b.Last["critic"] = a.now().UnixMilli(); return nil }); err != nil {
				a.mu.Unlock()
				return err
			}
		}
	}
	a.mu.Unlock()
	if next != "" {
		return a.critique(ctx, next, rev, nil)
	}
	return nil
}
