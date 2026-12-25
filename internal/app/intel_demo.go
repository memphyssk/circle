package app

import (
	"fmt"
	"time"
)

// Demo records use the same evidence path as a personal workspace.
func (b *Board) demoIntel(now time.Time) {
	var people []Person
	for i, name := range []string{"Jules Chow", "Imani Blake", "Kai Turner", "Owen Dean", "Lena Frost"} {
		p := b.person(name, "", fmt.Sprintf("https://www.linkedin.com/in/circle-example-%d/", 100+i))
		p.Export = &exportContact{Company: "Field Glass Works", Position: []string{"Product engineer", "Founder", "Researcher", "Software engineer", "Designer"}[i]}
		people = append(people, *p)
	}
	post := func(i, d int, body string) {
		p := people[i]
		u := fmt.Sprintf("https://www.linkedin.com/feed/update/urn:li:activity:9987771%d%d/", i, d)
		b.Items = append(b.Items, Observation{ID: id(), Kind: "post", URL: u, Public: true, Profile: p.Profile, Author: p.Name, Text: body, Date: now.Add(-time.Duration(d) * 24 * time.Hour).Format(time.RFC3339)})
	}
	post(0, 22, "Managing cloud costs starts with a list of owners.")
	post(0, 11, "Our WCAG 2.2 accessibility study starts with a screen reader.")
	post(0, 8, "Our next WCAG 2.2 accessibility test will cover the entire payment flow.")
	post(0, 6, "We launched a new WCAG 2.2 accessibility toolkit for independent developers.")
	post(0, 4, "For Orbit 2 we moved the code review checklist into the release notes.")
	post(1, 10, "WCAG 2.2 accessibility for a customer portal depends on the login flow.")
	post(2, 7, "We checked WCAG 2.2 accessibility with a keyboard and a screen reader.")
	post(3, 5, "Better code review for Orbit 2 starts with a smaller diff.")
	post(4, 8, "A code review of Orbit 2 is easier when the designer explains the state transitions.")
	for _, n := range []int{1, 4, 7, 21} {
		b.relationEntry("LinkedIn", id(), people[1].Profile, "in", "I can compare the results on Friday.", "", now.AddDate(0, 0, -n))
	}
	for _, n := range []int{16, 18, 22} {
		b.relationEntry("LinkedIn", id(), people[2].Profile, "in", "What did the pilot teach you?", "", now.AddDate(0, 0, -n))
	}
	for i, from := range []string{"Frost Valley Labs", "Paper Kite"} {
		b.Archive.Changes = append(b.Archive.Changes, intelMove{Person: people[i].ID, From: from, To: people[i].Export.Company, At: now.AddDate(0, 0, -(12 + i)).UnixMilli()})
	}
}
