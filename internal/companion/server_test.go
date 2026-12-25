package companion

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const serverAddress = "192.168.68.2:51234"
const device = "192.168.68.12:43321"

type fixture struct {
	s     *Service
	pin   string
	now   time.Time
	count atomic.Int32
}

func setup(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{now: time.Now()}
	var err error
	f.s, f.pin, err = newSession(serverAddress, netip.MustParsePrefix("192.168.68.2/24"), "ABCD", func(v Request) (any, error) { f.count.Add(1); return v.Action, nil }, func() {}, func() time.Time { return f.now })
	if err != nil {
		t.Fatal(err)
	}
	return f
}
func (f *fixture) req(path, body string, cookie *http.Cookie, adjust func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "https://"+serverAddress+path, strings.NewReader(body))
	r.RemoteAddr = device
	r.Header.Set("Origin", "https://"+serverAddress)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Circle", "review")
	if cookie != nil {
		r.AddCookie(cookie)
	}
	if adjust != nil {
		adjust(r)
	}
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	return w
}
func (f *fixture) pair(t *testing.T) *http.Cookie {
	t.Helper()
	got := f.req("/pair", fmt.Sprintf(`{"Code":"%s"}`, f.pin), nil, nil)
	cookies := got.Result().Cookies()
	if got.Code != 200 || len(cookies) != 1 {
		t.Fatal("pair failed", got.Code)
	}
	c := cookies[0]
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Domain != "" || c.Path != "/" || len(c.Value) < 42 || c.MaxAge != 0 {
		t.Fatal("bad session")
	}
	if strings.Contains(got.Body.String(), c.Value) || strings.Contains(got.Body.String(), f.pin) {
		t.Fatal("credential returned in body")
	}
	return c
}
func TestTemporaryTLSIdentity(t *testing.T) {
	ip := netip.MustParseAddr("192.168.68.2")
	crt, fp, err := cert(ip, time.Now())
	if err != nil || len(fp) != 64 {
		t.Fatal("certificate", err)
	}
	decoded, err := x509.ParseCertificate(crt.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if decoded.VerifyHostname(ip.String()) != nil || decoded.VerifyHostname("192.168.68.3") == nil || decoded.IsCA {
		t.Fatal("host binding")
	}
	roots := x509.NewCertPool()
	roots.AddCert(decoded)
	l, r := net.Pipe()
	defer l.Close()
	defer r.Close()
	l.SetDeadline(time.Now().Add(3 * time.Second))
	r.SetDeadline(time.Now().Add(3 * time.Second))
	server := tls.Server(l, &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{crt}})
	client := tls.Client(r, &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, ServerName: ip.String()})
	done := make(chan error, 1)
	go func() { done <- server.Handshake() }()
	if err := client.Handshake(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if client.ConnectionState().Version != tls.VersionTLS13 {
		t.Fatal("unexpected protocol")
	}
}
func TestPhonePairAndClose(t *testing.T) {
	f := setup(t)
	if got := f.req("/review", `{"Action":"queue"}`, nil, nil); got.Code != 401 {
		t.Fatal("anonymous read")
	}
	c := f.pair(t)
	if got := f.req("/review", `{"Action":"approve"}`, c, nil); got.Code != 403 {
		t.Fatal("unconfirmed session")
	}
	v := f.s.State()
	if !v.Pending || v.Connected || len(v.Compare) != 6 || f.s.Confirm("") == nil {
		t.Fatal("no Mac confirmation required")
	}
	if f.s.Confirm(v.Compare) != nil || f.s.Confirm(v.Compare) == nil || !f.s.Connected() {
		t.Fatal("wrong confirmation")
	}
	if got := f.req("/pair", fmt.Sprintf(`{"Code":"%s"}`, f.pin), nil, nil); got.Code == 200 {
		t.Fatal("PIN reused")
	}
	if got := f.req("/review", `{"Action":"queue"}`, c, nil); got.Code != 200 {
		t.Fatal(got.Code)
	}
	if f.count.Load() != 1 {
		t.Fatal("expected exactly one review")
	}
	f.s.Close()
	if got := f.req("/review", `{"Action":"approve"}`, c, nil); got.Code == 200 || f.count.Load() != 1 {
		t.Fatal("closed session accepted")
	}
}
func TestPhoneLimits(t *testing.T) {
	f := setup(t)
	for i := 0; i < 5; i++ {
		f.req("/pair", `{"Code":"no"}`, nil, nil)
	}
	if !f.s.State().Locked || f.s.pair("192.168.68.12", f.pin) != "" {
		t.Fatal("guess limit not enforced")
	}
	f = setup(t)
	f.now = f.now.Add(pairingPeriod)
	if f.s.State().Active || f.s.pair("192.168.68.12", f.pin) != "" {
		t.Fatal("expired pairing")
	}
	f = setup(t)
	c := f.pair(t)
	f.s.Confirm(f.s.State().Compare)
	f.now = f.now.Add(sessionPeriod)
	if f.s.Connected() || f.req("/review", `{"Action":"queue"}`, c, nil).Code == 200 {
		t.Fatal("expired session")
	}
}
func TestPhoneOriginAndScope(t *testing.T) {
	f := setup(t)
	c := f.pair(t)
	f.s.Confirm(f.s.State().Compare)
	for name, mutate := range map[string]func(*http.Request){
		"plain":                 func(r *http.Request) { r.TLS = nil },
		"subnet":                func(r *http.Request) { r.RemoteAddr = "192.168.10.3:321" },
		"same LAN, wrong phone": func(r *http.Request) { r.RemoteAddr = "192.168.68.13:321" },
		"site":                  func(r *http.Request) { r.Header.Set("Origin", "https://other.example") },
		"host":                  func(r *http.Request) { r.Host = "other.example" },
		"query":                 func(r *http.Request) { r.URL.RawQuery = "pin=1" },
		"form":                  func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") },
		"missing header":        func(r *http.Request) { r.Header.Del("X-Circle") },
		"get":                   func(r *http.Request) { r.Method = "GET" },
		"cookie":                func(r *http.Request) { r.Header.Set("Cookie", sessionCookie+"=other") },
	} {
		t.Run(name, func(t *testing.T) {
			if f.req("/review", `{"Action":"approve"}`, c, mutate).Code < 400 {
				t.Fatal("untrusted request")
			}
		})
	}
	for _, body := range []string{`{"Action":"state"}`, `{"Action":"options"}`, `{"Action":"approve","Account":"example"}`, `{"Action":"approve"}{}`, `{"Action":"approve","Feedback":"` + strings.Repeat("a", 50000) + `"}`} {
		if f.req("/review", body, c, nil).Code != 400 {
			t.Fatal("unexpected action accepted")
		}
	}
	if f.count.Load() != 0 {
		t.Fatal("unsafe review")
	}
}
func TestPhoneSinglePairRace(t *testing.T) {
	f := setup(t)
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if f.s.pair("192.168.68.12", f.pin) != "" {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("pairings", wins.Load())
	}
}
func TestPhoneAssets(t *testing.T) {
	f := setup(t)
	for _, path := range []string{"/", "/review.js", "/review.css"} {
		w := f.req(path, "", nil, func(r *http.Request) { r.Method = "GET" })
		if w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") || w.Body.Len() < 250 {
			t.Fatal(path, w.Code)
		}
	}
	raw, _ := json.Marshal(f.s.State())
	if strings.Contains(string(raw), f.pin) {
		t.Fatal("pairing code leaked")
	}
}

func TestPhoneAbortPending(t *testing.T) {
	f := setup(t)
	c := f.pair(t)
	if got := f.req("/leave", "{}", c, nil); got.Code != 200 || f.s.State().Active {
		t.Fatal("pending phone not disconnected")
	}
}

func TestPhoneAdjustmentAcceptsDirectionsOnly(t *testing.T) {
	f := setup(t)
	c := f.pair(t)
	if err := f.s.Confirm(f.s.State().Compare); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		`{"Action":"edit","Body":"replacement post"}`,
		`{"Action":"edit"}`,
		`{"Action":"revise","Body":"replacement","Feedback":"Keep it short"}`,
		`{"Action":"revise","Comment":"replace this","Feedback":"Make it playful"}`,
		`{"Action":"revise","Thread":["new thread"],"Feedback":"Turn it into a thread"}`,
		`{"Action":"revise","Feedback":"  "}`,
		`{"Action":"revise","Feedback":"` + strings.Repeat("a", 1501) + `"}`,
		`{"Action":"approve","Feedback":"Change the destination"}`,
	} {
		if got := f.req("/review", body, c, nil); got.Code != 400 {
			t.Fatalf("edit or mixed intent accepted: %d", got.Code)
		}
	}
	if f.count.Load() != 0 {
		t.Fatal("invalid instructions reached the Mac")
	}
	if got := f.req("/review", `{"Action":"revise","ID":"x","Day":"today","Rev":2,"Feedback":"Adapt this for LinkedIn"}`, c, nil); got.Code != 200 || f.count.Load() != 1 {
		t.Fatal("valid direction failed", got.Code)
	}
}
