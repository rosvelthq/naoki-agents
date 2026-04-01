package contextmanager

import (
	"strings"
)

const (
	// proseBytesPerToken is a rough byte-to-token ratio for natural language.
	// ~4 characters per token on average for English prose.
	proseBytesPerToken = 4
	// codeBytesPerToken is tighter because code has short identifiers and symbols.
	codeBytesPerToken = 3
	// codeIndicatorThreshold is the fraction of lines that must look like code
	// before we switch to the code ratio.
	codeIndicatorThreshold = 0.25
)

// EstimateTokens returns a rough token count for text content.
// It uses len(text)/4 for prose and len(text)/3 for code-heavy content.
func EstimateTokens(text string) int64 {
	if len(text) == 0 {
		return 0
	}
	divisor := proseBytesPerToken

	lines := strings.Split(text, "\n")
	if len(lines) > 3 {
		codeLines := 0
		for _, line := range lines {
			if looksLikeCode(strings.TrimSpace(line)) {
				codeLines++
			}
		}
		if float64(codeLines)/float64(len(lines)) >= codeIndicatorThreshold {
			divisor = codeBytesPerToken
		}
	}

	tokens := int64(len(text)) / int64(divisor)
	if tokens == 0 {
		tokens = 1
	}
	return tokens
}

// looksLikeCode returns true if a line has common code indicators.
func looksLikeCode(line string) bool {
	if line == "" {
		return false
	}
	indicators := []string{
		"{", "}", ";", "//", "/*", "*/",
		"import ", "func ", "def ", "class ",
		"return ", "if ", "for ", "const ", "var ", "let ",
	}
	for _, ind := range indicators {
		if strings.Contains(line, ind) {
			return true
		}
	}
	return false
}
