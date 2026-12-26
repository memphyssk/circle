package app

import "time"

// Pick a time for a newly generated daily card. This happens before review.
// A user-selected time and an approved time are never adjusted by this code.
func (b *Board) suggestedTime(now time.Time, cfg Config) int64 {
	return b.suggestedNetworkTime(now, cfg, "", cfg.Posts)
}
func (b *Board) suggestedNetworkTime(now time.Time, cfg Config, network string, posts int) int64 {
	var report impactSummary
	if network == "" {
		report = b.impactReport(now, cfg.Account)
	}
	times := []int{570, 750, 990, 1170, 1305}
	learned := len(report.Timing) > 1 && report.Timing[0].Median-report.Timing[1].Median >= 1
	if learned {
		// Prefer the middle of a successful daytime window if it is still ahead.
		start := report.Timing[0].StartHour
		if start != 0 {
			times = append([]int{60 * (start + 3)}, times...)
		}
	}
	if minute := b.strategyMinute(network, now); minute > 0 {
		times = append([]int{minute}, times...)
		learned = true
	}
	if posts <= 1 && !learned {
		return 0
	}
	earliest := now.Add(15 * time.Minute)
	planned := 0
	for _, c := range b.Cards {
		if c.Network != network || c.Kind != "post" || c.Day != day(now) {
			continue
		}
		planned++
		if c.Status == "denied" || c.Status == "closed" {
			continue
		}
		at := now
		if c.At != 0 {
			at = time.UnixMilli(c.At)
		} else if c.Approved != 0 {
			at = time.UnixMilli(c.Approved)
		}
		if next := at.Add(90 * time.Minute); next.After(earliest) {
			earliest = next
		}
	}
	for _, m := range times {
		// Avoid selecting a late preferred window if it crowds out later daily cards.
		if m+90*max(0, posts-planned-1) >= 24*60 {
			continue
		}
		t := time.Date(now.Year(), now.Month(), now.Day(), m/60, m%60, 0, 0, now.Location())
		if !t.Before(earliest) {
			return t.UnixMilli()
		}
	}
	if day(earliest) == day(now) && earliest.Hour() < 23 {
		return earliest.Truncate(time.Minute).Add(time.Minute).UnixMilli()
	}
	// Late-day drafts remain available for explicit immediate approval.
	return 0
}

// At most one catch-up pass after a scheduled check was missed because Chrome
// was unavailable. No replay of an approved provider action is involved.
func (a *Engine) catchupDue(now time.Time) bool {
	li, x := a.missedChecks(now)
	return li || x
}
func (a *Engine) missedChecks(now time.Time) (bool, bool) {
	last := a.st.Real.Last
	due := func(waiting, done int64) bool {
		return waiting > 0 && day(time.UnixMilli(waiting).In(now.Location())) == day(now) && done < waiting
	}
	return due(last["waitingLinkedIn"], last["catchup"]), due(last["x.waiting"], last["x.catchup"])
}

func (b *Board) staleSources(now time.Time) {
	// Source freshness, mention validity and target identity are observations
	// for the delivery agent. Keep the saved card and let the agent compare the
	// current page with the original brief during its independent checks.
	_ = now
}
