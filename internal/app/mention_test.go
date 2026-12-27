package app

import (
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestMentionEvidenceAndIdentity")
}

func TestMentionCooldownAndPending(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestMentionCooldownAndPending")
}

func TestMentionSpelling(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestMentionSpelling")
}
