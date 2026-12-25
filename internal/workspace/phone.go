package workspace

import (
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/local/circle/internal/app"
	"github.com/local/circle/internal/companion"
)

// Only the connected Mac binds a LAN port. The pin, comparison code, cookie,
// TLS key, client address and local interface list never cross the wire.
type phoneCall struct {
	Session, Seq uint64
	Expires      int64
	Request      companion.Request
}
type phoneAnswer struct {
	Session, Seq uint64
	Error        bool
	Result       json.RawMessage
}

type serviceReview struct {
	current      *app.DesktopReview
	session, seq uint64
}

func (s *serviceReview) end() {
	if s.current != nil {
		s.current.Detach()
		s.current = nil
	}
}
func (s *serviceReview) handle(engine *app.Engine, q phoneCall) (phoneAnswer, error) {
	out := phoneAnswer{Session: q.Session, Seq: q.Seq, Error: true}
	if q.Session == 0 || q.Seq <= s.seq {
		return out, app.ErrStale
	}
	s.seq = q.Seq
	if q.Expires != 0 {
		if q.Session <= s.session || q.Request != (companion.Request{}) {
			return out, app.ErrStale
		}
		s.end()
		s.session = q.Session
		r, err := engine.PairDesktopReview(time.UnixMilli(q.Expires))
		if err != nil {
			return out, err
		}
		s.current = r
		out.Error = false
		return out, nil
	}
	if s.current == nil || q.Session != s.session {
		return out, app.ErrStale
	}
	if q.Request == (companion.Request{}) {
		s.end()
		out.Error = false
		return out, nil
	}
	v, err := s.current.Review(q.Request)
	if err != nil {
		return out, err
	}
	out.Result, err = json.Marshal(v)
	out.Error = err != nil
	return out, err
}

type macReview struct {
	mu           sync.Mutex
	w            *wire
	done         <-chan struct{}
	svc          *companion.Service
	session, seq uint64
	enabled      bool
	pending      sync.Map
}

var errPhone = errors.New("Check the session on the Mac and refresh before retrying.")

func (p *macReview) receive(b json.RawMessage) error {
	var v phoneAnswer
	if json.Unmarshal(b, &v) != nil {
		return errOffline
	}
	if c, ok := p.pending.LoadAndDelete(v.Seq); ok {
		c.(chan phoneAnswer) <- v
	}
	return nil
}
func (p *macReview) send(q phoneCall, wait bool) (chan phoneAnswer, error) {
	p.seq++
	q.Seq = p.seq
	q.Session = p.session
	var ch chan phoneAnswer
	if wait {
		ch = make(chan phoneAnswer, 1)
		p.pending.Store(q.Seq, ch)
	}
	if err := p.w.send("phone", q); err != nil {
		p.pending.Delete(q.Seq)
		return nil, err
	}
	return ch, nil
}
func (p *macReview) forward(session uint64, r companion.Request) (any, error) {
	p.mu.Lock()
	if r.Action == "" || p.session != session || p.svc == nil || !p.svc.Connected() {
		p.mu.Unlock()
		return nil, errPhone
	}
	ch, err := p.send(phoneCall{Request: r}, true)
	n := p.seq
	p.mu.Unlock()
	if err != nil {
		return nil, errPhone
	}
	defer p.pending.Delete(n)
	select {
	case <-p.done:
	case <-time.After(12 * time.Second):
	case v := <-ch:
		p.mu.Lock()
		defer p.mu.Unlock()
		if !v.Error && v.Session == session && session == p.session && p.svc != nil && p.svc.Connected() {
			return v.Result, nil
		}
	}
	return nil, errPhone
}
func (p *macReview) stop() {
	if p.svc != nil {
		p.svc.Close()
		p.svc = nil
		_, _ = p.send(phoneCall{}, false)
	}
}
func (p *macReview) disable() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.enabled = false
	p.stop()
}
func (p *macReview) view(enabled bool) any {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.enabled = enabled
	if !enabled {
		p.stop()
	}
	if p.svc != nil {
		st := p.svc.State()
		if st.Active {
			return st
		}
		p.stop()
	}
	return app.Object{"Active": false, "Addresses": companion.Addresses()}
}
func (p *macReview) command(method, text string, notify func()) (any, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch method {
	case "phoneStop":
		p.stop()
		return true, nil
	case "phoneStart":
		if !p.enabled || p.svc != nil && p.svc.State().Active {
			return nil, errPhone
		}
		p.stop()
		p.session++
		key := p.session
		srv, pin, err := companion.Start(text, func(r companion.Request) (any, error) { return p.forward(key, r) }, notify)
		if err != nil {
			return nil, err
		}
		p.svc = srv
		return app.Object{"URL": srv.State().URL, "Code": pin}, nil
	case "phoneConfirm":
		if !p.enabled || p.svc == nil {
			return nil, errPhone
		}
		if err := p.svc.Confirm(text); err != nil {
			return nil, err
		}
		ch, err := p.send(phoneCall{Expires: p.svc.State().Expires}, true)
		session, n := p.session, p.seq
		if err != nil {
			p.stop()
			return nil, errPhone
		}
		defer p.pending.Delete(n)
		p.mu.Unlock()
		var v phoneAnswer
		select {
		case <-p.done:
		case <-time.After(8 * time.Second):
		case v = <-ch:
		}
		p.mu.Lock()
		if session != p.session || p.svc == nil {
			return nil, errPhone
		}
		if v.Session != session || v.Error || !p.svc.Connected() {
			p.stop()
			return nil, errPhone
		}
		return true, nil
	}
	return nil, errPhone
}
