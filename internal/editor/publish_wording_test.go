package editor

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestComposerWordingSingleCopy(t *testing.T) {
	skipLegacyContract(t)
	p := responsePublishFixture("x", "comment", pubXSelf, pubXPeer, "Ask @ops_dev.\n\n“Which  test?” 🐝")
	p.Brief.Prior, p.Brief.Retry, p.Brief.ApprovedAt = "Other delivery", "failed", 1234
	p.Brief.ReferralName, p.Brief.ReferralProfile = "ops_dev", "https://x.com/ops_dev"
	p.Evidence = `{"draft":"Ask @ops_dev.\n\n“Which  test?” 🐝","draftAlternate":"Ask @ops_dev. “Which test?” 🐝",
		"enteredByCircle":true,"insertions":1,"draftSource":"Draft.js text blocks","draftLinks":[],"links":[],
		"referral":{"name":"ops_dev","profile":"https://x.com/ops_dev"},"own":[{"text":"An independent prior post"}],
		"approved":"forged","brief":{"body":"forged"},"wording":{"approved":"forged"},"freshRead":false}`
	p.Rechecking = true
	p.Step = 4
	p.Options = []PublishOption{{7, "submit", "Reply"}}
	before, _ := json.Marshal(p)
	raw, err := p.modelInput()
	if err != nil {
		t.Fatal(err)
	}
	var input struct {
		Brief    PublishBrief
		Wording  composerWording
		Evidence map[string]json.RawMessage
	}
	if err := json.Unmarshal(raw, &input); err != nil {
		t.Fatal("composer evidence must be a JSON object", err)
	}
	want := *p.Brief
	want.Body = ""
	if input.Brief != want || bytes.Contains(raw, []byte(`"body":`)) || bytes.Contains(raw, []byte("forged")) {
		t.Fatal("unexpected brief, duplicated wording or page-supplied task")
	}
	w := input.Wording
	if !w.FreshRead || w.Approved != p.Brief.Body || w.Visible == nil || *w.Visible != p.Brief.Body ||
		w.Alternate == nil || *w.Alternate != "Ask @ops_dev. “Which test?” 🐝" || bytes.Count(raw, []byte("Ask @ops_dev")) != 3 {
		t.Fatal("each independently supplied reading must occur once, unmodified")
	}
	for _, key := range []string{"enteredByCircle", "insertions", "draftSource", "draftLinks", "links", "referral", "own"} {
		if input.Evidence[key] == nil {
			t.Errorf("missing independent evidence %s", key)
		}
	}
	after, _ := json.Marshal(p)
	if !bytes.Equal(before, after) || (PublishDecision{Action: "submit", Target: 7}).Validate(p) != nil {
		t.Fatal("model input changed the original referral, approval or browser evidence")
	}
}

func TestComposerMediaWordingSingleCopy(t *testing.T) {
	skipLegacyContract(t)
	for _, tc := range []struct {
		site, format, approved, visible string
		want                            MediaWording
	}{
		{"x", "poll", `{"poll":["Caption","A","B"]}`, `"poll":["Caption","A","B"]`, MediaWording{Poll: []string{"A", "B"}}},
		{"linkedin", "poll", `{"poll":["Question","A","B"]}`, `"poll":["Question","A","B"]`, MediaWording{Poll: []string{"Question", "A", "B"}}},
		{"linkedin", "document", `{"documentTitle":"Paper"}`, `"documentTitle":"Paper"`, MediaWording{DocumentTitle: "Paper"}},
		{"x", "image", `{"imageDescriptions":["Alt"]}`, `"imageDescriptions":["Alt"]`, MediaWording{ImageDescriptions: []string{"Alt"}}},
	} {
		t.Run(tc.site+" "+tc.format, func(t *testing.T) {
			p := publishFixture()
			p.Site, p.Format = tc.site, tc.format
			p.Brief = &PublishBrief{Body: "Caption", MediaText: tc.approved}
			p.Evidence = `{"draft":"Caption","own":[],` + tc.visible + `}`
			raw, err := p.modelInput()
			if err != nil {
				t.Fatal(err)
			}
			var input struct {
				Wording  composerWording
				Evidence map[string]json.RawMessage
			}
			if err := json.Unmarshal(raw, &input); err != nil {
				t.Fatal(err)
			}
			if len(input.Evidence) != 1 || input.Evidence["own"] == nil || bytes.Contains(raw, []byte(`"mediaText"`)) ||
				bytes.Count(raw, []byte("Caption")) != 2 || p.Brief.MediaText != tc.approved {
				t.Fatal("duplicated or modified original media fields")
			}
			for _, m := range []*MediaWording{input.Wording.ApprovedMedia, input.Wording.VisibleMedia} {
				if m == nil || !slices.Equal(m.Poll, tc.want.Poll) || !slices.Equal(m.ImageDescriptions, tc.want.ImageDescriptions) || m.DocumentTitle != tc.want.DocumentTitle {
					t.Fatal("media wording lost or reordered")
				}
			}
		})
	}
}

func TestComposerWordingScope(t *testing.T) {
	for _, phase := range []string{"verify", "reconcile"} {
		p := responsePublishFixture("x", "comment", pubXSelf, pubXPeer, "Approval")
		p.Phase, p.Evidence, p.Baseline = phase, `{"candidates":[]}`, `{"draft":"Approval","own":[]}`
		got, err := p.modelInput()
		want, _ := json.Marshal(p)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatal("verification evidence changed", phase, err)
		}
	}
	for _, phrase := range []string{"wording.approved", "wording.visible", "NEVER additional text", "specific extra words verbatim", "no changed passage", "draft_unreadable"} {
		if !strings.Contains(wordingGuidance, phrase) {
			t.Errorf("missing reviewer guidance %q", phrase)
		}
	}
	if strings.Contains(publishGuidance, "brief.body") || strings.Contains(publishGuidance, "evidence.draft ") {
		t.Fatal("prompt still asks for duplicate text fields")
	}
}
