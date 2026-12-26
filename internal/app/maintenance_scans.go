package app

import (
	"time"

	"github.com/local/circle/internal/bridge"
)

type timelinePlan struct {
	due, deep bool
	// retry carries only bounded recovery context. The reader agent chooses
	// the live lane and how far to continue from the current page.
	retry map[string]bool
}

// The last 128 scan records are already stored with the encrypted feed.
// Use those records as the retry budget, so a restart never zeros a streak
// or turns an old failure into immediate work. These are read jobs only.
func (a *Engine) timelinePlan(site string, now time.Time) timelinePlan {
	inHours := now.Hour() >= 7 && now.Hour() < 23
	if a.feed.blocked || a.Hello.Version != bridge.TabVersion {
		return timelinePlan{}
	}
	last, deep := int64(0), int64(0)
	for _, s := range a.feed.scans {
		if s.Site != site || s.When > now.UnixMilli() {
			continue
		}
		last = max(last, s.When)
		if s.Deep && !s.Failed {
			deep = max(deep, s.When)
		}
	}
	if inHours && now.Sub(time.UnixMilli(last)) >= 30*time.Minute {
		return timelinePlan{due: true, deep: now.Sub(time.UnixMilli(deep)) >= 4*time.Hour}
	}
	return timelinePlan{}
}

func transientFeed(s feedScan) bool {
	if !s.Failed {
		return false
	}
	switch s.Code {
	case "timeout", "loading", "tab", "bridge", "busy", "reader", "script":
		return true
	}
	return false
}
