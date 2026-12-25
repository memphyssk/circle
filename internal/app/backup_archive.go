package app

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
)

const (
	maxCiphertext   = 256 << 20
	maxUncompressed = 1 << 30
	backupFormat    = "Circle/portable/1"
)

var (
	errBackupSize    = errors.New("Backup exceeds 256 MiB compressed or 1 GiB uncompressed. The last cloud copy is unchanged.")
	errBackupLocal   = errors.New("Circle could not read the full workspace. The last cloud copy is unchanged.")
	errBackupInvalid = errors.New("Couldn’t open this backup. Check your recovery key or select a different version.")
)

type backupStorage interface {
	Revision() uint64
	Snapshot(func([]byte) error, func(string, int64, []byte) error) (uint64, error)
	Recover(uint64, []byte, func() (string, int64, []byte, error)) error
}

// Only the named preferences can cross devices. Browser installation ids,
// credentials, diagnostic settings and write permissions are never copied.
type portablePreferences struct {
	Account, XAccount, Style                          string
	FeedDisabled, FeedQuiet, FeedOffline, CloudImages bool
	Posts, XPosts, MonitorMinutes                     int
}
type portableBoard struct {
	Version  int
	Settings portablePreferences
	Real     json.RawMessage
}
type portableRow struct {
	Key  string
	At   int64
	Body json.RawMessage
}
type limitedOutput struct {
	w    io.Writer
	left int
}

func (l *limitedOutput) Write(p []byte) (int, error) {
	if len(p) > l.left {
		return 0, errBackupSize
	}
	l.left -= len(p)
	return l.w.Write(p)
}
func backupCipher(key string) (cipher.AEAD, error) {
	raw, err := hex.DecodeString(key)
	defer clear(raw)
	if err != nil || len(raw) != 32 {
		return nil, errBackupInvalid
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, errBackupInvalid
	}
	return cipher.NewGCM(block)
}

// Snapshot the committed state and all encrypted feed rows at one point in
// time. Compress before encryption and hash the compressed plaintext locally
// to skip unchanged snapshots after restarts. Only ciphertext leaves the Mac.
func encodeBackup(ctx context.Context, db backupStorage, key string) (blob []byte, hash string, revision uint64, err error) {
	aead, err := backupCipher(key)
	if err != nil {
		return nil, "", 0, err
	}
	var buf bytes.Buffer
	out, _ := gzip.NewWriterLevel(&limitedOutput{&buf, maxCiphertext - aead.NonceSize() - aead.Overhead()}, gzip.BestSpeed)
	enc := json.NewEncoder(&limitedOutput{out, maxUncompressed})
	revision, err = db.Snapshot(func(raw []byte) error {
		var portable portableBoard
		if json.Unmarshal(raw, &portable) != nil || portable.Version != 1 || len(portable.Real) == 0 {
			return errBackupLocal
		}
		return enc.Encode(&portable)
	}, func(k string, at int64, raw []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return enc.Encode(portableRow{k, at, raw})
	})
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	defer clear(buf.Bytes())
	if err != nil {
		if errors.Is(err, errBackupSize) {
			return nil, "", 0, errBackupSize
		}
		return nil, "", 0, errBackupLocal
	}
	hash = digest(buf.Bytes())
	nonce := make([]byte, aead.NonceSize(), aead.NonceSize()+buf.Len()+aead.Overhead())
	if _, err = rand.Read(nonce); err != nil {
		return nil, "", 0, errBackupLocal
	}
	return aead.Seal(nonce, nonce, buf.Bytes(), []byte(backupFormat)), hash, revision, nil
}

// Verify authentication before decoding, then validate each restored record.
// All feed rows and the new state commit together or roll back together.
func recoverBackup(db backupStorage, revision uint64, s *State, key string, blob []byte) error {
	aead, err := backupCipher(key)
	if err != nil || len(blob) < 40 || len(blob) > maxCiphertext {
		return errBackupInvalid
	}
	n := aead.NonceSize()
	plain, err := aead.Open(nil, blob[:n], blob[n:], []byte(backupFormat))
	if err != nil {
		return errBackupInvalid
	}
	defer clear(plain)
	zr, err := gzip.NewReader(bytes.NewReader(plain))
	if err != nil {
		return errBackupInvalid
	}
	defer zr.Close()
	r := &io.LimitedReader{R: zr, N: maxUncompressed + 1}
	dec := json.NewDecoder(r)
	var p portableBoard
	if dec.Decode(&p) != nil || p.Version != 1 || len(p.Real) == 0 || p.Real[0] != '{' || json.Unmarshal(p.Real, &s.Real) != nil {
		return errBackupInvalid
	}
	pref := p.Settings
	s.Settings = Config{Account: pref.Account, XAccount: pref.XAccount, Style: pref.Style, Posts: pref.Posts, XPosts: pref.XPosts, MonitorMinutes: pref.MonitorMinutes, CloudImages: pref.CloudImages, FeedDisabled: pref.FeedDisabled, FeedQuiet: pref.FeedQuiet, FeedOffline: pref.FeedOffline}
	if s.Real.Last == nil {
		s.Real.Last = map[string]int64{}
	}
	for i := range s.Real.Cards {
		c := &s.Real.Cards[i]
		switch c.Status {
		case "retrying":
			c.cancelRetry()
		case "approved":
			c.Status = "review"
			c.Rev++
			c.At = 0
		case "sending", "linking":
			c.interruptedDelivery("Delivery was in progress when this backup was made.")
		}
		c.rememberDelivery()
		c.ApprovedHash = ""
		c.Expires = 0
		c.Approved = 0
	}
	data, err := json.Marshal(s)
	if err != nil {
		return errBackupInvalid
	}
	defer clear(data)
	err = db.Recover(revision, data, func() (string, int64, []byte, error) {
		var row portableRow
		err := dec.Decode(&row)
		if r.N <= 0 {
			return "", 0, nil, errBackupSize
		}
		if err == io.EOF {
			return "", 0, nil, io.EOF
		}
		var entry feedRecord
		if err != nil || json.Unmarshal(row.Body, &entry) != nil || (entry.Scan == nil) == (entry.Post == nil) {
			return "", 0, nil, errBackupInvalid
		}
		if post := entry.Post; post != nil {
			if post.Extra == nil || post.Seen != row.At || post.Owner == "" || post.Owner != s.Settings.ownerID(post.Site).profile || feedKey(post.Site, post.Owner, post.URL) != row.Key {
				return "", 0, nil, errBackupInvalid
			}
		} else if scan := entry.Scan; scan.Owner == "" || scan.Owner != s.Settings.ownerID(scan.Site).profile || scan.When != row.At {
			return "", 0, nil, errBackupInvalid
		}
		return row.Key, row.At, row.Body, nil
	})
	if err != nil {
		if errors.Is(err, errBackupSize) || errors.Is(err, errBackupInvalid) {
			return err
		}
		return errors.New("Could not save this recovery. Your workspace hasn’t changed.")
	}
	return nil
}
