package gmail

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A new message uses a single bare mailbox, never a display name, group,
// quoted address, domain literal, or list. Preserve the exact spelling shown
// for review, including Unicode and plus tags.
func newMailbox(v string) bool {
	if len(v) > 254 || !utf8.ValidString(v) || !plainAddress(v) {
		return false
	}
	local, domain, ok := strings.Cut(v, "@")
	if !ok || len(local) == 0 || len(local) > 64 || !strings.Contains(domain, ".") {
		return false
	}
	for _, r := range local {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || strings.ContainsRune(".!#$%&'*+-/=?^_\x60{|}~", r)) {
			return false
		}
	}
	for _, label := range strings.Split(domain, ".") {
		if len(label) == 0 || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, r := range label {
			if !(unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '-') {
				return false
			}
		}
	}
	return true
}

// This key is only for self-address checks. It is never sent to the provider
// or used to merge contacts. Dots can distinguish two Workspace mailboxes.
func selfMailbox(v string) string {
	local, domain, _ := strings.Cut(strings.ToLower(v), "@")
	local, _, _ = strings.Cut(local, "+")
	if domain == "gmail.com" || domain == "googlemail.com" {
		local = strings.ReplaceAll(local, ".", "")
		domain = "gmail.com"
	}
	return local + "@" + domain
}

// Reject empty-looking text and invisible direction overrides while preserving
// legitimate combined characters, emoji joiners and line breaks in the body.
func reviewable(value string, limit int, multiline bool) bool {
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > limit {
		return false
	}
	visible := false
	for _, r := range value {
		if multiline && (r == '\n' || r == '\r' || r == '\t') {
			continue
		}
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || unicode.Is(unicode.Bidi_Control, r) {
			return false
		}
		if unicode.IsGraphic(r) && !unicode.IsSpace(r) && !unicode.IsMark(r) {
			visible = true
		}
	}
	return visible
}

// ValidateNew checks exactly the same values at card creation and dispatch.
// No MIME headers, address parsing shortcuts, or silent truncation are used.
func ValidateNew(account, to, subject, body string) error {
	if !newMailbox(account) {
		return ErrStale
	}
	if !newMailbox(to) || strings.EqualFold(selfMailbox(account), selfMailbox(to)) {
		return errors.New("enter one recipient email address other than your connected Gmail account")
	}
	if subject != strings.TrimSpace(subject) || !reviewable(subject, 240, false) {
		return errors.New("enter a single-line Gmail subject of up to 240 characters")
	}
	if !reviewable(body, 3000, true) {
		return errors.New("enter a plain-text Gmail message of up to 3,000 characters")
	}
	return nil
}

func receiptID(v string) bool {
	if len(v) == 0 || len(v) > 256 {
		return false
	}
	for _, r := range v {
		if !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

// SendNew sends the approved plain text as a new message. The host persists
// intent and binds the account, recipient, subject and body to an approval.
// The same request and guard are used for every provider continuation. Never
// retry an uncertain send. The ID confirms acceptance, not delivery.
func (c Config) SendNew(ctx context.Context, account, to, subject, body string) (string, error) {
	if err := ValidateNew(account, to, subject, body); err != nil {
		return "", err
	}
	s, err := c.session(ctx, account, true)
	if err != nil {
		return "", err
	}
	check := func() error { return checkSendGuard(ctx) }
	var receipt message
	err = s.call(ctx, "send_message", object{
		"to": []string{to}, "cc": []string{}, "bcc": []string{},
		"subject": subject, "body": body, "includeSignature": false,
	}, &receipt, check)
	if err != nil {
		return "", err
	}
	// The documented result guarantees IDs. If Google also returns any
	// envelope or content fields, contradictory evidence cannot confirm a send.
	if !receiptID(receipt.ID) || !receiptID(receipt.ThreadID) ||
		(receipt.Sender != "" && !strings.EqualFold(receipt.Sender, s.account)) ||
		(receipt.ToRecipients != nil && (len(receipt.ToRecipients) != 1 || !strings.EqualFold(receipt.ToRecipients[0], to))) ||
		len(receipt.CcRecipients)+len(receipt.BccRecipients) > 0 ||
		(receipt.Subject != "" && receipt.Subject != subject) ||
		(receipt.PlaintextBody != "" && receipt.PlaintextBody != body) || contains(receipt.LabelIDs, "DRAFT") {
		return "", ErrUnknown
	}
	return receipt.ID, nil
}
