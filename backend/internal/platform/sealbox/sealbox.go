// Package sealbox seals small secrets kept in our database (AES-256-GCM). One server key (CRM_TOKEN_KEY) serves
// several purposes: each gets its own key, derived from it with HMAC-SHA256, so a value sealed for one purpose
// can't be opened as another.
package sealbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
)

type Box struct{ aead cipher.AEAD }

// New returns nil, nil when key is empty (nothing is sealed, so nothing is kept). key: 32 bytes, base64url.
func New(key, purpose string) (*Box, error) {
	if key == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(key, "="))
	if err != nil || len(raw) != 32 {
		return nil, errors.New("the seal key must be 32 bytes, base64url")
	}
	mac := hmac.New(sha256.New, raw)
	mac.Write([]byte("eduline sealbox: " + purpose))
	block, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Seal: nonce, then the sealed value. ad binds it to where it is kept (a row's key), so it can't be moved.
func (b *Box) Seal(plain, ad []byte) []byte {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		panic(err) // crypto/rand doesn't fail
	}
	return b.aead.Seal(nonce, nonce, plain, ad)
}

func (b *Box) Open(sealed, ad []byte) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(sealed) < n {
		return nil, errors.New("sealbox: too short")
	}
	return b.aead.Open(nil, sealed[:n], sealed[n:], ad)
}
