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
	// The connected agent owns the evidence decision. The native process keeps
	// only the current phase and the positive option selected by that agent.
	// Parsing candidate meaning here caused profile relationship evidence to be
	// mistaken for a publication receipt and blocked an otherwise valid confirm.
	if p.Phase == "" || id < 1 {
		return visiblePublication{}, false
	}
	return visiblePublication{ID: id}, true
}

func (j *publishJob) validEvidence(p editor.PublishPage) bool {
	if p.Phase != "" {
		var view struct{ Candidates json.RawMessage }
		return json.Unmarshal([]byte(p.Evidence), &view) == nil
	}
	var view struct {
		Draft           json.RawMessage
		Own             []json.RawMessage
		Pending, Direct bool
	}
	if json.Unmarshal([]byte(p.Evidence), &view) != nil || len(view.Own) > 8 {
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
