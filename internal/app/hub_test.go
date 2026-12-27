package app

import (
	"context"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func TestHubVisibleActionsAndFeedback(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestHubVisibleActionsAndFeedback")
}
func TestHubPrivateBacklogAndFreshEvidence(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestHubPrivateBacklogAndFreshEvidence")
}
func TestHubLearningAndExpiration(t *testing.T) {
	now := time.Now()
	var b Board
	b.Hub.Areas = map[string]string{"a": "formats", "b": "memory", "c": "ideas"}
	b.Impact.Cards = map[string]impactDecision{"a": {Day: day(now), Status: "confirmed", Approved: 1, Post: "post"}, "b": {Day: day(now), Status: "denied"}, "c": {Day: day(now.AddDate(0, 0, -32)), Status: "denied"}}
	before := b.hubLearning(now)
	b.Impact.Posts = map[string]impactPost{"post": {Reactions: 2}}
	after := b.hubLearning(now)
	if after["formats"] <= before["formats"] || after["memory"] >= 0 || after["ideas"] != 0 {
		t.Fatal(before, after)
	}
	b.Hub.Marks = map[string]hubMark{"old": {Hidden: true, At: now.AddDate(0, 0, -57).UnixMilli()}, "recent": {Until: now.Add(time.Hour).UnixMilli(), At: now.UnixMilli()}}
	b.recordHub(now)
	if len(b.Hub.Marks) != 1 {
		t.Fatal("feedback retention")
	}
	b.recordHub(now.Add(time.Hour))
	if len(b.Hub.Marks) != 0 {
		t.Fatal("snooze expiration")
	}
}

func TestStagedDailyChartAndMeme(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestStagedDailyChartAndMeme")
}

type formatRewriteFixture func(editor.FormatBrief) editor.FormatDraft

func (fn formatRewriteFixture) Format(_ context.Context, req editor.FormatBrief) (editor.FormatDraft, error) {
	return fn(req), nil
}
func TestFormatFeedbackRebuildsSameSlot(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFormatFeedbackRebuildsSameSlot")
}
