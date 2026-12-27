// Circle's private single-workspace service. Terminate TLS at the hosting edge.
package main

import (
	"context"
	"encoding/hex"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
	_ "time/tzdata"

	"github.com/local/circle/internal/storage"
	"github.com/local/circle/internal/workspace"
)

func main() {
	root := os.Getenv("CIRCLE_DATA")
	if root == "" {
		root = "/data"
	}
	if !filepath.IsAbs(root) || filepath.Clean(root) == "/" {
		log.Fatal("invalid volume")
	}
	if os.Getenv("RAILWAY_ENVIRONMENT_ID") != "" && os.Getenv("RAILWAY_VOLUME_MOUNT_PATH") != root {
		log.Fatal("persistent volume required")
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	token := os.Getenv("CIRCLE_DESKTOP_TOKEN")
	diagnostics := os.Getenv("CIRCLE_DIAGNOSTICS_TOKEN")
	if diagnostics == "" {
		diagnostics = token
	}
	key, err := hex.DecodeString(os.Getenv("CIRCLE_STORAGE_KEY"))
	if err != nil || len(key) != 32 || hex.EncodeToString(key) == token {
		log.Fatal("provide distinct storage and access secrets")
	}
	db, err := storage.OpenService(filepath.Join(root, "workspace"), key)
	clear(key)
	if err != nil {
		log.Fatal("unable to open private volume")
	}
	defer db.Close()
	server, err := workspace.NewWithDiagnostics(db, token, diagnostics)
	if err != nil {
		log.Fatal("unable to authenticate workspace or configuration")
	}
	go server.Schedule(context.Background())
	host := "127.0.0.1"
	if os.Getenv("RAILWAY_ENVIRONMENT_ID") != "" {
		host = "0.0.0.0"
	}
	h := http.Server{Addr: host + ":" + port, Handler: server, ReadHeaderTimeout: 8 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	log.Print("workspace ready")
	log.Fatal(h.ListenAndServe())
}
