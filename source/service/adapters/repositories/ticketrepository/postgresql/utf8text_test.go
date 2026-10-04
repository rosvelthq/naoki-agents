package postgresql

import (
	"testing"
)

func TestUTF8Text_ReplacesInvalidSequence(t *testing.T) {
	t.Parallel()
	// Exact stage failure pattern: 0xc3 0xe2 is not valid UTF-8
	// (0xc3 starts a 2-byte sequence; 0xe2 is not a continuation).
	raw := string([]byte{0xc3, 0xe2})
	got := utf8Text(raw)
	if got == raw {
		t.Fatalf("expected sanitization, got identical %q", got)
	}
	want := "\uFFFD"
	if got != want {
		t.Fatalf("got %q (% x) want %q", got, got, want)
	}
}

func TestUTF8Text_PreservesValid(t *testing.T) {
	t.Parallel()
	in := "café · 日本語"
	if got := utf8Text(in); got != in {
		t.Fatalf("got %q want %q", got, in)
	}
	if got := utf8Text(""); got != "" {
		t.Fatalf("empty → %q", got)
	}
}

func TestUTF8Text_ReplacesNUL(t *testing.T) {
	t.Parallel()
	// Shell output can carry NUL: valid UTF-8, still rejected by Postgres TEXT.
	if got, want := utf8Text("a\x00b"), "a\uFFFDb"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if got, want := utf8Text("\x00"+string([]byte{0xc3, 0xe2})), "\uFFFD\uFFFD"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
