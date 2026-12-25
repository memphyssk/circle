// Command recovery checks a restored Railway volume. It has no application
// engine, provider clients, browser port, writer, or job scheduler.
package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/local/circle/internal/storage"
)

// Bind the drill binary to one isolated Railway service at build time.
var target string

func check(root string, key []byte) (map[string]int64, error) {
	scratch, e := os.MkdirTemp("", "circle-restored-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(scratch)
	for _, suffix := range []string{"", "-wal"} {
		name := "circle.sqlite3" + suffix
		src := filepath.Join(root, name)
		info, e := os.Lstat(src)
		if suffix != "" && os.IsNotExist(e) {
			continue
		}
		if e != nil || !info.Mode().IsRegular() || suffix == "" && info.Size() == 0 {
			return nil, errors.New("missing snapshot")
		}
		f, e := os.Open(src)
		if e != nil {
			return nil, e
		}
		out, e := os.OpenFile(filepath.Join(scratch, name), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if e != nil {
			f.Close()
			return nil, e
		}
		n, e := io.Copy(out, f)
		f.Close()
		closed := out.Close()
		if e != nil || closed != nil || n != info.Size() {
			return nil, errors.New("incomplete copy")
		}
	}
	db, e := storage.OpenService(scratch, key)
	if e != nil {
		return nil, e
	}
	defer db.Close()
	result, e := db.RecoveryDrill()
	if e != nil || result["verifiedBoard"] < 1 || result["verifiedFeed"] != result["feedLive"] || result["verifiedOlderFeed"] != result["feedVersions"] {
		return nil, errors.New("restore check failed")
	}
	return result, nil
}

func main() {
	if target == "" || os.Getenv("RAILWAY_SERVICE_ID") != target || os.Getenv("RAILWAY_VOLUME_MOUNT_PATH") != "/data" {
		log.Fatal("isolated service required")
	}
	key, e := hex.DecodeString(os.Getenv("CIRCLE_STORAGE_KEY"))
	if e != nil || len(key) != 32 {
		log.Fatal("missing recovery key")
	}
	result, e := check("/data/workspace", key)
	clear(key)
	if e != nil {
		log.Fatal("snapshot validation failed")
	}
	log.Printf("RESTORE VERIFIED board=%d live=%d older=%d samples=%d", result["verifiedBoard"], result["verifiedFeed"], result["verifiedOlderFeed"], result["verifiedChecks"])
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	srv := http.Server{Addr: ":" + port, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
