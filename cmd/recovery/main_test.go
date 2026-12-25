package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/local/circle/internal/storage"
)

func TestIsolatedRecoveryCopy(t *testing.T) {
	dir := t.TempDir()
	key := bytes.Repeat([]byte{25}, 32)
	if _, e := check(dir, key); e == nil {
		t.Fatal("empty restore accepted")
	}
	db, e := storage.OpenService(dir, key)
	if e != nil {
		t.Fatal(e)
	}
	if e = db.Save(map[string]any{"Real": map[string]string{"note": "synthetic test"}}); e != nil {
		t.Fatal(e)
	}
	db.Close()
	name := filepath.Join(dir, "circle.sqlite3")
	original, e := os.ReadFile(name)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := check(dir, bytes.Repeat([]byte{26}, 32)); e == nil {
		t.Fatal("wrong recovery key accepted")
	}
	result, e := check(dir, key)
	if e != nil || result["verifiedBoard"] != 1 {
		t.Fatal(e, result)
	}
	after, e := os.ReadFile(name)
	if e != nil || !bytes.Equal(original, after) {
		t.Fatal("changed the original")
	}
}
