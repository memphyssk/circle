package app

import (
	"encoding/json"

	"github.com/local/circle/internal/editor"
)

// Browser observations describe the page. Only the Mac may describe the task.
// A private delivery includes its approved wording and recipient. Contact
// notes and incoming private correspondence are outside this task.
func publishKind(kind string) bool {
	return kind == "post" || kind == "comment" || kind == "follow" || isSocial(kind)
}
func outreachKind(kind string) bool {
	return kind == "message" || kind == "invitation" || kind == "reaction" || kind == "connect" || kind == "follow"
}

func (j *publishJob) surface() string {
	switch j.format {
	case "comment":
		if j.site == "x" {
			return "Reply"
		}
		return "Comment"
	case "invitation", "connect":
		return "Invitation"
	case "follow":
		return "Follow"
	case "message":
		return "Message"
	case "reaction":
		return "Reaction"
	case "thread", "reply":
		return "Reply"
	default:
		return "Composer"
	}
}

// A thread's head and earlier receipts are outside the static approval hash.
// Require an unbroken chain of our own distinct statuses before binding the
// next step to its persisted immediate parent.
func approvedFollowup(c Card) (format, destination, parent, body string, ok bool) {
	if c.Kind != "post" || c.SourceReceipt != "" || len(c.ThreadReceipts) > len(c.Thread) {
		return
	}
	destination, parent = c.Permalink, c.Body
	switch c.Network {
	case "x":
		if !xOwnedStatus(destination, c.Account) {
			return
		}
		used := map[string]bool{xStatusID(destination): true}
		for i, receipt := range c.ThreadReceipts {
			if !xOwnedStatus(receipt, c.Account) || used[xStatusID(receipt)] {
				return
			}
			used[xStatusID(receipt)] = true
			destination, parent = receipt, c.Thread[i]
		}
		if i := len(c.ThreadReceipts); i < len(c.Thread) {
			return "thread", destination, parent, c.Thread[i], true
		}
	case "":
		if len(c.Thread) > 0 || !postRE.MatchString(destination) {
			return
		}
	default:
		return
	}
	return "comment", destination, parent, c.Comment, c.Comment != ""
}

// Only the approved public identity goes to Chrome. Keep the evidence,
// rationale, contact record and fallback draft on the Mac.
func (c Card) attachReferral(cmd Object) {
	if r := c.Referral; r != nil {
		cmd["referral"] = Object{"name": r.Name, "profile": r.Profile}
	}
}

// Supply only text that the composer exposes for this format. Source
// comments and thread continuations have independent, text-only approvals.
func (c Card) approvedMediaText() string {
	var m editor.MediaWording
	if c.Publish == nil {
		if c.Alt == "" {
			return ""
		}
		m.ImageDescriptions = []string{c.Alt}
	} else {
		switch p := c.Publish; p.Kind {
		case "poll":
			question := p.Question
			if c.Network == "x" {
				question = c.Body
			}
			m.Poll = append([]string{question}, p.Options...)
		case "document":
			m.DocumentTitle = p.Title
		case "gallery":
			for _, image := range p.Assets {
				m.ImageDescriptions = append(m.ImageDescriptions, image.Alt)
			}
		default:
			return ""
		}
	}
	raw, _ := json.Marshal(m)
	return string(raw)
}

func approvedPublishBrief(c Card, cmd Object, _ bool) (string, editor.PublishBrief, bool) {
	return agenticPublishBrief(c, cmd)
}

// agenticPublishBrief deliberately carries the task envelope without making
// browser-side decisions about identity, target, wording, audience, or prior
// delivery. The connected publishing agent makes those decisions from the
// current page observation. This function only keeps the native packet
// bounded and names the service that should receive it.
func agenticPublishBrief(c Card, cmd Object) (string, editor.PublishBrief, bool) {
	var invalid editor.PublishBrief
	if cmd["type"] != "execute" || (c.Network != "" && c.Network != "x") {
		return "", invalid, false
	}
	kind, ok := cmd["kind"].(string)
	if !ok || !publishKind(kind) {
		return "", invalid, false
	}
	account, _ := cmd["account"].(string)
	destination, _ := cmd["url"].(string)
	body, _ := cmd["body"].(string)
	author, _ := cmd["author"].(string)
	profile, _ := cmd["profile"].(string)
	target, _ := cmd["targetText"].(string)
	if len(account) == 0 || len(account) > 2000 || len(destination) == 0 || len(destination) > 2000 ||
		len(body) == 0 || len(body) > 5000 || len(author) > 500 || len(profile) > 2000 || len(target) > 5000 {
		return "", invalid, false
	}
	format := kind
	if kind == "post" {
		format = "image"
		if c.Publish != nil {
			format = c.Publish.Kind
		}
	}
	brief := editor.PublishBrief{
		Account:     account,
		Destination: destination,
		Parent:      target,
		Body:        body,
		ApprovedAt:  c.Approved,
		Instruction: "Use the live page and the connected agent to decide the correct account, target, wording, audience, attachment and delivery outcome. Submit only when the agent judges the current observation appropriate.",
	}
	if profile != "" && brief.Parent == "" {
		brief.Parent = profile
	}
	if c.Referral != nil {
		brief.ReferralName, brief.ReferralProfile = c.Referral.Name, c.Referral.Profile
	}
	if kind == "post" {
		brief.MediaText = c.approvedMediaText()
	}
	return format, brief, true
}
