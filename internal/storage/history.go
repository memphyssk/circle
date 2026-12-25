package storage

import (
	"bytes"
	"compress/gzip"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

// The private service keeps an immutable, reconstructable version of each
// committed Real board, separate from the small live lists. Authentication,
// pairing, backup settings, tokens and demo records are outside this board.
const historySchema = `
CREATE TABLE IF NOT EXISTS board_parts(id BLOB PRIMARY KEY, body BLOB NOT NULL) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS board_versions(id INTEGER PRIMARY KEY, at INTEGER NOT NULL, body BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS feed_versions(id INTEGER PRIMARY KEY, key TEXT NOT NULL, seen INTEGER NOT NULL, body BLOB NOT NULL);
CREATE INDEX IF NOT EXISTS feed_older ON feed_versions(key);
CREATE TABLE IF NOT EXISTS checks(at INTEGER PRIMARY KEY, body BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS check_windows(at INTEGER PRIMARY KEY REFERENCES checks(at));
`

type journal struct {
	key   []byte
	last  []byte
	parts map[[32]byte]bool
}

func (s *Store) enableHistory(key []byte) error {
	if _, err := s.db.Exec(historySchema); err != nil {
		return err
	}
	h := hmac.New(sha256.New, key)
	h.Write([]byte("Circle/board-index/v1"))
	s.history = &journal{key: h.Sum(nil)}
	return nil
}
func (s *Store) openRecord(body []byte, aad string) ([]byte, error) {
	n := s.aead.NonceSize()
	if len(body) < n+s.aead.Overhead() {
		return nil, errors.New("truncated Circle journal")
	}
	return s.aead.Open(nil, body[:n], body[n:], []byte(aad))
}
func (j *journal) id(b []byte) [32]byte {
	h := hmac.New(sha256.New, j.key)
	h.Write(b)
	var k [32]byte
	h.Sum(k[:0])
	return k
}

// Use record boundaries when possible. A newly prepended history item
// should not force another encrypted copy of all the media after it.
func chunkLength(b []byte) int {
	if len(b) <= 4096 {
		return len(b)
	}
	limit := min(len(b), 65536)
	// Align long encoded attachments irrespective of an earlier edit.
	for i := 1; i < limit && i+8192 < len(b); i++ {
		if b[i-1] == '"' && bytes.IndexByte(b[i:i+8192], '"') < 0 {
			return i
		}
	}
	for i := 4096; i < limit; i++ {
		if b[i] == ',' && (b[i-1] == '}' || b[i-1] == ']' || (b[i-1] == '"' && i > 16384)) {
			return i + 1
		}
	}
	return limit
}
func versionAAD(seq, ms int64) string { return fmt.Sprintf("Circle/board/v1/%d/%d", seq, ms) }
func partAAD(k [32]byte) string       { return "Circle/part/v1/" + string(k[:]) }
func (s *Store) saveBoard(tx *sql.Tx, data []byte) (func(), error) {
	done := func() {}
	j := s.history
	if j == nil {
		return done, nil
	}
	var state struct{ Real json.RawMessage }
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	defer clear(state.Real)
	if len(state.Real) == 0 {
		return done, nil
	}
	if j.last == nil {
		var id, ms int64
		var enc []byte
		err := tx.QueryRow("SELECT id,at,body FROM board_versions ORDER BY id DESC LIMIT 1").Scan(&id, &ms, &enc)
		if err == nil {
			prior, e := s.openRecord(enc, versionAAD(id, ms))
			if e != nil {
				return nil, e
			}
			if len(prior)%32 != 0 {
				return nil, errors.New("invalid history manifest")
			}
			j.last = prior
		} else if err != sql.ErrNoRows {
			return nil, err
		}
	}
	refs := make([]byte, 0, len(j.last))
	current := make(map[[32]byte]bool)
	var buf bytes.Buffer
	var z *gzip.Writer
	for b := []byte(state.Real); len(b) > 0; {
		size := chunkLength(b)
		part := b[:size]
		b = b[size:]
		k := j.id(part)
		refs = append(refs, k[:]...)
		if current[k] {
			continue
		}
		current[k] = true
		if j.parts[k] {
			continue
		}
		var exists bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM board_parts WHERE id=?)", k[:]).Scan(&exists); err != nil {
			return nil, err
		}
		if exists {
			continue
		}
		buf.Reset()
		if z == nil {
			z, _ = gzip.NewWriterLevel(&buf, gzip.BestSpeed)
		} else {
			z.Reset(&buf)
		}
		if _, err := z.Write(part); err != nil {
			return nil, err
		}
		if err := z.Close(); err != nil {
			return nil, err
		}
		encrypted, err := s.seal(buf.Bytes(), []byte(partAAD(k)))
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec("INSERT INTO board_parts VALUES(?,?)", k[:], encrypted); err != nil {
			return nil, err
		}
	}
	if !bytes.Equal(refs, j.last) {
		var seq int64
		if err := tx.QueryRow("SELECT COALESCE(MAX(id),0)+1 FROM board_versions").Scan(&seq); err != nil {
			return nil, err
		}
		ms := time.Now().UnixMilli()
		enc, err := s.seal(refs, []byte(versionAAD(seq, ms)))
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec("INSERT INTO board_versions VALUES(?,?,?)", seq, ms, enc); err != nil {
			return nil, err
		}
	}
	// No uncommitted IDs may leak into the deduplication cache.
	return func() { j.last = refs; j.parts = current }, nil
}

func (s *Store) BoardAt(seq int64) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil || s.history == nil {
		return nil, os.ErrClosed
	}
	var ms int64
	var body []byte
	if err := s.db.QueryRow("SELECT at,body FROM board_versions WHERE id=?", seq).Scan(&ms, &body); err != nil {
		return nil, err
	}
	refs, err := s.openRecord(body, versionAAD(seq, ms))
	if err != nil {
		return nil, err
	}
	if len(refs)%32 != 0 {
		return nil, errors.New("invalid manifest")
	}
	var result []byte
	for len(refs) > 0 {
		k := [32]byte(refs)
		refs = refs[32:]
		if err = s.db.QueryRow("SELECT body FROM board_parts WHERE id=?", k[:]).Scan(&body); err != nil {
			return nil, err
		}
		part, err := s.openRecord(body, partAAD(k))
		if err != nil {
			return nil, err
		}
		z, err := gzip.NewReader(bytes.NewReader(part))
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(z, 65537))
		z.Close()
		if err != nil || len(data) > 65536 || k != s.history.id(data) {
			return nil, errors.New("invalid history segment")
		}
		result = append(result, data...)
	}
	if !json.Valid(result) {
		return nil, errors.New("invalid historical board")
	}
	return result, nil
}

func (s *Store) ArchivedFeed(seq int64) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil || s.history == nil {
		return nil, os.ErrClosed
	}
	var key string
	var at int64
	var body []byte
	if err := s.db.QueryRow("SELECT key,seen,body FROM feed_versions WHERE id=?", seq).Scan(&key, &at, &body); err != nil {
		return nil, err
	}
	return s.openFeed(key, at, body)
}
func (s *Store) HistoryCounts() (map[string]int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil || s.history == nil {
		return nil, os.ErrClosed
	}
	var boards, parts, older, live, dbBytes int64
	err := s.db.QueryRow(`SELECT (SELECT count(*) FROM board_versions),(SELECT count(*) FROM board_parts),
 (SELECT count(*) FROM feed_versions),(SELECT count(*) FROM feed),(SELECT page_count*page_size FROM pragma_page_count(),pragma_page_size())`).Scan(&boards, &parts, &older, &live, &dbBytes)
	return map[string]int64{"boards": boards, "parts": parts, "feedVersions": older, "feedLive": live, "bytes": dbBytes}, err
}
