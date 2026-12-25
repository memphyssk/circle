package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"net/mail"
	"strings"
	"sync"
	"time"

	"github.com/local/circle/internal/app"
	"github.com/local/circle/internal/calendar"
	"github.com/local/circle/internal/gmail"
)

type googleRequest struct {
	ID, Method, ClientID, Secret, Subject, Email string
	Send                                         bool
}
type googleReply struct{ ID, Subject, Email, RefreshToken string }

type googleSession struct {
	pending sync.Map
	done    <-chan struct{}
	w       *wire
}
type googleLogin struct {
	id string
	*googleSession
}

var errConsent = errors.New("Google sign-in stopped. Reconnect in Circle on your Mac.")

func (g googleLogin) start(ctx context.Context, q googleRequest) (googleReply, error) {
	var empty googleReply
	q.ID = g.id
	if !strings.HasSuffix(q.ClientID, ".apps.googleusercontent.com") || len(q.ClientID) > 256 || len(q.Secret) > 1024 {
		return empty, errConsent
	}
	ch := make(chan googleReply, 1)
	if _, used := g.pending.LoadOrStore(q.ID, ch); used {
		return empty, errConsent
	}
	defer g.pending.Delete(q.ID)
	if g.w.send("google", q) != nil {
		return empty, errOffline
	}
	select {
	case <-g.done:
		return empty, errOffline
	case <-ctx.Done():
		return empty, errConsent
	case <-time.After(5 * time.Minute):
		return empty, errConsent
	case v := <-ch:
		addr, err := mail.ParseAddress(v.Email)
		if err != nil || addr.Address != v.Email || v.Subject == "" || v.RefreshToken == "" || (q.Subject != "" && q.Subject != v.Subject) ||
			(q.Email != "" && !strings.EqualFold(v.Email, q.Email)) {
			return empty, errConsent
		}
		return v, nil
	}
}
func (g googleLogin) Mail(ctx context.Context, c gmail.Config, send bool) (gmail.Config, string, error) {
	v, err := g.start(ctx, googleRequest{Method: "connect", ClientID: c.ClientID, Secret: c.ClientSecret, Subject: c.Subject, Send: send})
	if err != nil {
		return gmail.Config{}, "", err
	}
	c.Subject, c.RefreshToken, c.CanSend = v.Subject, v.RefreshToken, send
	return c, v.Email, nil
}
func (g googleLogin) Agenda(ctx context.Context, c calendar.Config) (calendar.Config, error) {
	v, err := g.start(ctx, googleRequest{Method: "agendaConnect", ClientID: c.ClientID, Secret: c.ClientSecret, Subject: c.Subject, Email: c.Email})
	if err != nil {
		return calendar.Config{}, err
	}
	c.Subject, c.RefreshToken, c.Email = v.Subject, v.RefreshToken, v.Email
	return c, nil
}
func (g *googleSession) receive(raw json.RawMessage) {
	var v googleReply
	if len(raw) > 16<<10 || json.Unmarshal(raw, &v) != nil {
		return
	}
	if c, ok := g.pending.Load(v.ID); ok {
		select {
		case c.(chan googleReply) <- v:
		default:
		}
	}
}

// Only a matching, fresh request from the local UI can open a loopback
// listener or launch a consent screen. No previous token leaves the server.
func authOnMac(ctx context.Context, w *wire, q googleRequest, send func(any)) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	reply := googleReply{ID: q.ID}
	defer func() { _ = w.send("google", reply) }()
	open := func(url string) { send(app.Object{"event": "oauth", "data": url}) }
	switch q.Method {
	case "connect":
		c := gmail.Config{ClientID: q.ClientID, ClientSecret: q.Secret, Subject: q.Subject}
		grant, email, e := c.Connect(ctx, q.Send, func(url string) error { open(url); return nil })
		if e == nil {
			reply.Email, reply.Subject, reply.RefreshToken = email, grant.Subject, grant.RefreshToken
		}
	case "agendaConnect":
		c := calendar.Config{ClientID: q.ClientID, ClientSecret: q.Secret, Subject: q.Subject, Email: q.Email}
		grant, e := c.Connect(ctx, open)
		if e == nil {
			reply.Email, reply.Subject, reply.RefreshToken = grant.Email, grant.Subject, grant.RefreshToken
		}
	}
}
