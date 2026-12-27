package app

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"testing"

	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/creative"
)

func giphyFixture(t *testing.T) (*approvalRig, Params) {
	t.Helper()
	r := newXReaderFixture(t)
	r.giphyOnly = true
	r.Hello.Version = bridge.TabVersion
	r.st.Real.Last["day"] = r.clock.UnixMilli()
	id, e := r.Handle("formatMake", Params{Live: true, Kind: "meme", Network: "x", Format: formatParams{Topic: "Designing a clearer workflow"}})
	if e != nil {
		t.Fatal(e)
	}
	return r, Params{ID: id.(string), Rev: 1, Posts: 1, Live: true, Kind: "format", Allow: true}
}
func TestGiphyOnly(t *testing.T) {
	skipLegacyContract(t)
	r, p := giphyFixture(t)
	for _, m := range []string{"newArt", "astraImageKey", "formatNapkinBegin", "formatNapkinJob", "formatMusePlan", "formatMuseBegin", "formatClearClip", "formatCover", "mediaClipStart", "mediaStart", "formatQueue"} {
		r.reject(t, m, p)
	}
	for _, k := range []string{"video", "chart", "carousel", "napkin"} {
		r.reject(t, "formatMake", Params{Kind: k, Live: true, Format: formatParams{Topic: "Designing a clearer workflow"}})
	}
	for _, spec := range r.formatView().(formatState).Kinds {
		if !activeFormat(spec.ID) {
			t.Fatal(spec.ID)
		}
	}
	for _, m := range []string{"napkinCreate", "museCreate", "napkinEstimate", "museEstimate"} {
		if _, err := creative.Call(context.Background(), m, true, true, "subject", "6", "office"); err == nil {
			t.Fatal(m)
		}
	}
	p.Data = "https://example.org/fake.gif"
	r.reject(t, "giphyApply", p)
	c := Card{Kind: "post", Body: "The team spent an hour checking the new report."}
	c.awaitGiphy()
	b := &r.st.Real
	if e := c.validate(); e != nil {
		t.Fatal(e)
	}
	if b.giphyApproval(c) == nil {
		t.Fatal("unmatched approved")
	}
	m := reactionMedia{id: "Abc123", alt: "A surprised expression", clip: publicationFixture(t, "video", 0).Assets[0].Data}
	m.apply(&c)
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	if b.giphyApproval(c) != nil || c.Publish == nil || len(c.Image) > 0 {
		t.Fatal("wrong media")
	}
	c.MentionName = "Anyone"
	if c.validate() == nil {
		t.Fatal("tagged clip accepted")
	}
	c.awaitGiphy()
	if c.Publish != nil || !c.needsStill() || b.giphyApproval(c) == nil {
		t.Fatal("stale media")
	}
}
func TestLiveGiphyReview(t *testing.T) {
	if os.Getenv("CIRCLE_LIVE_GIPHY") != "1" {
		t.Skip("requires GIPHY")
	}
	r, p := giphyFixture(t)
	matches, err := creative.Search(context.Background(), "office eye roll")
	if err != nil || len(matches) == 0 {
		t.Fatal(err)
	}
	p.Data = matches[0].ID
	p.Text = "A coworker rolls their eyes."
	r.do(t, "giphyApply", p)
	r.reject(t, "giphyApply", p)
	b := &r.st.Real
	it := b.formatItem(p.ID)
	c := b.card(it.CardID)
	if c == nil || it.Motion == nil || it.Motion.Ref != p.Data || c.Status != "review" || c.Publish == nil || len(c.Image) != 0 || b.giphyApproval(*c) != nil {
		t.Fatal("missing clip")
	}
	if err := b.guardPackage(*c, r.now()); err != nil {
		t.Fatal(err)
	}
	m, err := getReaction(context.Background(), p.Data, p.Text, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = png.DecodeConfig(bytes.NewReader(m.still)); err != nil {
		t.Fatal(err)
	}
	post := Card{Kind: "post", Title: "The extra checks", Body: "How many checklists can one report need?", Account: r.st.Settings.Account}
	post.awaitGiphy()
	if err = b.add(post, r.now()); err != nil {
		t.Fatal(err)
	}
	c = b.card(b.Cards[0].ID)
	if c.FormatID != "" {
		c = &b.Cards[len(b.Cards)-1]
	}
	p.Kind, p.ID, p.Rev = "card", c.ID, c.Rev
	r.do(t, "giphyApply", p)
	c = r.st.Real.card(p.ID)
	if c.GiphyID != p.Data || c.Status != "review" || c.Publish == nil || c.validate() != nil {
		t.Fatal("standalone clip")
	}
}
