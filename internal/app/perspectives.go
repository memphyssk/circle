package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

// Use the same evidence and permissions as the destination editor. Never
// derive another author's quotation or an attestation from a model response.
func (b *Board) perspectiveBrief(p Params, cfg Config, now time.Time) (editor.PerspectiveBrief, error) {
	var req editor.PerspectiveBrief
	threads := p.Network == "threads" && cfg.Threads.connected() && (p.Kind == "adjust" || p.Kind == "headline" || p.Kind == "angle")
	if p.Network != "" && p.Network != "x" && !threads {
		return req, ErrStale
	}
	req.Subject, req.Evidence, req.Avoid = clip(p.Title, 420), clip(p.Summary, 3000), clip(p.Feedback, 1250)
	req.Limit = 260
	req.Fragment = p.Kind == "headline" || p.Kind == "audience" || p.Kind == "backlog" || ((p.Kind == "interview" || p.Kind == "revisit") && p.ID == "avoid")
	switch p.Kind {
	case "interview", "revisit":
		if !b.ownerReady() || p.Rev != b.Interview.Rev {
			return req, ErrStale
		}
		req.Purpose = "Answer this interview question directly, in my first person, as a specific choice about how I want to write, connect or work. For a factual question with no evidence, propose what I would test next."
		req.Subject, req.Evidence = "", ""
		if p.Kind == "revisit" {
			ans, ok := b.Interview.Answers[p.ID]
			if !ok {
				return req, ErrStale
			}
			req.Subject, req.Evidence = ans.Question, ans.Text
		} else {
			for _, q := range b.ownerQuestions(b.ownerPosts(), now) {
				if q.ID == p.ID {
					req.Subject, req.Evidence = q.Text, q.Example+"\n"+q.Reason
					break
				}
			}
		}
		if req.Subject == "" {
			return req, ErrStale
		}
		req.Evidence += "\n" + b.Interview.Headline
	case "amplify":
		owner := ampOwner(cfg, true, p.Network)
		if owner == "" || p.Amplify.Mode == "recommendation" {
			return req, ErrStale
		}
		plan, err := b.amplifyPlan(p.Amplify, p.Network, owner, now)
		if err != nil {
			return req, err
		}
		if perm := plan.binding.Permission; perm != "" && b.Amplify.Decisions[perm].Status != "granted" {
			return req, ErrStale
		}
		for _, ref := range plan.refs {
			if sameProfile(cfg.Account, ref.Profile) || sameProfile(cfg.XAccount, ref.Profile) || ref.Cooldown > 0 {
				return req, ErrStale
			}
			for _, m := range []string{"quote", "comment", "recommendation"} {
				if b.Amplify.Decisions[ampPermission(ref.ID, m, owner)].Status == "declined" {
					return req, ErrStale
				}
			}
		}
		req.Purpose = "Give my actual perspective to follow the selected public work. Engage with the specific point in the evidence. Credits, quotations and links are attached separately. Omit names and introductions."
		req.Subject, req.Evidence = amplifyModes[p.Amplify.Mode], plan.context()
		if quoted := strings.TrimSpace(p.Amplify.Quote); quoted != "" && strings.Contains(authorWords(plan.refs[0].Text), quoted) {
			req.Evidence += "\nSelected passage: " + clip(quoted, 300)
		}
		if p.Network == "x" {
			req.Limit = 110
		}
	case "reply":
		req.Subject, req.Evidence = "Reply to this comment on my post", ""
		for _, o := range b.Items {
			if o.Kind == "comment" && o.ID == p.ID && !b.isMuted(o.Profile, "") {
				req.Evidence = clip(o.Text, 900)
				break
			}
		}
		if req.Evidence == "" {
			return req, ErrStale
		}
		req.Purpose = "Write a concise public response to the actual comment. Add one fresh idea or a focused question."
	case "outreach":
		i := b.contactIndex(p.ID)
		if i < 0 || b.People[i].Muted {
			return req, ErrStale
		}
		person := b.People[i]
		req.Subject, req.Evidence = "Start a conversation", ""
		for _, src := range b.ideaSources(now) {
			if src.author != "" && (src.author == person.Profile || src.author == person.XProfile) {
				req.Evidence = src.Text
				break
			}
		}
		req.Purpose = "Write a warm, brief invitation to compare notes about one specific question. No introduction or references to a shared history."
		req.Limit = 180
	case "adjust":
		c := b.card(p.ID)
		if c == nil || c.Rev != p.Rev || c.Network != p.Network || c.Status != "review" || c.directEditOnly() || c.Day != day(now) {
			return req, ErrStale
		}
		req.Subject, req.Evidence = c.Kind, c.Body
		req.Purpose = "Give my writer one concrete instruction to revise this draft. Propose a stronger angle or question specific to its content."
	case "opinion":
		req.Purpose = "Write a specific, debatable opinion I could hold on one issue being discussed, in my own words."
	case "headline":
		req.Purpose = "Give my post a short, specific headline about a concrete, timely development. Pick a narrow subject from the evidence."
		req.Limit = 110
	case "angle":
		req.Purpose = "Write my specific point of view for a post on the selected topic, ready to use as an angle. Relate it to the supplied evidence."
	case "rewrite":
		req.Purpose = "Tell my writer one specific change that would improve the draft, with a precise creative angle."
	case "audience":
		req.Purpose = "Name one specific group I can invite to weigh in on the topic and what they would add."
		req.Limit = 145
	case "goal":
		req.Purpose = "Write my direction to my agent. Set one useful priority that could deepen conversations across my network with a concrete next step."
		req.Limit = 205
	case "style":
		req.Purpose = "Express one concrete writing preference for my future posts. Draw on recurring traits in the supplied samples and suggest one way to make that style more distinctive."
	case "backlog":
		req.Purpose = "Give my personal agent a short title for an unexpected new way to strengthen connections. Describe one useful improvement in a few words."
		req.Limit = 95
	case "benefit":
		req.Purpose = "Explain why this idea would help me develop stronger connections. Give a concrete outcome I could look for."
	case "focus":
		req.Purpose = "Set a distinctive editorial direction for my next few posts, tied to a specific issue I could revisit. Write in my voice."
		req.Limit = 205
	case "conversation":
		if p.OtherID != "" {
			i := b.contactIndex(p.OtherID)
			if i < 0 || b.People[i].Muted {
				return req, ErrStale
			}
			person := b.People[i]
			for _, src := range b.ideaSources(now) {
				if src.author != "" && (src.author == person.Profile || src.author == person.XProfile) {
					req.Evidence += "\nTheir recent public writing: " + src.Text
					break
				}
			}
		}
		req.Purpose = "Write my goal for connecting one person with a specific idea, with a question that invites disagreement or an example. This is a direction for the writer."
	case "question":
		req.Purpose = "Write a thoughtful exploratory question I could ask someone in a private message, without asserting a relationship or disclosing private details."
	case "followup":
		req.Purpose = "Write a brief message to continue a conversation about this event topic. Ask a distinctive question. Never assume attendance or imply a promise."
	default:
		return req, ErrStale
	}
	if strings.TrimSpace(req.Subject+req.Evidence) == "" {
		// Start with an actual thread from this network, never a category label.
		if rows := b.radar(now); len(rows) > 0 {
			req.Subject = rows[0].Topic
			for _, ev := range rows[0].Evidence {
				req.Evidence += "\n" + ev.Text
			}
		} else if sources := b.ideaSources(now); len(sources) > 0 {
			req.Subject, req.Evidence = sources[0].Title, sources[0].Text
		}
	}
	voice := b
	if p.Network == "x" {
		voice = &Board{Samples: b.XSamples, Voice: b.XVoice}
	}
	req.Style = b.editorialStyle(voice, p.Network, req.Subject+" "+req.Evidence, cfg.Style, now)
	if !b.missionReady() {
		req.Style += "\n" + b.ownerContext(true)
	}
	for _, sample := range b.verifiedPosts(p.Network, cfg.ownerID(p.Network).profile, 24) {
		req.Samples = append(req.Samples, sample.Text)
	}
	if len(req.Samples) == 0 {
		req.Samples = strings.Split(voice.Samples, "\n\n")
	}
	if req.Subject == "" && req.Evidence == "" {
		req.Evidence = b.profileRun(p.Network).Reading.Topics
	}
	return req, nil
}

type perspectiveWriter interface {
	Perspectives(context.Context, editor.PerspectiveBrief) (editor.Perspectives, error)
}

// Hold no engine lock while the writer is running. Suggestions are transient,
// never included in the saved state or counted against daily approval cards.
func (a *Engine) perspectives(p Params, writer perspectiveWriter) (editor.Perspectives, error) {
	var empty editor.Perspectives
	s, cfg := &a.st, a.st.Settings
	if !s.Live || s.Paused || !cfg.hasWriter() || p.phone != nil {
		return empty, errors.New("Resume Circle and connect a writer for suggestions.")
	}
	req, err := s.board().perspectiveBrief(p, cfg, a.now())
	if err != nil {
		return empty, err
	}
	token := writerIdentity(cfg)
	profile := cfg.ownerID(p.Network)
	rev := s.board().Interview.Rev
	a.mu.Unlock()
	var pair editor.Perspectives
	func() {
		defer a.mu.Lock()
		ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
		defer cancel()
		pair, err = writer.Perspectives(ctx, req)
	}()
	if err != nil {
		return empty, err
	}
	if !s.Live || s.Paused || writerIdentity(s.Settings) != token || s.Settings.ownerID(p.Network) != profile || s.board().Interview.Rev != rev {
		return empty, ErrStale
	}
	switch p.Kind {
	case "amplify", "outreach", "reply", "adjust", "conversation":
		cur, e := s.board().perspectiveBrief(p, s.Settings, a.now())
		if e != nil || cur.Evidence != req.Evidence {
			return empty, ErrStale
		}
	}
	if p.Kind == "amplify" && (!ampSafe(pair.Counterpoint) || !ampSafe(pair.Creative)) {
		return empty, errors.New("Try another pair of angles.")
	}
	return pair, nil
}
