package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func TestActivityManualAndReplyOnOtherConversations(t *testing.T) {
	r := activityReaderRig(t)
	b := &r.st.Real
	cfg := r.st.Settings
	ctx := context.Background()
	item, err := b.researchSubject(researchParams{Area: "person", ID: "reader"})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	walk := func(_ context.Context, _ Config, _ bool, seed editor.Investigation) (webReport, error) {
		count++
		hints := strings.Join(seed.Activity, " ")
		if !strings.Contains(hints, "disk flushes") || !strings.Contains(hints, "saturated queue") || strings.Contains(hints, "private") || strings.Contains(hints, "current statement") || !strings.Contains(hints, "position unknown") {
			t.Fatalf("missing history for %s: %q", seed.Kind, hints)
		}
		if seed.Kind == "person" {
			return webReport{ActivityInsights: []editor.ActivityInsight{{Text: "Asked if the benchmark covered saturation.", Rows: []int{2}}}}, editor.ErrNoContribution
		}
		return webReport{}, editor.ErrNoContribution
	}
	if err := r.lookupWith(ctx, item, false, nil, walk); err != nil {
		t.Fatal(err)
	}
	saved := b.researchItem(item.Key)
	if saved == nil || saved.Status != "ready" || len(saved.Activity) != 4 || len(saved.ActivityInsights) != 1 || len(saved.writingEvidence()) != 0 || len(saved.Sources) != 0 {
		t.Fatalf("activity-only report %+v", saved)
	}
	o := readerPeerItem("post", r.clock)
	o.Author = "Jamie"
	o.URL = xReaderPeer + "/status/321"
	o.Text = "My current statement about the latency benchmark."
	b.Items = []Observation{o}
	c := Card{Network: "x", Kind: "comment", Name: o.Author, Target: o.Text, URL: o.URL, Profile: o.Profile, Account: xReaderSelf, EvidenceID: o.ID}
	brief := editor.Brief{Kind: c.Kind, Network: c.Network}
	if err := r.researchReplyWith(ctx, cfg, c, &brief, walk); err != nil {
		t.Fatal(err)
	}
	if count != 2 || len(r.frames) != 3 || len(brief.Activity) != 4 || len(brief.Evidence) != 0 || brief.ResearchKey == "" || brief.ResearchKey == item.Key {
		t.Fatalf("wrong background or new tab reads %+v", brief)
	}
	c.ResearchKey = brief.ResearchKey
	revision := b.revisionBrief(c, c, cfg, "Make it concise.", r.clock)
	if !slices.Equal(brief.Activity, revision.Activity) {
		t.Fatal("lost remembered evidence during adjustment")
	}
	b.Research.Off = true
	off := editor.Brief{}
	if err := r.researchReplyWith(ctx, cfg, c, &off, walk); err != nil || len(off.Activity) > 0 || len(r.frames) != 3 || count != 2 {
		t.Fatal("off switch bypassed")
	}
}

func TestActivityTaggedPostUsesSelectedMemberBeforeArt(t *testing.T) {
	r := activityReaderRig(t)
	b := &r.st.Real
	b.Items = []Observation{{ID: "lead", Profile: member, Author: "Jamie", Kind: "post", Text: "What can code review tell us about AI?", Date: r.clock.Add(-time.Hour).Format(time.RFC3339), URL: fixturePost, Public: true}}
	ctx := context.Background()
	const before = "The least useful AI code review is the one you have to review twice."
	const after = "My favorite AI code review test is a saturated queue. Suddenly every timeout is a feature."
	const question = "which deadline would you measure under load?"
	previous := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previous })
	calls := 0
	http.DefaultTransport = overnightHTTP(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		var packet struct{ Input string }
		if req.URL.String() != "https://api.openai.com/v1/responses" || json.NewDecoder(req.Body).Decode(&packet) != nil || strings.Contains(packet.Input, "private context") || strings.Contains(packet.Input, "private@example.org") {
			t.Fatalf("invalid call %q", packet.Input)
		}
		calls++
		var result any
		switch calls {
		case 1, 3:
			var brief editor.Brief
			if json.Unmarshal([]byte(packet.Input), &brief) != nil {
				t.Fatal("missing writer brief")
			}
			d := editor.Local(brief)
			d.Body = before
			if calls == 3 {
				joined := strings.Join(brief.Activity, " ")
				if !strings.Contains(joined, "saturated queue") || !strings.Contains(joined, "disk flushes") || brief.Previous != before || len(brief.Evidence) > 0 {
					t.Fatalf("targeted rewrite missing context %+v", brief)
				}
				d.Body = after
				d.Title = "Queue review"
				d.Punchline = "Timeouts for everyone."
			}
			d.Reason = "A test case that changes a benchmark."
			result = d
		case 2, 4:
			var v struct {
				People []editor.PublicVoice
				Post   string
			}
			if json.Unmarshal([]byte(packet.Input), &v) != nil || len(v.People) != 1 || v.People[0].Name != "Jamie" {
				t.Fatal("wrong candidate", packet.Input)
			}
			q := "what is a useful code review?"
			if calls == 4 {
				if v.Post != after || !strings.Contains(strings.Join(v.People[0].Activity, " "), "saturated queue") {
					t.Fatalf("question not grounded in final draft %+v", v)
				}
				q = question
			}
			result = editor.Invitation{Choice: 1, Question: q}
		default:
			t.Fatalf("unexpected request %d", calls)
		}
		content, _ := json.Marshal(result)
		raw, _ := json.Marshal(Object{"status": "completed", "output": []Object{{"type": "message", "content": []Object{{"type": "output_text", "text": string(content)}}}}})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	})
	if err := r.write(ctx, "generate", Params{Title: "A better AI code review", Source: "Your brief"}); err != nil {
		t.Fatal(err)
	}
	if len(b.Cards) != 1 || calls != 4 || len(r.frames) != 3 {
		t.Fatal("unexpected workflow", len(b.Cards), calls, len(r.frames))
	}
	c := b.Cards[0]
	if c.Status != "review" || c.Body != after+"\n\n@Jamie, "+question || c.MentionURL != member || !strings.Contains(c.Alt, "Queue review") || c.TagResearchKey == "" || c.Approved != 0 {
		t.Fatalf("wrong proposed post: %s, %s, %s", c.Body, c.Alt, c.TagResearchKey)
	}
	if report := b.researchItem(c.TagResearchKey); report == nil || report.Kind != "activity" || len(report.Activity) < 4 {
		t.Fatal("missing tag report")
	}
	if s, _ := json.Marshal(c); strings.Contains(string(s), "disk flushes") {
		t.Fatal("private activity in review payload")
	}
	if brief := b.revisionBrief(c, c, r.st.Settings, "Shorter", r.clock); !brief.Tagged || len(brief.Activity) == 0 {
		t.Fatal("lost tag activity on adjust")
	}
}

func TestActivityOnlyAuthoredReplyEstablishesTagFit(t *testing.T) {
	skipLegacyContract(t)
	b, c, now := tagFixture()
	o := b.Items[0]
	b.Items = nil
	it := researchItem{Status: "ready", At: now.UnixMilli(), Kind: "activity", ActivityOwner: relKey(c.Account)}
	it.Activity = []activityRow{{Kind: "reply", Text: o.Text, Author: o.Author, URL: originalComment, Profile: o.Profile, Date: o.Date, Checked: now.UnixMilli()}}
	b.Research.Items = []researchItem{it}
	if rows := mentionCandidates(&b, c, now); len(rows) != 1 || !strings.Contains(rows[0].Reason, "Public reply") {
		t.Fatalf("did not recognize authored conversation: %+v", rows)
	}
	for _, kind := range []string{"repost", "reaction"} {
		it.Activity[0].Kind = kind
		if len(mentionCandidates(&b, c, now)) != 0 {
			t.Fatal("passive activity made a person taggable")
		}
	}
}
