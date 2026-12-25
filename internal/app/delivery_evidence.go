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
		if seen || strings.TrimSpace(c.Text) == "" {
			return result, false
		}
		result, seen = c, true
	}
	if !seen {
		return result, false
	}
	// Profile actions have no public wording or receipt body. Keep their
	// relationship-state binding in the approval envelope. Publication
	// wording, media and receipt semantics remain agent decisions.
	if j.format == "follow" || j.format == "connect" {
		matched := j.site == "x" && j.format == "follow" && result.Text == "Following" ||
			j.site == "linkedin" && j.format == "connect" && result.Text == "Invitation pending"
		return result, matched && result.URL == j.brief.Destination && result.Receipt == ""
	}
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
	if j.format == "follow" || j.format == "connect" {
		for _, o := range p.Options {
			if o.Action == "connect" && (j.format != "connect" || j.connectChosen) {
				return false
			}
			if o.Action == "submit" && view.Draft[0] != '"' {
				return false
			}
			if o.Action == "submit" || o.Action == "connect" {
				var action string
				if json.Unmarshal(view.Draft, &action) != nil || action != j.brief.Body {
					return false
				}
				if (view.Pending || view.Direct) && !(view.Pending && view.Direct && j.connectChosen && o.Action == "submit") {
					return false
				}
			}
		}
	}
	// Draft wording for public actions and receipt semantics are agent checks.
	return true
}

func deliveryUnconfirmed(reason string) string {
	if reason = strings.TrimSpace(reason); reason != "" {
		return clip(reason, 200)
	}
	return "No published result was visible. A retry will look for the earlier delivery first."
}
