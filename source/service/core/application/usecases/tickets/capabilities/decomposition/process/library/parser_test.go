package library

import (
	"strings"
	"testing"
)

func TestParseDecomposition_EmptyChildrenIsValid(t *testing.T) {
	parsed, err := ParseDecomposition(`{"summary":"stays whole","reasoning":"bounded","children":[]}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(parsed.Children) != 0 {
		t.Fatalf("want 0 children, got %d", len(parsed.Children))
	}
}

func TestParseDecomposition_TitleLengthCountsRunesNotBytes(t *testing.T) {
	// MaxTitleLength runes of a 3-byte character: valid by character count,
	// would exceed MaxTitleLength when measured in bytes.
	title := strings.Repeat("あ", MaxTitleLength)
	raw := `{"summary":"s","reasoning":"r","children":[{"title":"` + title + `","body":"b"}]}`
	if _, err := ParseDecomposition(raw); err != nil {
		t.Fatalf("title of %d chars should be accepted: %v", MaxTitleLength, err)
	}

	tooLong := strings.Repeat("あ", MaxTitleLength+1)
	raw = `{"summary":"s","reasoning":"r","children":[{"title":"` + tooLong + `","body":"b"}]}`
	if _, err := ParseDecomposition(raw); err == nil {
		t.Fatalf("title of %d chars should be rejected", MaxTitleLength+1)
	}
}

func TestParseDecomposition_DuplicateTitlesAreNormalized(t *testing.T) {
	raw := `{"summary":"s","reasoning":"r","children":[` +
		`{"title":"Build Header","body":"a"},` +
		`{"title":"build   header","body":"b"}]}`
	if _, err := ParseDecomposition(raw); err == nil {
		t.Fatal("case/whitespace-variant duplicate titles should be rejected")
	}
}
