package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func aggregateFixture(now time.Time, id, profile string, ago time.Duration, labels ...string) feedPost {
	site := "x"
	if !strings.HasPrefix(profile, xBase) {
		site = "linkedin"
	}
	row := feedPost{
		Site: site,
		Observation: Observation{
			Kind: "post", ID: id, URL: profile + "/status/" + id, Author: strings.TrimPrefix(profile, xBase),
			Profile: profile, Date: now.Add(-ago).Format(time.RFC3339), Seen: now.UnixMilli(),
			Public: true, Text: "Today's report on accessibility.",
		},
	}
	if len(labels) > 0 {
		row.Insight.Topics = labels
		row.Analyzed = now.UnixMilli()
	}
	return row
}

func TestFeedAnalyticsPeriods(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFeedAnalyticsPeriods")
}

func TestFeedAnalyticsDiscovery(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFeedAnalyticsDiscovery")
}

func TestFeedAnalyticsFallbackAndLimits(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFeedAnalyticsFallbackAndLimits")
}

func BenchmarkFeedAnalytics(b *testing.B) {
	now := time.Date(2026, 1, 1, 16, 0, 0, 0, time.UTC)
	board := Board{}
	rows := make([]feedPost, 10000)
	for i := range rows {
		row := aggregateFixture(now, fmt.Sprint(i), fmt.Sprintf("%sa%d", xBase, i%1500), time.Duration(i)*time.Minute)
		if i%4 == 0 {
			row.Text = fmt.Sprintf("After a 7-day pilot with %d people, we rebuilt the design system. Next week I will share our research on accessible design, renewable energy and open source funding.", i)
		} else {
			row.Analyzed = now.UnixMilli()
			row.Insight.Topics = []string{"Accessibility", "Design systems", "Open source", "Funding"}
		}
		rows[i] = row
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		board.feedAnalytics(rows, now)
	}
}
