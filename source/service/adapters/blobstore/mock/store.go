// Package mock is an in-memory [output.BlobStore] for tests: a
// map+mutex of stored objects with a Now seam for deterministic signed
// URL expiry. It is a real conformance-checked implementation, not a
// hand-stubbed fake, so it can back use-case and integration tests.
package mock

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"naokiagents/service/core/ports/output"
)

type object struct {
	data        []byte
	contentType string
}

// Store keeps objects in memory keyed by their storage path.
type Store struct {
	mu      sync.Mutex
	objects map[string]object

	// Now is the clock used to compute signed-URL expiry. Defaults to
	// time.Now; override in tests for determinism.
	Now func() time.Time
}

var _ output.BlobStore = (*Store)(nil)

func New() *Store {
	return &Store{
		objects: make(map[string]object),
		Now:     time.Now,
	}
}

func (s *Store) Put(_ context.Context, key string, r io.Reader, contentType string, _ int64) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[key] = object{data: data, contentType: contentType}
	return nil
}

func (s *Store) SignedURL(_ context.Context, key string, ttl time.Duration) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.objects[key]; !ok {
		return "", output.ErrObjectNotFound
	}
	exp := s.Now().Add(ttl).Unix()
	return fmt.Sprintf("mock://blob/%s?exp=%d", key, exp), nil
}

func (s *Store) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, key)
	return nil
}

// Get returns the stored bytes for key, for test assertions. The second
// result reports whether the key exists.
func (s *Store) Get(key string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objects[key]
	if !ok {
		return nil, false
	}
	return bytes.Clone(o.data), true
}

// Len reports how many objects are currently stored.
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.objects)
}
