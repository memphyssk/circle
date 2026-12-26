package editor

import "testing"

func TestNavigationDecisionKeepsSemanticsWithAgent(t *testing.T) {
	p := NavPage{Site: "linkedin", Goal: "read", Step: 1, Path: "/feed/", Summary: "page", Controls: []NavControl{{ID: 1, Label: "unexpected", Role: "button"}}}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (NavDecision{Action: "open", Target: 999}).Validate(p); err != nil {
		t.Fatalf("agent decision was locally bound to a page control: %v", err)
	}
}

func TestPublishDecisionKeepsSemanticsWithAgent(t *testing.T) {
	p := PublishPage{Site: "x", Format: "post", Step: 1, Summary: "page", Options: []PublishOption{{ID: 1, Action: "wait", Label: "wait"}}}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (PublishDecision{Action: "submit", Target: 777}).Validate(p); err != nil {
		t.Fatalf("agent decision was locally bound to a page option: %v", err)
	}
}
