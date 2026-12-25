package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/siwc"
)

// Keep existing installations on their chosen API key. Once the user picks
// a route, a missing grant or quota must never charge another account.
func (cfg Config) hasWriter() bool {
	switch cfg.OpenAI.Mode {
	case "plan":
		return true // Report a blocked writer explicitly at generation time.
	case "", "api":
		return cfg.AIKey != ""
	default:
		return false
	}
}

func (a *Engine) writer(cfg Config) editor.OpenAI {
	ai := editor.OpenAI{Key: cfg.AIKey, GiphyOnly: a.giphyOnly}
	if cfg.OpenAI.Mode == "plan" {
		ai.TextModel = editor.DefaultPlanTextModel
		ai.PlanInfer = a.planInfer()
		id := cfg.OpenAI.Active
		ai.PlanToken = func(ctx context.Context) (string, error) { return a.astraToken(ctx, id) }
		ai.PlanBlocked = func(reason string) {
			a.mu.Lock()
			defer a.mu.Unlock()
			if a.st.Settings.OpenAI.Active != id || a.st.Settings.OpenAI.Mode != "plan" {
				return
			}
			if err := a.mutate(func(s *State, b *Board) error { s.Settings.OpenAI.Blocked = reason; return nil }); err != nil {
				a.st.Settings.OpenAI.Blocked = reason // Fail closed even if the disk is full.
			}
		}
	}
	return ai
}

// Called by every inference, including the last draft in a scheduled batch.
// Acquire astraMu outside mu and keep the UI available during network I/O.
func (a *Engine) astraToken(ctx context.Context, id string) (string, error) {
	a.astraMu.Lock()
	defer a.astraMu.Unlock()
	a.mu.Lock()
	cfg := a.st.Settings.OpenAI
	before, ok := cfg.Find(id)
	ready := a.st.Live && !a.st.Paused && !a.busy["astra"] && cfg.Mode == "plan" && cfg.Active == id
	a.mu.Unlock()
	if !ready {
		return "", ErrStale
	}
	if cfg.Blocked != "" {
		return "", errors.New(cfg.Blocked)
	}
	if !ok || !before.Available || !before.HasPlan() {
		return "", errors.New("Check ChatGPT plan access in Accounts.")
	}
	next, err := (siwc.Client{}).Renew(ctx, before)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	cur := a.st.Settings.OpenAI
	old, _ := cur.Find(id)
	if old != before || cur.Mode != "plan" || cur.Active != id {
		return "", ErrStale
	}
	if next != before {
		if err = a.mutate(func(s *State, b *Board) error { s.Settings.OpenAI.Save(next); return nil }); err != nil {
			return "", errors.New("Could not save ChatGPT session. Sign in again.")
		}
	}
	if !next.HasPlan() {
		return "", errors.New("Reauthorize ChatGPT plan usage in Accounts.")
	}
	if !a.st.Live || a.st.Paused || a.busy["astra"] || cur.Blocked != "" {
		return "", ErrStale
	}
	return next.Access, nil
}

func (a *Engine) astraView() any {
	cfg := a.st.Settings
	c := cfg.OpenAI
	plan := c.Mode == "plan"
	accounts := []Object{}
	active := ""
	for i, s := range c.Accounts {
		name := fmt.Sprintf("Account %d", i+1)
		if s.Email != "" {
			name += " · " + s.Email
		}
		if plan && c.Active == s.ID {
			active = name
		}
		accounts = append(accounts, Object{"ID": s.ID, "Name": name, "Connected": s.Identity != "" || s.Access != "", "Granted": s.HasPlan(), "Available": s.Available})
	}
	label := "Local templates"
	if plan {
		label = "Using ChatGPT plan · " + editor.DefaultPlanTextModel
		if c.Blocked != "" {
			label = "ChatGPT plan paused · " + editor.DefaultPlanTextModel
		}
	} else if cfg.hasWriter() {
		label = "API billing · " + editor.DefaultTextModel
	}
	return Object{"Enabled": cfg.hasWriter(), "Plan": plan, "Key": cfg.AIKey != "", "Label": label, "Account": active, "Active": c.Active,
		"Accounts": accounts, "Busy": a.busy["astra"], "Notice": c.Notice, "Blocked": c.Blocked, "Welcome": plan && !c.Welcomed}
}

// A browser on another host must complete its own loopback flow. A private
// workspace injects this callback in memory, never through an RPC parameter.
type PlanAuth func(context.Context, string, siwc.Session) (siwc.Session, error)

func (a *Engine) PlanLogin(p Params, auth PlanAuth) (any, error) {
	if auth == nil || !p.Live || p.phone != nil || p.telegram != nil {
		return nil, ErrStale
	}
	p.planAuth = auth
	return a.Handle("astraLogin", p)
}

func (a *Engine) astraCommand(method string, p Params) (any, error) {
	if method == "astraWelcome" {
		return true, a.mutate(func(s *State, b *Board) error { s.Settings.OpenAI.Welcomed = true; return nil })
	}
	if len(a.busy) > 0 {
		return nil, errors.New("Wait for the current task to finish before changing OpenAI accounts.")
	}
	cfg := a.st.Settings
	c := cfg.OpenAI
	prior, found := c.Find(p.ID)
	key := strings.TrimSpace(p.Key)
	switch method {
	case "astraLocal", "astraRemoveKey":
		return true, a.mutate(func(s *State, b *Board) error {
			c := &s.Settings.OpenAI
			if method == "astraRemoveKey" {
				s.Settings.AIKey = ""
				s.Settings.CloudImages = false
			}
			if method == "astraLocal" || c.Mode != "plan" {
				c.Mode, c.Active, c.Blocked = "local", "", ""
			}
			c.Notice = ""
			return nil
		})
	case "astraKey", "astraImageKey", "astraAPI":
		if method == "astraImageKey" && cfg.hasWriter() && c.Mode != "plan" {
			return nil, errors.New("Switch writing to local text or a ChatGPT plan before replacing a key for images only.")
		}
		if method == "astraAPI" {
			key = cfg.AIKey
		}
		if key == "" || len(key) > 1024 || strings.ContainsAny(key, " \r\n\t") {
			return nil, errors.New("Enter a project API key.")
		}
	case "astraLogin":
		if p.ID != "" && !found {
			return nil, ErrStale
		}
		if c.HostID == "" {
			c.HostID = siwc.HostID()
			if err := a.mutate(func(s *State, b *Board) error { s.Settings.OpenAI.HostID = c.HostID; return nil }); err != nil {
				return nil, err
			}
		}
	case "astraSelect", "astraLogout":
		if !found {
			return nil, ErrStale
		}
	default:
		return nil, ErrStale
	}
	a.busy["astra"] = true
	a.changed()
	go a.astraJob(method, c.HostID, prior, key, p.planAuth)
	return true, nil
}

func (a *Engine) astraJob(method, host string, prior siwc.Session, key string, login PlanAuth) {
	a.astraMu.Lock()
	defer a.astraMu.Unlock()
	duration := 30 * time.Second
	if method == "astraLogin" {
		duration = 4 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()
	client := siwc.Client{}
	var update siwc.Session
	var err error
	var notice string
	switch method {
	case "astraLogout":
		notice = "Signed out of ChatGPT."
		if !client.Revoke(ctx, prior) {
			notice = "Signed out locally. Remote revocation was unconfirmed. Disconnect Circle in ChatGPT Settings."
		}
		update = prior.SignedOut()
	case "astraKey", "astraAPI", "astraImageKey":
		model := editor.DefaultTextModel
		if method == "astraImageKey" {
			model = editor.DefaultImageModel
		}
		var allowed bool
		allowed, err = client.Supports(ctx, key, model, false)
		if err == nil && !allowed {
			err = fmt.Errorf("This API key does not list %s. Check project access.", model)
		}
		if err == nil {
			notice = "API key verified for " + model + "."
		}
	case "astraLogin", "astraSelect":
		if method == "astraLogin" {
			if login != nil {
				update, err = login(ctx, host, prior)
			} else {
				update, err = client.Connect(ctx, host, prior, func(u string) { a.emit("oauth", u) })
			}
		} else {
			update, err = client.Renew(ctx, prior)
		}
		if err == nil {
			update.Available = false
			if !update.HasPlan() {
				err = errors.New("Signed in. Authorize ChatGPT plan usage to enable writing.")
			} else {
				update.Available, err = client.Supports(ctx, update.Access, editor.DefaultPlanTextModel, true)
				if err == nil && !update.Available {
					err = fmt.Errorf("This ChatGPT account does not list %s. Choose another account or connect a billed API key.", editor.DefaultPlanTextModel)
				}
				if err == nil {
					notice = editor.DefaultPlanTextModel + " is available through your ChatGPT plan."
				}
			}
		}
	}
	if err != nil {
		notice = err.Error()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.busy, "astra")
	saved := a.mutate(func(s *State, b *Board) error {
		c := &s.Settings.OpenAI
		if method == "astraLogin" && update.ID != "" {
			for _, saved := range c.Accounts {
				if saved.ClientID != update.ClientID {
					continue
				}
				if saved.Subject != update.Subject {
					c.Notice = "The OpenAI registration does not match the saved account. Reauthorize the original workspace."
					return nil
				}
				update.ID = saved.ID
				break
			}
		}
		c.Notice = notice
		// Persist rotated credentials even when the model catalog is unavailable.
		if update.ID != "" {
			c.Save(update)
			switch {
			case method == "astraLogout":
				if c.Active == update.ID {
					c.Mode, c.Active, c.Blocked = "local", "", ""
				}
			case err == nil:
				c.Mode, c.Active, c.Blocked = "plan", update.ID, ""
			case c.Active == update.ID:
				c.Blocked = notice
			}
		}
		if err == nil && key != "" && (method == "astraKey" || method == "astraAPI" || method == "astraImageKey") {
			if method != "astraImageKey" {
				c.Mode, c.Active, c.Blocked = "api", "", ""
			} else if c.Mode == "" && s.Settings.AIKey == "" {
				c.Mode = "local"
			}
			if key != s.Settings.AIKey {
				s.Settings.CloudImages = false
			}
			s.Settings.AIKey = key
		}
		return nil
	})
	if saved != nil {
		a.emit("notice", "Could not save the OpenAI account change. Check local storage.")
		a.changed()
	} else if err != nil {
		a.emit("notice", notice)
	}
}
