package editor

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// Device is the local agent adapter. It receives the same bounded observation
// as the cloud planner and returns a choice. It does not interpret destinations,
// feed labels, drafts, receipts or account state.
type ChoiceRequest struct {
	Task, View string
	Choices    []string
}
type Device func(context.Context, ChoiceRequest) (string, error)

func (ask Device) choose(ctx context.Context, task, view string, choices ...string) (string, error) {
	if ask == nil || len(view) > 12000 || len(task) > 2048 || ctx.Err() != nil {
		return "", errNavDecision
	}
	request := ChoiceRequest{Task: task, View: view, Choices: append([]string(nil), choices...)}
	choice, err := ask(ctx, request)
	if err != nil || ctx.Err() != nil {
		return "", errNavDecision
	}
	for _, offered := range request.Choices {
		if choice == offered {
			return choice, nil
		}
	}
	return "", errNavDecision
}

func controlChoice(action string, id int) string {
	return fmt.Sprintf("%s#%d", action, id)
}

func parseControlChoice(choice string) (string, int, bool) {
	if choice == "stop" || choice == "" {
		return "stop", 0, true
	}
	action, raw, ok := strings.Cut(choice, "#")
	if !ok {
		return choice, 0, true
	}
	id, err := strconv.Atoi(raw)
	return action, id, err == nil && id > 0
}

// navigationChoices exposes the observation's available controls. The agent
// chooses both the operation and the control. No site or goal receives a
// scripted shortcut here.
func navigationChoices(p NavPage) []string {
	choices := []string{"stop"}
	for _, action := range p.actions() {
		if action == "stop" {
			continue
		}
		choices = append(choices, action)
		for _, c := range p.Controls {
			if action == "navigate" && c.Path == "" {
				continue
			}
			if action == "navigate" || action == "open" || action == "inspect" ||
				action == "scrollDown" || action == "scrollUp" || action == "scan" {
				choices = append(choices, controlChoice(action, c.ID))
			}
		}
	}
	return choices
}

func (ask Device) Navigate(ctx context.Context, p NavPage) (NavDecision, error) {
	if err := p.Validate(); err != nil {
		return NavDecision{}, err
	}
	choice, err := ask.choose(ctx,
		"Choose the single next browser action from this observation. You own every semantic decision.",
		p.Summary, navigationChoices(p)...)
	if err != nil {
		return NavDecision{}, err
	}
	action, target, ok := parseControlChoice(choice)
	if !ok {
		return NavDecision{}, errNavDecision
	}
	if action == "navigate" && target > 0 {
		for _, c := range p.Controls {
			if c.ID == target {
				return NavDecision{Action: action, Target: target, Path: c.Path}, nil
			}
		}
	}
	d := NavDecision{Action: action, Target: target}
	if d.Validate(p) != nil {
		return NavDecision{}, errNavDecision
	}
	return d, nil
}

// publishChoices exposes every current browser option. The local agent makes
// the semantic choice. This adapter does not inspect evidence or infer a safe
// subset of options.
func publishChoices(p PublishPage) []string {
	choices := []string{"stop"}
	for _, o := range p.Options {
		choices = append(choices, controlChoice(o.Action, o.ID))
	}
	return choices
}

func (ask Device) PlanPublish(ctx context.Context, p PublishPage) (PublishDecision, error) {
	if err := p.Validate(); err != nil {
		return PublishDecision{}, err
	}
	choice, err := ask.choose(ctx,
		"Choose the single next browser action from this publishing or verification observation. You own every semantic decision.",
		p.Summary, publishChoices(p)...)
	if err != nil {
		return PublishDecision{}, err
	}
	action, target, ok := parseControlChoice(choice)
	if !ok {
		return PublishDecision{}, errPublishDecision
	}
	d := PublishDecision{Action: action, Target: target}
	if d.Validate(p) != nil {
		return PublishDecision{}, errPublishDecision
	}
	return d, nil
}

// sentItem is an evidence record retained for compatibility with stored
// observations. It has no decision logic.
type sentItem struct {
	ID                int
	URL, Text, Detail string
}
