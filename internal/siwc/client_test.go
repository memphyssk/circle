package siwc

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
func response(body string) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestAuthorizeAndCallback(t *testing.T) {
	host := HostID()
	if !regexp.MustCompile(`^urn:uuid:[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(host) {
		t.Fatal(host)
	}
	addr := "127.0.0.1:1234"
	uri := "http://" + addr + callback
	f := begin(host, uri, Session{})
	u, _ := url.Parse(f.authorize())
	p := u.Query()
	digest := sha256.Sum256([]byte(f.verifier))
	if u.Host != "auth.openai.com" || p.Get("client_id") != register || p.Get("agent_name_hint") != "Circle" || p.Get("nonce") != f.nonce || p.Get("ext_agent_host_id") != host || p.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(digest[:]) || p.Get("scope") != scopes || p.Get("resource") != resource {
		t.Fatal("incomplete authorization")
	}
	ret := make(chan result, 2)
	h := f.handler(addr, ret)
	send := func(target, host string, status int) {
		r := httptest.NewRequest("GET", target, nil)
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%d want %d", w.Code, status)
		}
	}
	target := callback + "?state=" + f.state + "&code=C&client_id=oaiapp_123"
	send(target, "other", 404)
	send(callback+"?state=wrong", addr, 400)
	send(target+"&state="+f.state, addr, 400)
	send(target, addr, 200)
	send(target, addr, 410)
	result := <-ret
	if result.err != nil || result.params.Get("client_id") != "oaiapp_123" || result.params.Get("code_verifier") != f.verifier || len(ret) != 0 {
		t.Fatal("callback")
	}
	if _, err := f.parseResponse(url.Values{"state": {f.state}, "code": {"C"}}); err == nil {
		t.Fatal("accepted missing client")
	}
	f = begin(host, uri, Session{ClientID: "oaiapp_123", Identity: "private-id", Email: "me@example.org"})
	u, _ = url.Parse(f.authorize())
	if u.Query().Has("agent_name_hint") || u.Query().Get("client_id") != "oaiapp_123" || u.Query().Get("id_token_hint") != "private-id" {
		t.Fatal("registration or identity hint")
	}
	for _, id := range []string{"", "wrong_id"} {
		v := url.Values{"state": {f.state}, "code": {"C"}}
		if id != "" {
			v.Set("client_id", id)
		}
		x, err := f.parseResponse(v)
		if id == "" && (err != nil || x.Get("client_id") != "oaiapp_123") || id != "" && err == nil {
			t.Fatal("accepted account substitution")
		}
	}
}

func TestIdentityRotationAndCatalog(t *testing.T) {
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	clientID := "oaiapp_private"
	ctx := context.Background()
	token := func(nonce, aud, sub string, expiry int64) string {
		claims, _ := json.Marshal(map[string]any{"iss": issuer, "sub": sub, "aud": aud, "email": "me@example.org", "exp": expiry, "iat": time.Now().Unix(), "nonce": nonce})
		payload := encode([]byte(`{"alg":"RS256","kid":"one"}`)) + "." + encode(claims)
		hash := sha256.Sum256([]byte(payload))
		sig, err := rsa.SignPKCS1v15(rand.Reader, private, crypto.SHA256, hash[:])
		if err != nil {
			t.Fatal(err)
		}
		return payload + "." + encode(sig)
	}
	exp := time.Now().Unix() + 3600
	valid := token("nonce", clientID, "account", exp)
	c := Client{transport: transport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case issuer + "/.well-known/jwks.json":
			return response(fmt.Sprintf(`{"keys":[{"alg":"RS256","kid":"one","kty":"RSA","n":"%s","e":"AQAB"}]}`, encode(private.N.Bytes())))
		case issuer + "/api/accounts/oauth/token":
			if req.FormValue("client_id") != clientID || req.FormValue("resource") != resource {
				t.Fatal("wrong token exchange")
			}
			if req.FormValue("grant_type") == "refresh_token" {
				if req.FormValue("refresh_token") != "rotate" || req.Form.Has("scope") {
					t.Fatal("wrong refresh")
				}
				return response(`{"access_token":"next","expires_in":3600,"token_type":"bearer","refresh_token":"new"}`)
			}
			return response(fmt.Sprintf(`{"access_token":"auth","expires_in":3600,"token_type":"Bearer","refresh_token":"rotate","scope":"%s","id_token":"%s"}`, scopes, valid))
		case resource + "/models":
			if req.Header.Get("Authorization") != "Bearer next" {
				t.Fatal("credential isolation")
			}
			return response(`{"models":[{"slug":"one","visibility":"list"},{"slug":"hidden","visibility":"hide"}],"data":[{"id":"two"}]}`)
		case issuer + "/.well-known/openid-configuration":
			return response(`{"issuer":"https://auth.openai.com","revocation_endpoint":"https://auth.openai.com/revoke"}`)
		case issuer + "/revoke":
			if req.FormValue("token") != "new" || req.FormValue("token_type_hint") != "refresh_token" || req.FormValue("client_id") != clientID {
				t.Fatal("revocation")
			}
			return response("")
		default:
			t.Fatalf("unexpected endpoint %s", req.URL.Path)
			return nil, nil
		}
	})}
	for _, bad := range []string{"broken", valid + "X", token("bad", clientID, "account", exp), token("nonce", "wrong", "account", exp), token("nonce", clientID, "account", 1)} {
		if _, err := c.verify(ctx, bad, clientID, "nonce"); err == nil {
			t.Fatal("accepted invalid identity")
		}
	}
	params := url.Values{"client_id": {clientID}, "resource": {resource}, "grant_type": {"authorization_code"}}
	s, err := c.exchange(ctx, params, Session{}, "nonce")
	if err != nil || !s.HasPlan() || s.Email != "me@example.org" || s.Subject != "account" || s.ID == "" {
		t.Fatal("exchange", err)
	}
	if _, err := c.exchange(ctx, params, Session{Subject: "other", ClientID: clientID}, "nonce"); err == nil {
		t.Fatal("wrong profile")
	}
	s.Expiry = time.Now().Unix() + 5
	s, err = c.Renew(ctx, s)
	if err != nil || s.Access != "next" || s.Refresh != "new" || !s.HasPlan() {
		t.Fatal("rotation", err)
	}
	for _, pair := range []struct {
		model      string
		plan, want bool
	}{{"one", true, true}, {"two", true, false}, {"one", false, false}, {"hidden", true, false}, {"two", false, true}} {
		ok, err := c.Supports(ctx, s.Access, pair.model, pair.plan)
		if err != nil || ok != pair.want {
			t.Error(pair, err)
		}
	}
	if !c.Revoke(ctx, s) {
		t.Fatal("revoke")
	}
	loggedOut := s.SignedOut()
	if loggedOut.HasPlan() || loggedOut.Refresh != "" || loggedOut.Identity != "" || loggedOut.ClientID != clientID || loggedOut.ID != s.ID {
		t.Fatal("sign out")
	}
}
