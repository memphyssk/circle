package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
	"github.com/local/circle/internal/threads"
)

func TestDiscussionAgentEvidence(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDiscussionAgentEvidence")
}

type agentSearchFixture struct {
	roamReadFixture
	queries []string
}

func (r *agentSearchFixture) Search(_ context.Context, q string, _ time.Time) ([]sources.RedditHit, error) {
	r.queries = append(r.queries, q)
	return nil, nil
}
func TestDiscussionAgentQueriesAndNoFallback(t *testing.T) {
	for _, mode := range []string{"plan", "error", "abstain"} {
		r := &agentSearchFixture{}
		var meta []string
		terms := []string{"database migration", "migration rollback cost", "cache consistency", "cache recovery"}
		batch := roamBatch{now: time.Now(), terms: []string{"old local query"}, read: r,
			threads: func(_ context.Context, q string, _ time.Time) ([]threads.Match, error) {
				meta = append(meta, q)
				return nil, nil
			},
			planner: func(context.Context, editor.RoamSearchBrief) ([]string, error) {
				if mode == "error" {
					return nil, errors.New("private error")
				}
				if mode == "abstain" {
					return nil, nil
				}
				return terms, nil
			}}
		result := batch.collect(context.Background())
		if mode == "plan" {
			if !slices.Equal(r.queries, terms) || !slices.Equal(meta, terms[:2]) || !slices.Equal(result.queries, terms) {
				t.Fatal(result)
			}
		} else if len(r.queries)+len(meta)+len(result.queries) != 0 || len(result.notices) == 0 || strings.Contains(result.notices[0], "private error") {
			t.Fatal(mode, result)
		}
	}
}
