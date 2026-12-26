package app

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/local/circle/internal/editor"
)

// Raw editor readings are short lived and stay out of State and all log
// rows. Only the Mac inspector can ask for one current card's snapshots.
// All access, including appending a decision, is protected by Engine.mu.
const draftCheckLifetime = 30 * time.Minute
const draftCheckLimit = 8

type draftCapture struct {
	jobID, approval string
	owner           ownerPair
	rev             int
	at              time.Time
	report          draftCheck
}

type draftCheck struct {
	Site, Format, Approved string
	Readings               []draftReading
}

type draftReading struct {
	Step            int
	Visible         *string
	Alternate       *string `json:",omitempty"`
	EnteredByCircle bool
	Insertions      *int `json:",omitempty"`
	FreshRead       bool
	Source          string `json:",omitempty"`
	Action          string
	Reason          string `json:",omitempty"`
}

func (a *Engine) pruneDraftChecks() {
	if len(a.liveLog.checks) == 0 {
		return
	}
	now := a.now()
	for key, saved := range a.liveLog.checks {
		card := a.st.Real.card(key)
		installation := a.st.Settings.Installation
		account := a.st.Settings.Account
		if card != nil && card.Network == "x" {
			installation = a.st.Settings.XInstallation
			account = a.st.Settings.XAccount
		}
		if !a.st.Live || now.Before(saved.at) || now.Sub(saved.at) >= draftCheckLifetime ||
			card == nil || card.Status != "sending" || card.Rev != saved.rev || card.Account != saved.owner.profile || account != saved.owner.profile || installation != saved.owner.installation || card.ApprovedHash != saved.approval {
			delete(a.liveLog.checks, key)
		}
	}
}

// Capture a validated observation before planning. Never keep the parent,
// prior publications, control labels, credentials or other page content.
func (a *Engine) captureDraft(job *publishJob, p editor.PublishPage) {
	if !a.st.Live || p.Phase != "" || p.Format == "reaction" || p.Format == "connect" || p.Format == "follow" || p.Evidence == "" {
		return
	}
	var obs struct {
		Draft, DraftAlternate *string
		EnteredByCircle       bool
		Insertions            *int
		DraftSource           string
	}
	if json.Unmarshal([]byte(p.Evidence), &obs) != nil {
		return
	}
	if obs.Insertions != nil && (*obs.Insertions < 0 || *obs.Insertions > 16) {
		obs.Insertions = nil
	}
	switch obs.DraftSource {
	case "Draft.js text blocks", "editor DOM", "textarea":
	default:
		obs.DraftSource = ""
	}
	if a.liveLog.checks == nil {
		a.liveLog.checks = make(map[string]*draftCapture)
	}
	checks := a.liveLog.checks
	key := job.card.ID
	saved := checks[key]
	if saved == nil || saved.jobID != job.id {
		if saved == nil && len(checks) >= draftCheckLimit {
			var oldest string
			for k, value := range checks {
				if oldest == "" || value.at.Before(checks[oldest].at) {
					oldest = k
				}
			}
			delete(checks, oldest)
		}
		saved = &draftCapture{jobID: job.id, approval: job.card.ApprovedHash, rev: job.card.Rev,
			owner:  ownerPair{job.card.Account, job.installation},
			report: draftCheck{Site: p.Site, Format: p.Format, Approved: job.brief.Body}}
		checks[key] = saved
	}
	saved.at = a.now()
	// The protocol bounds composer observations to 16 steps per job.
	saved.report.Readings = append(saved.report.Readings, draftReading{
		Step: p.Step, Visible: obs.Draft, Alternate: obs.DraftAlternate, EnteredByCircle: obs.EnteredByCircle,
		Insertions: obs.Insertions, FreshRead: p.Rechecking, Source: obs.DraftSource, Action: "pending",
	})
}

func (a *Engine) finishDraftCheck(job *publishJob, p editor.PublishPage, d editor.PublishDecision, failure, concern string) {
	saved := a.liveLog.checks[job.card.ID]
	if p.Phase != "" || saved == nil || saved.jobID != job.id {
		return
	}
	last := &saved.report.Readings[len(saved.report.Readings)-1]
	if last.Step != p.Step {
		return
	}
	last.Action, last.Reason = d.Action, d.StopDetail()
	if failure != "" {
		last.Action, last.Reason = "stop", failure
	} else if concern != "" {
		last.Reason = concern
	}
}

func (a *Engine) readDraftCheck(p Params) (any, error) {
	if p.phone != nil || p.telegram != nil || !p.Live || !a.st.Live {
		return nil, ErrStale
	}
	a.pruneDraftChecks()
	saved := a.liveLog.checks[p.ID]
	card := a.st.Real.card(p.ID)
	installation := a.st.Settings.Installation
	account := a.st.Settings.Account
	if card != nil && card.Network == "x" {
		installation = a.st.Settings.XInstallation
		account = a.st.Settings.XAccount
	}
	if saved == nil || card == nil || saved.rev != p.Rev || card.Status != "sending" || card.Rev != saved.rev || card.Account != saved.owner.profile || account != saved.owner.profile || installation != saved.owner.installation || card.ApprovedHash != saved.approval {
		return nil, ErrStale
	}
	// The native pipe can encode this after releasing mu while the agent
	// finishes its decision. Readings' string and number values are immutable.
	out := saved.report
	out.Readings = slices.Clone(out.Readings)
	return out, nil
}
