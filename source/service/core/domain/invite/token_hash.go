package invite

import (
	"crypto/sha256"
	"encoding/hex"
)

// HashToken returns the SHA-256 digest of a bearer invite token as lowercase hex.
func HashToken(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}
