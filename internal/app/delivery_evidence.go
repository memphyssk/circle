package app

import (
	"encoding/json"
	"strings"

	"github.com/local/circle/internal/editor"
)

// The agent owns identity, wording, media and receipt semantics. The Mac only
// binds a numbered observation to the current read and keeps the transport
// packet bounded.
type visiblePublication struct {
	ID                         int
	URL, Receipt, Text, Detail string
}

func (j *publishJob) candidate(p editor.PublishPage, id int) (visiblePublication, bool) {
	var data struct{ Candidates []visiblePublication }
	var result visiblePublication
	if p.Phase == "" || json.Unmarshal([]byte(p.Evidence), &data) != nil || len(data.Candidates) > 8 {
		return result, false
	}
	seen := false
	for _, c := range data.Candidates {
		if c.ID != id {
			continue
		}
		// Candidate meaning belongs to the delivery agent. The Mac only binds
		// the numbered option to one bounded observation row.
		if seen {
			return result, false
		}
		result, seen = c, true
	}
	if !seen {
		return result, false
	}
	// Identity, destination, wording, media and receipt consistency are all
	// semantic decisions made by the independent agent over this observation.
	return result, true
}

func (j *publishJob) validEvidence(p editor.PublishPage) bool {
	if p.Phase != "" {
		// Confirm choices are semantic decisions made by the agent. The Mac
		// only checks that the target exists in the bounded observation.
		for _, o := range p.Options {
			if o.Action == "confirm" {
				if _, ok := j.candidate(p, o.ID); !ok {
					return false
				}
			}
		}
		return true
	}
	var view struct {
		Draft           json.RawMessage
		Own             []json.RawMessage
		Pending, Direct bool
	}
	if json.Unmarshal([]byte(p.Evidence), &view) != nil || view.Own == nil || len(view.Own) > 8 || len(view.Draft) == 0 {
		return false
	}
	// Draft wording, profile state, recipient identity, media and receipt
	// semantics are agent checks. Keep only the bounded JSON envelope above.
	return true
}

func deliveryUnconfirmed(reason string) string {
	if reason = strings.TrimSpace(reason); reason != "" {
		return clip(reason, 200)
	}
	return "No published result was visible. A retry will look for the earlier delivery first."
}
