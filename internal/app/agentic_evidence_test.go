package app

import (
	"testing"
	"time"
)

func TestUnlinkedXObservationsRemainAgentEvidenceAndDeduplicate(t *testing.T) {
	now := time.UnixMilli(1700000000000)
	items := []Observation{
		{ID: "x:observation:first", Author: "Ada", Profile: "https://x.com/ada", Text: "First visible row"},
		{ID: "x:observation:second", Author: "Ben", Profile: "https://x.com/ben", Text: "Second visible row"},
	}
	var b Board
	fresh, rejected := b.importX(items, "feed", "https://x.com/home", "https://x.com/owner", now)
	if fresh != 2 || rejected != 0 {
		t.Fatalf("initial evidence import fresh=%d rejected=%d", fresh, rejected)
	}
	if len(b.Items) != 2 || b.Items[0].URL != "" || b.Items[1].URL != "" {
		t.Fatalf("unlinked evidence became a delivery target: %+v", b.Items)
	}
	fresh, rejected = b.importX(items, "feed", "https://x.com/home", "https://x.com/owner", now.Add(time.Minute))
	if fresh != 0 || rejected != 0 || len(b.Items) != 2 {
		t.Fatalf("re-read duplicated unlinked evidence fresh=%d rejected=%d items=%d", fresh, rejected, len(b.Items))
	}
}
