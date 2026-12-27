package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const (
	signalAccount = "https://www.linkedin.com/in/owner/"
	signalMaya    = "https://www.linkedin.com/in/maya/"
	signalPost    = "https://www.linkedin.com/feed/update/urn:li:activity:123456/"
	signalReply   = signalPost + "?commentUrn=urn%3Ali%3Acomment%3A(activity%3A123456%2C789)"
)

var signalTime = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

func signalExample(kind, text string) Observation {
	o := Observation{ID: "notice:1", URL: signalMaya, Profile: signalMaya, Author: "Maya Lee", Kind: kind, Text: text, Date: signalTime.Add(-time.Hour).Format(time.RFC3339)}
	switch kind {
	case "profile":
		o.ID = "profile:" + signalMaya
		o.Date = ""
	case "comment":
		o.ID = signalReply
		o.URL = signalReply
	case "own":
		o.ID = signalPost
		o.URL = signalPost
		o.Author = "Owner"
		o.Profile = signalAccount
	}
	return o
}

func TestSignalCardsRequireSpecificEvidence(t *testing.T) {
	skipLegacyContract(t)
	for _, tc := range []struct{ kind, text, contains string }{
		{"notification", "Wish Maya Lee a happy birthday!", "Birthday"},
		{"notification", "Today is Maya Lee’s birthday.", "Birthday"},
		{"notification", "Congratulate Maya Lee on starting a new position at Example.", "new role"},
		{"notification", "Maya Lee was promoted to VP Engineering.", "new role"},
		{"profile", "I’m starting a new role as an engineer at Example.", "new role"},
		{"notification", "Maya Lee invited you to attend the Developer Summit.", "event"},
		{"notification", "Maya Lee is hosting a design workshop next week.", "event"},
		{"notification", "Maya Lee celebrated Sam’s birthday.", ""},
		{"notification", "Maya Lee invited you to an event.", ""},
		{"notification", "Maya Lee is hosting a design workshop. Cancelled.", ""},
		{"notification", "Maya Lee is looking for a new job at Example.", ""},
		{"profile", "VP Engineering at Example", ""},
		{"profile", "I just started a new positioning campaign.", ""},
		{"notification", "Maya Lee liked a post about Daniel’s new role.", ""},
		{"post", "I just started a new job at Example.", ""},
	} {
		t.Run(tc.text, func(t *testing.T) {
			o := signalExample(tc.kind, tc.text)
			b := Board{}
			n := addSignals(&b, []Observation{o}, signalAccount, signalTime)
			if tc.contains == "" {
				if n != 0 {
					t.Fatal("weak evidence generated a card")
				}
				return
			}
			if n != 1 {
				t.Fatalf("expected one manual suggestion, got %d", n)
			}
			c := b.Cards[0]
			if c.Kind != "message" || c.Account != signalAccount || c.URL != o.URL || c.Target != o.Text || c.Name != o.Author || !strings.Contains(c.Title, tc.contains) || c.Status != "review" || c.Source == "" || c.Reason == "" || c.Body == "" || c.validate() != nil {
				t.Fatalf("incomplete card %#v", c)
			}
			if tc.kind == "profile" && !strings.Contains(c.Reason, "timestamp") {
				t.Fatal("undated evidence not surfaced")
			}
			b.Cards[0].Status = "denied"
			if addSignals(&b, []Observation{o}, signalAccount, signalTime) != 0 {
				t.Fatal("denied suggestion repeated")
			}
			b.Cards = nil
			if addSignals(&b, []Observation{o}, signalAccount, signalTime.Add(time.Hour)) != 0 {
				t.Fatal("pruning lost deduplication")
			}
		})
	}
}

func TestSignalsCheckIdentityAndFreshness(t *testing.T) {
	for name, change := range map[string]func(*Observation){
		"yesterday":       func(o *Observation) { o.Date = signalTime.Add(-24 * time.Hour).Format(time.RFC3339) },
		"future":          func(o *Observation) { o.Date = signalTime.Add(time.Hour).Format(time.RFC3339) },
		"unknown":         func(o *Observation) { o.Date = "" },
		"blank ID":        func(o *Observation) { o.ID = "" },
		"bad timestamp":   func(o *Observation) { o.Date = "unknown" },
		"changed profile": func(o *Observation) { o.URL = "https://www.linkedin.com/in/other/" },
		"self":            func(o *Observation) { o.Profile = signalAccount; o.URL = signalAccount },
		"no identity":     func(o *Observation) { o.Profile = "" },
		"spoof":           func(o *Observation) { o.URL = "https://www.linkedin.com.fake/in/maya/" },
	} {
		t.Run(name, func(t *testing.T) {
			o := signalExample("notification", "Wish Maya Lee a happy birthday!")
			change(&o)
			if addSignals(&Board{}, []Observation{o}, signalAccount, signalTime) != 0 {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestReplyOnlyForVerifiedOriginalPost(t *testing.T) {
	skipLegacyContract(t)
	own := signalExample("own", "What did you test before releasing?")
	c := signalExample("comment", "How do you test a local build?")
	b := Board{}
	if addSignals(&b, []Observation{c}, signalAccount, signalTime) != 0 {
		t.Fatal("no evidence the user owns the post")
	}
	if addSignals(&b, []Observation{c, own, c}, signalAccount, signalTime) != 1 || b.Cards[0].Kind != "reply" || b.Cards[0].URL != signalReply || b.Cards[0].Target != c.Text {
		t.Fatal("wrong comment or duplicate")
	}
	b = Board{Items: []Observation{own}}
	for _, invalid := range []string{signalPost, signalReply + "&extra=1", strings.Replace(signalReply, "123456%", "234567%", 1), "https://example.test/"} {
		bad := c
		bad.URL = invalid
		if addSignals(&b, []Observation{bad}, signalAccount, signalTime) != 0 {
			t.Fatalf("accepted invalid permalink %s", invalid)
		}
	}
	weak := c
	weak.Text = "Very well said and thank you!"
	if addSignals(&b, []Observation{weak}, signalAccount, signalTime) != 0 {
		t.Fatal("offered an empty follow-up to a generic reaction")
	}
	me := c
	me.Profile = signalAccount
	me.URL = strings.Replace(signalReply, "789", "790", 1)
	me.Date = signalTime.Format(time.RFC3339)
	if addSignals(&b, []Observation{me, c}, signalAccount, signalTime) != 0 {
		t.Fatal("possible existing reply ignored")
	}
}

func TestSignalBudgetPrioritizesStarredPeopleAndReservesPosts(t *testing.T) {
	skipLegacyContract(t)
	b := Board{People: []Person{{Profile: signalMaya, Star: true}}}
	for i := 0; i < 15; i++ {
		if err := b.add(Card{Kind: "email"}, signalTime); err != nil {
			t.Fatal(err)
		}
	}
	var rows []Observation
	for i := 0; i < 12; i++ {
		o := signalExample("notification", "Today is Maya Lee’s birthday.")
		o.ID = fmt.Sprintf("notice:%d", i)
		o.Profile = fmt.Sprintf("https://www.linkedin.com/in/maya-%d/", i)
		o.URL = o.Profile
		rows = append(rows, o)
	}
	rows = append(rows, signalExample("notification", "Maya Lee is hosting a developer conference."))
	if n := addSignals(&b, rows, signalAccount, signalTime); n != 1 || b.Cards[15].URL != signalMaya {
		t.Fatal("VIP priority or slot cap missed")
	}
	for i := 0; i < 4; i++ {
		if err := b.add(Card{Kind: "post"}, signalTime); err != nil {
			t.Fatal(err)
		}
	}
	if n := addSignals(&Board{}, rows, signalAccount, signalTime); n != 6 {
		t.Fatalf("expected at most six manual suggestions, got %d", n)
	}
}
