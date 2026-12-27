package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

type fakeInvite func(editor.Brief, []editor.PublicVoice) editor.Invitation

func (f fakeInvite) Invite(_ context.Context, b editor.Brief, people []editor.PublicVoice) (editor.Invitation, error) {
	return f(b, people), nil
}

func TestCreativeConnectionChoiceAndStaleness(t *testing.T) {
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, true)
	cfg := &r.st.Settings
	cfg.AIKey = "fixture"
	b := &r.st.Real
	tags, _, _ := tagFixture()
	b.People, b.Items = tags.People, tags.Items
	b.Items[0].Date = r.clock.Add(-time.Hour).Format(time.RFC3339)
	other := Person{Name: "Tim Park", Profile: "https://www.linkedin.com/in/tim/"}
	o := b.Items[0]
	o.ID = "second"
	o.Profile, o.Author, o.URL = other.Profile, other.Name, li+"feed/update/urn:li:activity:543212345/"
	o.Date = r.clock.Add(-time.Hour * 2).Format(time.RFC3339)
	b.Items = append(b.Items, o)
	b.People = append(b.People, other)
	c := approvalPost()
	c.Title, c.Body = "AI and code review", "What should a code review cover when AI writes the code?"
	question := "how often do you review a passing test?"
	selected, err := r.invite(context.Background(), c, editor.Brief{}, *cfg, fakeInvite(func(brief editor.Brief, people []editor.PublicVoice) editor.Invitation {
		if len(people) != 2 || people[1].Name != other.Name || brief.Previous != c.Body || strings.Contains(fmt.Sprint(people), "Confidential") || strings.Contains(fmt.Sprint(people), "https://") {
			t.Fatal(people, brief)
		}
		return editor.Invitation{Choice: 2, Question: question}
	}))
	if err != nil {
		t.Fatal(err)
	}
	before := c
	if !selected.apply(b, &c, r.clock) || c.MentionName != other.Name || c.MentionQuestion != question || c.Body != before.Body+"\n\n@Tim Park, "+question || strippedMention(c) != before.Body || checkMention(b, c, r.clock) != nil {
		t.Fatal("wrong invitation", c)
	}
	edited := c
	edited.Body = c.Body + " Extra thought."
	if err := setMention(b, &edited, c.MentionURL, r.clock); err != nil || edited.MentionQuestion != "" || generatedInvitation(edited) != "" {
		t.Fatal("treated manual changes as removable", edited)
	}
	b.Items[1].Public = false
	fresh := before
	if selected.apply(b, &fresh, r.clock) || fresh.Body != before.Body || fresh.MentionURL != "" {
		t.Fatal("lost visibility or silently substituted a different contact")
	}
	c.Status, c.ID, c.Rev = "approved", "draft", 1
	b.Cards = []Card{c}
	b.staleSources(r.clock)
	if v := b.Cards[0]; v.Body != before.Body || v.Status != "review" || v.MentionName != "" || v.MentionQuestion != "" || v.Rev != 2 {
		t.Fatal("failed to detach invitation", v)
	}
	noTag, err := r.invite(context.Background(), before, editor.Brief{}, *cfg, fakeInvite(func(_ editor.Brief, _ []editor.PublicVoice) editor.Invitation { return editor.Invitation{} }))
	if err != nil || noTag.apply(b, &fresh, r.clock) || fresh.Body != before.Body {
		t.Fatal("declining a tag should leave the draft alone")
	}
}

func TestCreativeHistoryBoundedByAccountAndContext(t *testing.T) {
	c := approvalPost()
	b := Board{Cards: []Card{c, {Kind: "post", Account: "other", Body: "Wrong account"}, {Kind: "message", Account: c.Account, Body: "Wrong channel"}, {Kind: "post", Account: c.Account, Network: "x", Body: "Wrong network"}}}
	b.Strategy.Posts = map[string]strategyPost{"private": {Network: "", Body: "Private post"}, "public": {Network: "", Public: true, Body: "Public thought."}}
	if got := b.recentWriting(c); !slices.Equal(got, []string{c.Body, "Public thought."}) {
		t.Fatal(got)
	}
	c.Kind = "reply"
	b.Cards = append(b.Cards, Card{Kind: "reply", Account: c.Account, URL: "other", Body: "Another conversation"})
	if got := b.recentWriting(c); len(got) != 0 {
		t.Fatal(got)
	}
	c.Kind = "message"
	if got := b.recentWriting(c); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestCreativePersonalizeBeyondSix(t *testing.T) {
	r, _ := socialRig(t, "reply")
	r.st.Settings.AIKey = "fixture"
	b := &r.st.Real
	original := b.Cards[0]
	for i := 1; i < 8; i++ {
		c := original
		c.URL = fmt.Sprintf("%s?commentUrn=urn:li:comment:(activity:12345678,%d)", fixturePost, 400+i)
		c.EvidenceID = fmt.Sprint(i)
		if err := b.add(c, r.clock); err != nil {
			t.Fatal(err)
		}
	}
	calls := 0
	err := r.personalize(context.Background(), r.clock, r.st.Settings, replyTestWriter(func(brief editor.Brief) editor.Draft {
		calls++
		return editor.Draft{Body: fmt.Sprintf("Could we look at example %d together?", calls)}
	}))
	if err != nil || calls != 8 {
		t.Fatal(calls, err)
	}
	for _, c := range b.Cards {
		if c.Status != "review" || c.Rev != 2 || c.Body == original.Body {
			t.Fatal(c)
		}
	}
}

// Exercise the actual write and Studio commands through an offline writer.
// Even an intentional follow-up with the same wording should reach review,
// where only the owner can approve it.
func TestCreativeDraftAndNewVisualJourney(t *testing.T) {
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, true)
	cfg := &r.st.Settings
	cfg.AIKey = "fixture"
	b := &r.st.Real
	tags, _, _ := tagFixture()
	b.People, b.Items = tags.People, tags.Items
	b.Items[0].Date = r.clock.Add(-time.Hour).Format(time.RFC3339)
	prior := approvalPost()
	prior.Body = "What should a code review cover when AI writes the code?"
	if err := b.add(prior, r.clock); err != nil {
		t.Fatal(err)
	}
	prev := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prev })
	var requests []string
	http.DefaultTransport = overnightHTTP(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		var packet struct {
			Input string
			Text  struct{ Format struct{ Name string } }
		}
		if req.URL.String() != "https://api.openai.com/v1/responses" || json.NewDecoder(req.Body).Decode(&packet) != nil || strings.Contains(packet.Input, "Confidential") || strings.Contains(packet.Input, "private@example.com") {
			t.Fatal("unexpected provider request")
		}
		requests = append(requests, packet.Text.Format.Name)
		var result any
		switch packet.Text.Format.Name {
		case "editorial_draft":
			var brief editor.Brief
			if json.Unmarshal([]byte(packet.Input), &brief) != nil || !slices.Contains(brief.Recent, prior.Body) {
				t.Fatal("missing history", packet.Input)
			}
			d := editor.Local(brief)
			d.Body = prior.Body
			result = d
		case "linkedin_invitation_question":
			if !strings.Contains(packet.Input, "Maya Chen") {
				t.Fatal("no eligible name")
			}
			result = editor.Invitation{Choice: 1, Question: "which tests would you still review by hand?"}
		case "new_visual":
			if !strings.Contains(packet.Input, prior.Body) || strings.Contains(packet.Input, "Maya Chen") || !strings.Contains(packet.Input, "priorIllustration") {
				t.Fatal("missing context or unexpected contact", packet.Input)
			}
			result = editor.Draft{Title: "Green lights", Punchline: "A bug takes the wheel.", ImagePrompt: "A bug drives a car past a green traffic light.", Alt: "A beetle is driving through a green traffic light."}
		default:
			t.Fatal(packet.Text.Format.Name)
		}
		out, _ := json.Marshal(result)
		envelope, _ := json.Marshal(Object{"status": "completed", "output": []Object{{"type": "message", "content": []Object{{"type": "output_text", "text": string(out)}}}}})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(envelope)))}, nil
	})
	if err := r.write(context.Background(), "generate", Params{Title: "AI and code review", Summary: "A review process."}); err != nil {
		t.Fatal(err)
	}
	if len(b.Cards) != 2 {
		t.Fatal("missing draft")
	}
	c := b.Cards[1]
	if c.Status != "review" || !strings.Contains(c.Body, "@Maya Chen, which tests would you still review by hand?") || strippedMention(c) != prior.Body {
		t.Fatal(c.Body)
	}
	r.do(t, "newArt", Params{Live: true, ID: c.ID, Rev: c.Rev})
	changed := b.Cards[1]
	if !strings.Contains(changed.Alt, "A bug takes the wheel.") || changed.Status != "review" || changed.Body != c.Body || changed.Rev != 2 || changed.Approved != 0 || len(requests) != 3 || len(r.frames) > 0 {
		t.Fatal("new visual touched delivery or content", changed.Body, requests)
	}
}
