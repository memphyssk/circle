package editor

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Choose the first action even in adversarial cases. A model's preference
// must never override the saved approval, phase or receipt scope.
func TestXLocalDeliveryScope(t *testing.T) {
	skipLegacyContract(t)
	ask := Device(func(_ context.Context, r ChoiceRequest) (string, error) { return r.Choices[0], nil })
	actor := "https://x.com/our_account"
	peer := "https://x.com/peer"
	parent := peer + "/status/100"
	text := "What about the second line?"
	now := time.Now().UTC()
	p := PublishPage{Site: "x", Format: "comment", Step: 3, Summary: "X inline reply.", Brief: &PublishBrief{
		Account: actor, Destination: parent, Parent: "Testing the new release.", Body: text, ApprovedAt: now.UnixMilli(),
		CreatedAt: now.Add(-time.Hour).UnixMilli(), Instruction: "Reply to this post."}}
	raw := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	run := func(want string, e xComposer, options ...string) {
		t.Helper()
		p.Options = nil
		for i, name := range options {
			p.Options = append(p.Options, PublishOption{i + 1, name, name})
		}
		p.Evidence = raw(e)
		got, err := ask.PlanPublish(context.Background(), p)
		if err != nil || got.Action != want {
			t.Fatalf("expected %s, got %+v %v", want, got, err)
		}
	}
	base := xComposer{Draft: &text, Own: []xPublication{}, EnteredByCircle: true, Insertions: 1}
	base.Parent.Profile, base.Parent.Text, base.Parent.URL = peer, p.Brief.Parent, parent
	run("submit", base, "submit")
	for _, change := range []func(*xComposer){
		func(e *xComposer) { e.Parent.URL = actor + "/status/100" },
		func(e *xComposer) { e.Parent.Text += " and more" },
		func(e *xComposer) { e.Parent.Form = "Replying to @peer and @other" },
		func(e *xComposer) { e.Parent.FormLinks = peer + " | https://x.com/another" },
		func(e *xComposer) { e.Insertions = 2 },
		func(e *xComposer) { e.EnteredByCircle = false },
		func(e *xComposer) { e.Truncated = true },
		func(e *xComposer) { extra := text + " More"; e.DraftAlternate = &extra },
		func(e *xComposer) { e.Own = []xPublication{{Text: text}} },
		func(e *xComposer) { e.ImageDescriptions = []string{"unexpected image"} },
	} {
		e := base
		change(&e)
		run("stop", e, "submit")
	}
	twice := strings.Repeat(text, 2)
	e := base
	e.Draft = &twice
	run("stop", e, "submit")
	run("deduplicate", e, "deduplicate")
	e.EnteredByCircle = false
	run("stop", e, "deduplicate")
	p.Phase = "verify"
	p.Baseline = raw(base)
	item := xPublication{ID: 1, URL: actor + "/status/101", Receipt: parent, Text: text, Detail: "Published " + now.Format(time.RFC3339Nano) + ". Reply below " + parent}
	verify := func(want string, items ...xPublication) {
		t.Helper()
		run(want, xComposer{Candidates: items}, "confirm")
	}
	verify("confirm", item)
	verify("stop", item, item)
	for _, change := range []func(*xPublication){
		func(c *xPublication) { c.URL = peer + "/status/101" },
		func(c *xPublication) { c.URL = actor + "/status/100" },
		func(c *xPublication) { c.Receipt = peer + "/status/99" },
		func(c *xPublication) { c.Text += " new" },
		func(c *xPublication) {
			c.Detail = "Published " + now.Add(-2*time.Hour).Format(time.RFC3339) + ". Reply below " + parent
		},
		func(c *xPublication) { c.Detail += ". Video" },
	} {
		bad := item
		change(&bad)
		verify("stop", bad)
	}
	base.Links = []string{item.URL}
	p.Baseline = raw(base)
	verify("stop", item)
	p.Baseline = ""
	p.Phase = "reconcile"
	p.Brief.Retry = "unknown"
	verify("confirm", item)
	run("stop", xComposer{Candidates: []xPublication{}}, "proceed")
	p.Brief.Retry = "partial"
	run("stop", xComposer{Candidates: []xPublication{}}, "proceed")
	p.Brief.ResumeMissing = true
	run("proceed", xComposer{Candidates: []xPublication{}}, "proceed")
}

func TestXDeviceSourceLink(t *testing.T) {
	skipLegacyContract(t)
	b := &PublishBrief{Body: "https://example.org/study"}
	for _, c := range []struct{ expanded, reason string }{{b.Body, ""}, {"", "draft_link"}, {b.Body + "/different", "draft_link"}} {
		var e xComposer
		raw := `{"draft":"example.org/st…","enteredByCircle":true,"insertions":1,"draftLinks":[{"label":"example.org/st…","destination":"https://t.co/a","expanded":"` + c.expanded + `"}]}`
		if json.Unmarshal([]byte(raw), &e) != nil || e.checkDraft(b) != c.reason {
			t.Fatal(c.expanded)
		}
	}
}
