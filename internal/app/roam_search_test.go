package app

import (
	"context"
	"encoding/json"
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
	skipLegacyContract(t)
	now := time.Now()
	b := Board{Samples: "PrivateCanary", People: []Person{{Note: "PrivateCanary"}}}
	b.Items = []Observation{{Kind: "email", Public: true, Text: "PrivateCanary mailing"}, {Kind: "own", Public: false, Text: "PrivateCanary hidden"}}
	if len(b.discussionSearchBrief(now, true).Interests) != 0 {
		t.Fatal("injected interests")
	}
	b.Mission.Focus = "Database migration"
	b.News = []editor.Story{{Source: "Hacker News", Title: "The Nobel Prize", Published: now}, {Source: "TechCrunch", Title: "PrivateCanary Old", Published: now.Add(-49 * time.Hour)}}
	b.Roam = roamLog{Last: now.UnixMilli(), Queries: []string{"database migration"}, Signals: map[string]roamSignal{"a": {Topic: digest([]byte("database migration")), At: now.UnixMilli(), Useful: true}}}
	sample := b.discussionSearchBrief(now, false)
	raw, _ := json.Marshal(sample)
	if strings.Contains(string(raw), "PrivateCanary") || !strings.Contains(string(raw), "Nobel Prize") || sample.Limit != 2 || len(sample.Recent) != 1 || sample.Recent[0].Feedback <= 0 {
		t.Fatal(string(raw))
	}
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
