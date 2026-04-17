package github

import (
	"context"
	"crypto/rsa"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	gh "github.com/google/go-github/v68/github"

	"naokiagents/service/core/ports/output"
)

var _ output.VCSProviderRegistry = (*Registry)(nil)

// Config holds the GitHub App credentials needed to authenticate.
type Config struct {
	AppID         int64
	PrivateKeyPEM []byte
	WebhookSecret string
}

// Registry manages GitHub App authentication and produces installation-scoped
// VCSProvider instances. Tokens are cached per installation ID and auto-renewed.
type Registry struct {
	cfg   Config
	key   *rsa.PrivateKey
	mu    sync.RWMutex
	cache map[int64]cachedEntry
}

type cachedEntry struct {
	client *gh.Client
	token  string
	expiry time.Time
}

// NewRegistry parses the private key and returns a ready-to-use Registry.
func NewRegistry(cfg Config) (*Registry, error) {
	key, err := jwt.ParseRSAPrivateKeyFromPEM(cfg.PrivateKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("parse GitHub App private key: %w", err)
	}
	return &Registry{
		cfg:   cfg,
		key:   key,
		cache: make(map[int64]cachedEntry),
	}, nil
}

// ForInstallation returns a VCSProvider authenticated for the given installation.
// The installationID is the GitHub-native installation ID (numeric, stored as string
// in vcs.Installation.ExternalID).
func (r *Registry) ForInstallation(ctx context.Context, installationID string) (output.VCSProvider, error) {
	id, err := strconv.ParseInt(installationID, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid GitHub installation ID %q: %w", installationID, err)
	}
	client, err := r.authenticatedClient(ctx, id)
	if err != nil {
		return nil, err
	}
	tokenSource := func(ctx context.Context) (string, error) {
		return r.installationToken(ctx, id)
	}
	return newProvider(client, tokenSource), nil
}
