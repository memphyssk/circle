package bridge

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const sample = `{"type":"hello","installation":"8f92fc9c-10fd-46a2-9973-602db58ebe8b","version":"0.1.0","account":"https://www.linkedin.com/in/synthetic-user/"}`

func TestFrames(t *testing.T) {
	payload := []byte(`{"body":"Привет 🌿"}`)
	var b bytes.Buffer
	if err := writeFrame(&b, payload); err != nil {
		t.Fatal(err)
	}
	if int(binary.NativeEndian.Uint32(b.Bytes())) != len(payload) {
		t.Fatal("incorrect native byte count")
	}
	got, err := readFrame(&b, fromChrome)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("round trip: %v", err)
	}
	for _, bad := range [][]byte{nil, []byte("malformed"), {0xff}, bytes.Repeat([]byte(" "), 33)} {
		b.Reset()
		writeFrame(&b, bad)
		if _, err := readFrame(&b, 32); err == nil {
			t.Fatal("accepted invalid or oversized frame")
		}
	}
	if _, err := readFrame(strings.NewReader("xyz"), 32); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if !ValidHello([]byte(strings.Replace(sample, "https://www.linkedin.com/in/synthetic-user/", "", 1))) {
		t.Fatal("blank account should be allowed")
	}
	if ValidHello([]byte(strings.Replace(sample, "www.linkedin.com", "example.org", 1))) || ValidHello([]byte(`{"type":"read"}`)) {
		t.Fatal("invalid handshake")
	}
}

func TestWrongKey(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	server := make(chan error, 1)
	go func() { defer a.Close(); server <- authenticate(a, bytes.Repeat([]byte{1}, 32), true) }()
	if authenticate(b, bytes.Repeat([]byte{2}, 32), false) == nil || <-server == nil {
		t.Fatal("wrong key accepted")
	}
}

func TestInstall(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CIRCLE_HOME", root)
	t.Setenv("CIRCLE_RELAY_PATH", "relative/path")
	if Install() == nil {
		t.Fatal("non-absolute relay accepted")
	}
	relay := filepath.Join(root, "test app", "relay")
	if err := os.MkdirAll(filepath.Dir(relay), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(relay, nil, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CIRCLE_RELAY_PATH", relay)
	if err := Install(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "NativeMessagingHosts", "com.circle.bridge.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	if json.Unmarshal(data, &m) != nil || m.Name != "com.circle.bridge" || m.Path != relay ||
		m.Type != "stdio" || len(m.Origins) != 1 || m.Origins[0] != "chrome-extension://jjodpeaohgfhmjdmkfeijagdakdegppi/" {
		t.Fatal("unexpected manifest")
	}
	if err := Uninstall(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("manifest left behind")
	}
	if err := Uninstall(); err != nil {
		t.Fatal(err)
	}
}

// The child here is the same command Chrome launches, with synthetic native
// frames on stdin/stdout and the real desktop listener on the other side.
func TestRelayProcess(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping subprocess integration")
	}
	root := t.TempDir()
	t.Setenv("CIRCLE_HOME", root)
	relay := filepath.Join(root, "relay")
	if out, err := exec.Command("go", "build", "-buildvcs=false", "-o", relay, "../../cmd/relay").CombinedOutput(); err != nil {
		t.Fatalf("relay build: %v: %s", err, out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, relay, Origin+"untrusted").Output(); err == nil || len(out) > 0 {
		t.Fatal("wrong origin accepted")
	}
	if out, err := exec.CommandContext(ctx, relay, Origin).Output(); err == nil || len(out) > 0 {
		t.Fatal("no desktop available, expected clean rejection")
	}
	got := make(chan string, 4)
	lost := make(chan bool, 1)
	s, err := Start(func(b json.RawMessage) { got <- string(b) }, func() { lost <- true })
	var oe *net.OpError
	if errors.As(err, &oe) && oe.Op == "listen" && errors.Is(err, syscall.EPERM) {
		t.Skip("environment prohibits local Unix sockets, in-memory integration runs separately")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if second, err := Start(nil, nil); err == nil {
		second.Close()
		t.Fatal("duplicate desktop")
	}
	for _, name := range []string{s.tokenPath, s.listener.Addr().String()} {
		if fi, err := os.Stat(name); err != nil || fi.Mode().Perm() != 0600 {
			t.Fatalf("expected private file %q", name)
		}
	}
	if s.Send(42) == nil {
		t.Fatal("queued before connection")
	}
	p := exec.CommandContext(ctx, relay, Origin)
	stdin, err := p.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := p.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	p.Stderr = os.Stderr
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	for _, msg := range []string{sample, `{ "type": "reply", "body": "A < B & C" }`} {
		if err := writeFrame(stdin, []byte(msg)); err != nil {
			t.Fatal(err)
		}
		select {
		case actual := <-got:
			if actual != msg {
				t.Fatal("inbound bytes altered")
			}
		case <-ctx.Done():
			t.Fatal("desktop did not receive frame")
		}
	}
	// A second connection must never take over the active session.
	second, err := net.Dial("unix", s.listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if authenticate(second, s.key[:], false) == nil {
		t.Fatal("second client accepted")
	}
	if s.Send(bytes.Repeat([]byte{'a'}, toChrome+1)) == nil {
		t.Fatal("oversized send accepted")
	}
	want := json.RawMessage(`{ "type": "update", "text": "кафе & tea" }`)
	if err = s.Send(want); err != nil {
		t.Fatal(err)
	}
	raw, err := readFrame(stdout, toChrome)
	if err != nil || !bytes.Equal(raw, want) {
		t.Fatalf("outbound bytes altered: %v", err)
	}
	stdin.Close()
	if err = p.Wait(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-lost:
	case <-ctx.Done():
		t.Fatal("no disconnect")
	}
	if s.Send(42) == nil {
		t.Fatal("queued after disconnect")
	}
	s.Close()
	if _, err := os.Stat(s.tokenPath); !os.IsNotExist(err) {
		t.Fatal("key left behind")
	}
	restarted, err := Start(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	if bytes.Equal(s.key[:], restarted.key[:]) {
		t.Fatal("reused session key")
	}
}

func TestBridgeRoundTrip(t *testing.T) {
	got := make(chan string, 3)
	lost := make(chan bool, 1)
	s := &Server{onMessage: func(b json.RawMessage) { got <- string(b) }, onDisconnect: func() { lost <- true }}
	defer s.Close()
	if s.Send(42) == nil {
		t.Fatal("send before connection")
	}
	for i := 0; i < 2; i++ {
		desktop, relay := net.Pipe()
		chrome, host := net.Pipe()
		chrome.SetDeadline(time.Now().Add(time.Second * 5))
		s.attach(desktop)
		finished := make(chan error, 1)
		go func() { finished <- relayStreams(relay, s.key[:], host, host) }()
		for _, msg := range []string{sample, `{"type":"reply","text":"café & tea"}`} {
			if err := writeFrame(chrome, []byte(msg)); err != nil {
				t.Fatal(err)
			}
			select {
			case data := <-got:
				if data != msg {
					t.Fatal("inbound data changed")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("no data received")
			}
		}
		other, attempt := net.Pipe()
		s.attach(other)
		if authenticate(attempt, s.key[:], false) == nil {
			t.Fatal("second session accepted")
		}
		attempt.Close()
		if s.Send(bytes.Repeat([]byte{'a'}, toChrome+1)) == nil {
			t.Fatal("oversized send")
		}
		want := json.RawMessage(`{ "type": "update", "text": "кафе & tea" }`)
		if err := s.Send(want); err != nil {
			t.Fatal(err)
		}
		raw, err := readFrame(chrome, toChrome)
		if err != nil || !bytes.Equal(raw, want) {
			t.Fatalf("outbound data changed: %v", err)
		}
		chrome.Close()
		select {
		case err := <-finished:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(time.Second * 5):
			t.Fatal("relay remained active")
		}
		host.Close()
		select {
		case <-lost:
		case <-time.After(time.Second * 5):
			t.Fatal("missing disconnect")
		}
		s.lifecycle.Wait()
		if s.Send(42) == nil {
			t.Fatal("send after disconnect")
		}
	}
}

func TestNativeHostPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CIRCLE_HOME", "")
	manifestFile, err := manifestPath()
	if err != nil || manifestFile != filepath.Join(home, "Library/Application Support/Google/Chrome/NativeMessagingHosts/com.circle.bridge.json") {
		t.Fatal("incorrect Chrome manifest path")
	}
	root, err := circleHome()
	if err != nil || root != filepath.Join(home, "Library/Application Support/Circle") {
		t.Fatal("incorrect desktop storage path")
	}
	t.Setenv("CIRCLE_HOME", "relative/path")
	if Uninstall() == nil {
		t.Fatal("accepted relative test directory")
	}
}

func TestTabWelcomeAndControl(t *testing.T) {
	desktop, relay := net.Pipe()
	defer relay.Close()
	relay.SetDeadline(time.Now().Add(time.Second * 4))
	got := make(chan string, 1)
	s := &Server{onMessage: func(raw json.RawMessage) { got <- string(raw) }}
	defer s.Close()
	s.attach(desktop)
	if err := authenticate(relay, s.key[:], false); err != nil {
		t.Fatal(err)
	}
	relay.SetDeadline(time.Now().Add(time.Second * 4))
	hello := strings.Replace(sample, "0.1.0", TabVersion, 1)
	if err := writeFrame(relay, []byte(hello)); err != nil {
		t.Fatal(err)
	}
	welcome, err := readFrame(relay, toChrome)
	if err != nil || string(welcome) != `{"type":"welcome"}` {
		t.Fatalf("welcome %s %v", welcome, err)
	}
	select {
	case h := <-got:
		if h != hello {
			t.Fatal(h)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no hello")
	}
	sent := make(chan error, 1)
	msg := json.RawMessage(`{"type":"tabs","action":"open","site":"linkedin"}`)
	go func() { sent <- s.Send(msg) }()
	frame, err := readFrame(relay, toChrome)
	if err != nil || !bytes.Equal(frame, msg) {
		t.Fatal(err, string(frame))
	}
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
}

func TestDetectRegisteredHost(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CIRCLE_HOME", root)
	one, two := filepath.Join(root, "relay"), filepath.Join(root, "relay2")
	for _, file := range []string{one, two} {
		if err := os.WriteFile(file, nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CIRCLE_RELAY_PATH", one)
	if Registered() || Install() != nil || !Registered() {
		t.Fatal("could not detect host registration")
	}
	t.Setenv("CIRCLE_RELAY_PATH", two)
	if Registered() || Install() != nil || !Registered() {
		t.Fatal("stale registration after move")
	}
	if err := os.Chmod(two, 0600); err != nil {
		t.Fatal(err)
	}
	if Registered() {
		t.Fatal("inaccessible host reported registered")
	}
}

func TestFrozenWorkerDisconnectsWithoutForwardingHeartbeat(t *testing.T) {
	desktop, relay := net.Pipe()
	defer relay.Close()
	got := make(chan string, 8)
	lost := make(chan struct{})
	s := &Server{idleLimit: 350 * time.Millisecond, onMessage: func(raw json.RawMessage) { got <- string(raw) }, onDisconnect: func() { close(lost) }}
	defer s.Close()
	s.attach(desktop)
	if err := authenticate(relay, s.key[:], false); err != nil {
		t.Fatal(err)
	}
	relay.SetDeadline(time.Now().Add(4 * time.Second))
	hello := strings.Replace(sample, "0.1.0", TabVersion, 1)
	if err := writeFrame(relay, []byte(hello)); err != nil {
		t.Fatal(err)
	}
	if _, err := readFrame(relay, toChrome); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		time.Sleep(120 * time.Millisecond)
		if err := writeFrame(relay, []byte(`{"type":"heartbeat"}`)); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-lost:
	case <-time.After(2 * time.Second):
		t.Fatal("unresponsive Chrome remained connected")
	}
	if len(got) != 1 || <-got != hello {
		t.Fatal("unexpected message from transport")
	}
	if err := s.Send(json.RawMessage(`{"type":"tabs"}`)); err == nil {
		t.Fatal("frozen worker still accepts commands")
	}
}
