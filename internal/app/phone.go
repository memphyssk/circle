package app

import (
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"github.com/local/circle/internal/companion"
)

// An ephemeral capability. This object is never part of encrypted board state.
type phoneService interface {
	State() companion.Status
	Confirm(string) error
	Connected() bool
	Close()
}
type phoneSession struct {
	server phoneService
}

func (p *phoneSession) valid() bool { return p != nil && p.server != nil && p.server.Connected() }

func (a *Engine) stopPhone() {
	if a.Phone != nil {
		a.Phone.server.Close()
		a.Phone = nil
	}
}

// The pairing code is returned only to the initiating Mac call. No session
// secrets are included in future state snapshots or Activity.
func (a *Engine) phoneView() any {
	if !a.st.Live {
		return nil
	}
	if a.Phone != nil {
		if status := a.Phone.server.State(); status.Active {
			return status
		}
	}
	return Object{"Active": false, "Addresses": companion.Addresses()}
}

func (a *Engine) phoneCommand(method string, p Params) (any, error) {
	switch method {
	case "phoneStop":
		a.stopPhone()
		a.changed()
		return true, nil
	case "phoneStart":
		if !a.st.Live || a.st.Paused {
			return nil, errors.New("Open the personal workspace and resume the agent to connect an iPhone.")
		}
		if a.Phone != nil && a.Phone.server.State().Active {
			return nil, errors.New("Stop the current phone session before starting another.")
		}
		a.stopPhone()
		session := &phoneSession{}
		srv, pin, err := companion.Start(p.Text, func(r companion.Request) (any, error) { return a.onPhone(session, r) }, a.Notify)
		if err != nil {
			return nil, err
		}
		session.server = srv
		a.Phone = session
		a.changed()
		return Object{"Code": pin, "URL": srv.State().URL}, nil
	case "phoneConfirm":
		if !a.st.Live || a.st.Paused || a.Phone == nil {
			return nil, ErrStale
		}
		if err := a.Phone.server.Confirm(p.Text); err != nil {
			return nil, err
		}
		a.changed()
		return true, nil
	default:
		return nil, errors.New("Unknown iPhone action.")
	}
}

// Explicit projection. Never serialize a whole Card, account config, original
// mail record, saved people, history, samples, jobs or provider errors.
func phoneCard(c Card, loc *time.Location) Object {
	c = c.reviewCopy()
	at := "On approval"
	if c.At > 0 {
		at = time.UnixMilli(c.At).In(loc).Format("Mon 2 Jan · 15:04 MST")
	}
	who := c.Name
	if c.Kind == "email" && c.Mail != nil {
		who = c.Mail.From
	}
	item := Object{
		"ID": c.ID, "Rev": c.Rev, "Channel": c.channel(), "NewMail": c.newMail(), "DirectEditOnly": c.directEditOnly(), "Kind": c.Kind, "Name": who, "Profile": c.Profile, "Account": c.Account,
		"Title": c.Title, "Source": c.Source, "URL": c.URL, "Reason": c.Reason, "Target": c.Target, "Body": c.Body,
		"Comment": c.Comment, "Image": len(c.Image) > 0, "Alt": c.Alt, "Thread": append([]string{}, c.Thread...),
		"MentionName": c.MentionName, "MentionURL": c.MentionURL, "When": at, "Scheduled": c.At > 0,
	}
	if r := c.Referral; r != nil && (c.Kind == "comment" || c.Kind == "reply") {
		item["Referral"] = Object{"Name": r.Name, "Why": r.Why, "Profile": r.Profile, "Source": r.Source}
	}
	return item
}
func phoneKind(c Card) bool {
	if c.Manual || c.FormatID != "" || c.Publish != nil {
		return false
	}
	switch c.Kind {
	case "post", "comment", "message", "reply", "email", "reaction", "invitation", "connect", "follow":
		return true
	}
	return false
}

func (a *Engine) onPhone(session *phoneSession, req companion.Request) (any, error) {
	a.mu.Lock()
	if a.Phone != session || !session.valid() || a.st.Paused || !a.st.Live {
		a.mu.Unlock()
		return nil, ErrStale
	}
	now := a.now()
	today := day(now)
	if req.Action == "queue" {
		defer a.mu.Unlock()
		cards := []Object{}
		revising := false
		for _, c := range a.st.Real.reviewOrder(now) {
			if c.Day == today && c.Status == "review" && phoneKind(c) {
				item := phoneCard(c, now.Location())
				if a.revising == c.ID {
					item["Revising"] = true
					revising = true
				}
				cards = append(cards, item)
			}
		}
		return Object{"Day": today, "Cards": cards, "Cloud": a.st.Settings.hasWriter(), "Revising": revising}, nil
	}
	c := a.st.Real.card(req.ID)
	if c == nil || c.ID == "" || c.ID == a.revising || !phoneKind(*c) || c.directEditOnly() || req.Rev != c.Rev || req.Day != today || c.Day != today || c.Status != "review" {
		a.mu.Unlock()
		return nil, ErrStale
	}
	p := Params{Live: true, ID: c.ID, Rev: c.Rev, phone: session}
	switch req.Action {
	case "image", "approve", "deny":
		if req.Feedback != "" {
			a.mu.Unlock()
			return nil, ErrStale
		}
	case "revise":
		p.Feedback = strings.TrimSpace(req.Feedback)
	default:
		a.mu.Unlock()
		return nil, ErrStale
	}
	a.mu.Unlock()
	// Handle repeats the session check after acquiring the commit lock. The
	// operation still passes the normal Mac revision and authorization checks.
	result, err := a.Handle(req.Action, p)
	if err != nil {
		return nil, err
	}
	if req.Action == "image" {
		return result, nil
	}
	return true, nil
}

// DesktopReview is a short-lived capability held by one authenticated
// desktop connection. Only the Mac runs the LAN listener and handles codes.
type DesktopReview struct {
	engine  *Engine
	session *phoneSession
	expires time.Time
	closed  atomic.Bool
}

func (a *Engine) PairDesktopReview(until time.Time) (*DesktopReview, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if !a.st.Live || a.st.Paused || !until.After(now) || until.After(now.Add(31*time.Minute)) {
		return nil, ErrStale
	}
	a.stopPhone()
	r := &DesktopReview{engine: a, expires: until}
	r.session = &phoneSession{server: r}
	a.Phone = r.session
	return r, nil
}
func (r *DesktopReview) Connected() bool { return !r.closed.Load() && time.Now().Before(r.expires) }
func (r *DesktopReview) Close()          { r.closed.Store(true) }
func (r *DesktopReview) State() companion.Status {
	return companion.Status{Active: r.Connected(), Connected: r.Connected(), Expires: r.expires.UnixMilli()}
}
func (r *DesktopReview) Confirm(string) error { return ErrStale }
func (r *DesktopReview) Review(req companion.Request) (any, error) {
	return r.engine.onPhone(r.session, req)
}
func (r *DesktopReview) Detach() {
	r.Close()
	r.engine.mu.Lock()
	defer r.engine.mu.Unlock()
	if r.engine.Phone == r.session {
		r.engine.Phone = nil
	}
}
