// Package storage keeps an authenticated JSON snapshot and encrypted feed rows.
// SQLite sees only ciphertext, opaque feed keys and first-seen timestamps.
package storage

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"

	_ "modernc.org/sqlite"
)

const (
	dbName  = "circle.sqlite3"
	keySize = 32
	aad     = "Circle/state/AES-256-GCM/v1"
)

// Store holds a process lock for its lifetime. Individual operations are safe
// for concurrent callers. The app owns synchronization of the state it passes in.
type Store struct {
	mu       sync.Mutex
	lock     *os.File
	db       *sql.DB
	aead     cipher.AEAD
	verified bool
	revision atomic.Uint64
	history  *journal
}

// Open uses the user's macOS Keychain. An explicit CIRCLE_HOME selects an
// entirely separate test profile, with a file key unsuitable for real accounts.
func Open() (*Store, error) {
	dir := os.Getenv("CIRCLE_HOME")
	test := dir != ""
	if test {
		if !filepath.IsAbs(dir) || filepath.Clean(dir) == "/" {
			return nil, errors.New("CIRCLE_HOME requires an absolute test directory")
		}
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(home, "Library", "Application Support", "Circle")
	}
	return openDirectory(dir, test, nil)
}

// OpenService uses a deployment secret separate from the persistent volume.
// The service must never create a plaintext test key or use the Mac Keychain.
func OpenService(dir string, key []byte) (*Store, error) {
	if !filepath.IsAbs(dir) || filepath.Clean(dir) == "/" || len(key) != keySize {
		return nil, errors.New("expected an absolute service data directory and a 32-byte key")
	}
	return openDirectory(dir, false, key)
}

func openDirectory(dir string, test bool, serviceKey []byte) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSticky != 0 {
		return nil, errors.New("Circle requires a private application directory")
	}
	if info.Mode().Perm() != 0700 {
		if test || serviceKey != nil {
			// Never chmod an arbitrary, populated path from the environment.
			entries, err := os.ReadDir(dir)
			if err != nil {
				return nil, err
			}
			if len(entries) != 0 {
				return nil, errors.New("use a dedicated private CIRCLE_HOME directory (mode 0700)")
			}
		}
		if err := os.Chmod(dir, 0700); err != nil {
			return nil, err
		}
	}
	lock, err := privateFile(filepath.Join(dir, ".lock"))
	if err != nil {
		return nil, err
	}
	s := &Store{lock: lock}
	ok := false
	defer func() {
		if !ok {
			s.Close()
		}
	}()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.New("Circle is already running for this profile")
		}
		return nil, fmt.Errorf("lock Circle profile: %w", err)
	}
	path := filepath.Join(dir, dbName)
	// SQLite normally creates files according to the user's umask.
	f, err := privateFile(path)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "mode=rw&_pragma=synchronous%28FULL%29"}
	s.db, err = sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	s.db.SetMaxOpenConns(1)
	if _, err = s.db.Exec(`CREATE TABLE IF NOT EXISTS state (
  id INTEGER PRIMARY KEY CHECK(id=1), body BLOB NOT NULL
 )`); err != nil {
		return nil, fmt.Errorf("open Circle database: %w", err)
	}
	if _, err = s.db.Exec(feedSchema); err != nil {
		return nil, fmt.Errorf("open Circle feed: %w", err)
	}
	var existing bool
	if err = s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM state) OR EXISTS(SELECT 1 FROM feed)").Scan(&existing); err != nil {
		return nil, err
	}
	var key []byte
	if serviceKey != nil {
		key = append([]byte(nil), serviceKey...)
	} else if test {
		key, err = testKey(dir, !existing)
	} else {
		key, err = keychainKey(!existing)
	}
	if err != nil {
		return nil, err
	}
	defer clear(key)
	if len(key) != keySize {
		return nil, errors.New("invalid Circle encryption key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	s.aead, err = cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if serviceKey != nil {
		if err = s.enableHistory(key); err != nil {
			return nil, err
		}
	}
	s.verified = !existing
	ok = true
	return s, nil
}

func privateFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && (!info.Mode().IsRegular() || info.Sys().(*syscall.Stat_t).Nlink != 1) {
		err = errors.New("unsafe Circle storage file")
	}
	if err == nil && info.Mode().Perm() != 0600 {
		err = f.Chmod(0600)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func newKey() ([]byte, error) {
	key := make([]byte, keySize)
	_, err := rand.Read(key)
	return key, err
}

func testKey(dir string, create bool) ([]byte, error) {
	path := filepath.Join(dir, ".test-key")
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err == nil {
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			return nil, err
		}
		if !st.Mode().IsRegular() || st.Mode().Perm() != 0600 || st.Size() != keySize {
			return nil, errors.New("invalid Circle test key")
		}
		key := make([]byte, keySize)
		_, err = f.ReadAt(key, 0)
		return key, err
	}
	if !create || !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("open Circle test key: %w", err)
	}
	key, err := newKey()
	if err != nil {
		return nil, err
	}
	f, err = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	if _, err = f.Write(key); err == nil {
		err = f.Sync()
	}
	if shutdown := f.Close(); err == nil {
		err = shutdown
	}
	if err != nil {
		return nil, err
	}
	return key, nil
}

// read requires the store lock. Never mistake a bad key or damaged record
// for an empty database. A subsequent Save must also fail in that situation.
func (s *Store) read() ([]byte, error) {
	var body []byte
	err := s.db.QueryRow("SELECT body FROM state WHERE id=1").Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		// A feed write may have committed before the first state save.
		// Verify the profile key against a feed row in that case.
		return nil, s.verifyFeedKey()
	}
	if err != nil {
		return nil, err
	}
	n := s.aead.NonceSize()
	if len(body) < n+s.aead.Overhead() {
		return nil, errors.New("incomplete Circle state")
	}
	plain, err := s.aead.Open(nil, body[:n], body[n:], []byte(aad))
	if err != nil {
		return nil, errors.New("cannot authenticate Circle state, check the original key and database")
	}
	return plain, nil
}

// Load decodes the saved state. An empty store leaves v untouched.
func (s *Store) Load(v any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return os.ErrClosed
	}
	s.verified = false
	plain, err := s.read()
	if err != nil {
		return err
	}
	if plain != nil {
		defer clear(plain)
		if err = json.Unmarshal(plain, v); err != nil {
			return fmt.Errorf("decode Circle state: %w", err)
		}
		if s.history != nil {
			tx, e := s.db.Begin()
			if e != nil {
				return e
			}
			defer tx.Rollback()
			publish, e := s.saveBoard(tx, plain)
			if e != nil {
				return e
			}
			if e = tx.Commit(); e != nil {
				return e
			}
			publish()
		}
	}
	s.verified = true
	return nil
}

// Before mutating either table, authenticate an existing profile at least once.
// The caller holds the store lock.
func (s *Store) writable() error {
	if s.db == nil {
		return os.ErrClosed
	}
	if !s.verified {
		old, err := s.read()
		if err != nil {
			return err
		}
		clear(old)
		s.verified = true
	}
	return nil
}

func (s *Store) seal(plain, associated []byte) ([]byte, error) {
	n := s.aead.NonceSize()
	nonce := make([]byte, n, n+len(plain)+s.aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return s.aead.Seal(nonce, nonce, plain, associated), nil
}

// Save commits the sealed state and its service history in one transaction.
func (s *Store) Save(v any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.writable(); err != nil {
		return err
	}
	plain, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode Circle state: %w", err)
	}
	defer clear(plain)
	body, err := s.seal(plain, []byte(aad))
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	publish, err := s.saveBoard(tx, plain)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO state(id,body) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET body=excluded.body", body)
	if err != nil {
		return fmt.Errorf("commit Circle state: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	publish()
	s.revision.Add(1)
	return nil
}

func (s *Store) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db != nil {
		s.db.Close()
		s.db = nil
	}
	s.aead = nil
	if s.history != nil {
		clear(s.history.key)
		s.history = nil
	}
	// Keep the lock file in place, so two processes cannot lock different inodes.
	if s.lock != nil {
		s.lock.Close()
		s.lock = nil
	}
}
