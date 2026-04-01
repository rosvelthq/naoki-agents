package contextmanager

import (
	"strings"
	"testing"
)

func TestEstimateTokens_Empty(t *testing.T) {
	if got := EstimateTokens(""); got != 0 {
		t.Errorf("empty string: got %d, want 0", got)
	}
}

func TestEstimateTokens_Prose(t *testing.T) {
	text := "This is a simple English sentence with some words in it."
	got := EstimateTokens(text)
	// len=57, /4 = 14
	want := int64(len(text)) / 4
	if got != want {
		t.Errorf("prose: got %d, want %d", got, want)
	}
}

func TestEstimateTokens_Code(t *testing.T) {
	code := strings.Join([]string{
		"func main() {",
		"    if err != nil {",
		"        return err",
		"    }",
		"    const x = 42",
		"    var y = x + 1",
		"    for i := 0; i < 10; i++ {",
		"        fmt.Println(i)",
		"    }",
		"}",
	}, "\n")
	got := EstimateTokens(code)
	// Should use code ratio (len/3) since >25% lines look like code
	want := int64(len(code)) / 3
	if got != want {
		t.Errorf("code: got %d, want %d", got, want)
	}
}

func TestEstimateTokens_Short(t *testing.T) {
	// Very short text should return at least 1
	got := EstimateTokens("hi")
	if got < 1 {
		t.Errorf("short text: got %d, want >= 1", got)
	}
}
