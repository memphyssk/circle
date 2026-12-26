// Package workspace carries the existing desktop request and Chrome message
// protocols between one private workspace and its paired Mac.
package workspace

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"regexp"
	"sync"
	"time"

	"github.com/local/circle/internal/bridge"
	"golang.org/x/net/websocket"
)

const origin = "https://circle.local"
const endpoint = "/v1/desktop"

var secretRE = regexp.MustCompile("^[a-f0-9]{64}$")
var errOffline = errors.New("Circle workspace disconnected. Reconnect and check Activity before retrying.")

type Config struct {
	BrowserOnly bool
	URL         string
	OnDevice    bool
	Token       string
}

func (cfg Config) validate() error {
	u, err := url.Parse(cfg.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || cfg.URL != "https://"+u.Host || !secretRE.MatchString(cfg.Token) {
		return errors.New("Expected an HTTPS workspace origin and a private desktop token.")
	}
	return nil
}

func (cfg Config) dial(ctx context.Context) (*wire, error) { return cfg.connect(ctx, endpoint) }
func (cfg Config) connect(ctx context.Context, path string) (*wire, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	c, err := websocket.NewConfig("wss"+cfg.URL[5:]+path, origin)
	if err != nil {
		return nil, errOffline
	}
	c.Header.Set("Authorization", "Bearer "+cfg.Token)
	c.Header.Set("X-Circle-Version", bridge.TabVersion)
	c.Header.Set("X-Circle-Snapshot", "gzip")
	conn, err := c.DialContext(ctx)
	if err != nil {
		return nil, errOffline
	}
	return newWire(conn, 65<<20), nil
}

type packet struct {
	Kind string
	Body json.RawMessage
}
type wire struct {
	conn  *websocket.Conn
	write sync.Mutex
}

// Compress large dashboard snapshots independently. Keep credentials,
// commands, browser traffic and video transfers out of this codec.
const snapshotLimit = 63 << 20

func packSnapshot(raw []byte) ([]byte, error) {
	var buf bytes.Buffer
	writer, err := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	if err != nil {
		return nil, err
	}
	if _, err = writer.Write(raw); err != nil {
		return nil, err
	}
	if err = writer.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
func unpackSnapshot(body json.RawMessage) (json.RawMessage, error) {
	var data []byte
	if json.Unmarshal(body, &data) != nil {
		return nil, errOffline
	}
	r, e := gzip.NewReader(bytes.NewReader(data))
	if e != nil {
		return nil, errOffline
	}
	defer r.Close()
	raw, e := io.ReadAll(io.LimitReader(r, snapshotLimit+1))
	if e != nil || len(raw) > snapshotLimit || !json.Valid(raw) {
		return nil, errOffline
	}
	return raw, nil
}

func (w *wire) reply(body any, snapshot bool) error {
	if snapshot && w.conn.Request() != nil && w.conn.Request().Header.Get("X-Circle-Snapshot") == "gzip" {
		raw, e := json.Marshal(body)
		if e != nil {
			return e
		}
		if len(raw) > 64<<10 && len(raw) <= snapshotLimit {
			if b, err := packSnapshot(raw); err == nil && len(b)*4 < len(raw)*3 {
				return w.send("snapshot", b)
			}
		}
		return w.send("desktop", json.RawMessage(raw))
	}
	return w.send("desktop", body)
}

func newWire(conn *websocket.Conn, max int) *wire {
	conn.MaxPayloadBytes = max
	return &wire{conn: conn}
}
func (w *wire) send(kind string, body any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	w.write.Lock()
	defer w.write.Unlock()
	w.conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
	if err := websocket.JSON.Send(w.conn, packet{kind, data}); err != nil {
		w.conn.Close()
		return errOffline
	}
	return nil
}
func (w *wire) read() (packet, error) {
	return w.readWithTimeout(55 * time.Second)
}

// Browser-only native messaging sends a service-worker heartbeat once a
// minute. Give that path enough room for Chrome alarm jitter while still
// bounding an abandoned WebSocket.
func (w *wire) readWithTimeout(timeout time.Duration) (packet, error) {
	var p packet
	w.conn.SetReadDeadline(time.Now().Add(timeout))
	if websocket.JSON.Receive(w.conn, &p) != nil {
		return p, errOffline
	}
	return p, nil
}
