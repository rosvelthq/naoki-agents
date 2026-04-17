package github

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"

	gh "github.com/google/go-github/v68/github"
)

// rsaKeyPEM generates a throwaway RSA private key and returns it PEM-encoded.
func rsaKeyPEM(t *testing.T) []byte {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}
	der := x509.MarshalPKCS1PrivateKey(key)
	return pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: der})
}

func TestForInstallation_NonNumericID(t *testing.T) {
	r := &Registry{
		cfg:   Config{AppID: 1},
		key:   testRSAKey(t),
		cache: make(map[int64]cachedEntry),
	}

	_, err := r.ForInstallation(context.Background(), "not-a-number")
	if err == nil {
		t.Error("expected an error for non-numeric installation ID, got nil")
	}
}

func TestForInstallation_ValidID_ReturnsProvider(t *testing.T) {
	r := &Registry{
		cfg:   Config{AppID: 1},
		key:   testRSAKey(t),
		cache: make(map[int64]cachedEntry),
	}

	// Pre-seed the cache so authenticatedClient does not hit the real API.
	r.cache[42] = cachedEntry{
		client: gh.NewClient(nil),
		expiry: time.Now().Add(1 * time.Hour),
	}

	provider, err := r.ForInstallation(context.Background(), "42")
	if err != nil {
		t.Fatalf("ForInstallation: %v", err)
	}
	if provider == nil {
		t.Error("expected a non-nil VCSProvider")
	}
}

func TestNewRegistry_BadPEM(t *testing.T) {
	_, err := NewRegistry(Config{
		AppID:         1,
		PrivateKeyPEM: []byte("not valid pem"),
	})
	if err == nil {
		t.Error("expected error for invalid PEM, got nil")
	}
}

func TestNewRegistry_ValidPEM(t *testing.T) {
	r, err := NewRegistry(Config{
		AppID:         99,
		PrivateKeyPEM: rsaKeyPEM(t),
	})
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	if r == nil {
		t.Error("expected non-nil Registry")
	}
}
