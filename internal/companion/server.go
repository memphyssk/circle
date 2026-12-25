// Package companion runs one temporary, user-initiated review session on the
// selected private subnet. There is no background listener or public relay.
package companion

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed index.html review.css review.js
var files embed.FS

// Feedback is a direction for the writer. A paired phone can never
// provide replacement copy, the sender account, or delivery parameters.
type Request struct {
	ID, Day, Action, Feedback string
	Rev                       int
}
type Review func(Request) (any, error)
type Status struct {
	URL, Fingerprint, Peer, Compare    string
	Expires                            int64
	Active, Pending, Connected, Locked bool
}

type Service struct {
	mu                  sync.Mutex
	server              *http.Server
	timer               *time.Timer
	now                 func() time.Time
	review              Review
	notify              func()
	network             netip.Prefix
	address             string
	fingerprint         string
	until               time.Time
	stopped             bool
	attempts            int
	pinHash, cookieHash [32]byte
	peer, compare       string
	confirmed           bool
}

const sessionCookie = "__Host-circleReview"
const pairingPeriod = 3 * time.Minute
const sessionPeriod = 30 * time.Minute

var errInactive = errors.New("Session ended. Start another from your Mac.")

func addresses() []netip.Prefix {
	var out []netip.Prefix
	interfaces, _ := net.Interfaces()
	for _, dev := range interfaces {
		if dev.Flags&net.FlagUp == 0 || dev.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		list, _ := dev.Addrs()
		for _, a := range list {
			p, err := netip.ParsePrefix(a.String())
			if err == nil && p.Addr().Is4() && p.Addr().IsPrivate() && p.Bits() >= 8 && p.Bits() <= 30 {
				out = append(out, p)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Addr().Less(out[j].Addr()) })
	return out
}
func Addresses() []string {
	list := []string{}
	for _, p := range addresses() {
		list = append(list, p.Addr().String())
	}
	return list
}

func cert(ip netip.Addr, now time.Time) (tls.Certificate, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	sn, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 126))
	if err != nil {
		return tls.Certificate{}, "", err
	}
	tpl := &x509.Certificate{
		SerialNumber: sn.Add(sn, big.NewInt(1)), Subject: pkix.Name{CommonName: "Circle iPhone review"},
		NotBefore: now.Add(-2 * time.Minute), NotAfter: now.Add(time.Hour),
		IPAddresses: []net.IP{net.IP(ip.AsSlice())}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	digest := sha256.Sum256(der)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, strings.ToUpper(hex.EncodeToString(digest[:])), nil
}

func Start(ip string, review Review, notify func()) (*Service, string, error) {
	var subnet netip.Prefix
	for _, s := range addresses() {
		if s.Addr().String() == ip {
			subnet = s
			break
		}
	}
	if !subnet.IsValid() {
		return nil, "", errors.New("Choose a private IPv4 address currently assigned to this Mac.")
	}
	crt, fp, err := cert(subnet.Addr(), time.Now())
	if err != nil {
		return nil, "", errors.New("Could not create a temporary certificate.")
	}
	listen, err := net.Listen("tcp4", net.JoinHostPort(ip, "0"))
	if err != nil {
		return nil, "", errors.New("Circle could not start local review. Check Local Network access and the selected Wi-Fi address.")
	}
	s, pin, err := newSession(listen.Addr().String(), subnet, fp, review, notify, time.Now)
	if err != nil {
		listen.Close()
		return nil, "", err
	}
	s.server = &http.Server{
		Handler: s, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 20 * time.Second,
		IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8 << 10, ErrorLog: log.New(io.Discard, "", 0),
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{crt}},
	}
	s.timer = time.AfterFunc(pairingPeriod, s.timeout)
	go func() {
		if err := s.server.ServeTLS(listen, "", ""); err != nil && err != http.ErrServerClosed {
			s.Close()
			s.notify()
		}
	}()
	return s, pin, nil
}

func digits(base int64) (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(base))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", len(fmt.Sprint(base-1)), n.Int64()), nil
}
func newSession(address string, subnet netip.Prefix, fp string, review Review, changed func(), now func() time.Time) (*Service, string, error) {
	pin, err := digits(10000000000)
	if err != nil {
		return nil, "", err
	}
	return &Service{address: address, network: subnet, fingerprint: fp, review: review, notify: changed,
		now: now, until: now().Add(pairingPeriod), pinHash: sha256.Sum256([]byte(pin))}, pin, nil
}
func (s *Service) timeout() {
	s.mu.Lock()
	if remaining := s.until.Sub(s.now()); !s.stopped && remaining > 0 {
		s.timer.Reset(remaining)
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	s.Close()
	s.notify()
}

// Close also invalidates accepted but unprocessed requests. Callers should
// recheck Connected inside the lock that commits the decision.
func (s *Service) Close() {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return
	}
	s.stopped = true
	s.pinHash = [32]byte{}
	s.cookieHash = [32]byte{}
	s.compare = ""
	if s.timer != nil {
		s.timer.Stop()
	}
	server := s.server
	s.mu.Unlock()
	if server != nil {
		_ = server.Close()
	}
}
func (s *Service) active() bool { return !s.stopped && s.now().Before(s.until) }
func (s *Service) Connected() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active() && s.confirmed
}
func (s *Service) State() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.active() {
		return Status{}
	}
	return Status{Active: true, URL: "https://" + s.address, Fingerprint: s.fingerprint, Peer: s.peer, Compare: s.compare,
		Pending: s.peer != "" && !s.confirmed, Locked: s.attempts >= 5, Connected: s.confirmed, Expires: s.until.UnixMilli()}
}

// Confirm is called only from the private macOS pipe.
func (s *Service) Confirm(compare string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.active() || s.confirmed || s.peer == "" || compare == "" || s.compare != compare {
		return errInactive
	}
	s.compare = ""
	s.confirmed = true
	s.until = s.now().Add(sessionPeriod)
	if s.timer != nil {
		s.timer.Reset(sessionPeriod)
	}
	return nil
}
func (s *Service) pair(ip, code string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.active() || s.attempts >= 5 || s.peer != "" {
		return ""
	}
	sum := sha256.Sum256([]byte(code))
	if subtle.ConstantTimeCompare(sum[:], s.pinHash[:]) != 1 {
		s.attempts++
		return ""
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return ""
	}
	check, err := digits(1000000)
	if err != nil {
		return ""
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	s.pinHash = [32]byte{}
	s.cookieHash = sha256.Sum256([]byte(token))
	s.peer = ip
	s.compare = check
	return token
}
func (s *Service) session(ip, token string) (bool, bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.active() || s.peer != ip || token == "" {
		return false, false, ""
	}
	sum := sha256.Sum256([]byte(token))
	if subtle.ConstantTimeCompare(sum[:], s.cookieHash[:]) != 1 {
		return false, false, ""
	}
	return true, s.confirmed, s.compare
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func deny(w http.ResponseWriter, n int, msg string) { reply(w, n, map[string]string{"error": msg}) }

func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store, private")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src data:; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	ip, err := netip.ParseAddrPort(r.RemoteAddr)
	if r.TLS == nil || err != nil || !ip.Addr().IsPrivate() || !s.network.Contains(ip.Addr()) || r.Host != s.address || r.URL.RawQuery != "" || r.URL.RawPath != "" || !s.State().Active {
		deny(w, 403, "Unavailable.")
		return
	}
	path := r.URL.Path
	if r.Method == "GET" {
		file := map[string]string{"/": "index.html", "/review.js": "review.js", "/review.css": "review.css"}[path]
		if file == "" {
			http.NotFound(w, r)
			return
		}
		h.Set("Content-Type", map[string]string{"index.html": "text/html; charset=utf-8", "review.js": "text/javascript; charset=utf-8", "review.css": "text/css; charset=utf-8"}[file])
		data, _ := files.ReadFile(file)
		_, _ = w.Write(data)
		return
	}
	if r.Method != "POST" || r.Header.Get("Origin") != "https://"+s.address || r.Header.Get("X-Circle") != "review" || r.Header.Get("Content-Type") != "application/json" {
		deny(w, 403, "Request blocked.")
		return
	}
	who := ip.Addr().String()
	decode := func(value any) bool {
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 48<<10))
		d.DisallowUnknownFields()
		return d.Decode(value) == nil && d.Decode(new(any)) == io.EOF
	}
	if path == "/pair" {
		var input struct{ Code string }
		if !decode(&input) {
			deny(w, 400, "Check the code.")
			return
		}
		token := s.pair(who, input.Code)
		if token == "" {
			if s.State().Locked {
				s.notify()
			}
			deny(w, 403, "Invalid or used code. Check your Mac.")
			return
		}
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
		s.notify()
		reply(w, 200, struct{}{})
		return
	}
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		deny(w, 401, "Pair this phone in Circle.")
		return
	}
	ok, connected, compare := s.session(who, cookie.Value)
	if !ok {
		deny(w, 401, "This session ended. Pair again on your Mac.")
		return
	}
	if path == "/session" {
		reply(w, 200, map[string]any{"connected": connected, "compare": compare, "expires": s.State().Expires})
		return
	}
	if path == "/leave" {
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
		reply(w, 200, struct{}{})
		s.mu.Lock()
		s.until = s.now()
		s.mu.Unlock()
		if s.timer != nil {
			s.timer.Reset(time.Second)
		}
		s.notify()
		return
	}
	if !connected {
		deny(w, 403, "Confirm this phone on the Mac first.")
		return
	}
	if path != "/review" {
		http.NotFound(w, r)
		return
	}
	var in Request
	if !decode(&in) {
		deny(w, 400, "Invalid review request.")
		return
	}
	switch in.Action {
	case "queue", "image", "approve", "deny":
		if in.Feedback != "" {
			deny(w, 400, "Send instructions with Adjust.")
			return
		}
	case "revise":
		if strings.TrimSpace(in.Feedback) == "" || len([]rune(in.Feedback)) > 1500 || strings.ContainsRune(in.Feedback, 0) {
			deny(w, 400, "Describe the change in up to 1,500 characters.")
			return
		}
	default:
		deny(w, 400, "Unsupported review action.")
		return
	}
	out, err := s.review(in)
	if err != nil {
		deny(w, 409, err.Error())
		return
	}
	if !s.Connected() {
		deny(w, 401, "Review closed.")
		return
	}
	reply(w, 200, out)
}
