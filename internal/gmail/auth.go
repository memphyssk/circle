// Package gmail is Circle's Google desktop OAuth and Gmail MCP adapter.
// Credentials stay in the host's credential store. No requests go to a model.
package gmail

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	tokenURL  = "https://oauth2.googleapis.com/token"
	authURL   = "https://accounts.google.com/o/oauth2/v2/auth"
	infoURL   = "https://openidconnect.googleapis.com/v1/userinfo"
	readScope = "https://www.googleapis.com/auth/gmail.readonly"
	sendScope = "https://www.googleapis.com/auth/gmail.send"
)

var (
	ErrReconnect    = errors.New("reconnect Gmail with a desktop OAuth client and the requested permissions")
	ErrStale        = errors.New("Gmail account, recipient or thread changed. Review a new suggestion")
	ErrConfirmation = errors.New("Google requires an interactive confirmation. Run this operation from Circle")
	ErrDenied       = errors.New("Google confirmation declined")
	ErrBlocked      = errors.New("Google or your administrator blocked this operation")
	ErrUnknown      = errors.New("Gmail acceptance is uncertain. Check Sent before taking any further action")
	errUnavailable  = errors.New("Gmail is unavailable. Check your connection, Google project and agent access")
	errInvalid      = errors.New("unexpected or incomplete Gmail response")
)

// Config belongs in Keychain, never the public app state or logs. Always
// persist the whole object returned by Connect, including Subject and CanSend.
type Config struct {
	ClientID, ClientSecret, RefreshToken string
	Subject                              string
	CanSend                              bool
	transport                            http.RoundTripper // unexported, only supplied by offline tests
}

type updateKey struct{}

// WithTokenUpdate installs a secure-storage callback for refresh token rotation.
func WithTokenUpdate(ctx context.Context, save func(Config) error) context.Context {
	return context.WithValue(ctx, updateKey{}, save)
}

func (c Config) client() *http.Client {
	return &http.Client{Timeout: 25 * time.Second, Transport: c.transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

type token struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Scope   string `json:"scope"`
}

func (t token) allows(s string) bool {
	for _, scope := range strings.Fields(t.Scope) {
		if scope == s {
			return true
		}
	}
	return false
}

// Never include transport errors, request URLs, or provider responses in
// returned errors. OAuth responses can contain keys and other private data.
func (c Config) exchange(ctx context.Context, v url.Values) (token, error) {
	v.Set("client_id", c.ClientID)
	if c.ClientSecret != "" {
		v.Set("client_secret", c.ClientSecret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(v.Encode()))
	if err != nil {
		return token{}, errUnavailable
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.client().Do(req)
	if err != nil {
		return token{}, errUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == 400 || resp.StatusCode == 401 {
		return token{}, ErrReconnect
	}
	if resp.StatusCode == 403 {
		return token{}, ErrBlocked
	}
	if resp.StatusCode != 200 {
		return token{}, errUnavailable
	}
	var t token
	if json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&t) != nil || t.Access == "" {
		return token{}, errInvalid
	}
	return t, nil
}

type identity struct {
	Email    string `json:"email"`
	Verified bool   `json:"email_verified"`
	Sub      string `json:"sub"`
}

func (c Config) identify(ctx context.Context, t token) (identity, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, infoURL, nil)
	if err != nil {
		return identity{}, errUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+t.Access)
	resp, err := c.client().Do(req)
	if err != nil {
		return identity{}, errUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return identity{}, ErrReconnect
	}
	if resp.StatusCode != 200 {
		return identity{}, errUnavailable
	}
	var id identity
	if json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&id) != nil || !id.Verified || id.Sub == "" || !plainAddress(id.Email) {
		return identity{}, ErrReconnect
	}
	return id, nil
}

func (c Config) session(ctx context.Context, account string, send bool) (*session, error) {
	if c.RefreshToken == "" || c.Subject == "" || c.ClientID == "" || (send && !c.CanSend) {
		return nil, ErrReconnect
	}
	if !plainAddress(account) {
		return nil, ErrStale
	}
	t, err := c.exchange(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {c.RefreshToken}})
	if err != nil {
		return nil, err
	}
	id, err := c.identify(ctx, t)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(id.Email, account) || id.Sub != c.Subject {
		return nil, ErrStale
	}
	if t.Scope != "" && (!t.allows(readScope) || (send && !t.allows(sendScope))) {
		return nil, ErrReconnect
	}
	if t.Refresh != "" && t.Refresh != c.RefreshToken {
		c.RefreshToken = t.Refresh
		save, _ := ctx.Value(updateKey{}).(func(Config) error)
		if save == nil || save(c) != nil {
			return nil, ErrReconnect
		}
	}
	return &session{http: c.client(), account: id.Email, access: t.Access}, nil
}

func randomToken() (string, error) {
	var v [32]byte
	if _, err := rand.Read(v[:]); err != nil {
		return "", errors.New("unable to start a secure Google sign-in")
	}
	return base64.RawURLEncoding.EncodeToString(v[:]), nil
}

// Connect runs Google's installed desktop app flow. openURL must open the
// system browser. Send access is requested only when the user enables it.
func (c Config) Connect(ctx context.Context, send bool, openURL func(string) error) (Config, string, error) {
	if c.ClientID == "" || openURL == nil {
		return Config{}, "", ErrReconnect
	}
	state, err := randomToken()
	if err != nil {
		return Config{}, "", err
	}
	verifier, err := randomToken()
	if err != nil {
		return Config{}, "", err
	}
	challenge := sha256.Sum256([]byte(verifier))
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return Config{}, "", errors.New("unable to open the local Google sign-in callback")
	}
	redirect := "http://" + listener.Addr().String() + "/"
	codeCh := make(chan string, 1)
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, MaxHeaderBytes: 16384, ErrorLog: log.New(io.Discard, "", 0)}
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		q := r.URL.Query()
		if r.Method != http.MethodGet || r.URL.Path != "/" || r.Host != listener.Addr().String() || q.Get("state") != state {
			http.Error(w, "Invalid sign-in callback.", 400)
			return
		}
		code := q.Get("code")
		if q.Get("error") != "" {
			code = ""
		}
		if code == "" {
			io.WriteString(w, "Google sign-in stopped. Return to Circle.")
		} else {
			io.WriteString(w, "Return to Circle to finish connecting Gmail.")
		}
		select {
		case codeCh <- code:
		default:
		}
	})
	go func() { _ = srv.Serve(listener) }()
	defer func() {
		end, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Shutdown(end)
		_ = listener.Close()
	}()
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	scope := "openid email " + readScope
	if send {
		scope += " " + sendScope
	}
	params := url.Values{
		"client_id": {c.ClientID}, "response_type": {"code"}, "access_type": {"offline"},
		"scope": {scope}, "redirect_uri": {redirect}, "state": {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"}, "prompt": {"select_account consent"},
	}
	if openURL(authURL+"?"+params.Encode()) != nil {
		return Config{}, "", errors.New("could not open Google sign-in in the default browser")
	}
	var code string
	select {
	case <-ctx.Done():
		return Config{}, "", errors.New("Google sign-in canceled or timed out")
	case code = <-codeCh:
	}
	if code == "" {
		return Config{}, "", ErrDenied
	}
	t, err := c.exchange(ctx, url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier}, "redirect_uri": {redirect},
	})
	if err != nil {
		return Config{}, "", err
	}
	if t.Refresh == "" || !t.allows(readScope) || (send && !t.allows(sendScope)) {
		return Config{}, "", ErrReconnect
	}
	id, err := c.identify(ctx, t)
	if err != nil {
		return Config{}, "", err
	}
	if c.Subject != "" && c.Subject != id.Sub {
		return Config{}, "", ErrStale
	}
	c.Subject, c.RefreshToken, c.CanSend = id.Sub, t.Refresh, send
	return c, id.Email, nil
}
