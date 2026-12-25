package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/threads"
)

// Only local settings persist the user token. Portable backups, the webview,
// Chrome and remote reviews receive no copy of it.
type threadsConfig struct {
	Profile     threads.Profile
	Token       string
	Daily       bool
	Checked     int64
	SearchRetry int64 // Local to this connection. Reverification clears a search cooldown.
}

func (t threadsConfig) connected() bool { return t.Profile.Valid() && t.Token != "" }
func (t threadsConfig) searchReady(now time.Time) bool {
	return t.connected() && t.SearchRetry <= now.UnixMilli()
}

func (a *Engine) threadsView() Object {
	t := a.st.Settings.Threads
	n := 0
	for _, c := range a.st.Real.Cards {
		if c.Network == "threads" && c.Day == day(a.now()) && c.Kind == "post" {
			n++
		}
	}
	return Object{"Connected": t.connected(), "Username": t.Profile.Username, "Daily": t.Daily, "Checked": t.Checked, "Posts": n}
}

func (c Card) confirmedThreadsPost() bool {
	return c.Network == "threads" && c.Kind == "post" && c.Status == "confirmed" && threads.OwnedPost(c.Permalink, strings.TrimPrefix(c.Name, "@"))
}

func (c Card) validateThreads() error {
	owner := threads.Profile{ID: c.Account, Username: strings.TrimPrefix(c.Name, "@")}
	if !owner.Valid() || c.Name != "@"+owner.Username || c.Kind != "post" || c.Network != "threads" ||
		c.Profile != "" || c.MentionURL != "" || c.MentionName != "" || c.Comment != "" ||
		c.Alt != "" || len(c.Image) > 0 || len(c.Thread) > 0 || c.Publish != nil || c.Manual || c.FormatID != "" ||
		c.Amplify != nil || c.Trip != nil || c.Memory != nil || c.Campaign != nil || c.Scout != nil || c.Mail != nil || c.Idea != nil {
		return errors.New("This Threads account accepts a single text post.")
	}
	if !editor.ThreadsValid(c.Body) {
		return editor.ErrThreadsText
	}
	return nil
}

func (t threadsConfig) allowed(c Card) error {
	if !t.connected() || t.Profile.ID != c.Account || "@"+t.Profile.Username != c.Name {
		return errors.New("Reconnect the Threads account shown on this post.")
	}
	return c.validateThreads()
}

// Caller holds a.mu. Verification never writes to the user's Threads account.
func (a *Engine) threadsCommand(method string, p Params) (any, error) {
	if !a.st.Live || p.phone != nil || p.telegram != nil {
		return nil, ErrStale
	}
	cfg := a.st.Settings.Threads
	if method == "threadsCompose" {
		if !cfg.connected() || a.st.Paused || p.Name != cfg.Profile.Username {
			return nil, ErrStale
		}
		body := strings.TrimSpace(p.Body)
		c := Card{Kind: "post", Network: "threads", Name: "@" + cfg.Profile.Username, Account: cfg.Profile.ID, Body: body,
			Title: clip(strings.Join(strings.Fields(body), " "), 90), Source: "Your draft"}
		if err := c.validate(); err != nil {
			return nil, err
		}
		return true, a.mutate(func(_ *State, b *Board) error {
			for _, old := range b.Cards {
				if old.Network == "threads" && old.Body == c.Body && old.Account == c.Account {
					return errors.New("That text is already on a Threads card.")
				}
			}
			if err := b.add(c, a.now()); err != nil {
				return err
			}
			b.log(a.now(), "Threads draft ready", c.Title, "")
			return nil
		})
	}
	if a.busy["threadsConnect"] || a.busy["send"] || a.busy["daily"] {
		return nil, errors.New("Wait for the current task to finish before changing Threads.")
	}
	switch method {
	case "threadsConnect":
		token := strings.TrimSpace(p.Secret)
		if token == "" {
			token = cfg.Token
		}
		a.busy["threadsConnect"] = true
		a.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		profile, err := a.threadsClient.Me(ctx, token)
		cancel()
		a.mu.Lock()
		delete(a.busy, "threadsConnect")
		if err != nil {
			return nil, err
		}
		if !a.st.Live || a.st.Settings.Threads != cfg || a.busy["send"] {
			return nil, ErrStale
		}
		if cfg.connected() && profile != cfg.Profile {
			return nil, errors.New("Disconnect the previous Threads profile before switching accounts.")
		}
		return true, a.mutate(func(s *State, b *Board) error {
			now := a.now()
			if token != cfg.Token {
				expireApprovals(b, now, "threads")
			}
			s.Settings.Threads = threadsConfig{Profile: profile, Token: token, Daily: p.Auto, Checked: now.UnixMilli()}
			b.log(now, "Threads verified", "@"+profile.Username, "")
			return nil
		})
	case "threadsDaily", "threadsDisconnect":
		if !cfg.connected() || cfg.Profile.Username != p.Name {
			return nil, ErrStale
		}
		return true, a.mutate(func(s *State, b *Board) error {
			if method == "threadsDaily" {
				s.Settings.Threads.Daily = p.Auto
				return nil
			}
			s.Settings.Threads = threadsConfig{}
			expireApprovals(b, a.now(), "threads")
			for i := range b.Cards {
				c := &b.Cards[i]
				if c.Network == "threads" && c.Status == "review" && c.Account == cfg.Profile.ID {
					c.Status = "closed"
					c.Result = "Threads disconnected."
					c.Rev++
				}
			}
			b.log(a.now(), "Threads disconnected", "@"+cfg.Profile.Username, "")
			return nil
		})
	}
	return nil, ErrStale
}

// Tick persisted "sending" before calling us. Recheck after the identity
// request and the container status check, right before publishing.
func (a *Engine) sendThreads(ctx context.Context, c Card) (string, string, string) {
	a.mu.Lock()
	t := a.st.Settings.Threads
	a.mu.Unlock()
	ready := func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		current := a.st.Real.card(c.ID)
		now := a.now()
		return a.st.Live && !a.st.Paused && a.st.Settings.Threads == t &&
			current != nil && current.Status == "sending" && c.ApprovedHash != "" &&
			c.ApprovedHash == current.ApprovedHash && c.hash() == c.ApprovedHash && current.hash() == c.ApprovedHash &&
			c.Approved > 0 && c.At <= now.UnixMilli() && c.Expires > now.UnixMilli() && c.Day == day(now) && a.allowed(c) == nil
	}
	if !ready() {
		return "failed", "Threads approval is no longer current.", ""
	}
	return a.threadsClient.Publish(ctx, t.Token, t.Profile, c.Body, ready)
}
