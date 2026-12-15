// Package seal closes a value so that it can be handed to the browser in a
// cookie: the browser keeps it and cannot read or change it. It is how the
// access borrowed from a vendor is kept without storing anything at the
// service (decision 6).
package seal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
)

// Sealer seals and opens with one key.
type Sealer struct {
	aead cipher.AEAD
}

// New returns a sealer for the service's key. The key used to seal is
// derived from it, so that sealing and signing the session never share one.
func New(key []byte) *Sealer {
	m := hmac.New(sha256.New, key)
	m.Write([]byte("aleogr sealed cookies v1"))
	block, err := aes.NewCipher(m.Sum(nil))
	if err != nil {
		panic(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return &Sealer{aead: aead}
}

// Seal returns v closed, as text that fits a cookie. name says what it is;
// only the same name opens it.
func (s *Sealer) Seal(name string, v any) (string, error) {
	plain, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(s.aead.Seal(nonce, nonce, plain, []byte(name))), nil
}

// Open reads into v what Seal closed under the same name and key.
func (s *Sealer) Open(name, sealed string, v any) error {
	raw, err := base64.RawURLEncoding.DecodeString(sealed)
	if err != nil || len(raw) < s.aead.NonceSize() {
		return errors.New("seal: not a sealed value")
	}
	nonce, body := raw[:s.aead.NonceSize()], raw[s.aead.NonceSize():]
	plain, err := s.aead.Open(nil, nonce, body, []byte(name))
	if err != nil {
		return errors.New("seal: not a sealed value")
	}
	return json.Unmarshal(plain, v)
}
