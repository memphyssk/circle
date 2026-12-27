package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func TestReplyContextMatchesAuthorThreadAndIdentity(t *testing.T) {
	skipLegacyContract(t)
	r, p := socialRig(t, "reply")
	b := &r.st.Real
	cfg := r.st.Settings
	cfg.Style = "Spare prose."
	cfg.XAccount = xReaderSelf
	b.People[0].Star = true
	b.People[0].XProfile = xReaderPeer
	b.LinkedInRun = ProfileRun{Account: fixtureAccount, Built: 1}
	b.LinkedInRun.Reading.Voice = "LinkedIn wit."
	b.XRun = ProfileRun{Account: xReaderSelf, Built: 1}
	b.XRun.Reading.Voice = "X wit."
	b.Samples = "An original LinkedIn example."
	b.XSamples = "My X writing sample."
	b.Items[0].Public = true
	b.Items = append(b.Items,
		Observation{Kind: "comment", URL: postedReply, ID: "peer", Profile: member, Text: "That broke for me too."},
		Observation{Kind: "comment", URL: postedReply, ID: "repeat", Profile: member, Text: "That broke for me too."},
		Observation{Kind: "comment", URL: signalReply, ID: "unrelated", Profile: member, Text: "Different conversation."},
		Observation{Kind: "notification", URL: member, ID: "private", Profile: member, Text: "Private correspondence."})
	c := *b.card(p.ID)
	got := b.revisionBrief(c, c, cfg, "Be concise.", r.clock)
	if !got.Tier1 || !strings.Contains(got.Style, cfg.Style) || !strings.Contains(got.Style, b.LinkedInRun.Reading.Voice) ||
		len(got.Samples) != 1 || got.Samples[0] != b.Samples || len(got.Thread) != 2 || !strings.Contains(got.Thread[0], b.Items[0].Text) ||
		!strings.Contains(got.Thread[1], "Same person: That broke") || got.Feedback != "Be concise." || got.Previous != c.Body {
		t.Fatalf("bad LinkedIn brief: %#v", got)
	}
	for _, s := range []string{"Private", "Different conversation", b.XRun.Reading.Voice, b.XSamples} {
		if strings.Contains(got.Style+strings.Join(got.Thread, "")+strings.Join(got.Samples, ""), s) {
			t.Fatal("foreign context", s)
		}
	}
	b.Items[0].Public = false
	b.enrichReply(&got, c, cfg)
	if len(got.Thread) != 0 {
		t.Fatal("nonpublic parent")
	}
	c.Network, c.Kind, c.Account, c.Profile, c.URL = "x", "comment", xReaderSelf, xReaderPeer, xReaderPost
	b.enrichReply(&got, c, cfg)
	if !got.Tier1 || len(got.Thread) != 0 || !strings.Contains(got.Style, b.XRun.Reading.Voice) || strings.Contains(got.Style, b.LinkedInRun.Reading.Voice) || len(got.Samples) != 1 || got.Samples[0] != b.XSamples {
		t.Fatalf("bad X brief: %#v", got)
	}
	c.Profile = xBase + "different"
	b.enrichReply(&got, c, cfg)
	if got.Tier1 {
		t.Fatal("same display name transferred star")
	}
	c.Account = xBase + "other"
	b.enrichReply(&got, c, cfg)
	if len(got.Samples) != 0 || got.Style != cfg.Style {
		t.Fatal("wrong owner")
	}
}

type stagedReplyWriter func(editor.Brief) (editor.Draft, error)

func (w stagedReplyWriter) Write(_ context.Context, b editor.Brief) (editor.Draft, error) {
	return w(b)
}

func stagedReplyRig(t *testing.T) *approvalRig {
	t.Helper()
	r := newXReaderFixture(t)
	r.st.Settings.AIKey = "fixture"
	r.st.Real.People = []Person{{Name: "Jamie", Profile: member, Star: true, Note: "Private supplier terms"}}
	r.transform = func(cmd Object, resp *Reply) {
		resp.Status = "ok"
		resp.Account = cmd["account"].(string)
		at := r.clock.Add(-time.Hour).Format(time.RFC3339)
		if resp.Account == xReaderSelf {
			resp.Items = []Observation{readerPeerItem("notification", r.clock)}
			return
		}
		resp.Items = []Observation{
			{ID: "owner", Author: "Owner", Profile: fixtureAccount, Kind: "own", Public: true, URL: fixturePost, Text: "The cost of a cold build.", Date: at},
			{ID: "comment", Author: "Jamie", Profile: member, Kind: "comment", URL: originalComment, Text: "What are the build costs?", Date: at},
		}
	}
	ctx := context.Background()
	if err := r.read(ctx, "own", ""); err != nil {
		t.Fatal(err)
	}
	if err := r.readX(ctx, "notifications", ""); err != nil {
		t.Fatal(err)
	}
	if len(r.st.Real.Cards) != 0 {
		t.Fatal("templates exposed on read")
	}
	return r
}

func TestStagedReplyFailureSkipAndRecovery(t *testing.T) {
	skipLegacyContract(t)
	r := stagedReplyRig(t)
	cfg := r.st.Settings
	calls := 0
	errOffline := errors.New("temporary outage")
	err := r.personalize(context.Background(), r.clock, cfg, stagedReplyWriter(func(b editor.Brief) (editor.Draft, error) {
		calls++
		if b.Network == "x" {
			return editor.Draft{}, editor.ErrNoContribution
		}
		if !b.Tier1 || len(b.Thread) != 1 || !strings.Contains(b.Thread[0], "cold build") || b.Previous != "" {
			t.Fatalf("bad automatic brief: %#v", b)
		}
		return editor.Draft{}, errOffline
	}))
	if calls != 2 || !errors.Is(err, errOffline) || len(r.st.Real.Cards) != 0 {
		t.Fatal(err, calls, r.st.Real.Cards)
	}
	var saved State
	if err := r.store.Load(&saved); err != nil || len(saved.Real.Cards) != 0 {
		t.Fatal("persisted stock reply", err)
	}
	const body = "Start with the minutes spent on a cold build."
	w := replyTestWriter(func(b editor.Brief) editor.Draft {
		calls++
		if b.Network == "x" {
			t.Fatal("retried a deliberate pass")
		}
		return editor.Draft{Body: body}
	})
	for range 2 {
		if err := r.personalize(context.Background(), r.clock, cfg, w); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 3 || len(r.st.Real.Cards) != 1 {
		t.Fatal("duplicate or lost candidate", calls, r.st.Real.Cards)
	}
	c := r.st.Real.Cards[0]
	if c.Body != body || c.Status != "review" || c.URL != originalComment || c.Rev != 1 || c.Slot != 1 || c.ApprovedHash != "" {
		t.Fatal(c)
	}
}

func TestStagedReplyStaleOrCanceled(t *testing.T) {
	skipLegacyContract(t)
	for _, change := range []string{"target", "tier", "cancel"} {
		t.Run(change, func(t *testing.T) {
			r := stagedReplyRig(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			err := r.personalizeNetworks(ctx, r.clock, r.st.Settings, replyTestWriter(func(b editor.Brief) editor.Draft {
				calls++
				switch change {
				case "target":
					r.st.Real.Items[1].Text = "Someone edited this."
				case "tier":
					r.st.Real.People[0].Star = false
				case "cancel":
					cancel()
				}
				return editor.Draft{Body: "A clean build removes the cache entirely."}
			}), true, false)
			if calls != 1 || len(r.st.Real.Cards) != 0 || errors.Is(err, context.Canceled) != (change == "cancel") {
				t.Fatal(calls, r.st.Real.Cards, err)
			}
		})
	}
}
