package bridge

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"syscall"
	"time"
)

type Server struct {
	listener     *net.UnixListener
	lock         *os.File
	tokenPath    string
	key          [32]byte
	onMessage    func(json.RawMessage)
	onDisconnect func()
	idleLimit    time.Duration

	lifecycle     sync.WaitGroup
	stop          sync.Once
	writeMu       sync.Mutex
	mu            sync.Mutex
	current       net.Conn
	ready, closed bool
}

// Start opens a user-private socket and serializes all inbound callbacks.
// A live desktop cannot be replaced by a second process.
func Start(onMessage func(json.RawMessage), onDisconnect func()) (*Server, error) {
	root, err := circleHome()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(root, "native-messaging")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || fi.Mode().Perm()&0077 != 0 {
		return nil, errors.New("Circle bridge requires a private directory")
	}
	lock, err := os.OpenFile(filepath.Join(dir, "desktop.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, errors.New("another Circle desktop is already running")
	}
	s := &Server{lock: lock, tokenPath: filepath.Join(dir, "session.key"), onMessage: onMessage, onDisconnect: onDisconnect}
	complete := false
	defer func() {
		if !complete {
			s.Close()
		}
	}()
	if _, err = rand.Read(s.key[:]); err != nil {
		return nil, err
	}
	sock := socketName(dir)
	// Recover only stale socket nodes. Never delete an arbitrary user file.
	if i, e := os.Lstat(sock); e == nil {
		if i.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("bridge socket path is occupied")
		}
		if err = os.Remove(sock); err != nil {
			return nil, err
		}
	}
	s.listener, err = net.ListenUnix("unix", &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err = os.Chmod(sock, 0600); err != nil {
		return nil, err
	}
	if err = atomicWrite(s.tokenPath, s.key[:]); err != nil {
		return nil, err
	}
	s.lifecycle.Add(1)
	go s.accept()
	complete = true
	return s, nil
}

func (s *Server) accept() {
	defer s.lifecycle.Done()
	for {
		c, err := s.listener.AcceptUnix()
		if err != nil {
			return
		}
		s.attach(c)
	}
}

func (s *Server) attach(c net.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil || s.closed {
		c.Close()
		return
	}
	s.current = c
	s.lifecycle.Add(1)
	go s.receive(c)
}

var uuid = regexp.MustCompile(`(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
var profile = regexp.MustCompile(`^https://www\.linkedin\.com/in/[a-zA-Z0-9%._-]+/?$`)

var xHandle = regexp.MustCompile(`^https://x\.com/[a-z0-9_]{1,15}$`)

func ValidHello(data []byte) bool {
	var h struct{ Type, Installation, Version, Account, XAccount string }
	return json.Unmarshal(data, &h) == nil && h.Type == "hello" && uuid.MatchString(h.Installation) &&
		(h.XAccount == "" || xHandle.MatchString(h.XAccount)) && h.Version != "" && len(h.Version) <= 64 && len(h.Account) <= 2048 && (h.Account == "" || profile.MatchString(h.Account))
}

func (s *Server) receive(c net.Conn) {
	defer s.lifecycle.Done()
	defer func() {
		c.Close()
		s.mu.Lock()
		connected := s.ready
		s.ready = false
		s.mu.Unlock()
		// Do not accept another relay until the previous account has been cleared.
		if connected && s.onDisconnect != nil {
			s.onDisconnect()
		}
		s.mu.Lock()
		s.current = nil
		s.mu.Unlock()
	}()
	if authenticate(c, s.key[:], true) != nil {
		return
	}
	c.SetReadDeadline(time.Now().Add(15 * time.Second))
	first, err := readFrame(c, 4096)
	if err != nil || !ValidHello(first) {
		return
	}
	c.SetReadDeadline(time.Time{})
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.ready = true
	s.mu.Unlock()
	// Opening a Chrome native port does not prove that the relay reached
	// this app. Acknowledge only after authentication and a valid hello.
	var metadata struct{ Version string }
	if json.Unmarshal(first, &metadata) == nil && HasTabs(metadata.Version) {
		if err := s.Send(json.RawMessage(`{"type":"welcome"}`)); err != nil {
			return
		}
	}
	if s.onMessage != nil {
		s.onMessage(first)
	}
	// Chrome can freeze with both ends of native messaging still open.
	// Current workers signal once a minute even during a long model turn.
	// Disconnect a silent relay so a stale identity cannot remain ready.
	idle := s.idleLimit
	if idle <= 0 {
		idle = 100 * time.Second
	}
	for {
		if metadata.Version == TabVersion {
			if err := c.SetReadDeadline(time.Now().Add(idle)); err != nil {
				return
			}
		}
		msg, err := readFrame(c, fromChrome)
		if err != nil {
			return
		}
		// The authenticated session cannot downgrade to an unversioned
		// transport or change its installed build without reconnecting.
		var header struct{ Type, Version string }
		if json.Unmarshal(msg, &header) != nil || (header.Type == "hello" && header.Version != metadata.Version) {
			return
		}
		if header.Type == "heartbeat" {
			continue // Transport only. Do not refresh identities or send to Railway.
		}
		if s.onMessage != nil {
			s.onMessage(msg)
		}
	}
}

// Send never queues an action for a future browser session. Raw JSON bytes are
// preserved exactly. An I/O failure closes the connection rather than retrying.
func (s *Server) Send(v any) error {
	s.mu.Lock()
	c := s.current
	connected := s.ready && !s.closed
	s.mu.Unlock()
	if !connected {
		return errors.New("Circle extension is disconnected")
	}
	var data []byte
	switch b := v.(type) {
	case []byte:
		data = b
	case json.RawMessage:
		data = b
	default:
		var err error
		data, err = json.Marshal(v)
		if err != nil {
			return err
		}
	}
	if err := frameOK(data, toChrome); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	err := writeFrame(c, data)
	if err != nil {
		c.Close()
	}
	return err
}

// Close waits for in-flight callbacks. Call it outside an inbound callback.
func (s *Server) Close() {
	s.stop.Do(func() {
		s.mu.Lock()
		s.closed = true
		c := s.current
		s.mu.Unlock()
		if s.listener != nil {
			s.listener.Close()
		}
		if c != nil {
			c.Close()
		}
		s.lifecycle.Wait()
		if s.lock != nil {
			os.Remove(s.tokenPath)
			s.lock.Close()
		}
	})
}
