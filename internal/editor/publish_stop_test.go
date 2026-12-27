package editor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestPublishStopReasonsAreBounded(t *testing.T) {
	skipLegacyContract(t)
	p := publishFixture()
	var result string
	ai := OpenAI{Key: "fixture", transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return response(200, navResponse(result))
	})}
	for _, result = range []string{
		`{"action":"stop","target":0,"reason":"untrusted page text"}`,
		`{"action":"stop","target":0,"reason":null}`,
		`{"action":"stop","target":0,"reason":"duplicate","reason":"loading"}`,
		`{"action":"stop","target":0,"reason":"loading","other":true}`,
		`{"action":"inspect","target":8,"reason":"duplicate"}`,
		`{"action":"submit","target":8,"reason":"none"}`,
	} {
		if _, err := ai.PlanPublish(context.Background(), p); !errors.Is(err, errPublishDecision) {
			t.Fatalf("invalid decision accepted: %s", result)
		}
	}
	result = `{"action":"stop","target":0,"reason":"duplicate"}`
	if _, err := decodeNavigation(result); err == nil {
		t.Fatal("reason accepted outside publishing")
	}
	d, err := ai.PlanPublish(context.Background(), p)
	if err != nil || !strings.Contains(d.StopDetail(), "earlier publication") ||
		PublishStopSummary("untrusted page "+d.StopDetail()) != d.StopDetail() ||
		PublishStopSummary("private page") != "" {
		t.Fatal("missing or unbounded stop detail", d, err)
	}
}

func TestXSecondLookScope(t *testing.T) {
	skipLegacyContract(t)
	p := publishFixture()
	p.Options = append(p.Options, PublishOption{18, "submit", "Post"}, PublishOption{19, "scroll", "Read more"})
	for _, code := range []string{"", "context_unclear", "draft_unreadable", "loading", "control_unavailable"} {
		d := PublishDecision{Action: "stop", Reason: code}
		q, ok := d.SecondLook(p)
		if !ok || len(q.Options) != 4 || len(p.Options) != 6 {
			t.Fatal("missing read-only view", code)
		}
		for _, opt := range q.Options {
			if opt.Action != "inspect" && opt.Action != "wait" && opt.Action != "scroll" {
				t.Fatal("unsafe recheck", opt)
			}
		}
		if _, ok = d.SecondLook(q); ok {
			t.Fatal("recursive recovery")
		}
	}
	for _, change := range []func(*PublishPage){
		func(q *PublishPage) { q.Phase = "verify" }, func(q *PublishPage) { q.Phase = "reconcile" },
		func(q *PublishPage) { q.Site = "linkedin" }, func(q *PublishPage) { q.Format = "follow" },
		func(q *PublishPage) { q.Step = 16 }, func(q *PublishPage) { q.Options = []PublishOption{{18, "submit", "Post"}} },
	} {
		q := p
		change(&q)
		if _, ok := (PublishDecision{Action: "stop", Reason: "loading"}).SecondLook(q); ok {
			t.Fatal("unexpected second look")
		}
	}
}

func TestDraftReadScope(t *testing.T) {
	skipLegacyContract(t)
	stop := PublishDecision{Action: "stop", Reason: "draft_changed"}
	for _, site := range []string{"x", "linkedin"} {
		for _, format := range []string{"image", "video", "document", "poll", "gallery", "comment", "reply", "thread", "message", "invitation"} {
			p := publishFixture()
			p.Site, p.Format = site, format
			read, ok := stop.FreshDraftRead(p)
			if !ok || read.Action != "wait" || read.Target != 100 {
				t.Fatal(site, format, read)
			}
			p.Rechecking = true
			if _, ok := stop.FreshDraftRead(p); ok {
				t.Fatal("repeated draft read")
			}
		}
	}
	for _, mutate := range []func(*PublishPage){
		func(p *PublishPage) { p.Step = 16 },
		func(p *PublishPage) { p.Format = "follow" },
		func(p *PublishPage) { p.Format = "reaction" },
		func(p *PublishPage) { p.Phase = "verify" },
		func(p *PublishPage) { p.Phase = "reconcile" },
		func(p *PublishPage) { p.Options = []PublishOption{{7, "submit", "Post"}} },
	} {
		p := publishFixture()
		mutate(&p)
		if _, ok := stop.FreshDraftRead(p); ok {
			t.Fatal("ineligible draft read")
		}
	}
}

func TestWordingModelInput(t *testing.T) {
	skipLegacyContract(t)
	p := publishFixture()
	p.Brief = &PublishBrief{Account: pubXSelf, Body: "First\n  paragraph 🐝", Destination: "https://x.com/home", MediaText: `{"imageDescriptions":["Two bees"]}`}
	p.Evidence = `{"draft":"First\n paragraph 🐝","draftAlternate":"First\n  paragraph 🐝","imageDescriptions":["One bee"],"own":[],"approved":"fake"}`
	raw, err := p.modelInput()
	if err != nil {
		t.Fatal(err)
	}
	var data struct{ Wording composerWording }
	if json.Unmarshal(raw, &data) != nil || data.Wording.Approved != p.Brief.Body || data.Wording.Visible == nil || *data.Wording.Visible != "First\n paragraph 🐝" || data.Wording.Alternate == nil || *data.Wording.Alternate != p.Brief.Body ||
		data.Wording.VisibleMedia.ImageDescriptions[0] != "One bee" || data.Wording.ApprovedMedia.ImageDescriptions[0] != "Two bees" {
		t.Fatal("approved and visible fields must reach the agent unmodified")
	}
}
