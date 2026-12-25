package app

import (
	"fmt"
	"net/url"
	"time"
)

func (b *Board) demoScout(now time.Time) {
	// Fictional public threads mirror the browser's evidence format.
	var connectors []Person
	for _, p := range b.People {
		if p.Export != nil && p.Profile != "" {
			connectors = append(connectors, p)
		}
	}
	for i, example := range []struct{ name, text string }{
		{"Inez Bloom", "Our accessibility review starts with a checkout using only the keyboard. What would you test first?"},
		{"Dev Shah", "We’re looking for design partners to test a new pricing model for cloud infrastructure."},
		{"Harper Dunn", "I’m hosting a meetup for people working on code review tools. Which testing problems are worth comparing?"},
	} {
		p := b.person(example.name, "", fmt.Sprintf("https://www.linkedin.com/in/circle-discover-%d/", i))
		n := fmt.Sprintf("308560400%d", i)
		u := li + "feed/update/urn:li:activity:" + n + "/"
		b.Items = append(b.Items, Observation{ID: u, Profile: p.Profile, Author: p.Name, URL: u, Public: true, Degree: 2, Kind: "post", Text: example.text, Date: now.Add(-time.Duration(20+i) * time.Hour).Format(time.RFC3339)})
		if i == 0 {
			for j, peer := range connectors[:min(2, len(connectors))] {
				link := u + "?commentUrn=" + url.QueryEscape(fmt.Sprintf("urn:li:comment:(activity:%s,%d)", n, 408528+j))
				body := []string{"The first thing we check is whether the focus stays in view.", "Our test starts when the checkout reports an error."}[j]
				b.Items = append(b.Items, Observation{ID: link, URL: link, Profile: peer.Profile, Author: peer.Name, Kind: "comment", Text: body, Date: now.Add(-time.Duration(17+j) * time.Hour).Format(time.RFC3339)})
			}
		}
	}
	p := b.xPerson("Tess Park", xBase+"circle_tess")
	link := p.XProfile + "/status/874529900"
	b.Items = append(b.Items, Observation{ID: "x:status:874529900", URL: link, Author: p.Name, Profile: p.XProfile, Public: true, Kind: "post", Text: "Our first open source release cut cloud costs. What would you measure to validate that across different teams?", Date: now.Add(-9 * time.Hour).Format(time.RFC3339)})
	b.saveScout(scoutTrack{ID: scoutID(demoXAccount, p.XProfile), Owner: demoXAccount, Name: p.Name, Profile: p.XProfile, Watch: true, Stage: "new"}, now.Add(-time.Hour), scoutEvent{Action: "watch"})
}
