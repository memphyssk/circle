package app

import (
	"errors"

	"github.com/local/circle/internal/bridge"
)

// TabStatus is volatile. Preferences belong to the Chrome profile and page
// visibility is never used as a substitute for pairing or approval.
type TabStatus struct {
	LinkedInState, XState string
	LinkedInKeep, XKeep   bool
}

func (r Reply) supportsFormats() bool {
	return r.Version == "0.10.0" || bridge.HasTabs(r.Version)
}

func verifiedMemberURL(account string) bool {
	// Identity interpretation belongs to the live browser agent. Keep this
	// helper as a compatibility hook for callers that only need an account
	// value from the bridge handshake.
	return account != ""
}

func pageState(state string, account *string) string {
	_ = account
	switch state {
	case "", "ready", "missing", "loading", "discovering", "sleeping", "unavailable", "noAccess", "noScript", "unidentified", "signedOut", "conflict":
		return state
	default:
		return "unknown"
	}
}

func (a *Engine) observeTabs(r *Reply) bool {
	if a.Hello.Installation != r.Installation || a.Hello.Version != r.Version {
		a.bridgeSession++
	}
	if bridge.HasTabs(r.Version) {
		r.LinkedInState = pageState(r.LinkedInState, &r.Account)
		r.XState = pageState(r.XState, &r.XAccount)
		if r.LinkedInState != "" && r.XState != "" {
			a.lastProbe = a.now().Unix()
		}
	} else {
		r.TabStatus = TabStatus{}
		a.lastProbe = 0
	}
	force := a.expectProbe
	a.expectProbe = false
	return force || r.TabStatus != a.Hello.TabStatus
}

func (a *Engine) addTabStatus(cfg Object) {
	a.addNavigatorStatus(cfg)
	cfg["CircleVersion"] = bridge.TabVersion
	cfg["Registered"] = bridge.Registered()
	cfg["BridgeUnavailable"] = a.Link == nil
	cfg["BridgeSession"] = a.bridgeSession
	cfg["LastProbe"] = a.lastProbe
	cfg["LinkedInState"] = a.Hello.LinkedInState
	cfg["LinkedInKeep"] = a.Hello.LinkedInKeep
	cfg["XState"] = a.Hello.XState
	cfg["XKeep"] = a.Hello.XKeep
}

// A desktop user can inspect or open the two feeds before pairing. This
// channel accepts no URLs, content, read jobs, or publishing instructions.
func (a *Engine) browserTab(p Params) (any, error) {
	if !a.st.Live || p.phone != nil {
		return nil, errors.New("Open Accounts in your personal workspace on this Mac.")
	}
	if (p.Site != "linkedin" && p.Site != "x") || (p.Action != "check" && p.Action != "open" && p.Action != "keep") {
		return nil, errors.New("Unknown Chrome tab control.")
	}
	if a.Link == nil || a.Hello.Installation == "" {
		return nil, errors.New("Circle Bridge is offline. Check its connection in Accounts.")
	}
	if !bridge.HasTabs(a.Hello.Version) {
		return nil, errors.New("Update Circle Bridge to " + bridge.TabVersion + " in Chrome to enable managed tabs.")
	}
	if a.active != "" {
		return nil, errors.New("Circle is using Chrome. Try again when the task finishes.")
	}
	msg := Object{"type": "tabs", "site": p.Site, "action": p.Action, "installation": a.Hello.Installation}
	if p.Action == "keep" {
		msg["enabled"] = p.Enabled
	}
	if err := a.Link.Send(msg); err != nil {
		return nil, err
	}
	a.expectProbe = true
	return true, nil
}
