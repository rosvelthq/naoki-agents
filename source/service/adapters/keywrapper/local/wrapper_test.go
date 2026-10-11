package local

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"testing"
)

func masterKey(t *testing.T) string {
	t.Helper()
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(k)
}

func TestWrapUnwrap(t *testing.T) {
	w, err := New(masterKey(t))
	if err != nil {
		t.Fatal(err)
	}
	plain, wrapped, ref, err := w.NewDataKey(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(plain) != 32 || bytes.Contains(wrapped, plain) {
		t.Fatalf("data key len %d, wrapped must not contain it", len(plain))
	}
	got, err := w.Unwrap(context.Background(), wrapped, ref)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("unwrap = %x, %v; want %x", got, err, plain)
	}
}

func TestUnwrapUnderAnotherMasterKeyFails(t *testing.T) {
	a, _ := New(masterKey(t))
	b, _ := New(masterKey(t))
	_, wrapped, ref, _ := a.NewDataKey(context.Background())
	if _, err := b.Unwrap(context.Background(), wrapped, ref); err == nil {
		t.Fatal("a key wrapped under another master key must not unwrap")
	}
}

func TestRejectsBadMasterKey(t *testing.T) {
	for _, k := range []string{"", "not base64!", base64.StdEncoding.EncodeToString([]byte("short"))} {
		if _, err := New(k); err == nil {
			t.Fatalf("New(%q) should fail", k)
		}
	}
}
