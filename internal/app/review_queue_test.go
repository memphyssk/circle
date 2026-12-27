package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func TestReviewQueuePlanSettings(t *testing.T) {
	r, _ := newApprovalRig(t, true)
	b := &r.st.Real
	if p := b.reviewPlan(); p.Time != "09:00" || p.Minutes != 5 || p.Mode != "full" || p.Goal != defaultGoal || b.reviewLimit() != 20 {
		t.Fatal("unexpected initial plan", p)
	}
	b.Hub.Picks = []editor.OpportunityPick{{ID: "obsolete"}}
	p := ReviewPlan{Time: "08:15", Minutes: 2, Mode: "focused", Goal: "  Focus on engineering teams.  "}
	params := Params{Live: true, Posts: 1, Write: true, Review: &p}
	r.do(t, "options", params)
	saved := r.settled(t, 0)
	p.Goal = strings.TrimSpace(p.Goal)
	if saved.reviewPlan() != p || saved.reviewLimit() != 8 || saved.Ideas.Goal != p.Goal || saved.Hub.Goal != p.Goal || len(saved.Hub.Picks) != 0 || !saved.Agent.Off || !saved.Roam.Off || saved.Ideas.Daily || saved.Hub.Daily {
		t.Fatal("focused preferences not stored", saved.reviewPlan())
	}
	// Save a custom mix without forcing independent controls to either preset.
	b.Hub.Daily = true
	p.Mode, p.Time = "custom", "21:37"
	r.do(t, "options", params)
	if b.reviewPlan() != p || !b.Agent.Off || !b.Roam.Off || !b.Hub.Daily || b.Ideas.Daily {
		t.Fatal("lost custom mix")
	}
	for _, invalid := range []ReviewPlan{
		{Time: "25:31", Minutes: 2, Mode: "full"},
		{Time: "8:20", Minutes: 2, Mode: "full"},
		{Time: p.Time, Minutes: 0, Mode: "full"},
		{Time: p.Time, Minutes: 6, Mode: "full"},
		{Time: p.Time, Minutes: 3, Mode: "all"},
		{Time: p.Time, Minutes: 1, Mode: "full", Goal: strings.Repeat("ø", 601)},
		{Time: p.Time, Minutes: 1, Mode: "full", Goal: "bad\x00goal"},
	} {
		r.reject(t, "options", Params{Live: true, Posts: 1, Write: true, Review: &invalid})
		if got := b.reviewPlan(); got != p {
			t.Fatal("invalid plan changed settings", got)
		}
	}
	p.Mode = "full"
	for minutes := 1; minutes <= 5; minutes++ {
		p.Minutes = minutes
		r.do(t, "options", params)
		summary := r.view()["Review"].(Object)
		if b.reviewPlan() != p || summary["Plan"] != p || summary["Limit"] != 4*minutes || b.Agent.Off || b.Roam.Off || !b.Hub.Daily || !b.Ideas.Daily {
			t.Fatal(summary)
		}
	}
}

func TestReviewQueuePlanRespectsExistingChoices(t *testing.T) {
	b := Board{Agent: AgentLog{Off: true}, Roam: roamLog{Off: true}, Ideas: ideaLog{Goal: "Keep in touch."}}
	b.initializeReview()
	if p := b.reviewPlan(); p.Mode != "focused" || p.Minutes != 5 || p.Time != "09:00" || b.Ideas.Goal != "Keep in touch." {
		t.Fatal("overrode a prior routine", p)
	}
	b.Review = ReviewPlan{Minutes: 1, Time: "17:35"}
	b.initializeReview()
	if b.reviewTime() != "17:35" || b.reviewLimit() != 4 {
		t.Fatal("reset budget on restart")
	}
	b.Review = ReviewPlan{Minutes: -1, Time: "noon"}
	if b.reviewTime() != "09:00" || b.reviewLimit() != 20 {
		t.Fatal("invalid settings bypassed safe defaults")
	}
}

func TestReviewQueuePrioritiesAndElapsedTime(t *testing.T) {
	skipLegacyContract(t)
	now := time.Date(2026, 12, 17, 10, 5, 0, 0, time.FixedZone("MSK", 3*3600))
	b := Board{Review: ReviewPlan{Minutes: 3}, People: []Person{
		{Profile: li + "in/important/", Star: true},
		{Profile: li + "in/muted/", Star: true, Muted: true},
	}}
	add := func(id, kind string) *Card {
		b.Cards = append(b.Cards, Card{ID: id, Day: day(now), Kind: kind, Status: "review", Rev: 1})
		return &b.Cards[len(b.Cards)-1]
	}
	add("ack", "reaction")
	add("plain", "post")
	add("muted", "reply").Profile = li + "in/muted/"
	add("same-priority", "reply")
	add("star", "reply").Profile = li + "in/important/"
	add("soon", "post").At = now.Add(30 * time.Minute).UnixMilli()
	revised := add("revised", "email")
	revised.Rev, revised.Feedback = 2, "Make this warmer."
	add("yesterday", "reply").Day = day(now.AddDate(0, 0, -1))
	for _, status := range []string{"approved", "confirmed", "denied", "closed", "unknown", "handoff", "sending"} {
		add(status, "reply").Status = status
	}
	order := []string{"revised", "star", "soon", "muted", "same-priority", "plain", "ack"}
	summary := b.reviewSummary(now)
	if ids := summary["Order"].([]string); !slices.Equal(ids, order) || summary["Seconds"] != len(order)*15 || summary["Limit"] != 12 {
		t.Fatal("wrong review order or estimate", summary)
	}
	if b.Cards[0].ID != "ack" {
		t.Fatal("display ranking changed the stored slot order")
	}
}

func TestReviewQueueBudgetReservesDeniedSlots(t *testing.T) {
	now := time.Now()
	b := Board{Review: ReviewPlan{Minutes: 1}, preparing: true}
	for i := 0; i < 4; i++ {
		if err := b.add(Card{Kind: "reply"}, now); err != nil {
			t.Fatal(err)
		}
		b.Cards[i].Status = "denied"
	}
	if !errors.Is(b.add(Card{Kind: "reply"}, now), errReviewBudget) || len(b.reviewOrder(now)) != 0 {
		t.Fatal("automation reused denied slots")
	}
	b.preparing = false
	for i := 4; i < 20; i++ {
		if err := b.add(Card{Kind: "reply"}, now); err != nil {
			t.Fatal("manual card rejected within hard cap", i, err)
		}
	}
	if b.add(Card{Kind: "reply"}, now) == nil || len(b.Cards) != 20 || b.Cards[19].Slot != 20 {
		t.Fatal("absolute limit bypassed")
	}
	if err := b.add(Card{Kind: "reply"}, now.AddDate(0, 0, 1)); err != nil || b.Cards[20].Slot != 1 {
		t.Fatal("budget did not reset with local day", err)
	}
}

func queuedDiscussion(now time.Time, index int) roamItem {
	url := fmt.Sprintf("https://www.reddit.com/r/tooling/comments/abc%d/", index)
	return roamItem{ID: digest([]byte(url)), URL: url, Community: "r/tooling", Title: "How do you check reviews?", Checked: true, Published: now.Add(-time.Hour).UnixMilli(), Excerpt: "What tools do you use?", Query: "review automation", Reply: "Compare missed issues. What would you measure first?", Why: "A concrete question.", Gap: "Share a benchmark.", Rev: 1}
}

func queuedThreads(now time.Time) roamItem {
	x := queuedDiscussion(now, 10)
	x.URL = "https://www.threads.com/@alex/post/abc123"
	x.ID = digest([]byte(x.URL))
	x.Community = "Threads"
	x.Checked = false
	return x
}

func TestReviewQueueDiscussionEligibilityAndLimits(t *testing.T) {
	skipLegacyContract(t)
	now := time.Now()
	b := Board{}
	for i, reason := range []string{"missing body", "unchecked", "wrong id", "other community", "expired", "future", "unsafe", "too long", "overweight", "muted"} {
		x := queuedDiscussion(now, i)
		switch reason {
		case "missing body":
			x.Reply = "  "
		case "unchecked":
			x.Checked = false
		case "wrong id":
			x.ID = "wrong"
		case "other community":
			x.Community = "r/coding"
		case "expired":
			x.Published = now.Add(-49 * time.Hour).UnixMilli()
		case "future":
			x.Published = now.Add(time.Hour).UnixMilli()
		case "unsafe":
			x.URL = "https://www.threads.com.attacker.invalid/@alex/post/abc123"
			x.ID = digest([]byte(x.URL))
			x.Community = "Threads"
		case "too long":
			x.Reply = strings.Repeat("q", 901)
		case "overweight":
			x = queuedThreads(now)
			x.Reply = strings.Repeat("q", 461)
		case "muted":
			x.URL = "https://www.reddit.com/r/muted/comments/abc123/"
			x.ID = digest([]byte(x.URL))
			x.Community = "r/muted"
			b.Roam.Muted = []string{x.Community}
		}
		b.Roam.Items = append(b.Roam.Items, x)
	}
	b.queueDiscussions(now)
	if len(b.Cards) != 0 {
		t.Fatal("an unsupported reply was queued", b.Cards[0].URL)
	}
	b.Roam.Items = []roamItem{queuedDiscussion(now, 1), queuedThreads(now), queuedDiscussion(now, 1), queuedDiscussion(now, 2), queuedDiscussion(now, 3), queuedDiscussion(now, 4)}
	b.queueDiscussions(now)
	b.queueDiscussions(now)
	if len(b.Cards) != 4 || b.Cards[0].Source != "Reddit" || b.Cards[1].Source != "Threads" || b.Cards[2].URL != b.Roam.Items[3].URL {
		t.Fatal("wrong mix or duplicates", len(b.Cards))
	}
	for _, c := range b.Cards {
		if c.Kind != "discussion" || !c.Manual || c.Status != "review" || b.discussionFor(c, now) == nil || c.Account != "" || c.At != 0 || c.ApprovedHash != "" {
			t.Fatal("expected a manual card", c)
		}
	}
	b.Cards = nil
	b.Review.Minutes = 1
	for i := 0; i < 3; i++ {
		_ = b.add(Card{Kind: "message"}, now)
		b.Cards[i].Status = "denied"
	}
	b.queueDiscussions(now)
	if len(b.Cards) != 4 || b.Cards[3].URL != b.Roam.Items[0].URL {
		t.Fatal("discussions ignored other reserved slots")
	}
}

func queueSingleDiscussion(t *testing.T, threads bool) (*approvalRig, Params) {
	t.Helper()
	r, _ := newApprovalRig(t, true)
	x := queuedDiscussion(r.clock, 1)
	if threads {
		x = queuedThreads(r.clock)
	}
	r.mu.Lock()
	err := r.mutate(func(_ *State, b *Board) error {
		b.Roam.Items = []roamItem{x}
		b.queueDiscussions(r.clock)
		return nil
	})
	r.mu.Unlock()
	b := r.settled(t, 0)
	if err != nil || len(b.Cards) != 1 {
		t.Fatal(err, len(b.Cards))
	}
	return r, Params{Live: true, ID: b.Cards[0].ID, Rev: b.Cards[0].Rev}
}

func TestReviewQueueFeedbackThenHandoff(t *testing.T) {
	skipLegacyContract(t)
	for _, threads := range []bool{false, true} {
		t.Run(map[bool]string{false: "Reddit", true: "Threads"}[threads], func(t *testing.T) {
			r, p := queueSingleDiscussion(t, threads)
			original := r.st.Real.Cards[0]
			p.Feedback = "Make it shorter."
			p.Body = "This is an instruction, not the replacement."
			r.do(t, "revise", p)
			b := r.settled(t, 0)
			c := b.Cards[0]
			if len(b.Cards) != 1 || c.ID != original.ID || c.Rev != 2 || c.Slot != original.Slot || c.PreviousBody != original.Body || c.Body != "Compare missed issues." || c.Feedback != p.Feedback || c.Status != "review" || c.Body != b.Roam.Items[0].Reply || !b.Roam.Items[0].Edited || len(b.reviewOrder(r.clock)) != 1 {
				t.Fatal("direction did not come back for review", c)
			}
			r.reject(t, "approve", p)
			p.Rev = c.Rev
			r.do(t, "approve", p)
			approved := r.check(t, "handoff", 0)
			if approved.Rev != 3 || approved.Body != c.Body || approved.URL != original.URL || approved.ApprovedHash != "" || approved.Permalink != "" || approved.Approved != 0 || approved.Expires != 0 {
				t.Fatal("manual handoff became deliverable", approved)
			}
			r.reject(t, "approve", p)
			b = r.settled(t, 0)
			b.queueDiscussions(r.clock)
			if !b.Roam.Signals[c.EvidenceID].Useful || len(b.reviewOrder(r.clock)) != 0 || len(b.Cards) != 1 {
				t.Fatal("duplicate handoff or missing feedback")
			}
		})
	}
}

func TestReviewQueueDiscussionDenialAndExpiry(t *testing.T) {
	skipLegacyContract(t)
	for _, action := range []string{"deny", "dismiss", "mute", "expired", "changed", "expired handoff"} {
		t.Run(action, func(t *testing.T) {
			r, p := queueSingleDiscussion(t, false)
			x := r.st.Real.Roam.Items[0]
			switch action {
			case "deny":
				r.do(t, "deny", p)
				b := r.settled(t, 0)
				if mark, ok := b.Roam.Signals[x.ID]; !ok || mark.Useful || len(b.Roam.Items) != 0 || b.Cards[0].Status != "denied" {
					t.Fatal("missing negative signal")
				}
				b.Roam.merge(roamResult{items: []roamItem{x}}, r.clock)
				b.queueDiscussions(r.clock)
				if len(b.Roam.Items) != 0 || len(b.Cards) != 1 {
					t.Fatal("recovered a declined item")
				}
			case "dismiss":
				r.do(t, "roamDismiss", Params{Live: true, ID: x.ID, Rev: x.Rev})
			case "mute":
				r.do(t, "roamMute", Params{Live: true, Name: x.Community})
			case "expired", "changed", "expired handoff":
				if action == "expired handoff" {
					r.do(t, "approve", p)
					r.check(t, "handoff", 0)
				}
				r.mu.Lock()
				err := r.mutate(func(_ *State, b *Board) error {
					if action == "changed" {
						b.Roam.Items[0].Excerpt = "Changed evidence"
					} else {
						b.Roam.Items[0].Published = r.clock.Add(-49 * time.Hour).UnixMilli()
					}
					return nil
				})
				r.mu.Unlock()
				if err != nil {
					t.Fatal(err)
				}
			}
			r.reject(t, "approve", p)
			b := r.settled(t, 0)
			if action != "deny" && b.Cards[0].Status != "closed" || len(b.reviewOrder(r.clock)) != 0 {
				t.Fatal("stale item still available", b.Cards[0])
			}
		})
	}
}

func TestReviewQueueDecisionSurvivesMidnightAndUsefulToggle(t *testing.T) {
	for _, method := range []string{"approve", "deny"} {
		t.Run(method, func(t *testing.T) {
			r, p := queueSingleDiscussion(t, false)
			x := r.st.Real.Roam.Items[0]
			r.do(t, method, p)
			if method == "approve" {
				r.check(t, "handoff", 0)
				item := r.settled(t, 0).Roam.Items[0]
				r.do(t, "roamUseful", Params{Live: true, ID: item.ID, Rev: item.Rev})
			}
			saved := r.settled(t, 0)
			if method == "approve" && saved.Roam.Items[0].Useful {
				t.Fatal("did not undo the Useful vote")
			}
			// Simulate tomorrow's fresh search with the persisted log, after the
			// daily ledger has been cleared. The original is still inside 48 hours.
			next := r.clock.Add(24 * time.Hour)
			saved.Cards = nil
			other := queuedDiscussion(next, 2)
			saved.Roam.merge(roamResult{items: []roamItem{x, other}}, next)
			saved.queueDiscussions(next)
			if len(saved.Cards) != 1 || saved.Cards[0].URL != other.URL {
				t.Fatal("asked for another decision about yesterday's reply")
			}
			saved.Roam.clean(r.clock.Add(49 * time.Hour))
			if len(saved.Roam.ReviewedUntil) != 0 {
				t.Fatal("expired markers were retained")
			}
		})
	}
}
