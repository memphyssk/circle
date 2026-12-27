package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestReferralPublishingKeepsOriginalDestination(t *testing.T) {
	skipLegacyContract(t)
	for _, channel := range []string{"linkedin", "linkedin nested", "x"} {
		t.Run(channel, func(t *testing.T) {
			r := newXReaderFixture(t)
			b := &r.st.Real
			memberToTag := Person{ID: "expert", Name: "Casey Jones", Profile: li + "in/casey/", XProfile: xBase + "ops_dev", Star: true}
			b.People = []Person{memberToTag}
			at := r.clock.Add(-time.Hour).Format(time.RFC3339)
			target := Observation{ID: "ask", Kind: "post", Author: "Jamie", Profile: member, URL: fixturePost, Date: at, Public: true, Text: "Who has fixed slow replica promotion?"}
			proof := Observation{ID: "expert-post", Kind: "post", Author: memberToTag.Name, Profile: memberToTag.Profile, URL: li + "feed/update/urn:li:activity:6543210012/", Date: at, Public: true, Text: "I traced slow replica promotion to network latency."}
			c := Card{Kind: "comment", Account: fixtureAccount, Name: target.Author, Target: target.Text, EvidenceID: target.ID}
			if channel == "x" {
				c.Network, c.Account = "x", xReaderSelf
				target.Profile, target.URL = xReaderPeer, xReaderPost
				proof.Profile, proof.URL = memberToTag.XProfile, memberToTag.XProfile+"/status/4588"
			} else {
				r.transform = func(_ Object, reply *Reply) { reply.Receipt = postedReply }
				if channel == "linkedin nested" {
					c.Kind, target.Kind, target.URL = "reply", "comment", originalComment
					b.Items = append(b.Items, Observation{ID: "parent", Kind: "own", URL: fixturePost, Public: true, Profile: c.Account, Text: "Faster failover."})
				}
			}
			c.Profile, c.URL = target.Profile, target.URL
			b.Items = append(b.Items, target, proof)
			matches := b.referralMatches(c, r.clock, nil)
			if len(matches) != 1 {
				t.Fatalf("matches %d", len(matches))
			}
			c.Referral = &matches[0]
			c.Referral.BaseBody, c.Referral.Why = "I would measure the network latency first.", "Private reason for selecting this contact."
			c.Body = c.Referral.BaseBody + " @" + c.Referral.Name + " traced slow replica promotion to network latency."
			if err := b.add(c, r.clock); err != nil {
				t.Fatal(err)
			}
			c = b.Cards[0]
			r.do(t, "approve", Params{Live: true, ID: c.ID, Rev: c.Rev})
			r.check(t, "confirmed", 1)
			cmd := r.frames[0].Object
			tag, ok := cmd["referral"].(Object)
			if !ok || len(tag) != 2 || tag["name"] != c.Referral.Name || tag["profile"] != proof.Profile ||
				cmd["agentic"] != true || cmd["judgment"] != true || cmd["profile"] != target.Profile || cmd["body"] != c.Body ||
				cmd["author"] != target.Author || cmd["mentionName"] != nil || cmd["mentionURL"] != nil {
				t.Fatal("reply identity or destination changed")
			}
			saved := r.frames[0].persisted
			format, brief, ok := approvedPublishBrief(saved, cmd, false)
			if !ok || format != c.Kind || brief.Destination != c.URL || brief.ReferralProfile != proof.Profile || brief.ReferralName != c.Referral.Name || brief.Body != c.Body {
				t.Fatalf("brief %+v", brief)
			}
			wire, _ := json.Marshal([]any{cmd, brief})
			for _, private := range []string{c.Referral.Why, c.Referral.Proof, c.Referral.Source, "BaseBody", "ContactID"} {
				if strings.Contains(string(wire), private) {
					t.Fatal("private recommendation metadata leaked")
				}
			}
			for _, edit := range []func(Object){
				func(v Object) { delete(v, "referral") },
				func(v Object) { v["referral"] = Object{"name": c.Referral.Name, "profile": target.Profile} },
				func(v Object) { v["referral"] = Object{"name": "Someone else", "profile": proof.Profile} },
				func(v Object) {
					v["referral"] = Object{"name": c.Referral.Name, "profile": proof.Profile, "why": "private"}
				},
				func(v Object) { v["profile"] = proof.Profile },
				func(v Object) { v["mentionName"] = c.Referral.Name },
				func(v Object) { v["mentionURL"] = proof.Profile },
				func(v Object) { v["agentic"] = false },
				func(v Object) { delete(v, "judgment") },
			} {
				mutated := Object{}
				for k, v := range cmd {
					mutated[k] = v
				}
				edit(mutated)
				if _, _, accepted := approvedPublishBrief(saved, mutated, false); accepted {
					t.Fatal("accepted altered command")
				}
			}
			saved.Referral = nil
			if _, _, accepted := approvedPublishBrief(saved, cmd, false); accepted {
				t.Fatal("accepted unapproved inline recommendation")
			}
		})
	}
}
