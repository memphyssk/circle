package storage

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
)

// RecoveryDrill opens a consistent encrypted copy with a separate SQLite
// connection. No application engine, scheduler or message sender runs there.
// Validation uses the running service's key without persisting another key.
func (s *Store) RecoveryDrill() (map[string]int64, error) {
	dir, err := os.MkdirTemp("", "circle-verify-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, dbName)
	scratch := &Store{}
	defer scratch.Close()
	err = func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.db == nil || s.history == nil {
			return os.ErrClosed
		}
		scratch.aead = s.aead
		scratch.history = &journal{key: bytes.Clone(s.history.key)}
		_, e := s.db.Exec("VACUUM INTO ?", path)
		return e
	}()
	if err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}
	scratch.db, err = sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	scratch.db.SetMaxOpenConns(1)
	var result string
	if err = scratch.db.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil || result != "ok" {
		return nil, errors.New("restored SQLite failed integrity check")
	}
	counts, err := scratch.HistoryCounts()
	if err != nil {
		return nil, err
	}
	var board struct{ Real json.RawMessage }
	_, err = scratch.Snapshot(func(b []byte) error { return json.Unmarshal(b, &board) }, func(_ string, _ int64, b []byte) error {
		if !json.Valid(b) {
			return errors.New("invalid live feed record")
		}
		counts["verifiedFeed"]++
		return nil
	})
	if err != nil {
		return nil, err
	}
	defer clear(board.Real)
	if counts["boards"] > 0 {
		v, e := scratch.BoardAt(counts["boards"])
		if e != nil {
			return nil, e
		}
		defer clear(v)
		if !bytes.Equal(v, board.Real) {
			return nil, errors.New("live and historical boards disagree")
		}
		counts["verifiedBoard"] = counts["boards"]
	}
	rows, e := scratch.db.Query("SELECT key,seen,body FROM feed_versions")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var at int64
		var body []byte
		if e = rows.Scan(&key, &at, &body); e != nil {
			return nil, e
		}
		b, e := scratch.openFeed(key, at, body)
		valid := e == nil && json.Valid(b)
		clear(b)
		if !valid {
			return nil, errors.New("unreadable archived feed")
		}
		counts["verifiedOlderFeed"]++
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if e = rows.Close(); e != nil {
		return nil, e
	}
	e = scratch.ReadChecks(func(_ int64, b json.RawMessage) error {
		if !json.Valid(b) {
			return errors.New("invalid restored health check")
		}
		counts["verifiedChecks"]++
		return nil
	})
	return counts, e
}
