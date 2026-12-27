package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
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
	skipLegacyContract(t)
	b, now := adaptiveFixture("x")
	cfg := Config{Account: impactMe, XAccount: "https://x.com/owner", XPosts: 1}
	news := []editor.Story{{Title: "Orbit 3 release", URL: "https://example.net/tool"}, {Title: "Another idea", URL: "https://example.net/other"}}
	original := slices.Clone(news)
	if got := b.adaptiveStories(news, "", cfg, now); len(got) != 2 || got[0] != news[1] {
		t.Fatalf("did not leave the better story for X: %+v", got)
	}
	if got := b.adaptiveStories([]editor.Story{news[1], news[0]}, "x", cfg, now); got[0] != news[0] {
		t.Fatalf("missed topic: %+v", got)
	}
	if !slices.Equal(news, original) || len(b.Cards) != 0 {
		t.Fatal("modified original stories or created live actions")
	}
	cfg.XPosts = 0
	if got := b.adaptiveStories(news, "", cfg, now); got[0] != news[0] {
		t.Fatal("inactive channel influenced selection")
	}
	cfg.XPosts = 1
	b.Mission.FixedMix = true
	if got := b.adaptiveStories(news, "", cfg, now); got[0] != news[0] {
		t.Fatal("fixed mix ignored")
	}
	b.Mission.FixedMix = false
	p := b.Strategy.Posts["0"]
	p.Rate = nil
	b.Strategy.Posts["0"] = p
	if got := b.adaptiveStories(news, "", cfg, now); got[0] != news[0] {
		t.Fatal("missing count treated as evidence")
	}
	p.Rate = impactRate(20, 1000)
	p.Public = false
	b.Strategy.Posts["0"] = p
	if got := b.adaptiveStories(news, "", cfg, now); got[0] != news[0] {
		t.Fatal("private evidence affected public targeting")
	}
	b.Cards = []Card{{Kind: "post", Network: "x", Day: day(now), URL: news[0].URL + "?utm_source=hn", Title: "Original headline", Status: "denied"}}
	got := b.adaptiveStories(append(news, editor.Story{Title: "ORIGINAL headline.", URL: "https://example.net/new"}, editor.Story{Title: "Too old", Published: now.Add(-49 * time.Hour)}), "", cfg, now)
	if len(got) != 1 || got[0] != news[1] {
		t.Fatalf("repeat or expired story leaked %+v", got)
	}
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
	skipLegacyContract(t)
	b, now := adaptiveFixture("")
	b.Impact.Cards = map[string]impactDecision{}
	for i := 0; i < 6; i++ {
		cue := []string{"dry", "absurd"}[i%2]
		key := fmt.Sprint(i)
		b.Impact.Cards[key] = impactDecision{Kind: "post", Day: day(now), Status: "confirmed", Post: key, Approved: 1, ArtCue: cue}
	}
	if got := b.adaptiveArt("", now); got != "dry" || !strings.Contains(adaptiveArtPrompt("a scene", got), "understated sarcasm") {
		t.Fatal("wrong requested image direction", got)
	}
	if b.adaptiveArt("threads", now) != "" || b.strategyMinute("", now) != 570 || b.strategyMinute("x", now) != 0 {
		t.Fatal("channel or timing drift")
	}
	if !strings.Contains(b.strategyStyle("", "Orbit", now), "genuine question") {
		t.Fatal("writing guidance missing")
	}
	v := b.strategyComparison("", "humor", now)
	if v.Preferred != 0 || !strings.Contains(v.Note, "requested") || v.Arms[0].Measured != 3 {
		t.Fatalf("missing cue measurements %+v", v)
	}
	if len(b.impactReport(now, impactMe).Adaptive) < 3 {
		t.Fatal("missing learning summary")
	}
	p := b.Strategy.Posts["0"]
	p.Humor = "absurd"
	b.Strategy.Posts["0"] = p
	if v = b.strategyComparison("", "humor", now); v.Preferred != -1 || v.Arms[0].Measured != 2 {
		t.Fatal("explicit label lost", v)
	}
	b.Strategy.Tests = map[string]strategyExperiment{"": {Kind: "hook", Start: now.UnixMilli()}}
	if b.adaptiveArt("", now) != "" || b.strategyMinute("", now) != 0 {
		t.Fatal("overrode a controlled trial")
	}
	b.Strategy.Tests = nil
	b.Mission.FixedMix = true
	if b.adaptiveArt("", now) != "" || b.strategyMinute("", now) != 0 {
		t.Fatal("fixed mix changed")
	}
}

func TestAdaptiveImageReplaced(t *testing.T) {
	skipLegacyContract(t)
	b, now := adaptiveFixture("")
	b.Cards = []Card{{Kind: "post", ID: "draft", Day: day(now), Status: "review", ImageCue: "dry", Image: []byte("a")}}
	b.recordImpact(now)
	if b.Impact.Cards["draft"].ArtCue != "dry" || b.adaptiveArt("", now) != "absurd" {
		t.Fatal("unbalanced image assignment")
	}
	b.Cards[0].ArtRevision++
	b.recordImpact(now)
	if b.Impact.Cards["draft"].ArtCue != "" {
		t.Fatal("replacement image attributed to original style")
	}
}

func TestAdaptiveTagsRequireVisibleReplies(t *testing.T) {
	skipLegacyContract(t)
	b, c, now := tagFixture()
	b.Mission.Focus = "Testing automation"
	h := &b.Impact
	h.Cards = map[string]impactDecision{}
	h.Posts = map[string]impactPost{}
	h.Responses = map[string]impactResponse{}
	b.Strategy.Posts = map[string]strategyPost{}
	for i := 0; i < 4; i++ {
		key := fmt.Sprint(i)
		at := now.AddDate(0, 0, -i-5)
		h.Cards[key] = impactDecision{Kind: "post", Status: "confirmed", Post: key, Tag: "tag" + key, Approved: at.UnixMilli()}
		h.Posts[key] = impactPost{Owner: impactID(c.Account), Published: at.UnixMilli(), Sampled: at.Add(26 * time.Hour).UnixMilli()}
		b.Strategy.Posts[key] = strategyPost{ID: key, Public: true}
		h.Responses[key] = impactResponse{Parent: key, Actor: "peer", Published: at.Add(time.Hour).UnixMilli(), Seen: at.Add(3 * time.Hour).UnixMilli()}
	}
	if got := b.adaptiveMentions(c, now); len(got) != 0 {
		t.Fatal("no tagged responders, reduce mentions")
	}
	if got := mentionCandidates(&b, c, now); len(got) != 1 {
		t.Fatal("explicit eligibility changed")
	}
	delete(h.Responses, "1")
	if got := b.adaptiveMentions(c, now); len(got) != 1 {
		t.Fatal("missing evidence penalized contacts")
	}
	b.People[0].LastTag = now.Add(-time.Hour).UnixMilli()
	if got := b.adaptiveMentions(c, now); len(got) != 0 {
		t.Fatal("cooldown ignored")
	}
}

func TestAdaptiveExplorationBounded(t *testing.T) {
	skipLegacyContract(t)
	b, now := adaptiveFixture("")
	counts := map[string]int{}
	for i := 0; i < 25; i++ {
		d := now.AddDate(0, 0, i)
		for _, kind := range []string{"topic", "hook", "format", "timing", "humor"} {
			if b.adaptiveTrial("", kind, d) {
				counts[kind]++
			}
		}
	}
	if len(counts) != 5 {
		t.Fatal(counts)
	}
	for _, n := range counts {
		if n != 1 {
			t.Fatal(counts)
		}
	}
}
