package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func adaptiveFixture(net string) (Board, time.Time) {
	now := time.Date(2026, 12, 16, 8, 0, 0, 0, time.UTC)
	b := Board{Mission: MissionLog{Focus: "Product launches"}}
	b.Strategy.Posts = map[string]strategyPost{}
	for i := 0; i < 6; i++ {
		id := fmt.Sprint(i)
		p := strategyPost{ID: id, Network: net, Body: "A notebook from my last customer interview.", Public: true, Published: now.AddDate(0, 0, -i-2).Add(8 * time.Hour).UnixMilli(), Rate: impactRate(4, 1000)}
		if i%2 == 0 {
			p.Published = now.AddDate(0, 0, -i-2).UnixMilli()
			p.Body = "Did the Orbit 3 release help?"
			p.Rate = impactRate(12, 1000)
		}
		b.Strategy.Posts[id] = p
	}
	return b, now
}

func TestAdaptiveStoriesPerAudience(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestAdaptiveStoriesPerAudience")
}

func TestAdaptiveReviewWeightAndPrivacy(t *testing.T) {
	b, now := adaptiveFixture("")
	b.Strategy.Posts = nil
	title := "Orbit 3 release"
	for i := 0; i < 4; i++ {
		b.Cards = append(b.Cards, Card{ID: fmt.Sprint(i), Kind: "post", Day: day(now.AddDate(0, 0, -i)), Title: title, Body: "Confidential first draft", Feedback: "Never mention private notes", Account: impactMe, Status: "denied"})
	}
	b.recordImpact(now)
	score := func(owner string) int { return b.adaptiveHistory("", owner, now).score(adaptiveTopics(title)) }
	if score(impactMe) != -2 || score(impactPeer) != 0 {
		t.Fatal("wrong denial signal or scope")
	}
	for i := range b.Cards {
		c := &b.Cards[i]
		c.Status = "approved"
		c.Approved = now.UnixMilli()
	}
	b.recordImpact(now)
	if score(impactMe) != 0 {
		t.Fatal("pending approval treated as delivery")
	}
	for i := range b.Cards {
		c := &b.Cards[i]
		c.Status = "confirmed"
		c.Permalink = fmt.Sprintf("https://www.linkedin.com/feed/update/urn:li:activity:3222222%d/", i)
	}
	b.recordImpact(now)
	if score(impactMe) != 1 {
		t.Fatal("edited delivery should be weak positive", score(impactMe))
	}
	b.Impact = ImpactLog{}
	for i := range b.Cards {
		b.Cards[i].Feedback = ""
	}
	b.recordImpact(now)
	if score(impactMe) != 2 {
		t.Fatal("first version approval should be a stronger positive")
	}
	raw, _ := json.Marshal(b.Impact)
	for _, secret := range []string{title, "Confidential", "private notes", impactMe} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("unexpected draft data in measurements", secret)
		}
	}
	if k := adaptiveTopics("AI & machine learning"); k[0] != "" {
		t.Fatal("broad category used as topic", k)
	}
}

func TestAdaptiveArtAndTiming(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestAdaptiveArtAndTiming")
}

func TestAdaptiveImageReplaced(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestAdaptiveImageReplaced")
}

func TestAdaptiveTagsRequireVisibleReplies(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestAdaptiveTagsRequireVisibleReplies")
}

func TestAdaptiveExplorationBounded(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestAdaptiveExplorationBounded")
}
