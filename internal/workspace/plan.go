package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sync"
	"time"

	"github.com/local/circle/internal/app"
	"github.com/local/circle/internal/siwc"
)

// One OAuth exchange on the paired Mac, one refresh owner on the private
// service. No credential is sent to WebKit, Chrome Bridge or the activity log.
type planSession struct {
	pending sync.Map
	done    <-chan struct{}
	w       *wire
}
type planRequest struct {
	ID, Attempt, Host, Account, Client, Subject string
}
type planReply struct {
	Attempt string
	Grant   siwc.Session
}
type planIntent struct {
	account string
	until   time.Time
}

var planHost = regexp.MustCompile(`^urn:uuid:[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
var planClient = regexp.MustCompile(`^[A-Za-z0-9._~-]{6,255}$`)
var errPlanLogin = errors.New("ChatGPT sign-in did not finish. Check the browser and reconnect in Accounts.")

func (q planRequest) consume(intents *sync.Map) bool {
	v, ok := intents.LoadAndDelete(q.ID)
	if !ok || q.ID == "" || !planHost.MatchString(q.Host) || !planHost.MatchString(q.Attempt) {
		return false
	}
	intent := v.(*planIntent)
	if intent.account != q.Account || !time.Now().Before(intent.until) {
		return false
	}
	if q.Account == "" {
		return q.Client == "" && q.Subject == ""
	}
	return q.Subject != "" && planClient.MatchString(q.Client) && q.Client != "dynamic_agent_client"
}

func (p *planSession) login(id string) app.PlanAuth {
	return func(ctx context.Context, host string, prior siwc.Session) (siwc.Session, error) {
		var zero siwc.Session
		q := planRequest{ID: id, Attempt: siwc.HostID(), Host: host, Account: prior.ID, Client: prior.ClientID, Subject: prior.Subject}
		ch := make(chan siwc.Session, 1)
		p.pending.Store(q.Attempt, ch)
		defer p.pending.Delete(q.Attempt)
		if p.w.send("plan", q) != nil {
			return zero, errOffline
		}
		select {
		case <-p.done:
			return zero, errOffline
		case <-ctx.Done():
			return zero, errPlanLogin
		case grant := <-ch:
			if grant.ID == "" || grant.Subject == "" || grant.Identity == "" || !planClient.MatchString(grant.ClientID) ||
				grant.ClientID == "dynamic_agent_client" || (prior.ID != "" && (grant.ID != prior.ID || grant.ClientID != prior.ClientID || grant.Subject != prior.Subject)) {
				return zero, errPlanLogin
			}
			grant.Available = false // the service checks the catalog before selecting
			return grant, nil
		}
	}
}
func (p *planSession) receive(raw json.RawMessage) {
	var r planReply
	if len(raw) > 128<<10 || json.Unmarshal(raw, &r) != nil {
		return
	}
	if c, ok := p.pending.LoadAndDelete(r.Attempt); ok {
		c.(chan siwc.Session) <- r.Grant
	}
}

func planOnMac(parent context.Context, w *wire, q planRequest, send func(any)) {
	ctx, cancel := context.WithTimeout(parent, 4*time.Minute)
	defer cancel()
	prior := siwc.Session{ID: q.Account, ClientID: q.Client, Subject: q.Subject}
	grant, err := (siwc.Client{}).Connect(ctx, q.Host, prior, func(url string) { send(app.Object{"event": "oauth", "data": url}) })
	if err != nil {
		grant = siwc.Session{}
		send(app.Object{"event": "notice", "data": err.Error()})
	}
	if parent.Err() == nil {
		_ = w.send("plan", planReply{Attempt: q.Attempt, Grant: grant})
	}
}
