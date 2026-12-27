package app

import (
	"context"
	"github.com/local/circle/internal/editor"
	"strings"
	"testing"
	"time"
)

func TestHubVisibleActionsAndFeedback(t *testing.T) {
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, false)
	r.st.Demo = demo(r.clock)
	v := func() hubState { return r.view()["Hub"].(hubState) }
	before := v()
	total := len(r.st.Demo.Cards)
	seen := map[string]bool{}
	for i, m := range before.Items {
		if m.Key == "" || m.Label == "" || m.ID == "" || m.Score < 1 || m.Score > 99 || i > 0 && m.Score > before.Items[i-1].Score {
			t.Fatal(m)
		}
		seen[m.Area] = true
	}
	if len(before.Items) != 20 || len(seen) < 7 {
		t.Fatal(len(before.Items), seen)
	}
	item := before.Items[0]
	mark := Params{ID: item.Key, Kind: "useful"}
	r.reject(t, "hubMark", Params{ID: "old", Kind: "useful"})
	r.do(t, "hubMark", mark)
	if !v().Items[0].Useful || v().Items[0].Score != min(item.Score+10, 99) {
		t.Fatal("lost feedback")
	}
	mark.Kind = "snooze"
	r.do(t, "hubMark", mark)
	if v().Hidden != 1 || v().Items[0].Key == item.Key {
		t.Fatal("snooze")
	}
	r.do(t, "hubRestore", Params{})
	if v().Hidden != 0 || v().Items[0].Key != item.Key || !v().Items[0].Useful {
		t.Fatal("restore")
	}
	mark.Kind = "hide"
	r.do(t, "hubMark", mark)
	r.reject(t, "hubMark", mark)
	if len(r.st.Demo.Cards) != total || len(r.frames) > 0 {
		t.Fatal("local feedback acted externally")
	}
	r.reject(t, "hubRun", Params{})
	r.reject(t, "hubOptions", Params{Auto: true})
}
func TestHubPrivateBacklogAndFreshEvidence(t *testing.T) {
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, false)
	b := &r.st.Demo
	*b = demo(r.clock)
	v := r.view()["Hub"].(hubState)
	obs := v.Items[1].Key
	d := editor.Discovery{Picks: []editor.OpportunityPick{{ID: obs, Reason: "Fresh discussion", Step: "Check supporting evidence", Boost: 8}, {ID: "stale"}}, Gaps: []editor.Capability{{Title: "Group notes by theme", Why: "Two signals overlap", SourceID: obs}, {Title: "Old idea", SourceID: "stale"}}}
	if err := b.mergeDiscovery(v, d, r.clock); err != nil {
		t.Fatal(err)
	}
	if len(b.Hub.Picks) != 1 || len(b.Hub.Gaps) != 1 || b.Hub.Gaps[0].SourceID != obs {
		t.Fatal("stale result")
	}
	var found bool
	for _, m := range r.view()["Hub"].(hubState).Items {
		if m.Key == obs {
			found = m.Boost == 8 && m.Step != ""
		}
	}
	if !found {
		t.Fatal("missing recommendation")
	}
	r.do(t, "hubOptions", Params{Text: "Reach more engineers"})
	if len(b.Hub.Picks) != 0 {
		t.Fatal("old goal")
	}
	r.do(t, "hubAdd", Params{Title: "Follow unanswered questions"})
	r.reject(t, "hubAdd", Params{Title: "Follow unanswered questions"})
	r.reject(t, "hubAdd", Params{Title: "do not cross workspaces", Live: true})
	if len(b.Hub.Gaps) != 2 || !b.Hub.Gaps[0].Saved {
		t.Fatal("pin failed")
	}
	k := b.Hub.Gaps[1].Key
	r.do(t, "hubGap", Params{ID: k, Kind: "save"})
	if !b.Hub.Gaps[1].Saved {
		t.Fatal("save failed")
	}
	r.do(t, "hubGap", Params{ID: k, Kind: "remove"})
	if len(b.Hub.Gaps) != 1 || len(r.st.Real.Hub.Gaps) > 0 {
		t.Fatal("workspace isolation")
	}
}
func TestHubLearningAndExpiration(t *testing.T) {
	now := time.Now()
	var b Board
	b.Hub.Areas = map[string]string{"a": "formats", "b": "memory", "c": "ideas"}
	b.Impact.Cards = map[string]impactDecision{"a": {Day: day(now), Status: "confirmed", Approved: 1, Post: "post"}, "b": {Day: day(now), Status: "denied"}, "c": {Day: day(now.AddDate(0, 0, -32)), Status: "denied"}}
	before := b.hubLearning(now)
	b.Impact.Posts = map[string]impactPost{"post": {Reactions: 2}}
	after := b.hubLearning(now)
	if after["formats"] <= before["formats"] || after["memory"] >= 0 || after["ideas"] != 0 {
		t.Fatal(before, after)
	}
	b.Hub.Marks = map[string]hubMark{"old": {Hidden: true, At: now.AddDate(0, 0, -57).UnixMilli()}, "recent": {Until: now.Add(time.Hour).UnixMilli(), At: now.UnixMilli()}}
	b.recordHub(now)
	if len(b.Hub.Marks) != 1 {
		t.Fatal("feedback retention")
	}
	b.recordHub(now.Add(time.Hour))
	if len(b.Hub.Marks) != 0 {
		t.Fatal("snooze expiration")
	}
}

func TestStagedDailyChartAndMeme(t *testing.T) {
	skipLegacyContract(t)
	for _, kind := range []string{"chart", "meme"} {
		r, _ := newApprovalRig(t, false)
		b := &r.st.Demo
		*b = demo(r.clock)
		b.Cards = nil
		it, req, err := b.formatBrief(r.now(), Params{Kind: kind, Format: formatParams{Topic: "Code review"}}, Config{})
		if err != nil {
			t.Fatal(err)
		}
		it.Draft = editor.LocalFormat(req)
		if err = it.finalize(); err != nil {
			t.Fatal(err)
		}
		if err = b.queueFormat(&it, &r.st, r.clock, "", true); err != nil {
			t.Fatal(err)
		}
		b.Formats.Items = append(b.Formats.Items, it)
		c := b.card(it.CardID)
		if !c.Manual {
			t.Fatal("expected pending image")
		}
		p := Params{ID: c.ID, Rev: c.Rev}
		r.reject(t, "approve", p)
		v := publicationFixture(t, "gallery", 1)
		v.Kind = "image"
		finish := publicationUpload(t, r, p, v)
		r.do(t, "mediaFinish", finish)
		c = b.card(it.CardID)
		if c.Manual || c.Publish != nil || b.guardPackage(*c, r.now()) != nil || digest(c.Image) != v.Assets[0].Hash {
			t.Fatal("daily image")
		}
		r.reject(t, "approve", p)
		timeChange := Params{ID: it.ID, Rev: it.Rev, Posts: c.Rev, At: r.clock.Add(time.Hour).UnixMilli()}
		r.do(t, "formatTiming", timeChange)
		r.reject(t, "formatTiming", timeChange)
		if c = b.card(it.CardID); c.At != timeChange.At || c.Rev != p.Rev+2 {
			t.Fatal("time not revision bound")
		}
		r.reject(t, "batch", Params{Selected: []cardKey{{ID: c.ID, Rev: c.Rev}}})
		p.Rev = c.Rev
		r.do(t, "approve", p)
	}
}

type formatRewriteFixture func(editor.FormatBrief) editor.FormatDraft

func (fn formatRewriteFixture) Format(_ context.Context, req editor.FormatBrief) (editor.FormatDraft, error) {
	return fn(req), nil
}
func TestFormatFeedbackRebuildsSameSlot(t *testing.T) {
	skipLegacyContract(t)
	r, f, p := publicationRig(t, true, "x", "poll", true)
	p = publicationReady(t, r, p, publicationFixture(t, "poll", 0))
	f.Feedback = "Ask about maintenance."
	r.st.Settings.AIKey = "offline"
	before := *r.st.Real.card(p.ID)
	r.mu.Lock()
	_, err := r.rewriteFormat(f, r.clock, formatRewriteFixture(func(req editor.FormatBrief) editor.FormatDraft {
		if !strings.Contains(req.Goal, f.Feedback) || !strings.Contains(req.Goal, before.Publish.Question) || req.Network != "x" || len(req.Evidence) != 1 {
			t.Error("missing reviewed context")
		}
		d := editor.LocalFormat(req)
		d.Question = "Which maintenance cost would you measure first?"
		return d
	}))
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	c := r.st.Real.card(p.ID)
	if len(r.st.Real.Cards) != 1 || c.Slot != before.Slot || c.Rev != p.Rev+1 || c.Status != "review" || !c.Manual || c.Publish != nil || c.Feedback != f.Feedback || c.PreviousBody != before.Body || c.Comment != before.Comment || c.Body == before.Body {
		t.Fatal("rewrite changed review authority or failed to rebuild")
	}
	r.reject(t, "approve", p)
}
