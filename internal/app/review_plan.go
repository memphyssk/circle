package app

import (
	"errors"
	"sort"
	"strings"
	"time"
)

var errReviewBudget = errors.New("Daily review time reserved.")

// ReviewPlan is a time budget for automation. A user-created draft may
// still use an unreserved slot within the workspace's regular daily limit.
type ReviewPlan struct {
	Minutes          int
	Time, Mode, Goal string
}

func (b *Board) reviewMinutes() int {
	if b.Review.Minutes < 1 || b.Review.Minutes > 5 {
		return 5
	}
	return b.Review.Minutes
}
func (b *Board) reviewTime() string {
	if t, err := time.Parse("15:04", b.Review.Time); err == nil {
		return t.Format("15:04")
	}
	return "09:00"
}
func (b *Board) reviewLimit() int { return min(generalDailyLimit, b.reviewMinutes()*4) }

func (b *Board) reviewPlan() ReviewPlan {
	p := ReviewPlan{Minutes: b.reviewMinutes(), Time: b.reviewTime(), Goal: b.Hub.Goal, Mode: "custom"}
	if p.Goal == "" {
		p.Goal = defaultGoal
	}
	if b.Agent.Off && b.Roam.Off && !b.Hub.Daily && !b.Ideas.Daily {
		p.Mode = "focused"
	}
	if !b.Agent.Off && !b.Roam.Off && b.Hub.Daily && b.Ideas.Daily {
		p.Mode = "full"
	}
	return p
}
func (b *Board) setReviewPlan(p ReviewPlan) error {
	if _, err := time.Parse("15:04", p.Time); err != nil || len(p.Time) != 5 || p.Minutes < 1 || p.Minutes > 5 {
		return errors.New("Choose a local review time and between one and five minutes.")
	}
	p.Goal = strings.TrimSpace(p.Goal)
	if len([]rune(p.Goal)) > 600 && p.Goal != b.Hub.Goal || strings.ContainsRune(p.Goal, 0) {
		return errors.New("Keep the objective within 600 characters.")
	}
	switch p.Mode {
	case "full", "focused":
		full := p.Mode == "full"
		b.Hub.Daily, b.Ideas.Daily = full, full
		b.Agent.Off, b.Roam.Off = !full, !full
	case "custom":
	default:
		return errors.New("Choose a planning mode.")
	}
	if p.Goal != b.reviewPlan().Goal {
		b.Hub.Picks = nil
		b.Hub.Goal = p.Goal
		b.Ideas.Goal = p.Goal
	}
	b.Review = ReviewPlan{Minutes: p.Minutes, Time: p.Time}
	return nil
}

// Order is identical on desktop and Telegram. Stable ties preserve creation
// order. Use the planner's existing boosts and measured area preference.
func (b *Board) reviewOrder(now time.Time) []Card {
	var cards []Card
	scores := map[string]int{}
	weights := b.hubLearning(now)
	starred := map[string]bool{}
	for _, p := range b.People {
		if p.Star && !p.Muted {
			for _, key := range []string{p.Profile, p.XProfile, p.Email} {
				if key != "" {
					starred[key] = true
				}
			}
		}
	}
	for _, c := range b.Cards {
		if c.Status != "review" || c.Day != day(now) {
			continue
		}
		cards = append(cards, c)
		base, why := b.cardPriority(c, now)
		if reason := c.displayReason(); reason != "" {
			why += " · " + clip(reason, 180)
		}
		score := base + weights[hubArea(c)]
		switch c.Kind {
		case "post":
			score += 30
		case "reply":
			score += 32
		case "email", "message":
			score += 22
		case "comment", "discussion":
			score += 18
		case "reaction":
			score += 5
		}
		if c.At > 0 && c.At <= now.Add(45*time.Minute).UnixMilli() {
			score += 18
		}
		if starred[c.Profile] || starred[c.Name] {
			score += 14
		}
		if c.Feedback != "" && c.Rev > 1 {
			score += 45
		}
		if c.FormatID != "" && c.Manual {
			score -= 25
		}
		if b.Hub.Last > now.Add(-24*time.Hour).UnixMilli() {
			for _, p := range b.Hub.Picks {
				if p.ID == relKey("today", c.ID, c.Title, why) {
					score += p.Boost
				}
			}
		}
		scores[c.ID] = score
	}
	sort.SliceStable(cards, func(i, j int) bool { return scores[cards[i].ID] > scores[cards[j].ID] })
	return cards
}

func (b *Board) reviewSummary(now time.Time) Object {
	ordered := b.reviewOrder(now)
	ids := make([]string, 0, len(ordered))
	for _, c := range ordered {
		ids = append(ids, c.ID)
	}
	return Object{"Plan": b.reviewPlan(), "Order": ids, "Limit": b.reviewLimit(), "Seconds": len(ids) * 15}
}

func (b *Board) initializeReview() {
	if b.Review.Minutes == 0 {
		b.Review = ReviewPlan{Minutes: 5, Time: "09:00"}
		if !b.Roam.Off && !b.Agent.Off && b.Hub.Last == 0 && b.Ideas.Last == 0 && b.Hub.Goal == "" && b.Ideas.Goal == "" {
			b.Hub.Daily = true
			b.Ideas.Daily = true
		}
	}
}
