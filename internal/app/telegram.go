package app

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Only this small configuration is persisted in the encrypted local state.
// Pairing links, login codes and approval capabilities live solely in memory.
type telegramConfig struct {
	Token, Username string
	Bot, Owner      int64
	Paused, Quiet   bool
	BriefDay        string // One scheduled private preview per local day, including after relaunch.
}
type telegramRuntime struct {
	transport  http.RoundTripper
	session    *telegramSession
	pending    *telegramPair
	connecting bool
	status     string
}
type telegramPair struct {
	cfg         telegramConfig
	nonce, code string
	expires     time.Time
	attempts    int
}
type telegramSession struct {
	a          *Engine
	api        telegramAPI
	ctx        context.Context
	cancel     context.CancelFunc
	bot, owner int64
	// The polling goroutine alone owns all fields below.
	nextSend, nextDigest time.Time
	announced            map[string]int
	previews             map[string]tgRef
	prompt               *tgRef
	position             string
	waiting              *tgRef
	decisions            tgDecisions
}

var tgBotToken = regexp.MustCompile(`^[1-9][0-9]{4,18}:[A-Za-z0-9_-]{30,100}$`)
var tgBotName = regexp.MustCompile(`^[a-zA-Z0-9_]{4,32}$`)

func (a *Engine) telegramView() Object {
	t := &a.telegram
	cfg := a.st.Telegram
	v := Object{"ReviewTime": a.st.Real.reviewTime(), "Voice": tgVoiceKey(a.st.Settings) != "", "Connected": cfg.Owner > 0, "Username": cfg.Username, "Owner": cfg.Owner, "Paused": cfg.Paused, "Quiet": cfg.Quiet, "Status": t.status}
	if p := t.pending; p != nil {
		v["Pending"] = true
		v["Username"] = p.cfg.Username
		v["Owner"] = p.cfg.Owner
		v["Expires"] = p.expires.UnixMilli()
	}
	return v
}

func (a *Engine) telegramCommand(method string, p Params) (any, error) {
	if !a.st.Live || p.phone != nil || p.telegram != nil {
		return nil, ErrStale
	}
	t := &a.telegram
	cfg := a.st.Telegram
	switch method {
	case "telegramConnect":
		token := strings.TrimSpace(p.Secret)
		if cfg.Owner != 0 || t.pending != nil || t.connecting || a.st.Paused {
			return nil, ErrStale
		}
		if !tgBotToken.MatchString(token) {
			return nil, errors.New("Paste the full bot token from BotFather.")
		}
		t.connecting = true
		api := telegramAPI{token, t.transport}
		a.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		user, err := api.verify(ctx)
		cancel()
		a.mu.Lock()
		t.connecting = false
		if err != nil {
			return nil, err
		}
		if !a.st.Live || a.st.Paused || a.st.Telegram.Owner != 0 || t.pending != nil {
			return nil, ErrStale
		}
		nonce := id()
		t.pending = &telegramPair{cfg: telegramConfig{Token: token, Username: user.Username, Bot: user.ID}, nonce: nonce, expires: a.now().Add(5 * time.Minute)}
		a.changed()
		return "https://t.me/" + user.Username + "?start=" + nonce, nil
	case "telegramConfirm":
		pair := t.pending
		if pair == nil || pair.cfg.Owner <= 0 || pair.code == "" || !a.now().Before(pair.expires) || a.st.Paused {
			return nil, ErrStale
		}
		if subtle.ConstantTimeCompare([]byte(pair.code), []byte(strings.TrimSpace(p.Secret))) != 1 {
			pair.attempts++
			if pair.attempts >= 5 {
				t.pending = nil
				a.changed()
				return nil, errors.New("Pairing stopped. Generate a new link.")
			}
			return nil, errors.New("Enter the six digits from your private bot chat.")
		}
		cfg = pair.cfg
	case "telegramPause":
		if cfg.Owner == 0 {
			return nil, ErrStale
		}
		cfg.Paused = p.Enabled
	case "telegramQuiet":
		if cfg.Owner == 0 {
			return nil, ErrStale
		}
		cfg.Quiet = p.Enabled
	case "telegramDisconnect":
		t.pending = nil
		cfg = telegramConfig{}
	default:
		return nil, ErrStale
	}
	return true, a.mutate(func(s *State, b *Board) error { s.Telegram = cfg; return nil })
}

// Called under mu after each change and on the Mac timer. Cancellation
// invalidates every old button, including ones queued while the Mac was off.
func (a *Engine) syncTelegram() {
	t := &a.telegram
	cfg := a.st.Telegram
	enabled := a.st.Live && !a.st.Paused && !cfg.Paused
	paired := t.pending != nil && cfg.Owner != 0
	if pair := t.pending; pair != nil {
		if !enabled || cfg.Owner != 0 || !a.now().Before(pair.expires) {
			t.pending = nil
			a.emit("changed", nil)
		} else {
			cfg = pair.cfg
			cfg.Owner = 0 // Await confirmation on the Mac before disclosing any data.
		}
	}
	enabled = enabled && (cfg.Owner > 0 || t.pending != nil) && tgBotToken.MatchString(cfg.Token) && cfg.Bot > 0
	if s := t.session; s != nil {
		if enabled && s.api.token == cfg.Token && s.owner == cfg.Owner && s.bot == cfg.Bot {
			return
		}
		s.cancel()
		t.session = nil
		t.status = ""
	}
	if !enabled {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &telegramSession{a: a, api: telegramAPI{cfg.Token, t.transport}, ctx: ctx, cancel: cancel, bot: cfg.Bot, owner: cfg.Owner, previews: map[string]tgRef{}}
	t.session = s
	go s.poll(paired)
}

func (s *telegramSession) status(text string) {
	a := s.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.telegram.session == s && a.telegram.status != text {
		a.telegram.status = text
		a.emit("changed", nil)
	}
}

func (s *telegramSession) pair(m tgMessage) error {
	a := s.a
	a.mu.Lock()
	p := a.telegram.pending
	if a.telegram.session != s || !a.st.Live || a.st.Paused || p == nil || !a.now().Before(p.expires) || p.cfg.Owner != 0 || p.nonce == "" || m.Text != "/start "+p.nonce {
		a.mu.Unlock()
		return nil
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		a.mu.Unlock()
		return &tgFailure{}
	}
	code := fmt.Sprintf("%06d", n)
	p.code = code
	p.nonce = ""
	p.cfg.Owner = m.From.ID
	a.emit("changed", nil)
	a.mu.Unlock()
	_, err = s.send(m.From.ID, "Enter "+code+" in Circle on your Mac to pair this private chat. Ignore this code if you didn’t request it.", nil, nil)
	return err
}

func (s *telegramSession) activeLocked() bool {
	a := s.a
	cfg := a.st.Telegram
	return s.owner > 0 && a.telegram.session == s && a.st.Live && !a.st.Paused && !cfg.Paused && cfg.Bot == s.bot && cfg.Owner == s.owner && cfg.Token == s.api.token && s.ctx.Err() == nil
}
