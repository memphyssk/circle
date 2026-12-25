package app

import (
	"context"
	"github.com/local/circle/internal/calendar"
	"github.com/local/circle/internal/gmail"
)

// The callback runs on the connected Mac. The engine retains the existing
// grant until the replacement succeeds and the workspace is still eligible.
type GoogleAuth interface {
	Mail(context.Context, gmail.Config, bool) (gmail.Config, string, error)
	Agenda(context.Context, calendar.Config) (calendar.Config, error)
}

func (a *Engine) GoogleLogin(method string, p Params, auth GoogleAuth) (any, error) {
	if auth == nil || method != "agendaConnect" && method != "connect" {
		return nil, ErrStale
	}
	p.googleAuth = auth
	return a.Handle(method, p)
}
