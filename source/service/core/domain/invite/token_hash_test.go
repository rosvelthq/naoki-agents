package invite

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestHashToken_matchesSHA256Hex(t *testing.T) {
	const plaintext = "deadbeef"
	sum := sha256.Sum256([]byte(plaintext))
	want := hex.EncodeToString(sum[:])
	if got := HashToken(plaintext); got != want {
		t.Fatalf("HashToken = %q, want %q", got, want)
	}
}

func TestHashToken_empty(t *testing.T) {
	sum := sha256.Sum256(nil)
	want := hex.EncodeToString(sum[:])
	if got := HashToken(""); got != want {
		t.Fatalf("HashToken(\"\") = %q, want %q", got, want)
	}
}
