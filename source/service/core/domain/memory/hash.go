package memory

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// ContentHash identifies a note by what it says: whitespace runs collapse to
// one space and the ends are trimmed, so reflowing a note keeps its hash.
// Parts are joined with a NUL so ("ab","c") and ("a","bc") differ.
func ContentHash(parts ...string) string {
	normalized := make([]string, len(parts))
	for i, p := range parts {
		normalized[i] = strings.Join(strings.Fields(p), " ")
	}
	sum := sha256.Sum256([]byte(strings.Join(normalized, "\x00")))
	return hex.EncodeToString(sum[:])
}
