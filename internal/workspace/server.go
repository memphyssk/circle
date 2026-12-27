package workspace

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/local/circle/internal/app"
	"github.com/local/circle/internal/bridge"
	"golang.org/x/net/websocket"
)

// One engine, lock and volume per deployment. A token never selects a
// workspace by path or gives access to other tenants.
type Server struct {
	store       checkStore
	engine      *app.Engine
	token       string
	diagnostics string
	connected   atomic.Bool
	browser     atomic.Bool
	independent atomic.Bool
	drilling    atomic.Bool
	active      atomic.Pointer[wire]
	diagMu      sync.Mutex
	diagTokens  float64
	diagAt      time.Time
}

func New(db app.DB, token string) (*Server, error) {
	return NewWithDiagnostics(db, token, token)
}

func NewWithDiagnostics(db app.DB, token, diagnostics string) (*Server, error) {
	if !secretRE.MatchString(token) {
		return nil, errors.New("invalid desktop token")
	}
	if !secretRE.MatchString(diagnostics) {
		return nil, errors.New("invalid diagnostics token")
	}
	s := &Server{token: token, diagnostics: diagnostics, diagTokens: 20}
	s.store, _ = db.(checkStore)
	engine, err := app.NewGIPHY(db, func(name string, v any) {
		if w := s.active.Load(); w != nil {
			_ = w.send("desktop", app.Object{"event": name, "data": v})
		}
	})
	if err != nil {
		return nil, err
	}
	s.engine = engine
	return s, nil
}

func (s *Server) Schedule(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.engine.Tick()
			if s.store != nil {
				if err := s.record(false); err != nil {
					log.Print("Could not save scheduler check")
				}
			}
		}
	}
}

func (s *Server) ServeHTTP(out http.ResponseWriter, r *http.Request) {
	out.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == "/v1/feed" {
		s.diagnosticsHTTP(out, r)
		return
	}
	if r.URL.Path == "/v1/checks" || r.URL.Path == "/v1/checks/followup" || strings.HasPrefix(r.URL.Path, "/v1/history/") {
		s.ops(out, r)
		return
	}
	if r.Method != "GET" || r.URL.RawQuery != "" {
		http.NotFound(out, r)
		return
	}
	if r.URL.Path == "/healthz" {
		out.Header().Set("Content-Type", "application/json")
		json.NewEncoder(out).Encode(map[string]string{"version": bridge.TabVersion, "status": "ok"})
		return
	}
	if r.URL.Path == browserPath {
		s.browserHTTP(out, r)
		return
	}
	if r.URL.Path != endpoint || r.Header.Get("Origin") != origin || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.token)) != 1 {
		http.Error(out, "unauthorized", http.StatusUnauthorized)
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
	if !s.connected.CompareAndSwap(false, true) {
		http.Error(out, "already connected", 409)
		return
	}
	defer s.connected.Store(false)
	websocket.Handler(s.serve).ServeHTTP(out, r)
}

// A browser link belongs only to one connection. It is never reassigned
// to the next Mac, even if a provider replies after disconnection.
type sender struct {
	w     *wire
	epoch uint64
}
type browserMessage struct {
	Epoch   uint64
	Message json.RawMessage
}

func (b sender) Send(v any) error {
	var raw json.RawMessage
	switch t := v.(type) {
	case []byte:
		raw = t
	case json.RawMessage:
		raw = t
	default:
		data, err := json.Marshal(t)
		if err != nil {
			return err
		}
		raw = data
	}
	return b.w.send("browser", browserMessage{b.epoch, raw})
}

func (s *Server) serve(conn *websocket.Conn) {
	w := newWire(conn, 9<<20)
	s.active.Store(w)
	var tasks sync.WaitGroup
	var epoch uint64
	device := deviceLink{w: w, done: make(chan struct{})}
	google := &googleSession{done: device.done, w: w}
	plan := &planSession{done: device.done, w: w}
	detach := func() {
		if epoch != 0 {
			s.engine.Disconnected()
			s.engine.Attach(nil)
			s.browser.Store(false)
			epoch = 0
		}
		s.engine.SetPlanInference(nil)
	}
	defer func() {
		s.active.Store(nil)
		conn.Close()
		close(device.done)
		detach()
		s.engine.SetDevice(nil)
		tasks.Wait()
	}()
	first := true
	var archive archiveUpload
	var review serviceReview
	defer review.end()
	slots := make(chan struct{}, 16)
	if w.send("ready", bridge.TabVersion) != nil {
		return
	}
	for {
		msg, err := w.read()
		if err != nil {
			return
		}
		switch msg.Kind {
		case "ping":
			if w.send("pong", nil) != nil {
				return
			}
		case "device":
			if epoch != 0 || !first || string(msg.Body) != "true" {
				return
			}
			s.engine.SetDevice(device.choose)
			s.engine.SetPlanInference(device.infer)
		case "planDevice":
			if string(msg.Body) != "true" {
				return
			}
			s.engine.SetPlanInference(device.infer)
		case "google":
			google.receive(msg.Body)
		case "plan":
			plan.receive(msg.Body)
		case "choice":
			device.result(msg.Body)
		case "infer":
			device.inferenceResult(msg.Body)
		case "disconnect":
			detach()
		case "browser":
			var b browserMessage
			if json.Unmarshal(msg.Body, &b) != nil || b.Epoch == 0 || len(b.Message) > 8<<20 {
				return
			}
			if epoch == 0 {
				if !bridge.ValidHello(b.Message) || !s.browser.CompareAndSwap(false, true) {
					return
				}
				epoch = b.Epoch
				s.engine.Attach(sender{w, epoch})
			}
			if b.Epoch != epoch {
				return
			}
			s.engine.Incoming(b.Message)
		case "phone":
			var q phoneCall
			if len(msg.Body) > 32<<10 || json.Unmarshal(msg.Body, &q) != nil {
				return
			}
			answer, _ := review.handle(s.engine, q)
			if w.send("phone", answer) != nil {
				return
			}
		case "archive":
			if !archive.append(msg.Body) {
				return
			}
		case "archiveCancel":
			archive = archiveUpload{}
		case "desktop":
			var req struct {
				ID, Method string
				Params     app.Params
			}
			if len(msg.Body) > 2<<20 || json.Unmarshal(msg.Body, &req) != nil || req.ID == "" || len(req.ID) > 100 || len(req.Method) > 100 {
				return
			}
			if req.Method == "state" && first {
				first = false
				s.engine.Notify()
			}
			var imported archivePart
			if req.Method == "archivePreview" {
				if !req.Params.Live || req.ID != archive.part.ID || req.Params.Data != "" {
					return
				}
				imported = archive.part
				archive = archiveUpload{}
			}
			run := func() {
				var result any
				var e error
				switch req.Method {
				case "archivePreview":
					result, e = s.engine.PreviewArchive(imported.Name, imported.Data)
				case "install", "phoneStart", "phoneConfirm", "phoneStop":
					e = errors.New("This control must be handled on the Mac.")
				case "connect", "agendaConnect":
					result, e = s.engine.GoogleLogin(req.Method, req.Params, googleLogin{req.ID, google})
				case "astraLogin":
					result, e = s.engine.PlanLogin(req.Params, plan.login(req.ID))
				default:
					result, e = s.engine.Handle(req.Method, req.Params)
				}
				reply := app.Object{"id": req.ID, "result": result}
				if e != nil {
					reply = app.Object{"id": req.ID, "error": e.Error()}
				}
				if w.reply(reply, req.Method == "state" && e == nil) != nil {
					conn.Close()
				}
			}
			// Long requests can prompt the desktop for confirmation. Keep reading
			// Chrome and confirmation messages while they run, as in the local pipe.
			switch req.Method {
			case "telegramConnect", "backupList", "backupRestore", "perspectives", "amplifyWrite", "alternatives", "thread", "newArt", "archivePreview", "threadsConnect", "sourcesSubscribe":
				select {
				case slots <- struct{}{}:
					tasks.Add(1)
					go func() { defer tasks.Done(); defer func() { <-slots }(); run() }()
				default:
					_ = w.send("desktop", app.Object{"id": req.ID, "error": "Too many pending requests."})
				}
			default:
				run()
			}
		default:
			return
		}
	}
}
