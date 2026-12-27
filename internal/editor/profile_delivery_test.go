package editor

import "testing"

func TestProfileActionsAreScopedToOneNetworkAndMember(t *testing.T) {
	skipLegacyContract(t)
	for _, p := range []PublishPage{
		responsePublishFixture("x", "follow", pubXSelf, "https://x.com/peer", "Follow"),
		responsePublishFixture("linkedin", "connect", pubLISelf, "https://www.linkedin.com/in/peer/", "Connect"),
	} {
		p.Options = []PublishOption{{ID: 1, Action: "submit", Label: p.Brief.Body}}
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
		for _, action := range []string{"type", "attach", "connect"} {
			p.Options[0].Action = action
			if (p.Validate() == nil) != (action == "connect" && p.Format == "connect") {
				t.Fatalf("invalid %s option for %s", action, p.Format)
			}
		}
		p.Options[0].Action = "submit"
		b := *p.Brief
		for i, change := range []func(*PublishBrief){
			func(b *PublishBrief) { b.Destination = b.Account },
			func(b *PublishBrief) { b.Destination = "https://www.linkedin.com/in/MEMBER-%C3%A9/" },
			func(b *PublishBrief) { b.Destination = pubXPeer },
			func(b *PublishBrief) { b.Destination = pubLIPost },
			func(b *PublishBrief) { b.Destination = "https://x.com/home" },
			func(b *PublishBrief) { b.Body = "Send message" },
			func(b *PublishBrief) { b.Parent = "" },
		} {
			*p.Brief = b
			change(p.Brief)
			if p.Validate() == nil {
				t.Fatalf("accepted malformed %s target %d", p.Format, i)
			}
		}
		*p.Brief = b
		p.Phase, p.Evidence = "verify", `{"candidates":[]}`
		for _, action := range []string{"connect", "submit", "proceed"} {
			p.Options[0].Action = action
			if p.Validate() == nil {
				t.Fatal("verifier can write")
			}
		}
	}
}
