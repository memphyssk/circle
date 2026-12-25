package app

import (
	"fmt"
	"github.com/local/circle/internal/art"
	"github.com/local/circle/internal/editor"
	"time"
)

const demoXAccount = "https://x.com/demo_circle"

func demo(t time.Time) Board {
	b := Board{Last: map[string]int64{"day": t.UnixMilli()}}
	now := t.UnixMilli()
	for i, p := range []struct{ name, note, txt string }{
		{"Maya Chen", "Engineering director at Northwind", "How do we check AI-generated code from Orbit 2? Which tests do we still trust?"},
		{"Alex Rivera", "Founder at Terracotta", "We’re hiring our first developer advocate. A new role for our growing developer community."},
		{"Sam Patel", "Product lead at Paper Kite", "AI-generated code from Orbit 2 makes the question of who approves a release harder."},
		{"Nora Singh", "Design lead at Outline", "We are organizing a small design event next week. Who’s building for accessibility?"},
		{"Jon Bell", "Advisor at Alloy", "Which Orbit 2 code review checks can we actually automate?"},
		{"Elliot Shaw", "Platform engineer", "I’m hosting a developer community event on Thursday."},
	} {
		x := b.person(p.name, "", "")
		x.Profile = fmt.Sprintf("https://www.linkedin.com/in/circle-demo-%d/", i)
		x.Note = p.note
		x.Star = i == 0 || i == 1 || i == 3
		if x.Star {
			x.Checked = now - 86400000
		}
		b.Items = append(b.Items, Observation{ID: id(), Public: true, Profile: x.Profile, URL: fmt.Sprintf("https://www.linkedin.com/feed/update/urn:li:activity:1234567%d/", i), Author: p.name, Text: p.txt, Kind: "post", Date: t.Add(-time.Hour * time.Duration(3+i)).Format(time.RFC3339)})
	}
	b.News = []editor.Story{
		{Title: "What to look for in a code review", Source: "Google Engineering Practices", URL: "https://google.github.io/eng-practices/review/reviewer/looking-for.html", Published: t, Summary: "A review starts with the design, functionality and complexity of the change."},
		{Title: "Building for accessibility with WCAG 2.2", Source: "W3C", URL: "https://www.w3.org/WAI/fundamentals/accessibility-intro/", Published: t, Summary: "Tools can help, but people still need to evaluate whether a product is accessible."},
	}
	b.Samples = "Before we celebrate how fast we shipped, can somebody tell me who’s on call?\n\nEvery dashboard is green until a customer tries to do the one thing we never tested."
	for _, c := range []Card{
		{Kind: "post", Title: "Who reviews the AI?", Name: "Your LinkedIn profile", Account: "Demo profile", Source: "Google Engineering Practices", URL: b.News[0].URL, Target: b.News[0].Summary, Body: "The AI wrote the code. Then it reviewed the code. Excellent meeting. Everyone agreed.\n\nBefore merging, I’d ask one question. Which test would still pass if this change broke the thing a customer actually uses?\n\nWhat do you look for when the tests are green and you’re still suspicious?", Image: art.Render("Peer reviewed.", "By the same bot."), Alt: "An approving robot reviews its own work. Peer reviewed. By the same bot.", Comment: "Google’s checklist is worth a look, especially the section on tests.\n" + b.News[0].URL, Reason: "Maya, Sam and Jon all raised questions about reviewing AI-generated code this week."},
		{Kind: "reply", Name: "Maya Chen", Title: "Reply to Maya Chen", Target: "What happens when the test itself was written by the same model?", Body: "I’d start by asking someone else to break it. What’s a case a real customer would try that nobody put in the prompt?", Reason: "Maya asked a follow-up on your post about testing."},
		{Kind: "email", Source: "Gmail", Name: "Alex Rivera", Title: "Send Alex the checklist", Target: "Could you share your launch checklist this week?", Body: "Hi Alex, I’m happy to walk through the launch checklist together. Does Thursday afternoon work for you?", Account: "you@example.com", Reason: "You promised to follow up with Alex this week."},
		{Kind: "message", Name: "Nora Singh", Title: "Wish Nora a happy birthday", Target: "Birthday today", Body: "Happy birthday, Nora! Hope you get a day off from making everyone else’s work look good.", Reason: "Nora is a Tier 1 contact. Her birthday is today."},
		{Kind: "comment", Name: "Sam Patel", Title: "Comment on Sam’s post", Target: b.Items[2].Text, Body: "Who can explain the rollback plan without asking the model? That’s the person I’d put in charge of the release.", Reason: "Sam is discussing a subject your network keeps returning to."},
		{Kind: "comment", Name: "Elliot Shaw", Title: "Ask about Thursday’s event", Target: b.Items[5].Text, Body: "Are you planning to share the notes afterwards? I’d love to hear what the developers ask for.", Reason: "Two people in your network are planning community events."},
	} {
		_ = b.add(c, t)
	}
	b.XSamples = "The demo takes ten minutes. The rollback takes a week. Who booked the meeting?"
	xp := "https://x.com/circle_example"
	owner := b.xPerson("Riley Park", xp)
	owner.Following = true
	owner.Follower = true
	owner.Note = "Developer tools and infrastructure"
	b.Items = append(b.Items, Observation{Kind: "post", Author: owner.Name, Profile: xp, ID: "x:status:7280192", URL: xp + "/status/7280192", Text: "Our cloud costs fell when we started turning off abandoned test environments.", Date: t.Add(-2 * time.Hour).Format(time.RFC3339), Public: true, Seen: now})
	_ = b.add(Card{Network: "x", Kind: "post", Account: demoXAccount, Name: "Your X account", Title: "What the cloud bill found", Source: "X discussion", Body: "Our best inventory of internal projects is the cloud bill. Which abandoned experiment is still getting a monthly budget?", Image: art.Render("Still running.", "Nobody remembers why."), Alt: art.Alt("Still running.", "Nobody remembers why."), Reason: "Riley raised a question about the cost of dormant test environments on X."}, t)
	b.People[0].Email = "maya@example.test"
	b.People[3].Email = "nora@example.test"
	b.seedImpact(t)
	seedAgenda(&b, t)
	b.demoSources(t)
	b.demoRelations(t)
	b.demoStrategy(t)
	b.demoTrips(t)
	b.demoMemory(t)
	b.demoIntel(t)
	b.demoAmplify(t)
	b.demoFormats(t)
	b.demoInterview(t)
	b.demoScout(t)
	b.demoRadar(t)
	b.demoMission(t)
	b.demoResearch(t)
	b.demoAgent(t)
	b.log(t, "Demo workspace ready", "These are fictional people and simulated actions. No real accounts are connected.", "")
	return b
}
