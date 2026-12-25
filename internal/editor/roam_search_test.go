package editor

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestRoamSearchDecision(t *testing.T) {
	brief := RoamSearchBrief{Interests: []RoamInterest{{"database migration", "network", 4}}, Recent: []RoamInterest{{"cache eviction", "recent", -4}}, Limit: 2}
	const direct = `{"topic":"database migration","kind":"direct","phrase":"database migration"}`
	const adjacent = `{"topic":"database migration","kind":"adjacent","phrase":"migration rollback costs"}`
	const good = `{"queries":[` + direct + `,` + adjacent + `]}`
	output := good
	calls := 0
	ai := OpenAI{Key: "fake-key", transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		raw, _ := io.ReadAll(req.Body)
		for _, s := range []string{"database migration", "cache eviction", "public_search_plan", "adjacent", "Feedback", "-4"} {
			if !strings.Contains(string(raw), s) {
				t.Fatal("missing", s)
			}
		}
		return response(200, ideaEnvelope(output))
	})}
	run := func() ([]string, error) { return ai.PlanDiscussionSearch(context.Background(), brief) }
	terms, err := run()
	if err != nil || !slices.Equal(terms, []string{"database migration", "migration rollback costs"}) {
		t.Fatal(terms, err)
	}
	output = `{"queries":[]}`
	if terms, err = run(); err != nil || len(terms) != 0 {
		t.Fatal(terms, err)
	}
	for _, bad := range []string{"unknown project", "migration Alice Smith", "migration @ad", "migration 2028", "migration www.example.com", "migration private notes", "migration", "database migration"} {
		output = strings.Replace(good, "migration rollback costs", bad, 1)
		if terms, err = run(); err == nil || len(terms) > 0 {
			t.Fatal("unsafe or unrelated public query", terms)
		}
	}
	for _, output = range []string{`{"queries":[` + direct + `]}`, `{"queries":[` + direct + `,` + adjacent + `,` + direct + `]}`, strings.Replace(good, "adjacent", "direct", 1), strings.Replace(good, "database migration", "cache eviction", 1)} {
		if terms, err = run(); err == nil || len(terms) > 0 {
			t.Fatal(terms)
		}
	}
	before := calls
	brief.Interests[0].Topic = "private chat"
	if _, err = run(); err == nil || calls != before {
		t.Fatal("private topic escaped")
	}
	brief.Interests = nil
	if terms, err = run(); err != nil || len(terms) != 0 || calls != before {
		t.Fatal("cold start made a request")
	}
}
