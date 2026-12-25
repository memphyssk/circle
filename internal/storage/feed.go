package storage

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
)

// Keep the archive out of the frequently rewritten workspace snapshot. The
// index also lets SQLite stream a date range without sorting decrypted bodies.
const feedSchema = `
CREATE TABLE IF NOT EXISTS feed (
    key TEXT PRIMARY KEY NOT NULL,
    seen INTEGER NOT NULL,
    body BLOB NOT NULL
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS feed_recent ON feed(seen DESC, key ASC);`

var errFeedKey = errors.New("expected an opaque SHA-256 feed key")

func validFeedKey(key string) bool {
	if len(key) != sha256.Size*2 {
		return false
	}
	var digest [sha256.Size]byte
	_, err := hex.Decode(digest[:], []byte(key))
	return err == nil
}

// Domain separation prevents substitution between state and feed. Binding
// both indexed columns also detects moving a ciphertext or changing its date.
func feedAAD(key string, at int64) []byte {
	return binary.BigEndian.AppendUint64([]byte("Circle/feed/AES-256-GCM/v1/"+key), uint64(at))
}

func (s *Store) openFeed(key string, at int64, body []byte) ([]byte, error) {
	n := s.aead.NonceSize()
	if !validFeedKey(key) || len(body) < n+s.aead.Overhead() {
		return nil, errors.New("invalid Circle feed row")
	}
	data, err := s.aead.Open(nil, body[:n], body[n:], feedAAD(key, at))
	if err != nil {
		return nil, errors.New("cannot authenticate Circle feed row, check the original key and database")
	}
	return data, nil
}

// verifyFeedKey is used only when there is no state snapshot to authenticate.
func (s *Store) verifyFeedKey() error {
	var key string
	var at int64
	var body []byte
	err := s.db.QueryRow("SELECT key,seen,body FROM feed LIMIT 1").Scan(&key, &at, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	plain, err := s.openFeed(key, at, body)
	clear(plain)
	return err
}

func (s *Store) feedWrite(change func(*sql.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.writable(); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := change(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.revision.Add(1)
	return nil
}

// FeedPut atomically stores new and updated records. Callers supply the
// original first-seen Unix millisecond for each record, including updates.
func (s *Store) FeedPut(rows map[string][]byte, timestamps map[string]int64) error {
	return s.feedWrite(func(tx *sql.Tx) error {
		read, err := tx.Prepare("SELECT seen,body FROM feed WHERE key=?")
		if err != nil {
			return err
		}
		defer read.Close()
		write, err := tx.Prepare(`INSERT INTO feed(key,seen,body) VALUES(?,?,?)
ON CONFLICT(key) DO UPDATE SET seen=excluded.seen, body=excluded.body`)
		if err != nil {
			return err
		}
		defer write.Close()
		for key, data := range rows {
			if !validFeedKey(key) {
				return errFeedKey
			}
			at, ok := timestamps[key]
			if !ok || len(data) == 0 {
				return errors.New("feed record requires a first-seen timestamp and body")
			}
			// A damaged record must not become an ordinary overwrite on retry.
			old, err := s.readFeed(key, read.QueryRow(key))
			if err != nil {
				return err
			}
			if s.history != nil && len(old) > 0 && !bytes.Equal(old, data) {
				if _, err = tx.Exec("INSERT INTO feed_versions(key,seen,body) SELECT key,seen,body FROM feed WHERE key=?", key); err != nil {
					clear(old)
					return err
				}
			}
			clear(old)
			body, err := s.seal(data, feedAAD(key, at))
			if err != nil {
				return err
			}
			if _, err := write.Exec(key, at, body); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) readFeed(key string, row *sql.Row) ([]byte, error) {
	var at int64
	var body []byte
	err := row.Scan(&at, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.openFeed(key, at, body)
}

// FeedGet returns (nil, nil) only when the requested key is absent.
func (s *Store) FeedGet(key string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil, os.ErrClosed
	}
	if !validFeedKey(key) {
		return nil, errFeedKey
	}
	return s.readFeed(key, s.db.QueryRow("SELECT seen,body FROM feed WHERE key=?", key))
}

// FeedEach visits one authenticated record at a time, newest first, including
// the millisecond specified by since. The visitor may retain data and return an
// error to stop. It runs under the store lock and must not call Store methods.
func (s *Store) FeedEach(since int64, visit func(key string, at int64, data []byte) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return os.ErrClosed
	}
	rows, err := s.db.Query("SELECT key,seen,body FROM feed WHERE seen>=? ORDER BY seen DESC,key ASC", since)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var at int64
		var body []byte
		if err := rows.Scan(&key, &at, &body); err != nil {
			return err
		}
		data, err := s.openFeed(key, at, body)
		if err != nil {
			return err
		}
		if err := visit(key, at, data); err != nil {
			return err
		}
	}
	return rows.Err()
}

// FeedPrune removes explicitly selected records and all records strictly older
// than before. The whole change commits together, even for large key sets.
func (s *Store) FeedPrune(before int64, keys []string) error {
	return s.feedWrite(func(tx *sql.Tx) error {
		if s.history != nil {
			if _, err := tx.Exec("INSERT INTO feed_versions(key,seen,body) SELECT key,seen,body FROM feed WHERE seen<?", before); err != nil {
				return err
			}
		}
		if _, err := tx.Exec("DELETE FROM feed WHERE seen<?", before); err != nil {
			return err
		}
		if len(keys) == 0 {
			return nil
		}
		remove, err := tx.Prepare("DELETE FROM feed WHERE key=?")
		if err != nil {
			return err
		}
		defer remove.Close()
		for _, key := range keys {
			if !validFeedKey(key) {
				return errFeedKey
			}
			if s.history != nil {
				if _, err := tx.Exec("DELETE FROM feed_versions WHERE key=?", key); err != nil {
					return err
				}
			}
			if _, err := remove.Exec(key); err != nil {
				return err
			}
		}
		return nil
	})
}

// FeedLarge is an index-only check. Defer a long archive pass until after
// the desktop has its first workspace snapshot.
func (s *Store) FeedLarge() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return false
	}
	var large bool
	return s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM feed LIMIT 1 OFFSET 5000)").Scan(&large) == nil && large
}
