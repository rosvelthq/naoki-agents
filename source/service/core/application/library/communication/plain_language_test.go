package communication

import (
	"strings"
	"testing"
)

func TestPlainLanguage_DefaultsToNonTechnicalWithDetailsLast(t *testing.T) {
	for _, want := range []string{"not technical", "what happened", "what they can do next", "Details:", "formal or informal"} {
		if !strings.Contains(PlainLanguage, want) {
			t.Fatalf("PlainLanguage missing %q", want)
		}
	}
}
