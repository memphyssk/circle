package editor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// The Mac gets a bounded selection, never an executable command or a model credential.
type ChoiceRequest struct {
	Task, View string
	Choices    []string
}
type Device func(context.Context, ChoiceRequest) (string, error)

func (ask Device) choose(ctx context.Context, task, view string, choices ...string) (string, error) {
	r := ChoiceRequest{task, view, append(choices, "stop")}
	if ask == nil || len(view) > 12000 || len(task) > 2048 || ctx.Err() != nil {
		return "", errNavDecision
	}
	choice, err := ask(ctx, r)
	if err != nil || ctx.Err() != nil || !slices.Contains(r.Choices, choice) {
		return "", errNavDecision
	}
	return choice, nil
}
func (ask Device) Navigate(ctx context.Context, p NavPage) (NavDecision, error) {
	if err := p.Validate(); err != nil {
		return NavDecision{}, err
	}
	var action string
	var err error
	switch p.Goal {
	case "continueFeed":
		action, err = ask.choose(ctx, "Choose scan to collect more items, wait if loading, done if exhausted or stalled.", p.Summary, "scan", "done", "wait")
	case "feed":
		return ask.timeline(ctx, p)
	case "identity":
		menu := "home"
		if p.Site == "linkedin" {
			menu = "self"
		}
		action, err = ask.choose(ctx, "Identify the signed-in profile. Choose done if the account is identified, self for your LinkedIn profile or home for your home timeline.", strings.Split(p.Summary, "Visible page")[0], menu, "done", "wait")
	default:
		target, _, ok := strings.Cut(strings.TrimPrefix(p.Summary, "Requested path "), ". ")
		if !ok || !strings.HasPrefix(p.Summary, "Requested path /") || !readPath(target) {
			return NavDecision{}, errNavPage
		}
		action, err = ask.choose(ctx, "Compare the two strings character by character. Choose same if equal. Choose different if these paths are not identical.", "Current path: "+p.Path+"\nRequested path: "+target, "same", "different")
		switch action {
		case "different":
			action = "target"
		case "same":
			action = "done"
		}
	}
	d := NavDecision{Action: action}
	if err != nil || d.Validate(p) != nil {
		return NavDecision{}, errNavDecision
	}
	return d, nil
}

// Use only browser-verified, read-only feed controls. X keeps both
// timelines on /home. Re-read the selected tab after a switch and bound
// attempts even if a model keeps choosing to wait.
func (ask Device) timeline(ctx context.Context, p NavPage) (NavDecision, error) {
	var d NavDecision
	var e error
	if p.Step > 6 {
		return NavDecision{Action: "stop"}, nil
	}
	if !p.OnTimeline() {
		d.Action, e = ask.choose(ctx, "Choose home to open the network feed from this page.", p.Path, "home", "wait")
	} else {
		const prefix = "Find the network home timeline. Requested view: "
		target, _, _ := strings.Cut(strings.TrimPrefix(p.Summary, prefix), ". ")
		if p.Site == "linkedin" && strings.HasPrefix(p.Summary, prefix) &&
			(target == "Most relevant (Top)" || target == "Most recent") {
			// LinkedIn exposes one verified sort control and, after it is
			// opened, the requested option. Bind the next action to those
			// controls directly so a busy writer cannot turn a ready feed into
			// a false navigation failure.
			desired := "relevant"
			if target == "Most recent" {
				desired = "recent"
			}
			var current, option *NavControl
			for i := range p.Controls {
				c := &p.Controls[i]
				if c.Region != "feed" || c.Path != "" || c.Role != "button" && c.Role != "tab" {
					continue
				}
				view := timelineView(c.Label)
				if view == "" {
					continue
				}
				if c.Selected || strings.Contains(strings.ToLower(c.Label), "(current") || strings.Contains(strings.ToLower(c.Label), "(selected") {
					current = c
				}
				if view == desired {
					option = c
				}
			}
			if current != nil && timelineView(current.Label) == desired && (current.Selected || strings.Contains(strings.ToLower(current.Label), "(current") || strings.Contains(strings.ToLower(current.Label), "(selected")) {
				d.Action = "scan"
				// A current label is fresh agent evidence even when the bridge
				// omitted its Selected bit during a repaint. Use target zero in
				// that case so NavDecision.Validate does not reject a safe read.
				if current.Selected {
					d.Target = current.ID
				}
			} else if option != nil && !option.Selected {
				d.Action, d.Target = "open", option.ID
			} else if current != nil {
				d.Action, d.Target = "open", current.ID
			} else if timelineSummaryView(p.Summary) == desired {
				// A repaint can omit the control while the page summary still
				// reports the selected sort from the same observation. Bind the
				// read to that confirmed lane without asking the model to guess.
				d.Action, d.Target = "scan", 0
			} else {
				d.Action, e = ask.choose(ctx, "Choose scan to start collecting posts from the ready LinkedIn timeline.", "The requested LinkedIn feed view is ready.", "scan")
			}
		} else {
			var tabs []NavControl
			if p.Site == "x" && strings.HasPrefix(p.Summary, prefix) && (target == "Following" || target == "For You") {
				for _, c := range p.Controls {
					if c.Role == "tab" && c.Region == "feed" && c.Path == "" && strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(c.Label), " (selected)"), target) {
						tabs = append(tabs, c)
					}
				}
			}
			if len(tabs) == 0 && p.Site == "x" && strings.HasPrefix(p.Summary, prefix) {
				// X hides the tab strip while scrolling down a long timeline. A
				// home refresh is safe and reveals the selector before scanning.
				d.Action = "home"
			} else if len(tabs) == 1 && !tabs[0].Selected {
				// Selecting the requested read-only timeline tab is deterministic
				// once the browser has exposed the exact control. Waiting here can
				// strand the agent at a later step after a deep scan.
				d.Action = "open"
				d.Target = tabs[0].ID
			} else {
				// The browser checks that the account and feed surface are
				// ready immediately before starting the reader.
				d.Action, e = ask.choose(ctx, "Choose scan to start collecting visible posts from the ready timeline.", "Site: "+p.Site+"\nVerified network timeline ready for a read-only scan.", "scan")
				if len(tabs) == 1 && tabs[0].Selected && d.Action == "scan" {
					d.Target = tabs[0].ID
				}
			}
		}
	}
	if e != nil || d.Validate(p) != nil {
		return NavDecision{}, errNavDecision
	}
	return d, nil
}

func timelineView(label string) string {
	label = strings.ToLower(strings.TrimSpace(label))
	if i := strings.Index(label, "("); i >= 0 {
		label = strings.TrimSpace(label[:i])
	}
	label = strings.TrimPrefix(label, "sort by:")
	label = strings.TrimPrefix(label, "select feed view:")
	label = strings.TrimSpace(strings.TrimSuffix(label, "first"))
	if strings.Contains(label, "relevant") || strings.TrimSpace(label) == "top" {
		return "relevant"
	}
	if strings.Contains(label, "recent") || strings.Contains(label, "latest") {
		return "recent"
	}
	return ""
}

func timelineControlSelected(control *NavControl) bool {
	if control == nil {
		return false
	}
	label := strings.ToLower(strings.TrimSpace(control.Label))
	return control.Selected || strings.Contains(label, "(current") || strings.Contains(label, "(selected") ||
		strings.HasPrefix(label, "select feed view:") || strings.HasPrefix(label, "sort by:")
}

// timelineSummaryView reads only the bounded, agent-produced observation
// summary. The browser observation includes the selected LinkedIn sort here
// even when the control list is temporarily sparse during a repaint.
func timelineSummaryView(summary string) string {
	for _, line := range strings.Split(summary, "\n") {
		if !strings.Contains(strings.ToLower(line), "network feed") {
			continue
		}
		if view := timelineView(line); view != "" {
			return view
		}
	}
	return ""
}

type sentItem struct {
	ID                int
	URL, Text, Detail string
}

// Keep account, recipient, duplicate and receipt guards outside inference.
func (ask Device) PlanPublish(ctx context.Context, p PublishPage) (PublishDecision, error) {
	stop := PublishDecision{Action: "stop"}
	if p.Validate() != nil || p.Brief == nil || p.Brief.Body == "" {
		return stop, errors.New("invalid local delivery")
	}
	if p.Site == "x" {
		return ask.planX(ctx, p)
	}
	if p.Site != "linkedin" || p.Format != "message" {
		return stop, errors.New("unsupported local delivery")
	}
	var e struct {
		ConversationOpen, EnteredByCircle, Truncated bool
		Draft, DraftAlternate                        *string
		Own, Candidates                              []sentItem
	}
	if json.Unmarshal([]byte(p.Evidence), &e) != nil || e.Truncated {
		return stop, nil
	}
	b := p.Brief
	var options []string
	ids := map[string]int{}
	offer := func(o PublishOption) { options = append(options, o.Action); ids[o.Action] = o.ID }
	view := p.Summary
	if p.Phase != "" {
		// Never authorize another submission to settle an ambiguous attempt.
		for _, item := range e.Candidates {
			if item.Text != b.Body || item.URL != b.Destination || !strings.Contains(item.Detail, "Direct recipient "+b.Destination) || !strings.HasPrefix(item.Detail, "Own sent LinkedIn message · ID ") {
				continue
			}
			var before struct{ Own []sentItem }
			if p.Phase == "verify" {
				if json.Unmarshal([]byte(p.Baseline), &before) != nil {
					return stop, nil
				}
				for _, old := range before.Own {
					if old.Detail == item.Detail || old.Text == item.Text {
						return stop, nil
					}
				}
			}
			for _, o := range p.Options {
				if o.Action == "confirm" && o.ID == item.ID {
					if ids["confirm"] != 0 {
						return stop, nil
					}
					offer(o)
					view = "One-to-one recipient verified. Compare the approved text with this observed sent message.\nApproved: " + b.Body + "\nSent: " + item.Text
				}
			}
		}
		if len(options) == 0 && p.Phase == "reconcile" && b.Retry == "failed" && len(e.Candidates) == 0 && b.Prior == "" {
			// A sealed pre-submit failure is safe to resume once. Uncertain
			// outcomes stay in review unless a verified sent item is found.
			for _, o := range p.Options {
				if o.Action == "proceed" {
					offer(o)
				}
			}
			view = "Verified recipient profile. The previous job stopped before submission. No matching earlier delivery was found. Choose proceed to resume checking the conversation before typing."
		}
		if len(options) == 0 && p.Step <= 4 {
			for _, o := range p.Options {
				if o.Action == "wait" {
					offer(o)
				}
			}
		}
	} else {
		for _, old := range e.Own {
			if strings.TrimSpace(old.Text) == strings.TrimSpace(b.Body) {
				return stop, nil
			}
		}
		if e.ConversationOpen && e.Draft != nil {
			view += "\nApproved: " + b.Body + "\nDraft: " + *e.Draft
		}
		for _, o := range p.Options {
			switch o.Action {
			case "open", "scroll":
				if !e.ConversationOpen && !e.EnteredByCircle {
					offer(o)
				}
			case "type":
				if e.ConversationOpen && e.Draft != nil && *e.Draft == "" && !e.EnteredByCircle && (e.DraftAlternate == nil || *e.DraftAlternate == "") {
					offer(o)
				}
			case "submit":
				if e.ConversationOpen && e.Draft != nil && *e.Draft == b.Body && (e.EnteredByCircle || b.Retry == "failed") && (e.DraftAlternate == nil || *e.DraftAlternate == b.Body) {
					offer(o)
				}
			}
		}
		if len(options) == 0 && p.Step <= 8 {
			for _, o := range p.Options {
				if o.Action == "wait" {
					offer(o)
				}
			}
		}
	}
	if len(options) == 0 {
		if p.Phase == "" {
			stop.Reason = "control_unavailable"
		}
		return stop, nil
	}
	for _, o := range p.Options {
		if ids[o.Action] == o.ID {
			view += fmt.Sprintf("\n%s: %s", o.Action, o.Label)
		}
	}
	choice, err := ask.choose(ctx, "Choose the next action for a single approved LinkedIn message. Open the verified conversation. Type into an empty field. Submit only an exact match to the approved wording. Confirm an observed sent message only if the wording matches. Wait for rendering when needed.", view, options...)
	if err != nil || choice == "stop" {
		return stop, err
	}
	d := PublishDecision{Action: choice, Target: ids[choice]}
	return d, d.Validate(p)
}
