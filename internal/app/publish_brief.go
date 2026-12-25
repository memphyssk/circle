package app

import (
	"encoding/json"
	"fmt"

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

func approvedPublishBrief(c Card, cmd Object, link bool) (string, editor.PublishBrief, bool) {
	var invalid editor.PublishBrief
	if cmd["type"] != "execute" || cmd["account"] != c.Account || (c.Network != "" && c.Network != "x") {
		return "", invalid, false
	}
	site, home := "LinkedIn", li+"feed/"
	if c.Network == "x" {
		site, home = "X", xBase+"home"
	}
	kind, format := c.Kind, c.Kind
	u, target, body, author, profile := c.URL, c.Target, c.Body, c.Name, c.Profile
	goal := ""
	brief := editor.PublishBrief{Account: c.Account, Destination: c.URL}
	if raw, present := cmd["referral"]; present || c.Referral != nil {
		tag, ok := raw.(Object)
		r := c.Referral
		if !ok || len(tag) != 2 || r == nil || link || tag["name"] != r.Name || tag["profile"] != r.Profile ||
			cmd["agentic"] != true || cmd["judgment"] != true || c.MentionName != "" || c.MentionURL != "" || c.MentionQuestion != "" ||
			!editor.ValidPublishReferral(c.channel(), kind, c.Account, profile, body, r.Name, r.Profile) {
			return "", invalid, false
		}
		if _, nested := cmd["commentURL"]; nested != (kind == "reply") {
			return "", invalid, false
		}
		for _, key := range []string{"mentionURL", "mentionName", "mentions", "thread", "publish", "imageSHA256", "altText"} {
			if _, mixed := cmd[key]; mixed {
				return "", invalid, false
			}
		}
		brief.ReferralName, brief.ReferralProfile = r.Name, r.Profile
	}
	if link {
		var ok bool
		format, u, target, body, ok = approvedFollowup(c)
		if !ok {
			return "", invalid, false
		}
		kind, author, profile = "comment", c.Account, ""
		if c.Network == "x" {
			profile = c.Account
		}
		brief.Destination = u
		goal = "Add the approved source comment to my verified post"
		if format == "thread" {
			goal = "Continue my thread by replying directly to my last verified entry"
		}
	} else {
		if c.Permalink != "" || len(c.ThreadReceipts) != 0 {
			return "", invalid, false
		}
		switch kind {
		case "post":
			brief.MediaText = c.approvedMediaText()
			format = "image"
			if c.Publish != nil {
				format = c.Publish.Kind
			}
			u, brief.Destination = home, home
			goal = "Publish the approved original post in the home composer"
		case "follow", "connect":
			if c.validateAuthorAction() != nil {
				return "", invalid, false
			}
			target = ""
			goal = "Follow this public account"
			if kind == "connect" {
				goal = "Send this member a connection invitation without a note"
			}
		case "invitation", "message", "reaction":
			if c.Network != "" || !profileRE.MatchString(c.Profile) || c.Profile == c.Account || c.Name == "" {
				return "", invalid, false
			}
			if kind == "reaction" {
				if !postRE.MatchString(u) {
					return "", invalid, false
				}
				goal = "Use only the approved reaction on this LinkedIn post"
			} else {
				u, target = c.Profile, ""
				brief.Destination = c.Profile
				goal = "Send the approved one-to-one LinkedIn message to this member"
				if kind == "invitation" {
					goal = "Invite only this member with the approved personal note"
				}
			}
		case "comment":
			if c.Network == "x" {
				if !xOwnedStatus(u, profile) || profile == c.Account {
					return "", invalid, false
				}
				goal = "Reply directly to this exact public status"
			} else {
				if !postRE.MatchString(u) {
					return "", invalid, false
				}
				goal = "Add a top-level comment to this exact public post"
			}
		case "reply":
			u = commentParent(c.URL)
			if c.Network != "" || u == "" || cmd["commentURL"] != c.URL {
				return "", invalid, false
			}
			goal = "Reply directly to the specified individual comment"
		default:
			return "", invalid, false
		}
	}
	if cmd["kind"] != kind || cmd["url"] != u || cmd["body"] != body || (cmd["thread"] == true) != (format == "thread") {
		return "", invalid, false
	}
	brief.Body, brief.ApprovedAt = body, c.Approved
	if c.Status == "retrying" {
		brief.Retry = c.RetryFrom
	}
	if kind != "post" {
		actor, _ := cmd["profile"].(string)
		profileTarget := kind == "message" || kind == "invitation" || kind == "connect" || kind == "follow"
		if body == "" || target == "" && !profileTarget || cmd["author"] != author || cmd["targetText"] != target || actor != profile {
			return "", invalid, false
		}
		brief.Parent = clip(target, 500)
		if profileTarget {
			brief.Parent = clip(c.Name, 240)
		}
	}
	if c.Network == "x" && kind == "comment" {
		brief.Instruction = goal + " on X. Use the approved status link and the current page to decide where to reply. No recipient heading is required. Send the approved wording once from the approved account."
	} else {
		brief.Instruction = fmt.Sprintf("%s on %s at the approved destination. Verify the signed-in account and target before submitting once.", goal, site)
	}
	return format, brief, true
}
