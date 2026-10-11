// Package local wraps data keys with AES-256-GCM under a master key taken from
// configuration. It stands in for KMS on local and self-hosted installs, where
// the operator keeps the master key.
package local

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"

	"naokiagents/service/core/ports/output"
)

var _ output.KeyWrapper = (*Wrapper)(nil)

type Wrapper struct {
	aead cipher.AEAD
	ref  string
}

// New takes the master key as base64 of 32 bytes. The key reference stored
// with each wrapped key is a fingerprint of the master key, so a key wrapped
// under another master key is refused instead of decrypted into garbage.
func New(masterKeyB64 string) (*Wrapper, error) {
	master, err := base64.StdEncoding.DecodeString(masterKeyB64)
	if err != nil {
		return nil, fmt.Errorf("local key wrapper: master key is not base64: %w", err)
	}
	if len(master) != 32 {
		return nil, fmt.Errorf("local key wrapper: master key must be 32 bytes, got %d", len(master))
	}
	block, err := aes.NewCipher(master)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(master)
	return &Wrapper{aead: aead, ref: "local:" + hex.EncodeToString(sum[:8])}, nil
}

func (w *Wrapper) Name() string { return "local" }

func (w *Wrapper) NewDataKey(context.Context) ([]byte, []byte, string, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, nil, "", err
	}
	nonce := make([]byte, w.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, "", err
	}
	wrapped := w.aead.Seal(nonce, nonce, key, []byte(w.ref))
	return key, wrapped, w.ref, nil
}

func (w *Wrapper) Unwrap(_ context.Context, wrapped []byte, keyRef string) ([]byte, error) {
	if keyRef != w.ref {
		return nil, fmt.Errorf("local key wrapper: key was wrapped under %q, this install's master key is %q", keyRef, w.ref)
	}
	n := w.aead.NonceSize()
	if len(wrapped) < n {
		return nil, errors.New("local key wrapper: wrapped key too short")
	}
	return w.aead.Open(nil, wrapped[:n], wrapped[n:], []byte(keyRef))
}
