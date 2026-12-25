package workspace

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/local/circle/internal/app"
	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/creative"
)

// The installed Mac app never reads environment-provided service URLs.
// A malformed configuration must not silently open a second local ledger.
func DesktopConfig() (*Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(home, "Library", "Application Support", "Circle")
	if root := os.Getenv("CIRCLE_HOME"); root != "" {
		dir = root
	}
	path := filepath.Join(dir, "workspace.json")
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		if os.Getenv("CIRCLE_RECONNECT_ORIGIN") != "" {
			return nil, errOffline
		}
		return nil, nil
	}
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 4096 {
		return nil, errors.New("invalid private workspace configuration")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	defer clear(b)
	var cfg Config
	if json.Unmarshal(b, &cfg) != nil || cfg.validate() != nil {
		return nil, errors.New("invalid workspace address or token")
	}
	if prior := os.Getenv("CIRCLE_RECONNECT_ORIGIN"); prior != "" && cfg.URL != prior {
		return nil, errOffline
	}
	return &cfg, nil
}

func (cfg Config) Run(input io.Reader, send func(any)) error {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	w, err := cfg.dial(ctx)
	if err != nil {
		return err
	}
	defer w.conn.Close()
	var model string
	if cfg.OnDevice {
		model = macModel()
	}
	return cfg.run(w, input, send, model)
}
func (cfg Config) run(w *wire, input io.Reader, send func(any), model string) error {
	hello, err := w.read()
	var version string
	if err != nil || hello.Kind != "ready" || json.Unmarshal(hello.Body, &version) != nil || version != bridge.TabVersion {
		return errOffline
	}
	if model != "" && w.send("device", true) != nil {
		return errOffline
	}
	if model == "" && w.send("planDevice", true) != nil {
		return errOffline
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	send(app.Object{"event": "workspaceOnline", "data": cfg.URL})
	var consent sync.Map
	var plans sync.Map
	type grantIntent struct {
		method string
		send   bool
		until  time.Time
	}
	modelSlots := make(chan struct{}, 2)
	writerSlot := make(chan struct{}, 1)
	var epoch atomic.Uint64
	epoch.Store(1)
	host, hostErr := bridge.Start(func(raw json.RawMessage) {
		if w.send("browser", browserMessage{epoch.Load(), raw}) != nil {
			w.conn.Close()
		}
	}, func() {
		epoch.Add(1)
		_ = w.send("disconnect", nil)
	})
	if hostErr == nil {
		defer host.Close()
	}
	done := make(chan struct{})
	review := &macReview{w: w, done: done}
	defer review.disable()
	defer close(done)
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if w.send("ping", nil) != nil {
					return
				}
			}
		}
	}()
	go func() {
		defer w.conn.Close()
		scan := bufio.NewScanner(input)
		scan.Buffer(make([]byte, 4096), 2<<20)
		for scan.Scan() {
			var r struct {
				ID, Method string
				Params     struct {
					Live, Send, Allow    bool
					ID, Data, Text, Kind string
				}
			}
			if json.Unmarshal(scan.Bytes(), &r) != nil {
				continue
			}
			if creative.Local(r.Method) {
				go func() {
					out, err := creative.Call(ctx, r.Method, r.Params.Live, r.Params.Allow, r.Params.Text, r.Params.Data, r.Params.Kind)
					if err != nil {
						send(app.Object{"id": r.ID, "error": err.Error()})
						return
					}
					send(app.Object{"id": r.ID, "result": out})
				}()
				continue
			}
			if r.Method == "rewriteOnMac" {
				var preview struct{ Params wording }
				if !r.Params.Live || model == "" || json.Unmarshal(scan.Bytes(), &preview) != nil || !preview.Params.valid() {
					send(app.Object{"id": r.ID, "error": errWording.Error()})
					continue
				}
				select {
				case writerSlot <- struct{}{}:
					go func(id string, input wording) {
						defer func() { <-writerSlot }()
						body, err := rewriteOnMac(ctx, model, input)
						if err != nil {
							send(app.Object{"id": id, "error": err.Error()})
							return
						}
						send(app.Object{"id": id, "result": body})
					}(r.ID, preview.Params)
				default:
					send(app.Object{"id": r.ID, "error": "A Mac rewrite is already in progress."})
				}
				continue
			}
			if r.Method == "pause" || r.Method == "workspace" {
				review.disable()
			}
			if r.Method == "phoneStart" || r.Method == "phoneConfirm" || r.Method == "phoneStop" {
				notify := func() { send(app.Object{"event": "changed", "data": nil}) }
				var out any
				var e error
				if !r.Params.Live {
					e = app.ErrStale
				} else {
					out, e = review.command(r.Method, r.Params.Text, notify)
				}
				if e != nil {
					send(app.Object{"id": r.ID, "error": e.Error()})
				} else {
					send(app.Object{"id": r.ID, "result": out})
					notify()
				}
				continue
			}
			if r.Method == "astraLogin" && r.Params.Live {
				intent := &planIntent{account: r.Params.ID, until: time.Now().Add(20 * time.Second)}
				plans.Store(r.ID, intent)
				time.AfterFunc(21*time.Second, func() { plans.CompareAndDelete(r.ID, intent) })
			}
			if (r.Method == "connect" || r.Method == "agendaConnect") && r.Params.Live {
				consent.Store(r.ID, grantIntent{r.Method, r.Params.Send, time.Now().Add(20 * time.Second)})
				time.AfterFunc(21*time.Second, func() { consent.Delete(r.ID) })
			}
			if r.Method == "archivePreview" {
				if !r.Params.Live {
					send(app.Object{"id": r.ID, "error": "Switch to the personal workspace first."})
					continue
				}
				if err := transmitArchive(w, r.ID, r.Params.Data); err != nil {
					_ = w.send("archiveCancel", nil)
					send(app.Object{"id": r.ID, "error": err.Error()})
					continue
				}
				r.Params.Data = ""
				if w.send("desktop", r) != nil {
					return
				}
				continue
			}
			if r.Method == "install" {
				if !r.Params.Live || hostErr != nil || bridge.Install() != nil {
					send(app.Object{"id": r.ID, "error": "Could not register Circle Bridge on this Mac."})
				} else {
					send(app.Object{"id": r.ID, "result": true})
				}
				continue
			}
			if w.send("desktop", json.RawMessage(scan.Bytes())) != nil {
				return
			}
		}
	}()
	for {
		msg, err := w.read()
		if err != nil {
			return errOffline
		}
		switch msg.Kind {
		case "phone":
			if review.receive(msg.Body) != nil {
				return errOffline
			}
		case "pong":
		case "plan":
			var q planRequest
			if len(msg.Body) > 8192 || json.Unmarshal(msg.Body, &q) != nil || !q.consume(&plans) {
				return errOffline
			}
			go planOnMac(ctx, w, q, send)
		case "google":
			var q googleRequest
			if len(msg.Body) > 8192 || json.Unmarshal(msg.Body, &q) != nil {
				return errOffline
			}
			intent, ok := consent.LoadAndDelete(q.ID)
			if !ok || intent.(grantIntent).method != q.Method || intent.(grantIntent).send != q.Send || time.Now().After(intent.(grantIntent).until) {
				return errOffline
			}
			go authOnMac(ctx, w, q, send)
		case "choice":
			var q question
			if model == "" || len(msg.Body) > 70000 || json.Unmarshal(msg.Body, &q) != nil || q.ID == 0 {
				return errOffline
			}
			select {
			case modelSlots <- struct{}{}:
				go func() {
					defer func() { <-modelSlots }()
					_ = w.send("choice", answer{q.ID, chooseOnMac(ctx, model, q.Request)})
				}()
			default:
				_ = w.send("choice", answer{ID: q.ID})
			}
		case "infer":
			var q inferenceRequest
			if len(msg.Body) > 9<<20 || json.Unmarshal(msg.Body, &q) != nil || q.ID == 0 || q.Model == "" {
				return errOffline
			}
			go func() {
				text, err := inferOnMac(ctx, q)
				reply := inferenceAnswer{ID: q.ID, Text: text}
				if err != nil {
					reply.Error = err.Error()
				}
				_ = w.send("infer", reply)
			}()
		case "browser":
			var b browserMessage
			if json.Unmarshal(msg.Body, &b) != nil {
				return errOffline
			}
			if b.Epoch != epoch.Load() {
				continue
			}
			if hostErr != nil || host.Send(b.Message) != nil {
				return errOffline
			}
		case "desktop", "snapshot":
			if msg.Kind == "snapshot" {
				msg.Body, err = unpackSnapshot(msg.Body)
				if err != nil {
					return errOffline
				}
			}
			response, err := desktopReply(msg.Body, cfg.URL, hostErr != nil, model != "", review)
			if err != nil {
				return errOffline
			}
			send(response)
		default:
			return errOffline
		}
	}
}

// Keep local registration and the active data location accurate. Preserve
// all other fields as raw JSON, including integer timestamps and IDs.
func desktopReply(raw json.RawMessage, location string, unavailable, deviceWriter bool, review *macReview) (json.RawMessage, error) {
	var envelope, view, config map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	if json.Unmarshal(envelope["result"], &view) != nil || view["Live"] == nil || json.Unmarshal(view["Config"], &config) != nil || config == nil {
		return raw, nil
	}
	if review != nil {
		live := string(view["Live"]) == "true"
		status := review.view(live && string(view["Paused"]) == "false")
		if live {
			view["Phone"], _ = json.Marshal(status)
		}
	}
	config["Registered"], _ = json.Marshal(bridge.Registered())
	config["BridgeUnavailable"], _ = json.Marshal(unavailable)
	config["WorkspaceURL"], _ = json.Marshal(location)
	config["DeviceWriter"], _ = json.Marshal(deviceWriter && string(view["Live"]) == "true")
	view["Config"], _ = json.Marshal(config)
	envelope["result"], _ = json.Marshal(view)
	return json.Marshal(envelope)
}
