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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestAutomaticGiphyStudioAndFormats")
}
func TestAutomaticGiphyRetryAndRestart(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestAutomaticGiphyRetryAndRestart")
}
func TestAutomaticGiphyStaleResults(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestAutomaticGiphyStaleResults")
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXAutomaticGiphyUsesStillImage")
}

func TestGiphyFailedUploadNeedsFreshApproval(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestGiphyFailedUploadNeedsFreshApproval")
}

func TestAutomaticNativePoll(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestAutomaticNativePoll")
}
