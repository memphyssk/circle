package storage

import (
	"errors"
	"io"
	"os"
)

// Revision is a process-local change counter, never a cloud concurrency token.
func (s *Store) Revision() uint64 { return s.revision.Load() }

// Snapshot visits both tables in a single committed revision. Neither visitor
// may re-enter Store. Plaintext is short lived and never staged on disk.
func (s *Store) Snapshot(state func([]byte) error, row func(string, int64, []byte) error) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return 0, os.ErrClosed
	}
	data, err := s.read()
	if err != nil {
		return 0, err
	}
	err = state(data)
	clear(data)
	if err != nil {
		return 0, err
	}
	rows, err := s.db.Query("SELECT key,seen,body FROM feed ORDER BY key")
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var at int64
		var encrypted []byte
		if err := rows.Scan(&k, &at, &encrypted); err != nil {
			return 0, err
		}
		plain, err := s.openFeed(k, at, encrypted)
		if err != nil {
			return 0, err
		}
		err = row(k, at, plain)
		clear(plain)
		if err != nil {
			return 0, err
		}
	}
	return s.Revision(), rows.Err()
}

// Recover imports a portable workspace into a fresh profile in one SQL
// transaction. Reseal every record with the destination Mac's Keychain key.
// next must consume and validate its stream to EOF before anything commits.
func (s *Store) Recover(revision uint64, data []byte, next func() (string, int64, []byte, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.writable(); err != nil {
		return err
	}
	if revision != s.Revision() || len(data) == 0 {
		return errors.New("profile changed")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM feed)").Scan(&exists); err != nil {
		return err
	}
	if exists {
		return errors.New("feed exists")
	}
	enc, err := s.seal(data, []byte(aad))
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT OR REPLACE INTO state(id,body) VALUES(1,?)", enc); err != nil {
		return err
	}
	stmt, err := tx.Prepare("INSERT INTO feed(key,seen,body) VALUES(?,?,?)")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for {
		k, at, raw, err := next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if !validFeedKey(k) || at <= 0 || len(raw) == 0 {
			return errors.New("invalid archived feed record")
		}
		cipher, err := s.seal(raw, feedAAD(k, at))
		if err != nil {
			return err
		}
		if _, err = stmt.Exec(k, at, cipher); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err == nil {
		s.revision.Add(1)
	}
	return err
}
