package app

import (
	"context"
	"encoding/json"
	"github.com/local/circle/internal/editor"
	"strings"
	"testing"
	"time"
)

const member = li + "in/jamie/"
const originalComment = fixturePost + "?commentUrn=urn%3Ali%3Acomment%3A(activity%3A1234567890%2C6565)"
const postedReply = fixturePost + "?commentUrn=urn%3Ali%3Acomment%3A(activity%3A1234567890%2C9898)"

func socialRig(t *testing.T, kind string) (*approvalRig, Params) {
	t.Helper()
	r, _ := newApprovalRig(t, true)
	r.do(t, "person", Params{Live: true, Name: "Jamie", Profile: member, Note: "Private email about pricing"})
	p := Params{Live: true, Name: "Jamie", Profile: member, Kind: kind, Body: "Which test would catch the regression?", ID: r.st.Real.People[0].ID}
	switch kind {
	case "reaction", "reply":
		o := Observation{ID: "observed", Text: "Our accessibility checklist.", Kind: "post", Profile: member, Author: "Jamie", URL: fixturePost}
		if kind == "reply" {
			o.Kind, o.URL, o.Text = "comment", originalComment, "Why test this change?"
			r.st.Real.Items = append(r.st.Real.Items, Observation{ID: "parent", Kind: "own", URL: fixturePost, Profile: fixtureAccount, Text: "We found a bug in production."})
		} else {
			p.Body = "Celebrate"
		}
		r.st.Real.Items = append(r.st.Real.Items, o)
		p.ID, p.URL, p.Summary = o.ID, o.URL, o.Text
	}
	r.do(t, "social", p)
	c := r.check(t, "review", 0)
	if c.Kind != kind || c.Profile != member || c.Body != p.Body {
		t.Fatalf("lost proposal %+v", c)
	}
	r.transform = func(cmd Object, resp *Reply) {
		resp.URL = cmd["url"].(string)
		if kind == "reply" {
			resp.Receipt = postedReply
		}
	}
	return r, Params{ID: c.ID, Rev: 1, Live: true}
}

func TestSocialDispatch(t *testing.T) {
	skipLegacyContract(t)
	for _, kind := range []string{"reaction", "reply", "message", "invitation"} {
		t.Run(kind, func(t *testing.T) {
			r, p := socialRig(t, kind)
			r.do(t, "approve", p)
			c := r.check(t, "confirmed", 1)
			frame := r.frames[0]
			if frame.Object["kind"] != kind || frame.Object["author"] != "Jamie" || frame.Object["profile"] != member || frame.Object["body"] != c.Body || frame.Object["approved"] != c.Approved || frame.persisted.Status != "sending" || frame.persisted.hash() != c.ApprovedHash {
				t.Fatal("wrong or uncommitted action", frame.Object)
			}
			switch kind {
			case "reaction":
				if c.Permalink != fixturePost || frame.Object["targetText"] != c.Target || frame.Object["url"] != c.URL {
					t.Fatal("reaction lost target")
				}
			case "reply":
				if c.Permalink != postedReply || frame.Object["url"] != fixturePost || frame.Object["commentURL"] != originalComment || frame.Object["targetText"] != c.Target {
					t.Fatal("nested reply lost identity")
				}
			default:
				raw, _ := json.Marshal(frame.Object)
				if c.Permalink != member || frame.Object["url"] != member || frame.Object["targetText"] != "" || strings.Contains(string(raw), "Private email") {
					t.Fatal("leaked context or wrong target")
				}
			}
			r.reject(t, "approve", p)
			r.check(t, "confirmed", 1)
		})
	}
}
func TestSocialRejectChangedOrMuted(t *testing.T) {
	skipLegacyContract(t)
	for _, kind := range []string{"reaction", "reply", "message", "invitation"} {
		t.Run(kind, func(t *testing.T) {
			r, p := socialRig(t, kind)
			r.st.Real.People[0].Muted = true
			r.reject(t, "approve", p)
			r.st.Real.People[0].Muted = false
			if len(r.st.Real.Items) > 0 {
				r.st.Real.Items[len(r.st.Real.Items)-1].Text = "changed"
			} else {
				r.st.Real.People[0].Name = "Another member"
			}
			r.reject(t, "approve", p)
			r.check(t, "review", 0)
		})
	}
}
func TestSocialUncertainOutcome(t *testing.T) {
	skipLegacyContract(t)
	for _, kind := range []string{"reaction", "reply", "message", "invitation"} {
		t.Run(kind, func(t *testing.T) {
			r, p := socialRig(t, kind)
			r.transform = func(_ Object, resp *Reply) {
				if kind == "reply" {
					resp.Receipt = strings.ReplaceAll(originalComment, "(", "%28")
				} else {
					resp.URL = li + "in/unknown/"
				}
			}
			r.do(t, "approve", p)
			r.check(t, "unknown", 1)
			r.reject(t, "approve", p)
			r.check(t, "unknown", 1)
		})
	}
}
func TestSocialRejectInvalidEdits(t *testing.T) {
	skipLegacyContract(t)
	for kind, body := range map[string]string{"reaction": "Dislike", "reply": "@Someone else", "invitation": strings.Repeat("x", 201), "message": strings.Repeat("x", 3001)} {
		r, p := socialRig(t, kind)
		p.Body = body
		r.reject(t, "edit", p)
		r.check(t, "review", 0)
	}
}
func TestSignalMessageRecipient(t *testing.T) {
	r, _ := newApprovalRig(t, true)
	o := Observation{Kind: "notification", URL: fixturePost, Author: "Jamie", Profile: member, ID: "promotion", Text: "Jamie was promoted to Managing Director.", Date: r.clock.Add(-time.Hour).Format(time.RFC3339)}
	r.transform = func(cmd Object, x *Reply) {
		if cmd["type"] == "read" {
			x.Status = "ok"
			x.Items = []Observation{o}
		} else {
			x.URL = member
		}
	}
	r.do(t, "read", Params{Live: true, Source: "notifications"})
	c := r.check(t, "review", 1)
	if c.Kind != "message" || c.Profile != member || c.URL != fixturePost {
		t.Fatal("recipient and source were confused")
	}
	r.do(t, "approve", Params{Live: true, ID: c.ID, Rev: c.Rev})
	r.check(t, "confirmed", 2)
	if r.frames[1].Object["url"] != member || r.frames[1].Object["targetText"] != "" {
		t.Fatal("incorrect dispatch")
	}
}

type reactionFixture func([]string, int) []editor.ReactionChoice

func (f reactionFixture) Reactions(_ context.Context, posts []string, _ string, limit int) ([]editor.ReactionChoice, error) {
	return f(posts, limit), nil
}

func TestNetworkProposals(t *testing.T) {
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, true)
	board, _, now := tagFixture()
	r.clock = now
	b := &r.st.Real
	b.People, b.Items = board.People, board.Items
	b.Items[0].Text = "How did the Orbit 2 release go?"
	for i := range 5 {
		item := b.Items[0]
		item.ID = id()
		item.Profile = li + "in/" + string(rune('a'+i)) + "/"
		item.URL = fixturePost[:len(fixturePost)-2] + string(rune('1'+i)) + "/"
		b.Items = append(b.Items, item)
	}
	b.People[0].Muted = true
	calls := 0
	w := reactionFixture(func(posts []string, limit int) []editor.ReactionChoice {
		calls++
		if len(posts) != 5 || limit != 3 || len(b.Cards) != 0 {
			t.Fatal("unexpected shortlist or reaction visible before model choice", posts, limit)
		}
		return []editor.ReactionChoice{
			{Post: 2, Reaction: "Celebrate", Reason: "The author describes a hard-won release."},
			{Post: 1, Reaction: "Like", Reason: "The team shared a practical example."},
			{Post: 4, Reaction: "Support", Reason: "The author describes a setback."},
		}
	})
	run := func() {
		if err := r.suggestReactions(context.Background(), now, r.st.Settings, w); err != nil {
			t.Fatal(err)
		}
	}
	run()
	if calls != 0 || len(b.Cards) != 0 {
		t.Fatal("automatic reaction without a writer")
	}
	r.st.Settings.AIKey = "fixture"
	run()
	run()
	if len(b.Cards) != 3 || calls != 1 || b.Cards[0].Body != "Celebrate" || b.Cards[1].Body != "Like" || b.Cards[2].Body != "Support" || len(r.frames) > 0 {
		t.Fatal("ignored reaction choices or bypassed review", b.Cards)
	}
	for _, c := range b.Cards {
		if c.Profile == b.People[0].Profile || c.Status != "review" || c.Kind != "reaction" {
			t.Fatal("auto-dispatched or included a muted person")
		}
	}
}

func TestCreativeReactionCanSkipAndRecheckEvidence(t *testing.T) {
	skipLegacyContract(t)
	for _, test := range []string{"skip", "muted", "private", "changed"} {
		r, _ := newApprovalRig(t, true)
		b, _, now := tagFixture()
		r.clock = now
		r.st.Real.People, r.st.Real.Items = b.People, b.Items
		r.st.Settings.AIKey = "fixture"
		called := false
		w := reactionFixture(func(posts []string, limit int) []editor.ReactionChoice {
			called = true
			if limit != 1 || len(posts) != 1 || posts[0] != b.Items[0].Text {
				t.Fatal("wrong context")
			}
			switch test {
			case "skip":
				return nil
			case "muted":
				r.st.Real.People[0].Muted = true
			case "private":
				r.st.Real.Items[0].Public = false
			case "changed":
				r.st.Real.Items[0].Text = "This is completely different."
			}
			return []editor.ReactionChoice{{Post: 1, Reaction: "Like", Reason: "The post offers a fresh perspective."}}
		})
		if err := r.suggestReactions(context.Background(), now, r.st.Settings, w); err != nil || !called || len(r.st.Real.Cards) != 0 {
			t.Fatal(test, err)
		}
	}
}
