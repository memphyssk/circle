package app

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/local/circle/internal/creative"
	"github.com/local/circle/internal/editor"
)

func automaticFixture(t *testing.T) *approvalRig {
	r := newXReaderFixture(t)
	r.giphyOnly = true
	r.st.Real.Last["day"] = r.clock.UnixMilli()
	raw := publicationFixture(t, "video", 0).Assets[0].Data
	r.memes = &giphyWorker{
		search: func(context.Context, string) ([]creative.Match, error) {
			return []creative.Match{{ID: "FirstOne", Title: "Office worker sighs"}, {ID: "SecondOne", Title: "A reaction"}}, nil
		},
		fetch: func(_ context.Context, id, alt string, still bool) (reactionMedia, error) {
			m := reactionMedia{id: id, alt: alt}
			if still {
				m.still = approvalPost().Image
			} else {
				m.clip = raw
			}
			return m, nil
		},
	}
	return r
}
func waitMeme(t *testing.T, a *Engine) {
	t.Helper()
	until := time.Now().Add(20 * time.Second)
	for time.Now().Before(until) {
		a.mu.Lock()
		done := a.memes.active == nil
		a.mu.Unlock()
		if done {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("GIPHY request did not settle")
}
func TestAutomaticGiphyStudioAndFormats(t *testing.T) {
	skipLegacyContract(t)
	r := automaticFixture(t)
	err := r.write(context.Background(), "generate", Params{Live: true, Title: "Reducing the manual checks after automation"})
	if err != nil {
		t.Fatal(err)
	}
	waitMeme(t, r.Engine)
	r.do(t, "formatMake", Params{Live: true, Kind: "meme", Network: "x", Format: formatParams{Topic: "A calendar full of meetings"}})
	waitMeme(t, r.Engine)
	b := &r.st.Real
	if len(b.Cards) != 2 {
		t.Fatal("missing review drafts")
	}
	for _, c := range b.Cards {
		if c.Status != "review" || c.Approved != 0 || c.Publish == nil || c.Publish.Kind != "video" || b.giphyApproval(c) != nil || c.validate() != nil || b.guardPackage(c, r.clock) != nil {
			t.Fatalf("unready card %s / %s", c.Kind, c.FormatID)
		}
	}
	c := b.Cards[0]
	it := b.formatItem(b.Cards[1].FormatID)
	if c.GiphyID != "FirstOne" || it.Motion == nil || it.Motion.Ref != "SecondOne" || !it.Motion.Automatic {
		t.Fatal("expected distinct automatic matches")
	}
	oldRev := it.Rev
	d := it.Draft
	d.Body = "Which calendar entry would you cancel today?"
	r.do(t, "formatSave", Params{Live: true, ID: it.ID, Rev: it.Rev, Format: formatParams{Draft: d}})
	waitMeme(t, r.Engine)
	it = b.formatItem(b.Cards[1].FormatID)
	if it.Rev <= oldRev+1 || it.Motion == nil || b.allowFormat(b.Cards[1], r.clock) != nil || b.Cards[1].Body != d.Body {
		t.Fatal("stale format revision")
	}
}
func TestAutomaticGiphyRetryAndRestart(t *testing.T) {
	skipLegacyContract(t)
	r := automaticFixture(t)
	w := r.memes
	normal := w.search
	w.search = func(context.Context, string) ([]creative.Match, error) { return nil, errors.New("provider outage") }
	r.mu.Lock()
	r.st.Real.Formats.Daily = true
	_, err := r.makeFormat(context.Background(), r.clock, Params{Live: true, Network: "x", Kind: "meme", Format: formatParams{Topic: "Meetings to plan more meetings"}}, true, nil)
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	waitMeme(t, r.Engine)
	c := r.st.Real.Cards[0]
	if !c.giphyPending() || r.st.Real.giphyApproval(c) == nil || w.retries[c.ID].count != 1 {
		t.Fatal("outage lost review or retry")
	}
	w.search = normal
	r.Tick()
	waitMeme(t, r.Engine)
	if r.st.Real.Cards[0].Publish != nil {
		t.Fatal("ignored backoff")
	}
	r.clock = r.clock.Add(25 * time.Second)
	r.Tick()
	waitMeme(t, r.Engine)
	v := r.st.Real.Cards[0]
	if v.Publish == nil || v.At != c.At || v.ID != c.ID || v.Status != "review" || len(w.retries) != 0 {
		t.Fatal("failed automatic recovery")
	}
	// Simulate reopening an older workspace with one ordinary post still awaiting a match.
	r.mu.Lock()
	c = Card{Kind: "post", Network: "x", Account: r.st.Settings.XAccount, Title: "A longer thread", Body: "A closer look at automation costs.", Thread: []string{"How many manual checks remain?"}}
	c.awaitGiphy()
	err = r.st.Real.add(c, r.clock)
	if err == nil {
		err = r.store.Save(&r.st)
	}
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	a, err := NewGIPHY(r.store, func(string, any) {})
	if err != nil {
		t.Fatal(err)
	}
	a.now = r.now
	a.memes.search = normal
	a.memes.fetch = w.fetch
	a.Tick()
	waitMeme(t, a)
	c = a.st.Real.Cards[1]
	if c.GiphyID == "" || len(c.Image) == 0 || c.Publish != nil || c.Status != "review" || c.validate() != nil {
		t.Fatal("thread did not recover with a still")
	}
	if a.st.Real.Cards[0].Rev != v.Rev {
		t.Fatal("already matched post replaced")
	}
}
func TestAutomaticGiphyStaleResults(t *testing.T) {
	skipLegacyContract(t)
	r := automaticFixture(t)
	entered, release := make(chan struct{}), make(chan struct{})
	r.memes.search = func(ctx context.Context, q string) ([]creative.Match, error) {
		close(entered)
		<-release
		return []creative.Match{{ID: "OldMatch", Title: "A stale reaction"}}, nil
	}
	r.mu.Lock()
	err := r.mutate(func(s *State, b *Board) error { return b.add(approvalPost(), r.clock) })
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("did not find legacy card")
	}
	r.mu.Lock()
	c := r.st.Real.Cards[0]
	r.mu.Unlock()
	r.do(t, "deny", Params{Live: true, ID: c.ID, Rev: c.Rev})
	close(release)
	waitMeme(t, r.Engine)
	if v := r.st.Real.Cards[0]; v.Status != "denied" || v.GiphyID != "" || v.Publish != nil {
		t.Fatal("overwrote a later decision")
	}
}
func TestAutomaticGiphyAlternatives(t *testing.T) {
	in := editor.CreativeInput{Topic: "A calendar full of meetings"}
	round := editor.CreativeRound{Ideas: []editor.Concept{{Kind: "gif", Query: "slow clap"}, {Kind: "gif", Query: "happy dance"}, {Kind: "gif", Query: "office eye roll"}}, Reviews: []editor.Judgment{{Decision: "keep"}, {Decision: "keep"}, {Decision: "forced"}}, Pick: 2}
	queries := reactionQueries(in, round)
	if !slices.Equal(queries[:2], []string{"happy dance", "slow clap"}) || slices.Contains(queries, "office eye roll") {
		t.Fatal(queries)
	}
	w := automaticFixture(t).memes
	w.search = func(ctx context.Context, q string) ([]creative.Match, error) {
		if q == "slow clap" {
			return []creative.Match{{ID: "NeverUse", Title: "Unwanted"}, {ID: "Correct", Title: "A slow clap"}}, nil
		}
		return nil, errors.New("no results")
	}
	m, q := w.selectReaction(context.Background(), &giphyTask{queries: queries, scores: map[string]int{"NeverUse": -100}})
	if q != "slow clap" || m.id != "Correct" {
		t.Fatal("no alternate")
	}
	if reactionQueries(in, editor.CreativeRound{})[0] != "office eye roll" {
		t.Fatal("writer unavailable")
	}
}
func TestLiveAutomaticGiphy(t *testing.T) {
	if os.Getenv("CIRCLE_LIVE_GIPHY") != "1" {
		t.Skip("requires GIPHY")
	}
	r := automaticFixture(t)
	r.memes = &giphyWorker{search: creative.Candidates, fetch: getReaction}
	r.do(t, "formatMake", Params{Live: true, Kind: "meme", Network: "x", Format: formatParams{Topic: "Meeting to plan another meeting"}})
	waitMeme(t, r.Engine)
	c := r.st.Real.Cards[0]
	if c.Publish == nil || c.Status != "review" || c.validate() != nil || r.st.Real.giphyApproval(c) != nil {
		t.Fatal("expected automatically matched review")
	}
	t.Log("verified live automatic attachment", c.Publish.Title, c.Publish.Assets[0].Size)
}

type previewJudge struct{ pick int }

func (j previewJudge) ChooseGiphy(_ context.Context, _ editor.CreativeInput, _ bool, v []editor.ReactionPreview) (editor.GiphyChoice, error) {
	if len(v) != 2 || v[0].Label != "Office worker sighs" || v[1].Label != "A reaction" || len(v[1].Frame) == 0 {
		return editor.GiphyChoice{}, errors.New("bad previews")
	}
	return editor.GiphyChoice{Pick: j.pick, Alt: "Someone looks surprised."}, nil
}
func TestAutomaticGiphyFrames(t *testing.T) {
	r := automaticFixture(t)
	for _, still := range []bool{false, true} {
		job := &giphyTask{queries: []string{"office reaction", "looking confused"}, scores: map[string]int{}, still: still}
		m, q := r.memes.judgeFrames(context.Background(), job, previewJudge{2})
		if m.id != "SecondOne" || m.alt != "Someone looks surprised." || q != "office reaction" || still != (len(m.still) > 0) || still == (len(m.clip) > 0) {
			t.Fatal("did not use the inspected asset")
		}
		if m, _ := r.memes.selectReaction(context.Background(), job); m.id != "" {
			t.Fatal("used a rejected preview")
		}
	}
	r.st.Settings.AIKey = "fixture"
	c := approvalPost()
	c.Status, c.ID, c.Day, c.GiphyID = "review", "review-id", day(r.clock), "ManualChoice"
	if r.giphyEligible(&c, r.clock) {
		t.Fatal("manual selection scheduled again")
	}
	c.GiphyQuery = "considering options"
	if !r.giphyEligible(&c, r.clock) {
		t.Fatal("old automatic choice unable to receive visual review")
	}
	c.GiphyChecked = true
	if r.giphyEligible(&c, r.clock) {
		t.Fatal("duplicated visual check")
	}
}

func TestXAutomaticGiphyUsesStillImage(t *testing.T) {
	skipLegacyContract(t)
	r := automaticFixture(t)
	if err := r.write(context.Background(), "generate", Params{Live: true, Network: "x", Title: "Reducing the manual checks after automation"}); err != nil {
		t.Fatal(err)
	}
	waitMeme(t, r.Engine)
	c := r.st.Real.Cards[0]
	if c.Network != "x" || c.GiphyID == "" || len(c.Image) == 0 || c.Publish != nil || c.Status != "review" || c.validate() != nil || r.st.Real.giphyApproval(c) != nil {
		t.Fatalf("X GIPHY post was not prepared as a still image: %+v", c)
	}
}

func TestGiphyFailedUploadNeedsFreshApproval(t *testing.T) {
	skipLegacyContract(t)
	for _, network := range []string{""} {
		r := automaticFixture(t)
		err := r.write(context.Background(), "generate", Params{Live: true, Network: network, Title: "Reducing the manual checks after automation"})
		if err != nil {
			t.Fatal(err)
		}
		waitMeme(t, r.Engine)
		original := r.st.Real.Cards[0]
		original.Status = "failed"
		original.Approved = r.clock.UnixMilli()
		original.Result = "X did not finish processing the video."
		if network == "" {
			original.Result = "Cannot verify the edited LinkedIn video. Media panels 2, drop areas 1, files 0, buttons 4, pictures 0, text fields 0."
		}
		original.RetryFrom = "failed"
		original.ApprovedHash = original.hash()
		original.rememberDelivery()
		if !original.canRecoverGiphy() {
			t.Fatalf("expected recovery (%s)", original.Network)
		}
		for _, change := range []func(*Card){
			func(c *Card) { c.Status = "unknown" },
			func(c *Card) { c.Status = "partial" },
			func(c *Card) { c.Permalink = xReaderPublished },
			func(c *Card) { c.RetryFrom = "unknown" },
			func(c *Card) { c.Body += "!" },
			func(c *Card) { c.Result = "Could not confirm submission." },
		} {
			other := original
			change(&other)
			if other.canRecoverGiphy() {
				t.Fatal("unsafe automatic recovery")
			}
		}
		r.mu.Lock()
		r.st.Real.Cards[0] = original
		r.kickGiphy()
		r.mu.Unlock()
		waitMeme(t, r.Engine)
		c := r.st.Real.Cards[0]
		if c.Status != "review" || c.Rev != original.Rev+1 || c.Approved != 0 || c.ApprovedHash != "" || c.RetrySeal != "" || c.RetryFrom != "" || c.At != 0 || c.Publish != nil || c.GiphyID != original.GiphyID || c.Body != original.Body || c.GiphyQuery != original.GiphyQuery || len(c.Image) == 0 || r.st.Real.giphyApproval(c) != nil || c.validate() != nil {
			t.Fatalf("invalid recovered still %s %s", network, c.Status)
		}
	}
}

func TestAutomaticNativePoll(t *testing.T) {
	skipLegacyContract(t)
	for _, network := range []string{"x", ""} {
		r := automaticFixture(t)
		id, err := r.Handle("formatMake", Params{Live: true, Kind: "poll", Network: network, Format: formatParams{Topic: "Time spent checking automation"}})
		if err != nil {
			t.Fatal(err)
		}
		r.do(t, "formatQueue", Params{Live: true, ID: id.(string), Rev: 1})
		b := &r.st.Real
		it := b.formatItem(id.(string))
		c := b.card(it.CardID)
		if c == nil || c.Manual || c.Status != "review" || c.Publish == nil || c.Publish.Kind != "poll" || c.Publish.Question != it.Draft.Question || !slices.Equal(c.Publish.Options, it.Draft.Options) || b.guardPackage(*c, r.clock) != nil || c.validate() != nil || b.giphyApproval(*c) != nil {
			t.Fatal("poll not ready for review")
		}
		c.Publish.Options[0] = "Changed"
		if it.Draft.Options[0] == "Changed" || b.guardPackage(*c, r.clock) == nil {
			t.Fatal("poll options were not isolated from publication")
		}
	}
}
