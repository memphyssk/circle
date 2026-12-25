package gmail

import (
	"context"
	"errors"
	"net/mail"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// Message is evidence for one incoming message. Body is private and untrusted.
// A candidate can be answered only if it is still last and addressed to us.
type Message struct {
	ID, ThreadID, Account, From, Name, Subject, Body, URL string
	Date                                                  time.Time
	CanReply                                              bool
}

type Result struct {
	Messages []Message
	Omitted  int  // Known provider omissions plus incomplete or inaccessible threads.
	More     bool // Additional pages or a stopped refresh.
}

type guardKey struct{}

// WithSendGuard lets the app reject a write after the network round-trips or
// an interactive prompt. It should recheck the account and card revision,
// current pause state, expiration, and cancellation under the app's lock.
func WithSendGuard(ctx context.Context, valid func() bool) context.Context {
	return context.WithValue(ctx, guardKey{}, valid)
}

func checkSendGuard(ctx context.Context) error {
	if valid, _ := ctx.Value(guardKey{}).(func() bool); valid != nil && !valid() {
		return ErrStale
	}
	return nil
}

type message struct {
	ID, ThreadID, Subject, Sender, Date, PlaintextBody, ViewURL string
	ToRecipients, CcRecipients, BccRecipients, LabelIDs         []string
	AddressDisplayNames                                         []struct{ EmailAddress, DisplayName string }
}

type thread struct {
	ID, ViewURL  string
	Messages     []message
	MessageCount *int
}

type page struct {
	Threads        []thread
	NextPageToken  string
	OmittedContent struct {
		OmittedReasonCounts []struct{ OmittedCount int }
	}
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func plainAddress(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && !strings.ContainsAny(s, "\r\n\x00")
}

func address(s string) (string, string) {
	a, err := mail.ParseAddress(s)
	if err != nil || !plainAddress(a.Address) {
		return "", ""
	}
	return a.Address, a.Name
}

func gmailLink(v string) string {
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "https" || u.Host != "mail.google.com" || u.User != nil {
		return ""
	}
	return v
}

// Gmail returns the thread in chronological order. Ignore forged Date headers
// for ordering. Never let an earlier sender inherit the latest message ID.
func (s *session) latestInbound(ctx context.Context, id string) (Message, error) {
	var t thread
	if id == "" || len(id) > 256 || strings.ContainsAny(id, "\r\n\x00") {
		return Message{}, errInvalid
	}
	err := s.call(ctx, "get_thread", object{"threadId": id, "messageFormat": "PLAIN_TEXT"}, &t, nil)
	if err != nil {
		return Message{}, err
	}
	if t.ID != id || len(t.Messages) == 0 || (t.MessageCount != nil && *t.MessageCount != len(t.Messages)) {
		return Message{}, errInvalid
	}
	seen := map[string]bool{}
	for _, m := range t.Messages {
		if m.ID == "" || seen[m.ID] || (m.ThreadID != "" && m.ThreadID != id) {
			return Message{}, errInvalid
		}
		seen[m.ID] = true
	}
	for i := len(t.Messages) - 1; i >= 0; i-- {
		m := t.Messages[i]
		if contains(m.LabelIDs, "DRAFT") || contains(m.LabelIDs, "TRASH") || contains(m.LabelIDs, "SPAM") {
			return Message{}, errInvalid
		}
		if contains(m.LabelIDs, "SENT") {
			continue
		}
		from, name := address(m.Sender)
		if from == "" {
			return Message{}, errInvalid
		}
		if strings.EqualFold(from, s.account) {
			continue
		}
		for _, p := range m.AddressDisplayNames {
			if strings.EqualFold(p.EmailAddress, from) {
				name = p.DisplayName
				break
			}
		}
		date, err := time.Parse(time.RFC3339, m.Date)
		if err != nil || strings.ContainsAny(m.Subject+name, "\r\n\x00") {
			return Message{}, errInvalid
		}
		link := gmailLink(m.ViewURL)
		if link == "" {
			link = gmailLink(t.ViewURL)
		}
		// Avoid replying to group, list, forwarded-alias or Bcc-only mail.
		direct := false
		if len(m.ToRecipients) == 1 && len(m.CcRecipients)+len(m.BccRecipients) == 0 {
			to, _ := address(m.ToRecipients[0])
			direct = strings.EqualFold(to, s.account)
		}
		eligible := direct && i == len(t.Messages)-1 && strings.TrimSpace(m.PlaintextBody) != ""
		return Message{ID: m.ID, ThreadID: id, Account: s.account, From: from, Name: name,
			Subject: m.Subject, Body: m.PlaintextBody, Date: date, URL: link, CanReply: eligible}, nil
	}
	return Message{}, nil // An outgoing-only conversation has no inbound evidence.
}

// Search returns the most recent inbound message per matching thread, including
// already answered messages with CanReply=false. The caller must filter From
// against the desired contact. Gmail search matches at the thread level.
func (c Config) Search(ctx context.Context, account, query string, limit int) (Result, error) {
	var out Result
	if limit <= 0 || strings.TrimSpace(query) == "" {
		return out, errors.New("specify a Gmail search and positive thread limit")
	}
	if limit > 200 {
		limit = 200
	}
	s, err := c.session(ctx, account, false)
	if err != nil {
		return out, err
	}
	var token string
	ids, seen, visited := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for {
		args := object{"query": query, "view": "THREAD_VIEW_IDS_ONLY", "pageSize": min(50, limit-len(ids))}
		if token != "" {
			args["pageToken"] = token
		}
		visited[token] = true
		var p page
		if e := s.call(ctx, "search_threads", args, &p, nil); e != nil {
			out.More = true
			return out, e
		}
		for _, r := range p.OmittedContent.OmittedReasonCounts {
			if r.OmittedCount > 0 {
				out.Omitted += r.OmittedCount
			}
		}
		for _, t := range p.Threads {
			if ids[t.ID] {
				continue
			}
			if len(ids) >= limit {
				out.More = true
				break
			}
			ids[t.ID] = true
			m, e := s.latestInbound(ctx, t.ID)
			if e != nil {
				out.Omitted++
				if e == errInvalid {
					continue
				}
				out.More = true
				return out, e
			}
			if m.ID != "" && !seen[m.ID] {
				out.Messages = append(out.Messages, m)
				seen[m.ID] = true
			}
		}
		token = p.NextPageToken
		if token == "" {
			break
		}
		if len(ids) >= limit || visited[token] || len(visited) >= 20 {
			out.More = true
			break
		}
	}
	return out, nil
}

// Send is for an approved single-recipient card only. The caller must bind the
// reviewed body, evidence, account and time to its approval and persist intent
// before calling. On ErrUnknown reconcile with Gmail instead of resending.
// Success confirms provider acceptance, not delivery.
func (c Config) Send(ctx context.Context, original Message, body string) (string, error) {
	if !original.CanReply || original.ID == "" || original.ThreadID == "" || !plainAddress(original.From) ||
		!plainAddress(original.Account) || strings.EqualFold(original.From, original.Account) ||
		strings.ContainsAny(original.Subject, "\r\n\x00") {
		return "", ErrStale
	}
	if strings.TrimSpace(body) == "" || len(body) > 1<<20 || !utf8.ValidString(body) || strings.ContainsRune(body, 0) {
		return "", errors.New("invalid or empty Gmail reply")
	}
	s, err := c.session(ctx, original.Account, true)
	if err != nil {
		return "", err
	}
	// Recheck immediately before the initial write AND any user-approved
	// continuation. A manual reply during the Google prompt cancels the send.
	check := func() error {
		m, e := s.latestInbound(ctx, original.ThreadID)
		if e == errInvalid {
			return ErrStale
		}
		if e != nil {
			return e
		}
		if !m.CanReply || m.ID != original.ID || m.ThreadID != original.ThreadID ||
			m.From != original.From || m.Subject != original.Subject {
			return ErrStale
		}
		return checkSendGuard(ctx)
	}
	var receipt struct{ ID, ThreadID string }
	err = s.call(ctx, "reply", object{"messageId": original.ID, "body": body,
		"to": []string{original.From}, "cc": []string{}, "bcc": []string{},
		"replyAll": false, "includeSignature": false}, &receipt, check)
	if err != nil {
		return "", err
	}
	if receipt.ID == "" || receipt.ID == original.ID || receipt.ThreadID != original.ThreadID {
		return "", ErrUnknown
	}
	return receipt.ID, nil
}
