package app

import (
	"context"
	"errors"
	"fmt"
	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/gmail"
	"strings"
	"time"
)

func (a *Engine) forgetMail(b *Board) error {
	if len(a.busy) != 0 {
		return errors.New("Wait until the current task finishes.")
	}
	b.forgetRelations("Gmail")
	a.st.Settings.Gmail = gmail.Config{}
	a.st.Settings.Email = ""
	for i := range b.Cards {
		v := &b.Cards[i]
		if v.Kind == "email" {
			v.Status = "closed"
			v.Mail = nil
			v.Idea = nil
			v.Memory = nil
			v.Trip = nil
			v.Target = ""
			v.Body = ""
			v.Feedback, v.PreviousBody, v.PreviousComment, v.Reason, v.Result = "", "", "", "", ""
			v.Permalink, v.ApprovedHash = "", ""
			v.Account = ""
			v.Name = ""
			v.URL = ""
			v.Title = "Removed email"
		}
	}
	delete(b.Last, "gmail")
	b.log(a.now(), "Gmail disconnected", "Thread contents removed. Saved people remain in Circle.", "")
	return nil
}
func (a *Engine) mailContext(ctx context.Context, email string) context.Context {
	ctx = gmail.WithTokenUpdate(ctx, func(c gmail.Config) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.mutate(func(s *State, b *Board) error {
			if !s.Live || s.Settings.Email != email || c.Subject != s.Settings.Gmail.Subject {
				return ErrStale
			}
			s.Settings.Gmail = c
			return nil
		})
	})
	return gmail.WithConfirm(ctx, func(message string) bool {
		a.mu.Lock()
		if a.st.Paused || !a.st.Live || a.st.Settings.Email != email {
			a.mu.Unlock()
			return false
		}
		key := id()
		ch := make(chan bool, 1)
		a.prompts[key] = ch
		a.mu.Unlock()
		defer func() { a.mu.Lock(); delete(a.prompts, key); a.mu.Unlock() }()
		a.emit("confirm", Object{"id": key, "message": message})
		select {
		case answer := <-ch:
			return answer
		case <-ctx.Done():
		case <-time.After(2 * time.Minute):
		}
		return false
	})
}
func (a *Engine) mail(ctx context.Context, p Params, connect bool) error {
	a.mu.Lock()
	cfg := a.st.Settings
	paused := a.st.Paused
	a.mu.Unlock()
	if paused {
		return errors.New("Paused.")
	}
	if connect {
		gc := cfg.Gmail
		if p.ClientID != "" {
			if gc.ClientID != p.ClientID {
				gc.ClientSecret = ""
			}
			gc.ClientID = p.ClientID
		}
		if p.Secret != "" {
			gc.ClientSecret = p.Secret
		}
		var v gmail.Config
		var email string
		var err error
		if p.googleAuth != nil {
			v, email, err = p.googleAuth.Mail(ctx, gc, p.Send)
		} else {
			v, email, err = gc.Connect(ctx, p.Send, func(u string) error { a.emit("oauth", u); return nil })
		}
		if err != nil {
			return err
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.mutate(func(s *State, b *Board) error {
			if !s.Live || s.Paused || s.Settings.Email != cfg.Email {
				return ErrStale
			}
			if cfg.Email != "" && cfg.Email != email {
				b.forgetRelations("Gmail")
			}
			s.Settings.Gmail = v
			s.Settings.Email = email
			expireApprovals(b, a.now(), "gmail")
			b.log(a.now(), "Gmail connected", email, "")
			return nil
		})
	}
	if cfg.Email == "" {
		return errors.New("Connect Gmail first.")
	}
	res, err := cfg.Gmail.Search(a.mailContext(ctx, cfg.Email), cfg.Email, "in:inbox newer_than:14d -category:promotions -category:social", 24)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mutate(func(s *State, b *Board) error {
		if !s.Live || s.Settings.Email != cfg.Email {
			return ErrStale
		}
		n := 0
		reserved := b.countDay(day(a.now())).nonPosts
		maxMailSlots := 16
		if cfg.XAccount != "" {
			maxMailSlots -= min(4, cfg.XPosts)
		}
		for k, v := range b.Last {
			if strings.HasPrefix(k, "mail:") && a.now().Sub(time.UnixMilli(v)) > 15*24*time.Hour {
				delete(b.Last, k)
			}
		}
		for _, msg := range res.Messages {
			m := msg
			q := b.person(m.Name, m.From, "")
			b.relationEntry("Gmail", m.ID, m.From, "in", m.Body, m.URL, m.Date)
			if !q.Star || q.Muted || !m.CanReply {
				continue
			}
			seen := false
			for i := range b.Cards {
				x := &b.Cards[i]
				if x.Mail == nil || x.Mail.ThreadID != m.ThreadID {
					continue
				}
				if x.Mail.ID == m.ID {
					seen = true
				} else if x.Status == "review" || x.Status == "approved" {
					x.Status = "closed"
					x.Result = "Gmail conversation changed."
				}
			}
			key := "mail:" + digest([]byte(m.Account+"|"+m.ID))
			if seen || reserved >= maxMailSlots || b.Last[key] > 0 {
				continue
			}
			d := editor.Local(editor.Brief{Kind: "email", Title: m.Subject, Summary: m.Body})
			title := m.Subject
			if title == "" {
				title = "Reply to " + q.Name
			}
			if b.add(Card{Day: day(a.now()), Kind: "email", Account: cfg.Email, Name: m.From, Source: "Gmail", URL: m.URL, Mail: &m, Target: clip(m.Body, 2400), Body: d.Body, Title: title, Reason: "A starred contact has an unanswered message."}, a.now()) == nil {
				n++
				reserved++
				b.Last[key] = a.now().UnixMilli()
			}
		}
		b.Last["gmail"] = a.now().UnixMilli()
		detail := fmt.Sprintf("%d recent threads, %d starred replies drafted, %d known omissions.", len(res.Messages), n, res.Omitted)
		if res.More {
			detail += " More threads available."
		}
		b.log(a.now(), "Gmail checked", detail, "")
		return nil
	})
}
func (a *Engine) sendEmail(ctx context.Context, c Card) (string, string, string) {
	a.mu.Lock()
	cfg := a.st.Settings
	a.mu.Unlock()
	ctx = gmail.WithSendGuard(a.mailContext(ctx, c.Account), func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		v := a.st.Real.card(c.ID)
		return a.st.Live && !a.st.Paused && v != nil && a.st.Real.guardPackage(*v, a.now()) == nil && v.Status == "sending" && v.hash() == c.ApprovedHash && v.Expires > a.now().UnixMilli() && a.st.Settings.Gmail.Subject == cfg.Gmail.Subject && a.st.Settings.Gmail.CanSend && strings.EqualFold(a.st.Settings.Email, c.Account)
	})
	var reference string
	var err error
	if c.newMail() {
		reference, err = cfg.Gmail.SendNew(ctx, c.Account, c.Name, c.Title, c.Body)
	} else if c.Mail != nil {
		reference, err = cfg.Gmail.Send(ctx, *c.Mail, c.Body)
	} else {
		return "failed", "This message has no verified recipient.", ""
	}
	if errors.Is(err, gmail.ErrUnknown) {
		return "unknown", err.Error(), c.URL
	}
	if err != nil {
		return "failed", err.Error(), c.URL
	}
	if c.newMail() {
		return "confirmed", "Gmail accepted the message. Reference " + clip(reference, 80), ""
	}
	return "confirmed", "Gmail accepted the reply. Reference " + clip(reference, 80), c.URL
}
