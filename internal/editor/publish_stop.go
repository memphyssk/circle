package editor

import (
	"slices"
	"strings"
)

// These are the only diagnostics a composer decision can contribute. Never
// put page text, model output, URLs or draft fragments in the live log.
var publishStops = map[string]string{
	"context_unclear":     "The agent could not establish which conversation the editor belongs to.",
	"draft_unreadable":    "The agent could not read the full draft in the editor.",
	"loading":             "The editor was still updating when the agent checked it.",
	"control_unavailable": "The agent could not find an enabled control for the next step.",
	"draft_changed":       "The agent found a change in the wording of the draft.",
	"draft_missing":       "The agent found missing text in the editor.",
	"draft_extra":         "The agent found extra text in the editor.",
	"draft_number":        "The agent found a changed number or value in the editor.",
	"draft_link":          "The agent found a different link destination in the editor.",
	"draft_mention":       "The agent found a different name or handle in the editor.",
	"draft_media":         "The agent found different wording in the poll, document title or image description.",
	"duplicate":           "The agent found a possible earlier publication of this item.",
	"destination":         "The open conversation differs from the approved destination.",
	"participants":        "The agent saw an unexpected recipient in the reply controls.",
	"audience":            "The selected audience could not be matched to the approval.",
	"account":             "The agent could not confirm the approved publishing account.",
	"challenge":           "The site requested sign-in or a verification step.",
	"media":               "The agent could not confirm the approved attachment or poll.",
	"restricted":          "The site indicated that this action is restricted.",
	"no_progress":         "The available controls could not advance the approved action.",
}

func (d PublishDecision) StopDetail() string {
	if d.Action != "stop" {
		return ""
	}
	return publishStops[d.Reason]
}

// PublishPage.Validate restricts all controls to the relevant phase. Here
// the second decision gets a smaller set still bound to the same view. It
// cannot type, open a composer, submit, or accept a receipt.
func (d PublishDecision) SecondLook(p PublishPage) (PublishPage, bool) {
	if d.Action != "stop" || d.Target != 0 || p.Site != "x" || p.Phase != "" ||
		p.profileAction() || p.Step >= 16 || p.secondLook != "" {
		return PublishPage{}, false
	}
	switch d.Reason {
	case "", "loading", "control_unavailable", "draft_unreadable", "context_unclear":
	default:
		return PublishPage{}, false
	}
	var readOnly []PublishOption
	for _, o := range p.Options {
		switch o.Action {
		case "inspect", "wait", "scroll":
			readOnly = append(readOnly, o)
		}
	}
	p.Options = readOnly
	p.secondLook = d.StopDetail()
	if p.secondLook == "" {
		p.secondLook = "The earlier stop gave no reason. Check for any conflict before choosing a read. If blocked, identify the specific cause."
	}
	return p, len(readOnly) > 0
}

// Only return a known description to the trace. Raw browser errors may
// include the text of the draft or information about the recipient.
func PublishStopSummary(message string) string {
	for _, detail := range publishStops {
		if strings.HasSuffix(message, detail) {
			return detail
		}
	}
	return ""
}

func addPublishReason(schema map[string]any) {
	codes := []string{"none"}
	for code := range publishStops {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	schema["properties"].(map[string]any)["reason"] = map[string]any{"type": "string", "enum": codes}
	schema["required"] = append(schema["required"].([]string), "reason")
}

const secondLookGuidance = `You are considering a single read-only way to get new evidence about an X composer. The original task is unchanged. No browser action has been taken for this step. Only the listed read-only options are available. Choose an option likely to resolve the uncertainty: inspect for additional inline context, scroll for offscreen controls, or wait for a live transition. A new observation will follow. Do not repeat an ineffective action or wait for an optional heading. Stop if no useful read is available, a conflict is visible or the site blocks the task. This turn must never enter text or submit. Your earlier concern was: `
