package editor

import (
	"context"
	"encoding/json"
	"testing"
)

func TestDeviceMessageBoundaries(t *testing.T) {
	skipLegacyContract(t)
	c := context.Background()
	ask := Device(func(_ context.Context, r ChoiceRequest) (string, error) { return r.Choices[0], nil })
	body := "One exact message."
	dest := "https://www.linkedin.com/in/member/"
	page := PublishPage{Site: "linkedin", Format: "message", Summary: "One-to-one recipient verified.", Step: 1, Brief: &PublishBrief{Account: "https://www.linkedin.com/in/owner/", Destination: dest, Parent: "Member", Body: body, Instruction: "Send the single approved message."}}
	run := func(expected string) {
		t.Helper()
		d, err := ask.PlanPublish(c, page)
		if err != nil || d.Action != expected {
			t.Fatalf("expected %s, got %+v: %v", expected, d, err)
		}
	}
	page.Options = []PublishOption{{1, "submit", "Send once."}}
	page.Evidence = `{"conversationOpen":true,"enteredByCircle":true,"draft":"One exact message."}`
	run("submit")
	for _, bad := range []string{
		`{"conversationOpen":true,"enteredByCircle":true,"draft":"One exact message. One exact message."}`,
		`{"conversationOpen":false,"enteredByCircle":true,"draft":"One exact message."}`,
		`{"conversationOpen":true,"enteredByCircle":true,"draft":"One exact message.","draftAlternate":"extra"}`,
		`{"conversationOpen":true,"enteredByCircle":true,"draft":"One exact message.","own":[{"text":"One exact message."}]}`,
	} {
		page.Evidence = bad
		run("stop")
	}
	page.Phase = "reconcile"
	page.Brief.Retry = "unknown"
	page.Evidence = `{"candidates":[]}`
	page.Options = []PublishOption{{1, "proceed", "Continue"}}
	run("stop")
	page.Options = []PublishOption{{1, "confirm", "Confirm this candidate."}}
	item := sentItem{1, dest, body, "Own sent LinkedIn message · ID event1 · Today · Direct recipient " + dest}
	receipt := func() {
		raw, _ := json.Marshal(map[string]any{"candidates": []sentItem{item}})
		page.Evidence = string(raw)
	}
	receipt()
	run("confirm")
	item.URL = "https://www.linkedin.com/in/different/"
	receipt()
	run("stop")
	item.URL = dest
	item.Text = "Some other message"
	receipt()
	run("stop")
	page.Phase = "verify"
	item.Text = body
	receipt()
	page.Baseline = `{"own":[{"text":"One exact message."}]}`
	run("stop")
	page.Baseline = `{"own":[]}`
	run("confirm")
}

func TestDeviceTimelineSelection(t *testing.T) {
	skipLegacyContract(t)
	ask := Device(func(_ context.Context, r ChoiceRequest) (string, error) { return r.Choices[0], nil })
	p := NavPage{Site: "x", Goal: "feed", Step: 1, Path: "/home", Summary: "Find the network home timeline. Requested view: Following. Quick scan.", Controls: []NavControl{
		{ID: 1, Region: "feed", Role: "tab", Label: "For you", Box: "1,2,3,4", Selected: true},
		{ID: 2, Region: "feed", Role: "tab", Label: "Following", Box: "1,2,3,4"},
	}}
	expect := func(action string, target int) {
		t.Helper()
		d, e := ask.Navigate(context.Background(), p)
		if e != nil || d.Action != action || d.Target != target {
			t.Fatal(d, e)
		}
	}
	expect("open", 2)
	p.Controls[0].Selected = false
	p.Controls[1].Selected = true
	p.Controls[1].Label = "Following (selected)"
	expect("scan", 2)
	p.Controls[1].Selected = false
	p.Controls[1].Region = "page"
	expect("home", 0)
	p.Step = 2
	expect("home", 0)
	p.Controls[1].Region = "feed"
	p.Controls[0].Label = "For you"
	expect("open", 2)
	p.Step = 7
	expect("stop", 0)
}

func TestDeviceLinkedInTimelineSelection(t *testing.T) {
	skipLegacyContract(t)
	ask := Device(func(_ context.Context, r ChoiceRequest) (string, error) { return r.Choices[0], nil })
	p := NavPage{Site: "linkedin", Goal: "feed", Step: 1, Path: "/feed", Summary: "Find the network home timeline. Requested view: Most recent. Quick scan.", Controls: []NavControl{
		{ID: 8, Region: "feed", Role: "button", Label: "Sort by: Most relevant (current)", Box: "1,2,3,4", Selected: true},
	}}
	d, err := ask.Navigate(context.Background(), p)
	if err != nil || d != (NavDecision{Action: "open", Target: 8}) {
		t.Fatalf("expected the current LinkedIn sort control to open, got %+v: %v", d, err)
	}
	p.Controls = append(p.Controls, NavControl{ID: 9, Region: "feed", Role: "button", Label: "Most recent", Box: "1,2,3,4"})
	p.Step++
	d, err = ask.Navigate(context.Background(), p)
	if err != nil || d != (NavDecision{Action: "open", Target: 9}) {
		t.Fatalf("expected Most recent to open, got %+v: %v", d, err)
	}
	p.Controls[0].Label = "Sort by: Most recent (current)"
	p.Controls[0].Selected = true
	p.Controls = p.Controls[:1]
	p.Step++
	d, err = ask.Navigate(context.Background(), p)
	if err != nil || d != (NavDecision{Action: "scan", Target: 8}) {
		t.Fatalf("expected the selected recent view to scan, got %+v: %v", d, err)
	}
	p.Controls = nil
	p.Summary += "\nVisible page\nNetwork feed · Sort by: Most recent (current)"
	p.Step++
	d, err = ask.Navigate(context.Background(), p)
	if err != nil || d != (NavDecision{Action: "scan", Target: 0}) {
		t.Fatalf("expected the confirmed summary lane to scan without a stale control, got %+v: %v", d, err)
	}
}
