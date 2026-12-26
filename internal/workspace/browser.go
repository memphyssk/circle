package workspace

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/local/circle/internal/bridge"
	"golang.org/x/net/websocket"
)

const browserPath = "/v1/browser"

func workerSecret(token string) string {
	h := hmac.New(sha256.New, []byte(token))
	h.Write([]byte("Circle/independent-browser/v1"))
	return hex.EncodeToString(h.Sum(nil))
}

// A separate native host can use just the scoped browser grant. It cannot
// read desktop state, issue approval commands or replace an active browser.
func (s *Server) browserHTTP(out http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != origin || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+workerSecret(s.token))) != 1 {
		http.Error(out, "unauthorized", 401)
		return
	}
	if r.Header.Get("X-Circle-Version") != bridge.TabVersion {
		http.Error(out, "update Circle", 426)
		return
	}
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || r.ProtoMajor != 1 {
		http.Error(out, "upgrade required", 400)
		return
	}
	if !s.browser.CompareAndSwap(false, true) {
		http.Error(out, "already connected", 409)
		return
	}
	defer s.browser.Store(false)
	websocket.Handler(s.serveBrowser).ServeHTTP(out, r)
}

func (s *Server) serveBrowser(conn *websocket.Conn) {
	w := newWire(conn, 9<<20)
	defer conn.Close()
	var installation string
	last := time.Now()
	for {
		m, e := w.readWithTimeout(110 * time.Second)
		if e != nil || time.Since(last) > 100*time.Second {
			return
		}
		if m.Kind == "ping" && installation != "" {
			if w.send("pong", nil) != nil {
				return
			}
			continue
		}
		if m.Kind != "browser" || len(m.Body) > 8<<20 {
			return
		}
		var head struct{ Type, Installation, Version string }
		if json.Unmarshal(m.Body, &head) != nil {
			return
		}
		if installation == "" || head.Type == "hello" {
			if len(m.Body) > 4096 || !bridge.ValidHello(m.Body) || head.Version != bridge.TabVersion || installation != "" && head.Installation != installation {
				return
			}
			if installation == "" {
				installation = head.Installation
				if w.send("welcome", nil) != nil {
					return
				}
				s.independent.Store(true)
				s.engine.Attach(sender{w, 1})
				defer func() { s.independent.Store(false); s.engine.Disconnected(); s.engine.Attach(nil) }()
			}
		}
		last = time.Now()
		if head.Type != "heartbeat" {
			s.engine.Incoming(m.Body)
		}
	}
}

// Native ties the worker lifetime to Chrome's native port, independent of
// the desktop WebSocket. A broken connection ends the session immediately.
// Chrome starts a new process and proves both accounts again on reconnect.
func (cfg Config) Native(extension string, in io.Reader, out io.Writer) error {
	if extension != bridge.Origin || cfg.validate() != nil {
		return errOffline
	}
	first, err := bridge.NativeRead(in, true)
	if err != nil || !bridge.ValidHello(first) {
		return errOffline
	}
	if !cfg.BrowserOnly {
		cfg.Token = workerSecret(cfg.Token)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	w, err := cfg.connect(ctx, browserPath)
	if err != nil {
		return err
	}
	defer w.conn.Close()
	if w.send("browser", first) != nil {
		return errOffline
	}
	reply, e := w.read()
	if e != nil || reply.Kind != "welcome" {
		return errOffline
	}
	if e = bridge.NativeWrite(out, json.RawMessage(`{"type":"welcome"}`)); e != nil {
		return e
	}
	done := make(chan struct{})
	defer close(done)
	var last atomic.Int64
	last.Store(time.Now().Unix())
	go func() {
		defer w.conn.Close()
		for {
			data, err := bridge.NativeRead(in, false)
			if err != nil || w.send("browser", data) != nil {
				return
			}
			last.Store(time.Now().Unix())
		}
	}()
	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if time.Now().Unix()-last.Load() > 100 || w.send("ping", nil) != nil {
					w.conn.Close()
					return
				}
			}
		}
	}()
	for {
		p, err := w.read()
		if err != nil {
			return err
		}
		if p.Kind == "pong" {
			continue
		}
		var b browserMessage
		if p.Kind != "browser" || json.Unmarshal(p.Body, &b) != nil || b.Epoch != 1 || bridge.NativeWrite(out, b.Message) != nil {
			return errOffline
		}
	}
}
