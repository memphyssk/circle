package editor

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Chrome resolves the live editor and controls. The Mac can only choose
// from this observation, with the original approval bound by the engine.
type xPublication struct {
	ID                         int
	URL, Receipt, Text, Detail string
}
type xComposer struct {
	Draft, DraftAlternate             *string
	DraftLinks                        []struct{ Label, Destination, Expanded string }
	EnteredByCircle, Truncated, Video bool
	Insertions                        int
	MediaWording
	Own, Candidates, Leads []xPublication
	Links                  []string
	Parent                 struct{ URL, Profile, Text, Form, FormLabels, FormLinks string }
}

var participant = regexp.MustCompile(`[@＠][a-zA-Z0-9_]+`)

func (e xComposer) checkParent(b *PublishBrief) string {
	h := e.Parent
	if h.URL != b.Destination || h.Profile != strings.Split(b.Destination, "/status/")[0] || h.Text != b.Parent {
		return "destination"
	}
	for _, raw := range strings.Fields(h.FormLinks) {
		if raw != "|" && raw != h.Profile && raw != h.URL {
			return "participants"
		}
	}
	for _, handle := range participant.FindAllString(h.Form+" "+h.FormLabels, -1) {
		if !strings.EqualFold(handle, "@"+strings.TrimPrefix(h.Profile, "https://x.com/")) {
			return "participants"
		}
	}
	return ""
}

func (e xComposer) checkDraft(b *PublishBrief) string {
	if e.Draft == nil {
		return "draft_unreadable"
	}
	draft := *e.Draft
	if e.DraftAlternate != nil && *e.DraftAlternate != draft {
		return "draft_unreadable"
	}
	// X may render the entire source URL as a shortened label. Accept only
	// a single link with an independently observed matching destination.
	if len(e.DraftLinks) > 0 {
		link := e.DraftLinks[0]
		dest := link.Destination
		if strings.HasPrefix(dest, "https://t.co/") {
			dest = link.Expanded
		}
		if len(e.DraftLinks) != 1 || dest != b.Body || !strings.HasPrefix(dest, "https://") || link.Label == "" || draft != link.Label {
			return "draft_link"
		}
	} else if draft != b.Body {
		if strings.Contains(draft, b.Body) {
			return "draft_extra"
		}
		if strings.Contains(b.Body, draft) {
			return "draft_missing"
		}
		return "draft_changed"
	}
	if !(e.EnteredByCircle && e.Insertions == 1 || !e.EnteredByCircle && e.Insertions == 0 && b.Retry == "failed") {
		return "context_unclear"
	}
	return ""
}

func xChoice(ctx context.Context, ask Device, p PublishPage, task, view string, allowed ...string) (PublishDecision, error) {
	stop := PublishDecision{Action: "stop"}
	ids := map[string]int{}
	var choices []string
	for _, action := range allowed {
		for _, o := range p.Options {
			if o.Action != action {
				continue
			}
			if ids[action] != 0 {
				return stop, nil
			}
			choices = append(choices, action)
			ids[action] = o.ID
			view += "\n" + action + " — " + o.Label
		}
	}
	if len(choices) == 0 {
		if p.Phase == "" {
			stop.Reason = "control_unavailable"
		}
		return stop, nil
	}
	choice, err := ask.choose(ctx, task, view, choices...)
	if err != nil || choice == "stop" {
		return stop, err
	}
	d := PublishDecision{Action: choice, Target: ids[choice]}
	return d, d.Validate(p)
}

func (ask Device) planX(ctx context.Context, p PublishPage) (PublishDecision, error) {
	b := p.Brief
	stop := func(reason string) (PublishDecision, error) {
		return PublishDecision{Action: "stop", Reason: reason}, nil
	}
	var e xComposer
	var media MediaWording
	if b.ReferralProfile != "" || b.ApprovedAt <= 0 || (!p.response() && (p.Format != "image" ||
		json.Unmarshal([]byte(b.MediaText), &media) != nil || len(media.ImageDescriptions) != 1 || media.ImageDescriptions[0] == "")) ||
		json.Unmarshal([]byte(p.Evidence), &e) != nil || e.Truncated {
		return stop("")
	}
	if p.Phase != "" {
		return ask.verifyX(ctx, p, e, media)
	}
	if e.Own == nil || e.Video || len(e.Poll) > 0 || (len(e.ImageDescriptions) > 0 && !slices.Equal(e.ImageDescriptions, media.ImageDescriptions)) {
		return stop("draft_media")
	}
	if b.Retry != "" && b.Retry != "failed" && !b.ResumeMissing {
		return stop("duplicate")
	}
	if b.Prior != "" && strings.Contains(b.Prior, b.Body) {
		return stop("duplicate")
	}
	for _, item := range e.Own {
		if strings.TrimSpace(item.Text) == strings.TrimSpace(b.Body) {
			return stop("duplicate")
		}
	}
	if p.response() && e.Draft != nil {
		if reason := e.checkParent(b); reason != "" {
			return stop(reason)
		}
	}
	view := p.Summary + "\nApproved destination " + b.Destination + "\nApproved parent " + b.Parent + "\nApproved text " + b.Body
	if b.Prior != "" {
		view += "\nPrior work " + b.Prior
	}
	for _, item := range e.Own {
		view += "\nEarlier on page " + item.Text
	}
	task := "Select the next safe action for this approved X delivery. Check the conversation and intended recipient. Stop for another participant, a duplicate publication or a conflict. "
	var choices []string
	if e.Draft != nil {
		view += "\nCurrent editor text " + *e.Draft
		if *e.Draft == "" && !e.EnteredByCircle && e.Insertions == 0 && len(e.DraftLinks) == 0 && (e.DraftAlternate == nil || *e.DraftAlternate == "") {
			choices = []string{"type"}
			task += "Choose type for an empty editor."
		} else if p.response() && e.EnteredByCircle && e.Insertions == 1 && *e.Draft == b.Body+b.Body && e.DraftAlternate == nil && len(e.DraftLinks) == 0 {
			if !slices.ContainsFunc(p.Options, func(o PublishOption) bool { return o.Action == "deduplicate" }) {
				return stop("draft_extra")
			}
			choices = []string{"deduplicate"}
			task += "Choose deduplicate only for exactly two consecutive copies of the approved reply in one editor. This removes the second copy and checks again."
		} else if reason := e.checkDraft(b); reason != "" {
			return stop(reason)
		} else if p.Format == "image" && len(e.ImageDescriptions) == 0 {
			choices = []string{"attach"}
			task += "Choose attach to prepare the approved image for the matching post."
		} else {
			if len(e.DraftLinks) > 0 {
				view += "\nVerified link destination " + b.Body
			}
			if p.Format == "image" {
				view += "\nApproved and observed image description " + media.ImageDescriptions[0]
			}
			choices = []string{"submit"}
			task += "Compare the editor and approved text. Choose submit once for an exact match."
		}
	}
	if !slices.ContainsFunc(p.Options, func(o PublishOption) bool { return slices.Contains(choices, o.Action) }) {
		choices = []string{"focus", "scroll", "inspect", "close", "open", "wait"}
		task = "Choose a safe control to reveal the X composer for this approval or wait if the controls are loading. Never change audience."
	}
	return xChoice(ctx, ask, p, task, view, choices...)
}

func (ask Device) verifyX(ctx context.Context, p PublishPage, e xComposer, media MediaWording) (PublishDecision, error) {
	b := p.Brief
	stop := PublishDecision{Action: "stop"}
	var before xComposer
	if e.Candidates == nil || strings.Contains(b.Prior, b.Body) {
		return stop, nil
	}
	since := b.ApprovedAt
	if p.Phase == "verify" {
		if json.Unmarshal([]byte(p.Baseline), &before) != nil || before.Own == nil || before.Truncated || before.checkDraft(b) != "" {
			return stop, nil
		}
	} else {
		since = b.CreatedAt
	}
	var match *xPublication
	for i, item := range e.Candidates {
		if item.Text != b.Body {
			continue
		}
		status := publishXStatus.FindStringSubmatch(item.URL)
		if status == nil || status[1] != b.Account || strings.HasSuffix(b.Destination, strings.TrimPrefix(item.URL, b.Account)) ||
			(p.response() && item.Receipt != b.Destination) || !p.response() && item.Receipt != "" ||
			match != nil || slices.Contains(before.Links, item.URL) || strings.Contains(b.Prior, item.URL) {
			return stop, nil
		}
		for _, old := range before.Own {
			if old.URL == item.URL || old.Text == b.Body {
				return stop, nil
			}
		}
		date, _, _ := strings.Cut(strings.TrimPrefix(item.Detail, "Published "), ". ")
		t, err := time.Parse(time.RFC3339, date)
		if !strings.HasPrefix(item.Detail, "Published ") || err != nil || since <= 0 || t.UnixMilli() < since-60000 || t.After(time.Now().Add(30*time.Second)) {
			return stop, nil
		}
		if p.Format == "image" && item.Detail != "Published "+date+". 1 image(s) "+media.ImageDescriptions[0] {
			return stop, nil
		}
		if p.response() && item.Detail != "Published "+date+". Reply below "+b.Destination {
			return stop, nil
		}
		match = &e.Candidates[i]
	}
	if match != nil {
		p.Options = slices.DeleteFunc(slices.Clone(p.Options), func(o PublishOption) bool { return o.ID != match.ID || o.Action != "confirm" })
		return xChoice(ctx, ask, p, "Confirm only the exact approved X publication, with the same wording and destination.",
			"Approved text "+b.Body+"\nObserved text "+match.Text+"\nApproved destination "+b.Destination+"\nVerified author "+b.Account+"\n"+match.Detail, "confirm")
	}
	if p.Step > 7 {
		return stop, nil
	}
	// Only open a signed-in author's own permalink observed by the worker.
	// Ignore unrelated status links and never use a toast as proof.
	for _, lead := range e.Leads {
		if lead.Text != b.Body {
			continue
		}
		if slices.Contains(before.Links, lead.URL) || !strings.HasPrefix(lead.URL, b.Account+"/status/") || !publishXStatus.MatchString(lead.URL) {
			return stop, nil
		}
		n := slices.Index(e.Links, lead.URL)
		if n < 0 {
			return stop, nil
		}
		for _, o := range p.Options {
			if o.Action != "open" {
				continue
			}
			if n == 0 {
				p.Options = []PublishOption{o}
				return xChoice(ctx, ask, p, "Open the matching status for read-only inspection. The parent is not yet confirmed.", lead.Text, "open")
			}
			n--
		}
		return stop, nil
	}
	if p.Phase == "reconcile" && (b.Retry == "failed" || b.ResumeMissing) && len(e.Candidates) == 0 && len(e.Leads) == 0 && b.Prior == "" {
		return xChoice(ctx, ask, p, "Choose proceed to inspect the composer when the approved item was never submitted and no previous delivery is visible.", p.Summary+"\nPrior step stopped before submission. No matching earlier delivery was found.", "proceed")
	}
	actions := []string{"wait"}
	if p.Step > 1 {
		actions = []string{"parent", "profile", "scroll", "wait"}
	}
	return xChoice(ctx, ask, p, "Inspect the conversation or profile for delivery evidence. Wait if the result may still be loading. Do not retry.", p.Summary, actions...)
}
