package auth

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
)

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// audience is one name or a list of names.
type audience []string

func (a *audience) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		*a = audience{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return err
	}
	*a = many
	return nil
}

type claims struct {
	Issuer   string   `json:"iss"`
	Subject  string   `json:"sub"`
	Audience audience `json:"aud"`
	Party    string   `json:"azp"`
	Expires  int64    `json:"exp"`
	Nonce    string   `json:"nonce"`
}

// verify proves that the identity token was signed by the doorkeeper, for
// this console, for this sign-in attempt, and is still valid.
func (a *Auth) verify(ctx context.Context, token, nonce string) (Identity, error) {
	var none Identity
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return none, errors.New("identity token: not in three parts")
	}
	var head struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := decodePart(parts[0], &head); err != nil {
		return none, fmt.Errorf("identity token header: %w", err)
	}
	if head.Alg != "RS256" {
		return none, fmt.Errorf("identity token: signature kind %q is not accepted", head.Alg)
	}
	key, err := a.key(ctx, head.Kid)
	if err != nil {
		return none, err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return none, errors.New("identity token: unreadable signature")
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], sig); err != nil {
		return none, errors.New("identity token: the signature is not the doorkeeper's")
	}

	var c claims
	if err := decodePart(parts[1], &c); err != nil {
		return none, fmt.Errorf("identity token content: %w", err)
	}
	if c.Issuer != a.cfg.Issuer {
		return none, fmt.Errorf("identity token: issued by %q, not by the doorkeeper", c.Issuer)
	}
	forUs := false
	for _, aud := range c.Audience {
		forUs = forUs || aud == a.cfg.ClientID
	}
	if !forUs {
		return none, errors.New("identity token: made for another application")
	}
	if (len(c.Audience) > 1 || c.Party != "") && c.Party != a.cfg.ClientID {
		return none, errors.New("identity token: asked for by another application")
	}
	if !a.cfg.Now().Before(time.Unix(c.Expires, 0)) {
		return none, errors.New("identity token: expired")
	}
	if c.Nonce == "" || subtle.ConstantTimeCompare([]byte(c.Nonce), []byte(nonce)) != 1 {
		return none, errors.New("identity token: does not belong to this sign-in (nonce)")
	}
	if c.Subject == "" {
		return none, errors.New("identity token: no subject")
	}
	return Identity{Issuer: c.Issuer, Subject: c.Subject}, nil
}

// key finds the doorkeeper's public key by its name. An unknown name makes
// the keys be read again, at most once a minute: doorkeepers change keys.
func (a *Auth) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	p, err := a.discover(ctx)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	k, ok := a.keys[kid]
	now := a.cfg.Now()
	if a.keys == nil || now.Sub(a.keysAt) > cacheMaxAge || (!ok && now.Sub(a.keysAt) > time.Minute) {
		var set struct {
			Keys []jwk `json:"keys"`
		}
		if err := a.getJSON(ctx, p.JWKSURI, &set); err != nil {
			return nil, fmt.Errorf("reading the doorkeeper's keys: %w", err)
		}
		a.keys, a.keysAt = map[string]jwk{}, now
		for _, k := range set.Keys {
			if k.Kty == "RSA" && (k.Use == "" || k.Use == "sig") {
				a.keys[k.Kid] = k
			}
		}
		k, ok = a.keys[kid]
	}
	if !ok {
		return nil, errors.New("identity token: signed with a key the doorkeeper does not publish")
	}
	n, err1 := base64.RawURLEncoding.DecodeString(k.N)
	e, err2 := base64.RawURLEncoding.DecodeString(k.E)
	if err1 != nil || err2 != nil || len(n) < 256 || len(e) == 0 || len(e) > 4 {
		return nil, errors.New("the doorkeeper published an unusable key")
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}, nil
}

func decodePart(part string, v any) error {
	raw, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}
