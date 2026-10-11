package orgkeys

import (
	"bytes"
	"context"
	"crypto/rand"
	"sync"
	"testing"
	"time"

	"naokiagents/service/core/ports/output"
)

// fakeWrapper "wraps" by xor with a fixed pad; enough to prove the service
// never stores the plain key and unwraps through the wrapper.
type fakeWrapper struct {
	mu      sync.Mutex
	unwraps int
	issued  int
}

var pad = bytes.Repeat([]byte{0x5a}, 32)

func xor(b []byte) []byte {
	out := make([]byte, len(b))
	for i := range b {
		out[i] = b[i] ^ pad[i%len(pad)]
	}
	return out
}

func (w *fakeWrapper) Name() string { return "fake" }
func (w *fakeWrapper) NewDataKey(context.Context) ([]byte, []byte, string, error) {
	w.mu.Lock()
	w.issued++
	w.mu.Unlock()
	k := make([]byte, 32)
	_, _ = rand.Read(k)
	return k, xor(k), "fake-master", nil
}
func (w *fakeWrapper) Unwrap(_ context.Context, wrapped []byte, _ string) ([]byte, error) {
	w.mu.Lock()
	w.unwraps++
	w.mu.Unlock()
	return xor(wrapped), nil
}

type memKeys struct {
	mu   sync.Mutex
	rows map[string]output.OrgDataKey
}

func (m *memKeys) Get(_ context.Context, org string) (*output.OrgDataKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if k, ok := m.rows[org]; ok {
		return &k, nil
	}
	return nil, nil
}
func (m *memKeys) Create(_ context.Context, k output.OrgDataKey) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.rows[k.OrganizationID]; ok {
		return false, nil
	}
	m.rows[k.OrganizationID] = k
	return true, nil
}

func newTestService() (*Service, *fakeWrapper, *memKeys) {
	w := &fakeWrapper{}
	keys := &memKeys{rows: map[string]output.OrgDataKey{}}
	return NewService(keys, w), w, keys
}

func TestSealOpenRoundTrip(t *testing.T) {
	s, _, keys := newTestService()
	sealed, err := s.Seal(context.Background(), "org-a", []byte("sk-live-secret"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("sk-live-secret")) {
		t.Fatal("sealed value contains the plaintext")
	}
	if k := keys.rows["org-a"]; k.Wrapper != "fake" || k.Version != 1 || len(k.WrappedKey) != 32 {
		t.Fatalf("stored key = %+v", k)
	}
	got, err := s.Open(context.Background(), "org-a", sealed)
	if err != nil || string(got) != "sk-live-secret" {
		t.Fatalf("open = %q, %v", got, err)
	}
}

func TestAnotherOrganizationCannotOpen(t *testing.T) {
	s, _, _ := newTestService()
	sealed, _ := s.Seal(context.Background(), "org-a", []byte("secret"))
	_, _ = s.Seal(context.Background(), "org-b", []byte("other"))
	if _, err := s.Open(context.Background(), "org-b", sealed); err == nil {
		t.Fatal("org-b opened org-a's secret")
	}
}

func TestTamperedValueFails(t *testing.T) {
	s, _, _ := newTestService()
	sealed, _ := s.Seal(context.Background(), "org-a", []byte("secret"))
	sealed[len(sealed)-1] ^= 1
	if _, err := s.Open(context.Background(), "org-a", sealed); err == nil {
		t.Fatal("altered value opened")
	}
}

func TestOpenWithoutKeyFailsAndDoesNotCreateOne(t *testing.T) {
	s, w, keys := newTestService()
	if _, err := s.Open(context.Background(), "org-a", []byte{formatV1, 0, 0, 0, 1, 1, 2, 3}); err == nil {
		t.Fatal("open without a key must fail")
	}
	if len(keys.rows) != 0 || w.issued != 0 {
		t.Fatal("open must not create a key")
	}
}

func TestCacheAvoidsUnwrapUntilItExpires(t *testing.T) {
	s, w, _ := newTestService()
	now := time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	sealed, _ := s.Seal(context.Background(), "org-a", []byte("x"))
	for i := 0; i < 5; i++ {
		if _, err := s.Open(context.Background(), "org-a", sealed); err != nil {
			t.Fatal(err)
		}
	}
	if w.unwraps != 1 {
		t.Fatalf("unwraps = %d, want 1 while cached", w.unwraps)
	}
	now = now.Add(cacheTTL + time.Second)
	if _, err := s.Open(context.Background(), "org-a", sealed); err != nil {
		t.Fatal(err)
	}
	if w.unwraps != 2 {
		t.Fatalf("unwraps = %d, want 2 after the cache expired", w.unwraps)
	}
}

// raceKeys answers the first Get as if the organization had no key yet, while
// another request already stored one: the exact window of a concurrent first use.
type raceKeys struct {
	*memKeys
	missedOnce bool
}

func (r *raceKeys) Get(ctx context.Context, org string) (*output.OrgDataKey, error) {
	if !r.missedOnce {
		r.missedOnce = true
		return nil, nil
	}
	return r.memKeys.Get(ctx, org)
}

func TestLosingAConcurrentFirstUseSealsWithTheStoredKey(t *testing.T) {
	w := &fakeWrapper{}
	keys := &memKeys{rows: map[string]output.OrgDataKey{}}
	winner := NewService(keys, w)
	if _, err := winner.Seal(context.Background(), "org-a", []byte("first")); err != nil {
		t.Fatal(err)
	}
	loser := NewService(&raceKeys{memKeys: keys}, w)
	sealed, err := loser.Seal(context.Background(), "org-a", []byte("v"))
	if err != nil {
		t.Fatal(err)
	}
	reader := NewService(keys, w)
	if got, err := reader.Open(context.Background(), "org-a", sealed); err != nil || string(got) != "v" {
		t.Fatalf("the loser sealed under a key that was not kept: %q, %v", got, err)
	}
}
