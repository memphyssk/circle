package app

import (
	"context"
	"sync"
	"time"

	"github.com/local/circle/internal/creative"
	"github.com/local/circle/internal/editor"
)

type reactionJudge interface {
	ChooseGiphy(context.Context, editor.CreativeInput, bool, []editor.ReactionPreview) (editor.GiphyChoice, error)
}

// Inspect a small, diverse set of original frames. Only public reaction
// phrases reach GIPHY. Titles are hints, not evidence that a frame works.
func (w *giphyWorker) judgeFrames(ctx context.Context, job *giphyTask, judge reactionJudge) (reactionMedia, string) {
	ctx, cancel := context.WithTimeout(ctx, 32*time.Second)
	defer cancel()
	type candidate struct {
		id, query, label string
		media            reactionMedia
	}
	type batch struct {
		query string
		hits  []creative.Match
	}
	var sets []batch
	for _, query := range job.queries {
		if len(sets) >= 2 {
			break
		}
		sets = append(sets, batch{query: query})
	}
	// Include a general reaction to contrast with literal keyword matches.
	if len(sets) == 2 && sets[0].query != "confused reaction" && sets[1].query != "confused reaction" {
		sets = append(sets, batch{query: "confused reaction"})
	}
	var wg sync.WaitGroup
	for i := range sets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sub, stop := context.WithTimeout(ctx, 6*time.Second)
			defer stop()
			sets[i].hits, _ = w.search(sub, sets[i].query)
		}()
	}
	wg.Wait()
	var list []candidate
	seen := map[string]bool{}
	for rank := 0; rank < 6 && len(list) < 8; rank++ {
		for _, set := range sets {
			if rank >= len(set.hits) || len(list) >= 8 {
				continue
			}
			h := set.hits[rank]
			if seen[h.ID] || job.scores[h.ID] < 0 || !gifID.MatchString(h.ID) {
				continue
			}
			seen[h.ID] = true
			list = append(list, candidate{id: h.ID, query: set.query, label: h.Title})
		}
	}
	for i := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sub, stop := context.WithTimeout(ctx, 6*time.Second)
			defer stop()
			v := &list[i]
			v.media, _ = w.fetch(sub, v.id, "GIPHY reaction", true)
		}()
	}
	wg.Wait()
	var frames []editor.ReactionPreview
	var picks []candidate
	total := 0
	for _, v := range list {
		size := len(v.media.still)
		if size == 0 || size > 1<<20 || total+size > 4<<20 {
			continue
		}
		total += size
		frames = append(frames, editor.ReactionPreview{Label: v.label, Frame: v.media.still})
		picks = append(picks, v)
	}
	if len(frames) == 0 {
		return reactionMedia{}, ""
	}
	choice, err := judge.ChooseGiphy(ctx, job.input, job.still, frames)
	if err != nil {
		return reactionMedia{}, ""
	}
	for _, v := range picks {
		job.scores[v.id] = -100
	}
	if choice.Pick < 1 || choice.Pick > len(picks) || !publishText(choice.Alt, 200) || linkRE.MatchString(choice.Alt) {
		return reactionMedia{}, ""
	}
	v := picks[choice.Pick-1]
	if job.still {
		v.media.alt = choice.Alt
		return v.media, v.query
	}
	m, err := w.fetch(ctx, v.id, choice.Alt, false)
	if err != nil {
		return reactionMedia{}, ""
	}
	return m, v.query
}
