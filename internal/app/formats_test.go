package app

import (
	"context"
	"github.com/local/circle/internal/editor"
	"strings"
	"testing"
	"time"
)

func TestFormatStudio(t *testing.T) {
	skipLegacyContract(t)
	r, p := newApprovalRig(t, false)
	r.st.Demo = demo(r.now())
	b := &r.st.Demo
	state := b.formatState(r.now())
	if len(state.Items) != 2 || len(state.Picks) < 10 || len(state.Topics) < 2 {
		t.Fatal("demo content", len(state.Items), len(state.Picks), len(state.Topics))
	}
	for _, net := range []string{"", "x"} {
		for _, f := range editor.Formats {
			pp := Params{Kind: f.ID, Network: net, Format: formatParams{Topic: "AI code review", PartnerID: b.People[0].ID, Contribution: "I would test the smallest possible change."}}
			item, brief, err := b.formatBrief(r.now(), pp, Config{})
			if err != nil {
				t.Fatalf("%s %v", f.ID, err)
			}
			item.Draft = editor.LocalFormat(brief)
			if err = item.finalize(); err != nil {
				t.Errorf("%s %s %v", net, f.ID, err)
			}
		}
	}
	p.Kind = "interview"
	p.Format = formatParams{Topic: "AI code review", PartnerID: b.People[0].ID, Contribution: "I would test the smallest possible change."}
	v, err := r.Handle("formatMake", p)
	if err != nil {
		t.Fatal(err)
	}
	p.ID = v.(string)
	p.Rev = 1
	r.reject(t, "formatQueue", p)
	p.Allow = true
	r.do(t, "formatConsent", p)
	p.Rev++
	r.do(t, "formatQueue", p)
	cur := b.formatItem(p.ID)
	c := *b.card(cur.CardID)
	if err = b.allowFormat(c, r.now()); err != nil {
		t.Fatal(err)
	}
	c.Body += " changed"
	if b.allowFormat(c, r.now()) == nil {
		t.Fatal("tampering")
	}
	p.Format.Draft = cur.Draft
	p.Format.Draft.Body = "What other tests would you run first?"
	r.do(t, "formatSave", p)
	cur = b.formatItem(p.ID)
	if cur.Consent || b.allowFormat(*b.card(cur.CardID), r.now()) == nil {
		t.Fatal("editing retained consent")
	}
	r.reject(t, "formatSave", p)
}
func TestManualAndDailyFormats(t *testing.T) {
	skipLegacyContract(t)
	r, p := newApprovalRig(t, false)
	r.st.Demo = demo(r.now())
	p.ID = r.st.Demo.Formats.Items[0].ID
	p.Rev = 1
	r.do(t, "formatQueue", p)
	it := r.st.Demo.formatItem(p.ID)
	c := r.st.Demo.card(it.CardID)
	if !c.Manual || r.st.Demo.allowFormat(*c, r.now()) == nil {
		t.Fatal("unprepared native card")
	}
	p.Allow = true
	r.do(t, "formatDone", p)
	if c.Status != "manual" || c.Permalink != "" {
		t.Fatal("manual completion fabricated a receipt")
	}
	live, _ := newApprovalRig(t, true)
	live.st.Real = demo(live.now())
	live.st.Real.Cards = nil
	live.st.Real.Formats = FormatLog{Daily: true}
	live.st.Settings.Account = fixtureAccount
	live.st.Settings.Posts = 2
	for i := 0; i < 2; i++ {
		if err := live.dailyFormat(context.Background(), live.now()); err != nil {
			t.Fatal(err)
		}
	}
	if len(live.st.Real.Cards) != 1 || live.st.Real.Cards[0].Status != "review" {
		t.Fatal("daily duplicate or missing review")
	}
	live.st.Real.recordFormats(live.now().Add(95 * 24 * time.Hour))
	if len(live.st.Real.Formats.Items) != 0 {
		t.Fatal("history limit")
	}
}

func TestDailyFormatSubjectUsesCurrentPublicEvidence(t *testing.T) {
	skipLegacyContract(t)
	now := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
	var b Board
	old := editor.Story{Title: "Yesterday's release", URL: "https://example.org/older-story", Source: "Fixture", Published: now.Add(-49 * time.Hour)}
	fresh := editor.Story{Title: "New runtime benchmark", URL: "https://example.org/new-story", Source: "Fixture", Published: now.Add(-2 * time.Hour)}
	b.News = []editor.Story{old}
	for _, author := range []string{"a", "b"} {
		item := aggregateFixture(now, author, xBase+author, time.Hour).Observation
		item.Text = "GTA 6 release"
		item.Public = author == "a"
		b.Items = append(b.Items, item)
	}
	sources := b.formatState(now).Sources
	if got, id := b.formatSubject(now, sources, "x"); got != nil || id != "" {
		t.Fatal("private, stale or single author source became a public query", got, id)
	}
	b.News = append(b.News, fresh)
	sources = b.formatState(now).Sources
	if got, id := b.formatSubject(now, sources, "x"); got == nil || got.Kind != "post" || got.Title != fresh.Title || got.URL != fresh.URL || got.Source != fresh.Source || got.Network != "x" || id != "news-"+digest([]byte(fresh.URL)) {
		t.Fatal("lost canonical news metadata", got, id)
	}
	b.Items[1].Public = true
	if got, id := b.formatSubject(now, sources, ""); got == nil || got.Title != "GTA 6 release" || got.Source != "Public network discussion" || got.URL != "" || id != "" {
		t.Fatal("a current trend should take priority without author details", got, id)
	}
}

func TestFormatAdjustKeepsResearchOutsidePublishedText(t *testing.T) {
	skipLegacyContract(t)
	r, f, p := publicationRig(t, true, "x", "poll", true)
	r.st.Settings.AIKey = "offline"
	const finding = "Independent measurements exclude warmup."
	f.Feedback = "Use a sharper premise."
	item := r.st.Real.formatItem(f.ID)
	item.Findings = []string{finding}
	before := item.Comment
	r.mu.Lock()
	_, err := r.rewriteFormat(f, r.clock, formatRewriteFixture(func(req editor.FormatBrief) editor.FormatDraft {
		if len(req.Evidence) != 2 || req.Evidence[1] != finding {
			t.Errorf("missing saved findings in revision: %v", req.Evidence)
		}
		d := editor.LocalFormat(req)
		d.Question = "How would you measure maintenance costs?"
		return d
	}))
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	c := r.st.Real.card(p.ID)
	if c.Comment != before || strings.Contains(c.Body, finding) {
		t.Fatal("research changed the source comment or leaked into the body")
	}
}

func TestDailyFormatSkipsUnsupportedSubject(t *testing.T) {
	r, _ := newApprovalRig(t, true)
	r.st.Real.Cards = nil
	r.st.Real.Formats = FormatLog{Daily: true}
	r.st.Settings.Account = fixtureAccount
	r.st.Settings.Posts = 1
	r.st.Settings.AIKey = "fixture"
	r.st.Real.Items = nil
	// A title containing a handle is ineligible as public research terms.
	// The automatic format should yield its slot without calling the writer.
	r.st.Real.News = []editor.Story{{Title: "Update from @somebody", Source: "Fixture", URL: "https://example.org/blocked", Published: r.now()}}
	if len(r.st.Real.formatState(r.now()).Sources) != 1 {
		t.Fatal("missing public news source")
	}
	if err := r.dailyFormat(context.Background(), r.now()); err != nil || len(r.st.Real.Cards) != 0 || len(r.st.Real.Formats.Items) != 0 || r.busy["formats"] {
		t.Fatal("unresearched format surfaced or blocked other drafts", err)
	}
}
