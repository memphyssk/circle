package siwc

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"slices"
	"strings"
	"time"
)

type identity struct {
	Issuer    string          `json:"iss"`
	Subject   string          `json:"sub"`
	Audience  json.RawMessage `json:"aud"`
	Party     string          `json:"azp"`
	Nonce     string
	Email     string
	Expiry    int64 `json:"exp"`
	Issued    int64 `json:"iat"`
	NotBefore int64 `json:"nbf"`
}
type jwk struct{ KID, Kty, Use, Alg, N, E string }

// Match only the issuer's RS256 signing keys. Never follow jku/x5u links
// embedded in a token. This runs once per login or updated ID token.
func (c Client) verify(ctx context.Context, raw, client, nonce string) (identity, error) {
	if len(raw) > 65536 {
		return identity{}, errIdentity
	}
	fields := strings.Split(raw, ".")
	if len(fields) != 3 {
		return identity{}, errIdentity
	}
	decode := base64.RawURLEncoding.Strict().DecodeString
	head, e1 := decode(fields[0])
	body, e2 := decode(fields[1])
	sig, e3 := decode(fields[2])
	var h struct {
		Alg, Kid string
		Crit     []string
	}
	if e1 != nil || e2 != nil || e3 != nil || json.Unmarshal(head, &h) != nil || h.Alg != "RS256" || h.Kid == "" || len(h.Crit) > 0 {
		return identity{}, errIdentity
	}
	var ks struct{ Keys []jwk }
	if _, err := c.request(ctx, issuer+"/.well-known/jwks.json", nil, "", &ks); err != nil {
		return identity{}, err
	}
	var key *rsa.PublicKey
	for _, k := range ks.Keys {
		if k.KID != h.Kid {
			continue
		}
		if key != nil || k.Kty != "RSA" || k.Use != "" && k.Use != "sig" || k.Alg != "" && k.Alg != "RS256" {
			return identity{}, errIdentity
		}
		n, e1 := decode(k.N)
		exp, e2 := decode(k.E)
		if e1 != nil || e2 != nil || len(n) < 256 || len(n) > 1024 || len(exp) == 0 || len(exp) > 4 {
			return identity{}, errIdentity
		}
		e := int(new(big.Int).SetBytes(exp).Int64())
		if e < 3 || e%2 == 0 || e > 2147483647 {
			return identity{}, errIdentity
		}
		key = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: e}
	}
	digest := sha256.Sum256([]byte(fields[0] + "." + fields[1]))
	if key == nil || key.N.BitLen() < 2048 || rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig) != nil {
		return identity{}, errIdentity
	}
	var id identity
	if json.Unmarshal(body, &id) != nil {
		return identity{}, errIdentity
	}
	var audiences []string
	if json.Unmarshal(id.Audience, &audiences) != nil {
		var aud string
		if json.Unmarshal(id.Audience, &aud) != nil {
			return identity{}, errIdentity
		}
		audiences = []string{aud}
	}
	now := time.Now().Unix()
	if !slices.Contains(audiences, client) || (len(audiences) > 1 || id.Party != "") && id.Party != client ||
		id.Issuer != issuer || strings.TrimSpace(id.Subject) == "" || id.Expiry <= now || id.Issued <= 0 || id.Issued > now+5 || id.NotBefore > now+5 ||
		nonce != "" && subtle.ConstantTimeCompare([]byte(nonce), []byte(id.Nonce)) != 1 {
		return identity{}, errIdentity
	}
	return id, nil
}
