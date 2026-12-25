package app

import (
	"fmt"
	"strings"
	"time"
)

// Queue snapshots are taken under the same lock as the Mac review queue.
// Nothing returned here can authorize a delivery. Every action is revalidated.
type tgQueue struct {
	cards                     []Card
	mac                       int
	quiet, briefed, preparing bool
	now                       time.Time
	start                     string
	budget                    int
}
type tgDecisions struct {
	day                        string
	approved, denied, handoffs int
}

func (s *telegramSession) queue() tgQueue {
	a := s.a
	a.mu.Lock()
	defer a.mu.Unlock()
	var q tgQueue
	if !s.activeLocked() {
		q.quiet = true
		return q
	}
	b := &a.st.Real
	q.now = a.now()
	today := day(q.now)
	q.start, q.budget = b.reviewTime(), b.reviewMinutes()
	q.quiet, q.briefed, q.preparing = a.st.Telegram.Quiet, a.st.Telegram.BriefDay == today, a.busy["daily"]
	for _, c := range b.reviewOrder(q.now) {
		if c.Day != today || c.Status != "review" {
			continue
		}
		if c.Kind == "discussion" && b.discussionFor(c, q.now) == nil {
			continue
		}
		if tgReviewable(c, today) {
			q.cards = append(q.cards, c)
		} else {
			q.mac++
		}
	}
	return q
}

func (q tgQueue) summary() string {
	if len(q.cards)+q.mac == 0 {
		return "Your queue is clear."
	}
	var lines []string
	if n := len(q.cards); n > 0 {
		estimate := fmt.Sprintf("about %d min", (n+3)/4)
		if n < 4 {
			estimate = fmt.Sprintf("about %d sec", n*15)
		}
		lines = append(lines, fmt.Sprintf("Today · %d ready for review · %s", n, estimate))
		var posts, replies, mail, discussions, other int
		for _, c := range q.cards {
			switch c.Kind {
			case "post":
				posts++
			case "reply", "comment":
				replies++
			case "email":
				mail++
			case "discussion":
				discussions++
			default:
				other++
			}
		}
		var counts []string
		for _, category := range []struct {
			name string
			n    int
		}{{"Posts", posts}, {"Replies", replies}, {"Emails", mail}, {"Discussions", discussions}, {"Other", other}} {
			if category.n > 0 {
				counts = append(counts, fmt.Sprintf("%s %d", category.name, category.n))
			}
		}
		lines = append(lines, strings.Join(counts, " · "))
		if n > q.budget*4 {
			lines = append(lines, fmt.Sprintf("First %d fit your %d min budget.", q.budget*4, q.budget))
		}
	} else {
		lines = append(lines, "Today")
	}
	if q.mac > 0 {
		lines = append(lines, fmt.Sprintf("%d to review on your Mac", q.mac))
	}
	return strings.Join(lines, "\n")
}

func (s *telegramSession) markBriefed(today string) error {
	a := s.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if !s.activeLocked() || day(a.now()) != today || a.st.Telegram.Quiet {
		return ErrStale
	}
	if a.st.Telegram.BriefDay == today {
		return nil
	}
	return a.mutate(func(v *State, _ *Board) error { v.Telegram.BriefDay = today; return nil })
}

func (s *telegramSession) digest(requested bool) error {
	if s.waiting != nil {
		return s.revisionResult(requested)
	}
	now := s.a.now()
	if !requested && now.Before(s.nextDigest) {
		return nil
	}
	if s.prompt != nil && !now.Before(s.prompt.until) {
		s.prompt = nil
	}
	q := s.queue()
	if !requested && (q.quiet || q.preparing || s.prompt != nil || now.Format("15:04") < q.start) {
		return nil
	}
	seen := map[string]int{}
	changed := false
	for _, c := range q.cards {
		seen[c.ID] = c.Rev
		if rev, found := s.announced[c.ID]; !found || rev != c.Rev {
			changed = true
		}
	}
	daily := !requested && !q.briefed
	// After restarting the Mac, old buttons have expired. Suppress a second
	// push of the day's briefing, while /next still generates fresh previews.
	if !requested && (daily && len(q.cards)+q.mac == 0 || !daily && (s.announced == nil || !changed)) {
		s.announced = seen
		return nil
	}
	var keys Object
	if len(q.cards) > 0 && !daily {
		keys = tgKeys([]Object{tgButton("Review next", "next")})
	}
	if _, err := s.send(s.owner, q.summary(), keys, nil); err != nil {
		return err
	}
	s.announced = seen
	s.nextDigest = now.Add(90 * time.Second)
	if daily {
		if err := s.markBriefed(day(q.now)); err != nil {
			return err
		}
		if len(q.cards) > 0 {
			s.position = ""
			return s.previewCard(s.queue(), "", "")
		}
	}
	return nil
}

func (s *telegramSession) afterDecision(method string) error {
	q := s.queue()
	today := day(q.now)
	d := &s.decisions
	if d.day != today {
		*d = tgDecisions{day: today}
	}
	note := "Denied."
	if method == "approve" {
		d.approved++
		note = "Approved."
	} else if method == "handoff" {
		d.handoffs++
		note = ""
	} else {
		d.denied++
	}
	s.nextDigest = q.now.Add(90 * time.Second)
	if len(q.cards) > 0 {
		return s.previewCard(q, "", note)
	}
	summary := fmt.Sprintf("Review complete · %d approved · %d denied", d.approved+d.handoffs, d.denied)
	if d.handoffs > 0 {
		summary += fmt.Sprintf("\nManual replies ready to post · %d", d.handoffs)
	}
	if q.mac > 0 {
		summary += fmt.Sprintf("\n%d to review on your Mac.", q.mac)
	}
	a := s.a
	a.mu.Lock()
	issues := 0
	for _, c := range a.st.Real.Cards {
		if c.Day == today && c.needsDeliveryCheck() {
			issues++
		}
	}
	a.mu.Unlock()
	if issues > 0 {
		summary += fmt.Sprintf("\n%d delivery issues need attention in Activity.", issues)
	}
	if d.approved > 0 {
		summary += "\nCheck Activity for delivery results."
	}
	*d = tgDecisions{}
	s.position = ""
	return s.say(summary)
}

// A revision runs on the same asynchronous job as a Mac adjustment. Wait for
// completion and redisplay the new version without any automatic approval.
func (s *telegramSession) revisionResult(requested bool) error {
	ref := s.waiting
	if ref == nil {
		return nil
	}
	a := s.a
	a.mu.Lock()
	busy := a.busy["revise"] || a.revising == ref.id
	current := a.st.Real.card(ref.id)
	onMac := current != nil && current.Status == "review" && current.Day == day(a.now()) && !tgReviewable(*current, current.Day)
	a.mu.Unlock()
	if busy {
		if requested {
			return s.say("I’m still revising this draft. It will return for review.")
		}
		return nil
	}
	q := s.queue()
	for _, c := range q.cards {
		if c.ID != ref.id {
			continue
		}
		note := "Revised draft · Please review again."
		if c.Rev == ref.rev {
			note = "I couldn’t make that change. The original is still here. Tap Adjust to try again."
		}
		if err := s.previewCard(q, ref.id, note); err != nil {
			return err
		}
		s.waiting = nil
		return nil
	}
	s.waiting = nil
	if onMac {
		return s.say("The updated package needs review on your Mac. Use /next to continue here.")
	}
	return s.stale()
}
