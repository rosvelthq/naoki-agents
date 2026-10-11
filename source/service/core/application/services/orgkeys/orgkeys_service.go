// Package orgkeys gives each organization its own data key (envelope
// encryption): the key is created on first use, stored wrapped under the
// master key (KMS), and kept unwrapped in memory for a short while so a
// request does not call KMS for every secret.
//
// Sealed format: 1 byte format version | 4 bytes key version (big endian) |
// 12-byte nonce | AES-256-GCM ciphertext. The organization id is the
// associated data, so a sealed value moved to another organization fails.
package orgkeys

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

const (
	formatV1  byte = 1
	headerLen      = 1 + 4
	cacheTTL       = 15 * time.Minute
)

var _ interfaces.OrgKeysService = (*Service)(nil)

type cached struct {
	aead    cipher.AEAD
	version int
	until   time.Time
}

type Service struct {
	keys    output.OrgDataKeyRepository
	wrapper output.KeyWrapper
	now     func() time.Time

	mu    sync.Mutex
	cache map[string]cached
}

func NewService(keys output.OrgDataKeyRepository, wrapper output.KeyWrapper) *Service {
	return &Service{keys: keys, wrapper: wrapper, now: time.Now, cache: map[string]cached{}}
}

func (s *Service) Seal(ctx context.Context, organizationID string, plaintext []byte) ([]byte, error) {
	if organizationID == "" {
		return nil, errors.New("seal: organization id is required")
	}
	k, err := s.key(ctx, organizationID, true)
	if err != nil {
		return nil, err
	}
	out := make([]byte, headerLen, headerLen+k.aead.NonceSize()+len(plaintext)+k.aead.Overhead())
	out[0] = formatV1
	binary.BigEndian.PutUint32(out[1:headerLen], uint32(k.version))
	nonce := make([]byte, k.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out = append(out, nonce...)
	return k.aead.Seal(out, nonce, plaintext, []byte(organizationID)), nil
}

func (s *Service) Open(ctx context.Context, organizationID string, sealed []byte) ([]byte, error) {
	if organizationID == "" {
		return nil, errors.New("open: organization id is required")
	}
	if len(sealed) < headerLen || sealed[0] != formatV1 {
		return nil, errors.New("open: unknown sealed format")
	}
	k, err := s.key(ctx, organizationID, false)
	if err != nil {
		return nil, err
	}
	if v := int(binary.BigEndian.Uint32(sealed[1:headerLen])); v != k.version {
		return nil, fmt.Errorf("open: sealed with key version %d, organization key is version %d", v, k.version)
	}
	body := sealed[headerLen:]
	n := k.aead.NonceSize()
	if len(body) < n {
		return nil, errors.New("open: sealed value too short")
	}
	plain, err := k.aead.Open(nil, body[:n], body[n:], []byte(organizationID))
	if err != nil {
		return nil, errors.New("open: sealed value does not belong to this organization or was altered")
	}
	return plain, nil
}

// key returns the organization's unwrapped key from the cache, the store, or
// (when create is set and the organization has none) a new one.
func (s *Service) key(ctx context.Context, org string, create bool) (cached, error) {
	s.mu.Lock()
	if c, ok := s.cache[org]; ok && s.now().Before(c.until) {
		s.mu.Unlock()
		return c, nil
	}
	s.mu.Unlock()

	stored, err := s.keys.Get(ctx, org)
	if err != nil {
		return cached{}, err
	}
	if stored == nil {
		if !create {
			return cached{}, errors.New("open: organization has no data key")
		}
		if stored, err = s.create(ctx, org); err != nil {
			return cached{}, err
		}
	}
	if stored.Wrapper != s.wrapper.Name() {
		return cached{}, fmt.Errorf("organization key is wrapped by %q, this install uses %q", stored.Wrapper, s.wrapper.Name())
	}
	plain, err := s.wrapper.Unwrap(ctx, stored.WrappedKey, stored.KeyRef)
	if err != nil {
		return cached{}, err
	}
	aead, err := newAEAD(plain)
	clear(plain)
	if err != nil {
		return cached{}, err
	}
	c := cached{aead: aead, version: stored.Version, until: s.now().Add(cacheTTL)}
	s.mu.Lock()
	s.cache[org] = c
	s.mu.Unlock()
	return c, nil
}

// create stores a new key for the organization. Two requests may race to do
// it; the store keeps the first and the loser reads that one back.
func (s *Service) create(ctx context.Context, org string) (*output.OrgDataKey, error) {
	plain, wrapped, ref, err := s.wrapper.NewDataKey(ctx)
	if err != nil {
		return nil, err
	}
	clear(plain)
	k := output.OrgDataKey{OrganizationID: org, WrappedKey: wrapped, Wrapper: s.wrapper.Name(), KeyRef: ref, Version: 1}
	created, err := s.keys.Create(ctx, k)
	if err != nil {
		return nil, err
	}
	if created {
		return &k, nil
	}
	existing, err := s.keys.Get(ctx, org)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, errors.New("organization key vanished after a concurrent create")
	}
	return existing, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
