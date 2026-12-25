package storage

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

func feedTestKey(post string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(post))) }

func feedTestPut(t *testing.T, s *Store, key string, at int64, data string) {
	t.Helper()
	if err := s.FeedPut(map[string][]byte{key: []byte(data)}, map[string]int64{key: at}); err != nil {
		t.Fatal(err)
	}
}

func TestFeedUpgradeAndRetention(t *testing.T) {
	dir := profile(t)
	old := openStore(t)
	if err := old.Save("existing account"); err != nil {
		t.Fatal(err)
	}
	// Reproduce a state-only installation from an earlier release.
	if _, err := old.db.Exec("DROP TABLE feed"); err != nil {
		t.Fatal(err)
	}
	snapshot := body(t, old)
	old.Close()
	s := openStore(t)
	const rawID = "urn:li:activity:3271948000483030419"
	const privateText = `{"post":"` + rawID + `","author":"Private-Ada-72b8f971"}`
	a, b, c := feedTestKey(rawID), feedTestKey("middle"), feedTestKey("oldest")
	values := map[string][]byte{a: []byte(privateText), b: []byte("middle"), c: []byte("oldest")}
	if err := s.FeedPut(values, map[string]int64{a: 300, b: 200, c: 100}); err != nil {
		t.Fatal(err)
	}
	var sealed []byte
	if err := s.db.QueryRow("SELECT body FROM feed WHERE key=?", a).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	feedTestPut(t, s, a, 300, privateText)
	var updated []byte
	if err := s.db.QueryRow("SELECT body FROM feed WHERE key=?", a).Scan(&updated); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(sealed[:s.aead.NonceSize()], updated[:s.aead.NonceSize()]) {
		t.Fatal("feed update reused a nonce")
	}
	s.Close()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte(rawID)) || bytes.Contains(raw, []byte("Private-Ada-72b8f971")) {
			t.Fatal("unencrypted feed content on disk")
		}
	}
	s = openStore(t)
	var got []string
	if err := s.FeedEach(200, func(key string, at int64, data []byte) error {
		got = append(got, fmt.Sprintf("%s:%d", key, at))
		if !bytes.Equal(values[key], data) {
			t.Fatal("invalid feed contents")
		}
		return nil
	}); err != nil || !reflect.DeepEqual(got, []string{a + ":300", b + ":200"}) {
		t.Fatal(got, err)
	}
	if err := s.FeedPrune(200, []string{a, rawID}); err == nil {
		t.Fatal("accepted a raw key")
	}
	for key, value := range values {
		if data, err := s.FeedGet(key); err != nil || !bytes.Equal(data, value) {
			t.Fatal("partial prune", err)
		}
	}
	if err := s.FeedPrune(200, []string{a, a}); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{a, c} {
		if data, err := s.FeedGet(key); err != nil || data != nil {
			t.Fatal("expected miss", data, err)
		}
	}
	if data, err := s.FeedGet(b); err != nil || string(data) != "middle" {
		t.Fatal("deleted boundary record", err)
	}
	if !bytes.Equal(body(t, s), snapshot) {
		t.Fatal("feed changes rewrote state")
	}
}

func TestFeedAuthentication(t *testing.T) {
	for _, change := range []string{"key", "timestamp", "truncated", "ciphertext", "state"} {
		t.Run(change, func(t *testing.T) {
			profile(t)
			s := openStore(t)
			if err := s.Save("workspace"); err != nil {
				t.Fatal(err)
			}
			key, recent := feedTestKey("first"), feedTestKey("second")
			feedTestPut(t, s, key, 100, "private data")
			feedTestPut(t, s, recent, 200, "newest")
			var err error
			switch change {
			case "key":
				other := feedTestKey("moved")
				_, err = s.db.Exec("UPDATE feed SET key=? WHERE key=?", other, key)
				key = other
			case "timestamp":
				_, err = s.db.Exec("UPDATE feed SET seen=101 WHERE key=?", key)
			case "truncated":
				_, err = s.db.Exec("UPDATE feed SET body=x'0011' WHERE key=?", key)
			case "ciphertext":
				_, err = s.db.Exec("UPDATE feed SET body=zeroblob(length(body)) WHERE key=?", key)
			case "state":
				_, err = s.db.Exec("UPDATE feed SET body=(SELECT body FROM state) WHERE key=?", key)
			}
			if err != nil {
				t.Fatal(err)
			}
			// A visitor can stop before the damaged row. This also verifies
			// that the store does not eagerly decrypt the whole archive.
			stop := errors.New("stop")
			if err := s.FeedEach(0, func(k string, at int64, data []byte) error {
				if k != recent {
					t.Fatal("expected newest record first")
				}
				return stop
			}); !errors.Is(err, stop) {
				t.Fatal(err)
			}
			count := 0
			if err := s.FeedEach(0, func(string, int64, []byte) error {
				count++
				return nil
			}); err == nil || count != 1 {
				t.Fatal("failed to report corrupt row", count, err)
			}
			if data, err := s.FeedGet(key); err == nil || data != nil {
				t.Fatal("accepted damaged record on retry")
			}
			if err := s.FeedPut(map[string][]byte{key: []byte("new"), recent: []byte("changed")},
				map[string]int64{key: 100, recent: 200}); err == nil {
				t.Fatal("overwrote unauthenticated record")
			}
			if data, err := s.FeedGet(recent); err != nil || string(data) != "newest" {
				t.Fatal("partial feed write", err)
			}
		})
	}
}

func TestFeedOnlyKeyLoss(t *testing.T) {
	dir := profile(t)
	s := openStore(t)
	key := feedTestKey("only")
	feedTestPut(t, s, key, 100, "protected")
	s.Close()
	filename := filepath.Join(dir, ".test-key")
	if err := os.WriteFile(filename, make([]byte, keySize), 0600); err != nil {
		t.Fatal(err)
	}
	s = openStore(t)
	if s.FeedPrune(200, nil) == nil || s.Save("wrong key") == nil || s.Load(new(string)) == nil {
		t.Fatal("failed to protect feed-only workspace on key mismatch")
	}
	s.Close()
	if err := os.Remove(filename); err != nil {
		t.Fatal(err)
	}
	if replacement, err := Open(); err == nil {
		replacement.Close()
		t.Fatal("created a new key over an encrypted feed archive")
	}
}

func TestFeedValidationAndConcurrentUse(t *testing.T) {
	profile(t)
	s := openStore(t)
	key := feedTestKey("valid")
	if s.FeedPut(map[string][]byte{key: []byte("x")}, nil) == nil ||
		s.FeedPut(map[string][]byte{"raw-id": []byte("x")}, map[string]int64{"raw-id": 1}) == nil ||
		s.FeedPut(map[string][]byte{key: nil}, map[string]int64{key: 1}) == nil {
		t.Fatal("accepted an incomplete record")
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			k := feedTestKey(fmt.Sprint(i))
			if err := s.FeedPut(map[string][]byte{k: []byte("item")}, map[string]int64{k: 42}); err != nil {
				t.Error(err)
			}
			if err := s.Save(i); err != nil {
				t.Error(err)
			}
			if got, err := s.FeedGet(k); err != nil || string(got) != "item" {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	count := 0
	last := ""
	if err := s.FeedEach(42, func(k string, at int64, data []byte) error {
		if last >= k {
			t.Fatal("unstable tie break")
		}
		last, count = k, count+1
		return nil
	}); err != nil || count != 12 {
		t.Fatal(err, count)
	}
	s.Close()
	_, err := s.FeedGet(key)
	for _, e := range []error{err, s.FeedPut(nil, nil), s.FeedPrune(0, nil), s.FeedEach(0, nil)} {
		if !errors.Is(e, os.ErrClosed) {
			t.Fatal("closed store", e)
		}
	}
}
