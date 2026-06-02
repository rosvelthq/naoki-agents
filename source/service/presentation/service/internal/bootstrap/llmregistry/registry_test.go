package llmregistry

import "testing"

func TestRegistry_Client_UnknownProviderUsesMock(t *testing.T) {
	r := NewFromEnv()
	c1 := r.Client("not-a-real-provider")
	c2 := r.Client("not-a-real-provider")
	if c1 == nil || c1 != c2 {
		t.Fatal("expected stable mock client for unknown provider")
	}
}
