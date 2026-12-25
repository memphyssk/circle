// Package siwc implements OpenAI's public-client flow for locally hosted tools.
// The caller stores Config only inside Circle's encrypted desktop workspace.
package siwc

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	issuer    = "https://auth.openai.com"
	resource  = "https://api.openai.com/v1"
	register  = "dynamic_agent_client"
	planScope = "chatgpt.tokens.use.direct"
	scopes    = "openid profile email offline_access resource.invoke " + planScope
	callback  = "/auth/callback"
)

var (
	errDenied     = errors.New("ChatGPT sign-in was declined or interrupted.")
	errIdentity   = errors.New("OpenAI identity verification failed. The selected account was not changed.")
	errConnection = errors.New("Could not reach OpenAI. Check the connection and try again.")
	errSession    = errors.New("ChatGPT session unavailable. Sign in again in Accounts.")
	clientPattern = regexp.MustCompile(`^[A-Za-z0-9._~-]{6,255}$`)
)

type Config struct {
	HostID, Active, Mode string
	Accounts             []Session
	Welcomed             bool
	Notice, Blocked      string
}
type Session struct {
	ID, Email, Subject, ClientID, Scope string
	Access, Refresh, Identity           string
	Expiry, Earliest                    int64
	Available                           bool
}

func (c Config) Find(id string) (Session, bool) {
	for _, s := range c.Accounts {
		if id != "" && s.ID == id {
			return s, true
		}
	}
	return Session{}, false
}

// Replace without mutating older snapshots held by running jobs.
func (c *Config) Save(v Session) {
	c.Accounts = slices.Clone(c.Accounts)
	for i, s := range c.Accounts {
		if s.ID == v.ID {
			c.Accounts[i] = v
			return
		}
	}
	c.Accounts = append(c.Accounts, v)
}
func (s Session) HasPlan() bool {
	return s.Access != "" && slices.Contains(strings.Fields(s.Scope), planScope)
}
func (s Session) SignedOut() Session {
	return Session{ID: s.ID, Email: s.Email, Subject: s.Subject, ClientID: s.ClientID}
}
func random() string {
	var data [32]byte
	if _, err := rand.Read(data[:]); err != nil {
		panic("secure randomness unavailable")
	}
	return base64.RawURLEncoding.EncodeToString(data[:])
}
func HostID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("secure randomness unavailable")
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// Endpoints are never supplied by the user, feed, model or extension.
type Client struct{ transport http.RoundTripper }

func (c Client) request(ctx context.Context, endpoint string, form url.Values, bearer string, out any) (int, error) {
	method := http.MethodGet
	var body io.Reader
	if form != nil {
		method = http.MethodPost
		body = strings.NewReader(form.Encode())
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return 0, errConnection
	}
	if form != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "Circle/1.0 macOS")
	client := http.Client{Timeout: 20 * time.Second, Transport: c.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(request)
	if err != nil {
		return 0, errConnection
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, fmt.Errorf("OpenAI returned HTTP %d", resp.StatusCode)
	}
	if out == nil {
		return resp.StatusCode, nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil || len(raw) > 4<<20 || json.Unmarshal(raw, out) != nil {
		return resp.StatusCode, errors.New("OpenAI returned an unreadable response.")
	}
	return resp.StatusCode, nil
}

type flow struct {
	state, nonce, verifier, uri, host string
	prior                             Session
}

func begin(host, uri string, prior Session) flow {
	return flow{random(), random(), random(), uri, host, prior}
}
func (f flow) authorize() string {
	hash := sha256.Sum256([]byte(f.verifier))
	p := url.Values{
		"response_type": {"code"}, "redirect_uri": {f.uri}, "scope": {scopes}, "resource": {resource},
		"state": {f.state}, "nonce": {f.nonce}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(hash[:])},
		"ext_agent_host_id": {f.host},
	}
	if f.prior.ClientID == "" {
		p.Set("client_id", register)
		p.Set("agent_name_hint", "Circle")
	} else {
		p.Set("client_id", f.prior.ClientID)
		// Keep the ID token out of the UI bridge and browser history. The issued ID
		// and verified subject still bind this attempt to the original workspace.
		if f.prior.Email != "" {
			p.Set("login_hint", f.prior.Email)
		}
		// Bind a returning authorization to the identity that created this
		// issued client registration. OpenAI documents id_token_hint as the
		// stable account selector for reauthorization. Without it, a browser
		// session can silently attach the registration to another account or
		// workspace even when the displayed email matches.
		if f.prior.Identity != "" {
			p.Set("id_token_hint", f.prior.Identity)
		}
		if f.prior.Identity != "" && !f.prior.HasPlan() {
			p.Set("prompt", "consent")
		}
	}
	return issuer + "/api/accounts/authorize?" + p.Encode()
}
func (f flow) parseResponse(p url.Values) (url.Values, error) {
	if len(p["state"]) != 1 || subtle.ConstantTimeCompare([]byte(p.Get("state")), []byte(f.state)) != 1 {
		return nil, errIdentity
	}
	if p.Has("error") {
		return nil, errDenied
	}
	id := p.Get("client_id")
	if f.prior.ClientID != "" {
		if p.Has("client_id") && id != f.prior.ClientID {
			return nil, errIdentity
		}
		id = f.prior.ClientID
	}
	if !clientPattern.MatchString(id) || id == register || len(p["client_id"]) > 1 || len(p["code"]) != 1 || p.Get("code") == "" || len(p.Get("code")) > 8192 {
		return nil, errIdentity
	}
	return url.Values{"client_id": {id}, "code": {p.Get("code")}, "grant_type": {"authorization_code"}, "code_verifier": {f.verifier}, "redirect_uri": {f.uri}, "resource": {resource}}, nil
}

type result struct {
	params url.Values
	err    error
}

func (f flow) handler(host string, ret chan<- result) http.Handler {
	var once sync.Once
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if r.Method != "GET" || r.Host != host || r.URL.EscapedPath() != callback || r.URL.IsAbs() {
			http.NotFound(w, r)
			return
		}
		p, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(p["state"]) != 1 || subtle.ConstantTimeCompare([]byte(p.Get("state")), []byte(f.state)) != 1 {
			http.Error(w, "Unexpected response.", 400)
			return
		}
		used := true
		once.Do(func() { used = false; values, err := f.parseResponse(p); ret <- result{values, err} })
		if used {
			http.Error(w, "This sign-in link has already been used.", 410)
			return
		}
		fmt.Fprintln(w, "Return to Circle to check your sign-in. You can close this tab.")
	})
}
func (c Client) Connect(ctx context.Context, host string, prior Session, open func(string)) (Session, error) {
	if host == "" {
		return Session{}, errIdentity
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return Session{}, errors.New("The local OpenAI sign-in callback could not start.")
	}
	addr := ln.Addr().String()
	f := begin(host, "http://"+addr+callback, prior)
	ret := make(chan result, 1)
	server := &http.Server{Handler: f.handler(addr, ret), ReadHeaderTimeout: 4 * time.Second, WriteTimeout: 4 * time.Second, MaxHeaderBytes: 32768}
	done := make(chan struct{})
	go func() { defer close(done); _ = server.Serve(ln) }()
	defer server.Close()
	open(f.authorize())
	select {
	case r := <-ret:
		grace, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = server.Shutdown(grace)
		cancel()
		if r.err != nil {
			return Session{}, r.err
		}
		return c.exchange(ctx, r.params, prior, f.nonce)
	case <-ctx.Done():
		return Session{}, errors.New("ChatGPT sign-in timed out. Try again in Accounts.")
	case <-done:
		return Session{}, errors.New("The OpenAI callback stopped.")
	}
}

type set struct {
	Access   string          `json:"access_token"`
	Identity string          `json:"id_token"`
	Refresh  string          `json:"refresh_token"`
	Scope    string          `json:"scope"`
	Expires  int64           `json:"expires_in"`
	Earliest json.RawMessage `json:"earliest_refresh_at"`
	Type     string          `json:"token_type"`
}

func (c Client) exchange(ctx context.Context, params url.Values, prior Session, nonce string) (Session, error) {
	var tok set
	status, err := c.request(ctx, issuer+"/api/accounts/oauth/token", params, "", &tok)
	if err != nil {
		if status == 400 || status == 401 {
			return Session{}, errSession
		}
		return Session{}, err
	}
	renewal := params.Get("grant_type") == "refresh_token"
	id := params.Get("client_id")
	if renewal && tok.Scope == "" {
		tok.Scope = prior.Scope
	}
	s := prior
	if !renewal || tok.Identity != "" {
		claims, err := c.verify(ctx, tok.Identity, id, nonce)
		if err != nil {
			return Session{}, err
		}
		if prior.Subject != "" && (claims.Subject != prior.Subject || id != prior.ClientID) {
			return Session{}, errIdentity
		}
		s.Identity, s.Subject, s.Email = tok.Identity, claims.Subject, claims.Email
	}
	if s.ID == "" {
		s.ID = random()
	}
	s.ClientID, s.Scope, s.Access, s.Refresh = id, tok.Scope, tok.Access, tok.Refresh
	s.Expiry, s.Earliest = 0, 0
	if s.Access != "" {
		if !strings.EqualFold(tok.Type, "Bearer") || tok.Expires < 1 || tok.Expires > 86400 || strings.ContainsAny(tok.Access, " \t\r\n") {
			return Session{}, errSession
		}
		s.Expiry = time.Now().Unix() + tok.Expires
		raw := strings.Trim(string(tok.Earliest), "\"")
		if t, err := time.Parse(time.RFC3339, raw); err == nil {
			s.Earliest = t.Unix()
		} else if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
			s.Earliest = n
		}
	}
	if !s.HasPlan() {
		s.Available = false
	}
	if renewal && s.Refresh == "" {
		return Session{}, errSession
	}
	return s, nil
}

func (c Client) Renew(ctx context.Context, s Session) (Session, error) {
	if !s.HasPlan() || s.ClientID == "" || s.Subject == "" {
		return Session{}, errSession
	}
	now := time.Now().Unix()
	if s.Expiry > now+120 || (now < s.Earliest && s.Expiry > now+3) {
		return s, nil
	}
	if s.Refresh == "" || now < s.Earliest {
		return Session{}, errSession
	}
	return c.exchange(ctx, url.Values{"grant_type": {"refresh_token"}, "resource": {resource}, "client_id": {s.ClientID}, "refresh_token": {s.Refresh}}, s, "")
}

// Check the catalog of the selected billing route. A plan catalog has a
// visibility-filtered models list. A project API key returns data[].id.
func (c Client) Supports(ctx context.Context, token, model string, plan bool) (bool, error) {
	if token == "" || model == "" {
		return false, errSession
	}
	var catalog struct {
		Models []struct{ Slug, Visibility string }
		Data   []struct{ ID string }
	}
	status, err := c.request(ctx, resource+"/models", nil, token, &catalog)
	if err != nil {
		if status == 401 || status == 403 {
			return false, errors.New("OpenAI denied model discovery. Check access for this account or key.")
		}
		return false, err
	}
	if plan {
		for _, m := range catalog.Models {
			if m.Visibility == "list" && m.Slug == model {
				return true, nil
			}
		}
	} else {
		for _, m := range catalog.Data {
			if m.ID == model {
				return true, nil
			}
		}
	}
	return false, nil
}

func (c Client) Revoke(ctx context.Context, s Session) bool {
	if s.Refresh == "" {
		return true
	}
	var d struct {
		Issuer string
		URL    string `json:"revocation_endpoint"`
	}
	if _, err := c.request(ctx, issuer+"/.well-known/openid-configuration", nil, "", &d); err != nil || d.Issuer != issuer || !strings.HasPrefix(d.URL, issuer+"/") {
		return false
	}
	for i := 0; i < 3; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return false
			case <-time.After(time.Duration(i) * 400 * time.Millisecond):
			}
		}
		status, err := c.request(ctx, d.URL, url.Values{"token": {s.Refresh}, "client_id": {s.ClientID}, "token_type_hint": {"refresh_token"}}, "", nil)
		if err == nil {
			return true
		}
		if status > 0 && status < 500 {
			return false
		}
	}
	return false
}
