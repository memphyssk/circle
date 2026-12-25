package app

import "github.com/local/circle/internal/bridge"

// Health contains no page text, people, installation IDs, URLs or draft data.
type Health struct {
	FailedDeliveries, PartialDeliveries, AnalysisRetries                              int
	Version, Bridge, LinkedIn, X                                                      string
	Live, Paused, Auto, Writer, StorageBlocked, PairedLinkedIn, PairedX, FeedDisabled bool
	Independent, Desktop                                                              bool
	Posts, Analyzed, Review, Queued, Overdue, Unknown, Confirmed, Busy                int
	Scans                                                                             []ScanCheck
}
type ScanCheck struct {
	At                                      int64
	Network, Lane, Actual, Code, Tab        string
	Scheduled, Failed, Partial, Resumed     bool
	Seen, New, Unlinked, Batches, ElapsedMs int
}

func (a *Engine) Health() Health {
	a.mu.Lock()
	defer a.mu.Unlock()
	cfg := a.st.Settings
	h := Health{Version: bridge.TabVersion, Bridge: a.Hello.Version, Live: a.st.Live, Paused: a.st.Paused, Auto: cfg.Auto, FeedDisabled: cfg.FeedDisabled,
		Writer: cfg.hasWriter(), StorageBlocked: a.feed.blocked, LinkedIn: a.feedTabState("linkedin"), X: a.feedTabState("x"), PairedLinkedIn: a.paired(), PairedX: a.xPaired(), Posts: len(a.feed.posts)}
	now := a.now().UnixMilli()
	for _, busy := range a.busy {
		if busy {
			h.Busy++
		}
	}
	for _, p := range a.feed.posts {
		if p.Analyzed == 0 && p.Retry > 0 {
			h.AnalysisRetries++
		}
		if p.Analyzed > 0 {
			h.Analyzed++
		}
	}
	for _, c := range a.st.Real.Cards {
		switch c.Status {
		case "failed":
			h.FailedDeliveries++
		case "partial":
			h.PartialDeliveries++
		case "unknown":
			h.Unknown++
		case "confirmed":
			h.Confirmed++
		case "review":
			h.Review++
		}
		if c.queued() {
			h.Queued++
			if c.At > 0 && now-c.At > 300000 {
				h.Overdue++
			}
		}
	}
	for _, r := range a.feed.scans {
		if r.When < now-15*60000 || r.Owner != cfg.ownerID(r.Site).profile || r.Lane == "profile" {
			continue
		}
		h.Scans = append(h.Scans, ScanCheck{r.When, r.Site, r.Lane, r.Actual, r.Code, r.Tab, r.Scheduled, r.Failed, r.Partial, r.Resumed, r.Seen, r.New, r.Unlinked, r.Batches, r.ElapsedMs})
	}
	return h
}
