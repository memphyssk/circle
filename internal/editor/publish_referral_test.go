package editor

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPublishReferralIdentity(t *testing.T) {
	skipLegacyContract(t)
	const author = "https://www.linkedin.com/in/peer/"
	const member = "https://www.linkedin.com/in/casey/"
	const name = "Casey Jones"
	const body = "I'd ask @Casey Jones, who traced this replication gap."
	if !ValidPublishReferral("linkedin", "reply", pubLISelf, author, body, name, member) {
		t.Fatal("valid LinkedIn recommendation rejected")
	}
	for _, bad := range []string{"", " " + name, name + " ", "@Casey", "Casey\nJones", "Casey\u202eJones", "casey.example.org", strings.Repeat("x", 161)} {
		if ValidPublishReferral("linkedin", "comment", pubLISelf, author, "Ask @"+bad, bad, member) {
			t.Errorf("accepted name %q", bad)
		}
	}
	for _, bad := range []string{author, pubLISelf, "https://www.linkedin.com/in/PEER/", "https://www.linkedin.com/in/%63asey/", member + "?trk=1", strings.TrimSuffix(member, "/"), pubXSelf} {
		if ValidPublishReferral("linkedin", "comment", pubLISelf, author, body, name, bad) {
			t.Errorf("accepted profile %q", bad)
		}
	}
	for _, bad := range []string{body + " @other", body + " ＠other", body + " @" + name, "email@" + name, "@" + name + "son", name, "@casey jones"} {
		if ValidPublishReferral("linkedin", "reply", pubLISelf, author, bad, name, member) {
			t.Errorf("accepted text %q", bad)
		}
	}
	for _, kind := range []string{"image", "message", "invitation", "post", "reaction", "connect", "thread"} {
		if ValidPublishReferral("linkedin", kind, pubLISelf, author, body, name, member) {
			t.Errorf("accepted %s", kind)
		}
	}
	const xSource = "https://x.com/peer"
	const xProfile = "https://x.com/ops_dev"
	if !ValidPublishReferral("x", "comment", pubXSelf, xSource, "I'd ask @ops_dev.", "ops_dev", xProfile) {
		t.Fatal("valid X reply rejected")
	}
	for _, bad := range []string{"OPS_DEV", "@ops_dev", "home", "peer", "approved", "ops_dev/"} {
		if ValidPublishReferral("x", "comment", pubXSelf, xSource, "Ask @"+bad, bad, "https://x.com/"+bad) {
			t.Errorf("accepted X identity %q", bad)
		}
	}
	if ValidPublishReferral("x", "comment", pubXSelf, xSource, "Ask @other", "other", xProfile) ||
		ValidPublishReferral("x", "thread", pubXSelf, xSource, "Ask @ops_dev", "ops_dev", xProfile) ||
		ValidPublishReferral("x", "comment", pubXSelf, pubXSelf, "Ask @ops_dev", "ops_dev", xProfile) {
		t.Fatal("accepted mismatched X recommendation or self reply")
	}
}

func TestPublishReferralIsAgentOwnedAtSubmissionAndVerification(t *testing.T) {
	skipLegacyContract(t)
	for _, site := range []string{"x", "linkedin"} {
		t.Run(site, func(t *testing.T) {
			name, profile := "ops_dev", "https://x.com/ops_dev"
			page := responsePublishFixture("x", "comment", pubXSelf, pubXPeer, "Ask @ops_dev.")
			if site == "linkedin" {
				page = responsePublishFixture(site, "reply", pubLISelf, pubLIReply, "Ask @Casey Jones.")
				name, profile = "Casey Jones", "https://www.linkedin.com/in/casey/"
			}
			plain, _ := json.Marshal(page.Brief)
			if strings.Contains(string(plain), "referral") {
				t.Fatal("changed legacy brief")
			}
			page.Brief.ReferralName = name
			if page.Validate() == nil {
				t.Fatal("accepted incomplete identity")
			}
			page.Brief.ReferralProfile = profile
			tag := `{"name":"` + name + `","profile":"` + profile + `"}`
			check := func(phase, action, evidence string) {
				t.Helper()
				page.Options = []PublishOption{{ID: 2, Action: action, Label: "Choose"}}
				page.Evidence = evidence
				page.Phase = phase
				if err := page.Validate(); err != nil {
					t.Fatal(err)
				}
				d := PublishDecision{Target: 2, Action: action}
				if err := d.Validate(page); err != nil {
					t.Errorf("agent-owned %s decision rejected on %s: %v", action, evidence, err)
				}
			}
			check("", "type", `{"draft":"","own":[]}`)
			check("", "submit", `{"draft":"Ask @`+name+`."}`)
			check("", "submit", `{"referral":`+strings.Replace(tag, profile, profile+"wrong", 1)+`}`)
			draft := page.Brief.Body
			if site == "linkedin" {
				draft = strings.Replace(draft, "@", "", 1)
			}
			check("", "submit", `{"draft":"`+draft+`","referral":`+tag+`}`)
			for _, phase := range []string{"verify", "reconcile"} {
				check(phase, "confirm", `{"referral":`+tag+`,"candidates":[{"id":2}]}`)
				check(phase, "confirm", `{"candidates":[{"id":1,"referral":`+tag+`},{"id":2}]}`)
				check(phase, "confirm", `{"candidates":[{"id":2,"referral":`+tag+`}]}`)
			}
		})
	}
}
