package app

import (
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestSignalCardsRequireSpecificEvidence")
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestReplyOnlyForVerifiedOriginalPost")
}

func TestSignalBudgetPrioritizesStarredPeopleAndReservesPosts(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestSignalBudgetPrioritizesStarredPeopleAndReservesPosts")
}
