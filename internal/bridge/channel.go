// Package bridge connects one local Chrome native-messaging process to Circle.
// No browser tokens or network listeners are involved.
package bridge

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"
)

const (
	HostName         = "com.circle.bridge"
	Origin           = "chrome-extension://jjodpeaohgfhmjdmkfeijagdakdegppi/"
	toChrome         = 1 << 20 // Native messaging caps replies at one MiB.
	fromChrome       = 8 << 20
	handshakeTimeout = 5 * time.Second
)

func circleHome() (string, error) {
	if root := os.Getenv("CIRCLE_HOME"); root != "" {
		if !filepath.IsAbs(root) || filepath.Clean(root) == "/" {
			return "", errors.New("CIRCLE_HOME requires an absolute test directory")
		}
		return filepath.Clean(root), nil
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "Library", "Application Support", "Circle"), nil
}

// Darwin has a 104-byte sun_path, and temporary test directories can be long.
// The private key stays in the application support directory either way.
func socketName(dir string) string {
	name := filepath.Join(dir, "host.sock")
	if len(name) < 104 {
		return name
	}
	hash := sha256.Sum256([]byte(dir))
	base := os.TempDir()
	if len(base) > 66 {
		base = "/tmp"
	}
	return filepath.Join(base, fmt.Sprintf("circle-%x", hash[:12]))
}

func frameOK(data []byte, max int) error {
	if len(data) == 0 || len(data) > max {
		return fmt.Errorf("bridge message must be between 1 and %d bytes", max)
	}
	if !utf8.Valid(data) || !json.Valid(data) {
		return errors.New("invalid native JSON message")
	}
	return nil
}

func readFrame(r io.Reader, max int) (json.RawMessage, error) {
	var h [4]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, err
	}
	n := binary.NativeEndian.Uint32(h[:])
	if n == 0 || n > uint32(max) {
		return nil, errors.New("native message length out of range")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, err
	}
	return b, frameOK(b, max)
}

func writeFrame(w io.Writer, b []byte) error {
	var h [4]byte
	binary.NativeEndian.PutUint32(h[:], uint32(len(b)))
	if _, err := w.Write(h[:]); err != nil {
		return err
	}
	_, err := w.Write(b)
	return err
}

func pump(out io.Writer, in io.Reader, max int) error {
	for {
		data, err := readFrame(in, max)
		if err != nil {
			return err
		}
		if err = writeFrame(out, data); err != nil {
			return err
		}
	}
}

// A new 256-bit secret is created for each desktop session. Prove possession
// in both directions with fresh nonces before forwarding any Chrome data.
func authenticate(c net.Conn, key []byte, desktop bool) error {
	if err := c.SetDeadline(time.Now().Add(handshakeTimeout)); err != nil {
		return err
	}
	var client, server [32]byte
	send := func(n *[32]byte) error {
		if _, err := rand.Read(n[:]); err != nil {
			return err
		}
		_, err := c.Write(n[:])
		return err
	}
	read := func(n *[32]byte) error { _, err := io.ReadFull(c, n[:]); return err }
	proof := func(role string) []byte {
		h := hmac.New(sha256.New, key)
		h.Write([]byte("Circle/1/" + role))
		h.Write(client[:])
		h.Write(server[:])
		return h.Sum(nil)
	}
	prove := func(role string) error { _, err := c.Write(proof(role)); return err }
	check := func(role string) error {
		var got [32]byte
		if err := read(&got); err != nil {
			return err
		}
		if !hmac.Equal(got[:], proof(role)) {
			return errors.New("bridge authentication failed")
		}
		return nil
	}
	if desktop {
		if err := read(&client); err != nil {
			return err
		}
		if err := send(&server); err != nil {
			return err
		}
		if err := check("relay"); err != nil {
			return err
		}
		if err := prove("desktop"); err != nil {
			return err
		}
	} else {
		if err := send(&client); err != nil {
			return err
		}
		if err := read(&server); err != nil {
			return err
		}
		if err := prove("relay"); err != nil {
			return err
		}
		if err := check("desktop"); err != nil {
			return err
		}
	}
	return c.SetDeadline(time.Time{})
}

// Relay is the entry point of the short-lived Chrome process. The process
// exits when either side closes, including when Chrome closes its stdin.
func Relay(origin string, in io.Reader, out io.Writer) error {
	if origin != Origin {
		return errors.New("unapproved Chrome origin")
	}
	root, err := circleHome()
	if err != nil {
		return err
	}
	dir := filepath.Join(root, "native-messaging")
	key, err := os.ReadFile(filepath.Join(dir, "session.key"))
	if err != nil || len(key) != 32 {
		return errors.New("open Circle before connecting the extension")
	}
	c, err := net.DialTimeout("unix", socketName(dir), handshakeTimeout)
	if err != nil {
		return errors.New("Circle desktop bridge unavailable")
	}
	return relayStreams(c, key, in, out)
}

func relayStreams(c net.Conn, key []byte, in io.Reader, out io.Writer) error {
	defer c.Close()
	if err := authenticate(c, key, false); err != nil {
		return err
	}
	done := make(chan error, 2)
	go func() { done <- pump(c, in, fromChrome) }()
	go func() { done <- pump(out, c, toChrome) }()
	err := <-done
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// NativeRead and NativeWrite share the same size and JSON checks as the
// local socket transport. The online relay never accepts a URL from a frame.
func NativeRead(in io.Reader, first bool) (json.RawMessage, error) {
	limit := fromChrome
	if first {
		limit = 4096
	}
	return readFrame(in, limit)
}
func NativeWrite(out io.Writer, data json.RawMessage) error {
	if err := frameOK(data, toChrome); err != nil {
		return err
	}
	return writeFrame(out, data)
}
