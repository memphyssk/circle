package app

import (
	"strings"
	"testing"
	"time"
)

func tagFixture() (Board, Card, time.Time) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	p := Person{Name: "Maya Chen", Profile: "https://www.linkedin.com/in/maya-chen/", Email: "private@example.com", Note: "Confidential email on code review"}
	o := Observation{ID: "o", Public: true, Kind: "post", Author: p.Name, Profile: p.Profile, URL: "https://www.linkedin.com/feed/update/urn:li:activity:12345678/", Text: "What can code review tell us about AI?", Date: now.Add(-time.Hour).Format(time.RFC3339)}
	c := Card{ID: "fresh", Kind: "post", Status: "review", Account: "https://www.linkedin.com/in/author/", Title: "A better code review", Body: "@Maya Chen, how would you review code written with AI?"}
	return Board{People: []Person{p}, Items: []Observation{o}}, c, now
}

func TestMentionEvidenceAndIdentity(t *testing.T) {
	skipLegacyContract(t)
	b, c, now := tagFixture()
	candidates := mentionCandidates(&b, c, now)
	if len(candidates) != 1 || candidates[0].Profile != b.People[0].Profile || strings.Contains(candidates[0].Reason, "Confidential") || !strings.Contains(candidates[0].Reason, "code review") {
		t.Fatalf("bad suggestion %+v", candidates)
	}
	if err := setMention(&b, &c, b.People[0].Profile, now); err != nil {
		t.Fatal(err)
	}
	if err := checkMention(&b, c, now); err != nil {
		t.Fatal(err)
	}
	before := c.hash()
	if err := setMention(&b, &c, "", now); err != nil || c.MentionURL != "" || c.MentionName != "" || c.hash() == before {
		t.Fatal("did not revoke the tag")
	}
	if checkMention(&b, c, now) == nil {
		t.Fatal("approved an unresolved @name")
	}
	c.Body = "How would you review code written with AI?"
	if err := checkMention(&b, c, now); err != nil {
		t.Fatal(err)
	}
	for label, change := range map[string]func(*Observation){
		"private":           func(o *Observation) { o.Public = false },
		"email":             func(o *Observation) { o.Kind = "email" },
		"repost":            func(o *Observation) { o.Kind = "reshare" },
		"quoted":            func(o *Observation) { o.Text = "“AI code review”" },
		"other subject":     func(o *Observation) { o.Text = "A conference on renewable energy" },
		"different profile": func(o *Observation) { o.Profile = "https://www.linkedin.com/in/maya-2/" },
		"wrong name":        func(o *Observation) { o.Author = "Maya Kim" },
		"own post":          func(o *Observation) { o.Profile = c.Account },
		"missing permalink": func(o *Observation) { o.URL = "" },
		"missing date":      func(o *Observation) { o.Date = "" },
		"stale":             func(o *Observation) { o.Date = now.Add(-topicWindow).Format(time.RFC3339) },
		"future":            func(o *Observation) { o.Date = now.Add(time.Hour).Format(time.RFC3339) },
	} {
		fresh := b.Items[0]
		change(&fresh)
		trial := b
		trial.People = append([]Person{}, b.People...)
		trial.People[0].Star = true
		trial.Items = []Observation{fresh}
		if got := mentionCandidates(&trial, c, now); len(got) != 0 {
			t.Errorf("%s offered %+v", label, got)
		}
	}
	updated := b.Items[0]
	updated.Public = false
	b.Items = append(b.Items, updated)
	if len(mentionCandidates(&b, c, now)) != 0 {
		t.Fatal("old public copy still used after a visibility change")
	}
}

func TestMentionCooldownAndPending(t *testing.T) {
	skipLegacyContract(t)
	b, c, now := tagFixture()
	profile := b.People[0].Profile
	if err := setMention(&b, &c, profile, now); err != nil {
		t.Fatal(err)
	}
	b.Cards = []Card{c}
	if checkMention(&b, c, now) != nil {
		t.Fatal("card blocked its own reservation")
	}
	next := c
	next.ID = "other"
	for _, status := range []string{"review", "approved", "sending", "linking", "unknown", "partial"} {
		b.Cards[0].Status = status
		if setMention(&b, &next, profile, now) == nil {
			t.Errorf("reservation lost for %s", status)
		}
	}
	b.Cards[0].Status = "denied"
	if err := setMention(&b, &next, profile, now); err != nil {
		t.Fatal(err)
	}
	if b.People[0].LastTag != 0 {
		t.Fatal("proposal triggered cooldown")
	}
	markMention(&b, c, now)
	if b.People[0].LastTag != now.UnixMilli() || checkMention(&b, next, now) == nil {
		t.Fatal("confirmed mention was not protected")
	}
	b.People[0].LastTag = now.Add(-tagInterval).UnixMilli() + 1
	if checkMention(&b, next, now) == nil {
		t.Fatal("cooldown ended early")
	}
	if err := checkMention(&b, next, now.Add(time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	alias := b.People[0]
	alias.Profile = "https://www.linkedin.com/in/%6daya-chen/"
	b.People = append(b.People, alias)
	if err := checkMention(&b, next, now.Add(time.Millisecond)); err == nil {
		t.Fatal("duplicate profile allowed")
	}
}

func TestMentionSpelling(t *testing.T) {
	skipLegacyContract(t)
	b, c, now := tagFixture()
	for _, body := range []string{"Maya Chen", "@Maya", "@maya chen, hello", "@Maya Cheng", "email@Maya Chen", "@Maya Chen @Someone", "@Maya Chen @Maya Chen"} {
		c.Body = body
		if setMention(&b, &c, b.People[0].Profile, now) == nil {
			t.Errorf("bad mention %q", body)
		}
	}
	c.Body = "Thanks!\n\n@Maya Chen, what are we missing?"
	if err := setMention(&b, &c, b.People[0].Profile, now); err != nil {
		t.Fatal(err)
	}
	c.Kind = "email"
	if checkMention(&b, c, now) == nil {
		t.Fatal("mention permitted on email")
	}
}
