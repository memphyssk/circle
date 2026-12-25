// Circle helper. Invoked by the signed shell, with JSON lines on private pipes.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"github.com/local/circle/internal/app"
	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/creative"
	"github.com/local/circle/internal/storage"
	"github.com/local/circle/internal/workspace"
	"os"
	"sync"
	"time"
)

func main() {
	var writer sync.Mutex
	enc := json.NewEncoder(os.Stdout)
	send := func(o any) { writer.Lock(); defer writer.Unlock(); _ = enc.Encode(o) }
	event := func(name string, v any) { send(app.Object{"event": name, "data": v}) }
	cfg, err := workspace.DesktopConfig()
	if err != nil || cfg != nil {
		if err != nil || cfg.Run(os.Stdin, send) != nil {
			event("fatal", "workspace-offline")
		}
		return
	}
	db, err := storage.Open()
	if err != nil {
		event("fatal", err.Error())
		return
	}
	defer db.Close()
	engine, err := app.NewGIPHY(db, event)
	if err != nil {
		event("fatal", err.Error())
		return
	}
	host, linkErr := bridge.Start(engine.Incoming, engine.Disconnected)
	if linkErr == nil {
		engine.Attach(host)
		defer host.Close()
	}
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				engine.Tick()
			}
		}
	}()
	scan := bufio.NewScanner(os.Stdin)
	scan.Buffer(make([]byte, 4096), 2<<20)
	first := true
	for scan.Scan() {
		var r struct {
			ID, Method string
			Params     app.Params
		}
		if json.Unmarshal(scan.Bytes(), &r) != nil {
			send(app.Object{"id": r.ID, "error": "Invalid request."})
			continue
		}
		if creative.Local(r.Method) {
			go func() {
				out, err := creative.Call(context.Background(), r.Method, r.Params.Live, r.Params.Allow, r.Params.Text, r.Params.Data, r.Params.Kind)
				if err != nil {
					send(app.Object{"id": r.ID, "error": err.Error()})
					return
				}
				send(app.Object{"id": r.ID, "result": out})
			}()
			continue
		}
		if first && r.Method == "state" {
			first = false
			engine.Notify()
			if linkErr != nil {
				event("notice", "Chrome bridge unavailable. Local review remains available.")
			}
		}
		run := func() {
			value, err := engine.Handle(r.Method, r.Params)
			if err != nil {
				send(app.Object{"id": r.ID, "error": err.Error()})
			} else {
				send(app.Object{"id": r.ID, "result": value})
			}
		}
		switch r.Method {
		case "telegramConnect", "backupList", "backupRestore", "perspectives", "amplifyWrite", "alternatives", "thread", "newArt", "archivePreview", "threadsConnect", "sourcesSubscribe":
			go run()
		default:
			run()
		}
	}
}
