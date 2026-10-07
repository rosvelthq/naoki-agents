package memory

import "testing"

func TestContentHashIgnoresWhitespaceOnly(t *testing.T) {
	a := ContentHash("Use pnpm", "The repo\n uses   pnpm.\n")
	b := ContentHash("  Use pnpm ", "The repo uses pnpm.")
	if a != b {
		t.Fatal("whitespace changed the hash")
	}
	if a == ContentHash("Use pnpm", "The repo uses npm.") {
		t.Fatal("different text, same hash")
	}
	if ContentHash("ab", "c") == ContentHash("a", "bc") {
		t.Fatal("part boundaries are not part of the hash")
	}
	if len(a) != 64 {
		t.Fatalf("hash length = %d", len(a))
	}
}
