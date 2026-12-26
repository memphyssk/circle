package editor

import (
	"context"
	"testing"
)

func TestAgentDecisionsAreNotBoundToObservedOptions(t *testing.T) {
	page := NavPage{Site: "x", Goal: "feed", Step: 1, Path: "/home", Summary: "live page"}
	if err := (NavDecision{Action: "use-new-control", Target: 901, Path: "/search?q=agent"}).Validate(page); err != nil {
		t.Fatalf("navigation decision was still bound to the observation: %v", err)
	}
	publish := PublishPage{Site: "linkedin", Format: "agent", Step: 1, Summary: "live composer"}
	if err := (PublishDecision{Action: "provider-specific-control", Target: 77, Path: "/in/member/"}).Validate(publish); err != nil {
		t.Fatalf("publishing decision was still bound to the observation: %v", err)
	}
}

func TestDevicePassesThroughFreshAgentChoice(t *testing.T) {
	device := Device(func(context.Context, ChoiceRequest) (string, error) {
		return "new-control#99", nil
	})
	decision, err := device.Navigate(context.Background(), NavPage{
		Site: "x", Goal: "feed", Step: 1, Path: "/home", Summary: "live page",
		Controls: []NavControl{{ID: 1, Role: "button", Label: "Existing", Region: "main"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if decision.Action != "new-control" || decision.Target != 99 {
		t.Fatalf("device choice was rebound to the old controls: %+v", decision)
	}
}
