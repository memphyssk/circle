package storage

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func profile(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Circle ? demo #1")
	t.Setenv("CIRCLE_HOME", dir)
	return dir
}

func openStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func body(t *testing.T, s *Store) []byte {
	t.Helper()
	var b []byte
	if err := s.db.QueryRow("SELECT body FROM state WHERE id=1").Scan(&b); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestStore(t *testing.T) {
	dir := profile(t)
	s := openStore(t)
	var defaults = "preserve defaults"
	if err := s.Load(&defaults); err != nil || defaults != "preserve defaults" {
		t.Fatal("empty state", err, defaults)
	}
	if s2, err := Open(); err == nil {
		s2.Close()
		t.Fatal("second instance opened")
	}
	type State struct{ Display, Token string }
	original := State{"Анна 😀", "test-only-secret-a480d5fd96"}
	if err := s.Save(original); err != nil {
		t.Fatal(err)
	}
	b := body(t, s)
	if err := s.Save(original); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(b[:12], body(t, s)[:12]) {
		t.Fatal("repeated nonce")
	}
	if err := s.Save(make(chan bool)); err == nil {
		t.Fatal("unexpected success with unserializable data")
	}
	s.Close()
	s.Close()
	if err := s.Save("after close"); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
	if err := s.Load(&original); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
	for f, mode := range map[string]os.FileMode{"": 0700, ".test-key": 0600, ".lock": 0600, dbName: 0600} {
		name := filepath.Join(dir, f)
		st, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != mode {
			t.Fatalf("%v mode: %o", f, st.Mode().Perm())
		}
		if f != "" {
			data, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(data, []byte(original.Token)) || bytes.Contains(data, []byte(original.Display)) {
				t.Fatalf("plaintext in %v", f)
			}
		}
	}
	reopened := openStore(t)
	var got State
	if err := reopened.Load(&got); err != nil || got != original {
		t.Fatal(err, got)
	}
	if err := reopened.Save(State{Display: "updated"}); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := reopened.db.QueryRow("SELECT COUNT(*) FROM state").Scan(&count); err != nil || count != 1 {
		t.Fatal("snapshots", count, err)
	}
}

func TestRejectTamperedState(t *testing.T) {
	for _, test := range []string{"truncation", "ciphertext", "nonce", "wrong-key", "missing-key"} {
		t.Run(test, func(t *testing.T) {
			dir := profile(t)
			s := openStore(t)
			if err := s.Save("original"); err != nil {
				t.Fatal(err)
			}
			b := body(t, s)
			switch test {
			case "truncation":
				b = b[:5]
			case "ciphertext":
				b[len(b)-1] ^= 1
			case "nonce":
				b[0] ^= 1
			}
			if _, err := s.db.Exec("UPDATE state SET body=?", b); err != nil {
				t.Fatal(err)
			}
			s.Close()
			k := filepath.Join(dir, ".test-key")
			if test == "missing-key" {
				if err := os.Remove(k); err != nil {
					t.Fatal(err)
				}
				if fresh, err := Open(); err == nil {
					fresh.Close()
					t.Fatal("silently made a new key")
				}
				if _, err := os.Stat(k); !os.IsNotExist(err) {
					t.Fatal("key was replaced")
				}
				return
			}
			if test == "wrong-key" {
				if err := os.WriteFile(k, make([]byte, 32), 0600); err != nil {
					t.Fatal(err)
				}
			}
			changed := openStore(t)
			if err := changed.Save("oops"); err == nil {
				t.Fatal("overwrote unknown state")
			}
			var val string
			if err := changed.Load(&val); err == nil {
				t.Fatal("accepted changed data")
			}
			if err := changed.Save("oops"); err == nil {
				t.Fatal("overwrote damaged state")
			}
			if !bytes.Equal(b, body(t, changed)) {
				t.Fatal("changed stored content")
			}
		})
	}
}

func TestConcurrentWrites(t *testing.T) {
	profile(t)
	s := openStore(t)
	var group sync.WaitGroup
	for i := 0; i < 20; i++ {
		group.Add(1)
		go func(n int) {
			defer group.Done()
			if err := s.Save(n); err != nil {
				t.Error(err)
			}
			var v int
			if err := s.Load(&v); err != nil || v < 0 || v >= 20 {
				t.Error(err, v)
			}
		}(i)
	}
	group.Wait()
}

func TestRejectLinkedDirectory(t *testing.T) {
	dir := profile(t)
	target := t.TempDir()
	if err := os.Symlink(target, dir); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(); err == nil {
		s.Close()
		t.Fatal("accepted symlink as profile")
	}
	if names, err := os.ReadDir(target); err != nil || len(names) != 0 {
		t.Fatal(err, names)
	}
}
